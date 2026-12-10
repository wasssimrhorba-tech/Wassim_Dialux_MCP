package autonomy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

func fixture(t *testing.T, name string) Brief {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var b Brief
	if err = json.Unmarshal(data, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func pointer[V any](v V) *V { return &v }

func issueCodes(result Result) map[string]bool {
	out := map[string]bool{}
	for _, gate := range result.Gates {
		for _, issue := range gate.Issues {
			out[issue.Code] = true
		}
	}
	return out
}

func TestBriefReadyForCalculation(t *testing.T) {
	out, err := Validate(fixture(t, "ready-for-calculation"))
	if err != nil || out.Status != "ready" || out.NextStage != "" {
		t.Fatalf("expected ready: %+v, %v", out, err)
	}
	if out.Gates[2].Status != "ready" || out.Gates[3].Status != "not_requested" || out.Gates[4].Status != "not_requested" {
		t.Fatalf("wrong stage scope: %+v", out.Gates)
	}
}

func TestBriefReportsMissingInputsTogether(t *testing.T) {
	out, err := Validate(fixture(t, "blocked-incomplete-brief"))
	if err != nil || out.Status != "blocked" || out.NextStage != "design" {
		t.Fatalf("expected design blocked: %+v, %v", out, err)
	}
	codes := issueCodes(out)
	for _, want := range []string{"geometry_missing", "applicability_missing", "rooms_missing", "calculation_missing", "luminaires_missing", "approval_missing_or_stale"} {
		if !codes[want] {
			t.Errorf("no %s in %+v", want, codes)
		}
	}
}

func TestBriefRejectsUnsafeEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Brief)
		stage  string
		code   string
	}{
		{"drawing used as independent check", func(b *Brief) { b.Geometry.KnownDimension.ReferenceEvidenceID = "geometry" }, "design", "dimension_not_independent"},
		{"truncated unit scale", func(b *Brief) { b.Geometry.MetersPerSourceUnit = pointer(1.0) }, "design", "unit_scale_conflict"},
		{"converted known dimension differs", func(b *Brief) { b.Geometry.KnownDimension.ObservedSourceUnits = pointer(4990.0 - 1) }, "design", "known_dimension_mismatch"},
		{"invalid uniformity ratio", func(b *Brief) {
			c := &b.Rooms[0].Criteria[0]
			c.Metric = "uniformity_u0"
			c.Unit = "ratio"
			c.Limit = pointer(60.0)
		}, "design", "criterion_metric_units"},
		{"ghost result surface", func(b *Brief) { b.Rooms[0].Criteria[0].SurfaceID = "other" }, "design", "criterion_surface_missing"},
		{"native build changed", func(b *Brief) { b.Calculation.ObservedVendorBuild = "5.15.0.1" }, "calculate", "vendor_build_unverified"},
		{"catalog drifted", func(b *Brief) { b.Calculation.ObservedToolSchemaSHA256 = strings.Repeat("3", 64) }, "calculate", "mcp_schema_unverified"},
		{"room isolation conflicts", func(b *Brief) { b.Calculation.Mode = "room_independent" }, "calculate", "interreflection_requires_full_project"},
		{"invalid model backup", func(b *Brief) { b.Calculation.BackupEvidenceID = "input" }, "calculate", "backup_not_separate"},
		{"stale approval scope", func(b *Brief) { b.Approvals[0].ScopeRevision = "rev-previous" }, "calculate", "approval_missing_or_stale"},
		{"room uses placeholder product", func(b *Brief) { b.Rooms[0].LuminaireIDs = []string{"marker"} }, "calculate", "room_fixture_unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			brief := fixture(t, "ready-for-calculation")
			tc.change(&brief)
			out, err := Validate(brief)
			if err != nil || out.Status != "blocked" || out.NextStage != tc.stage || !issueCodes(out)[tc.code] {
				t.Fatalf("expected %s at %s: %+v, %v", tc.code, tc.stage, out, err)
			}
		})
	}
}

func TestOptimizationIsOptInAndBounded(t *testing.T) {
	brief := fixture(t, "ready-for-calculation")
	brief.TargetStage = "optimize"
	brief.Optimization = &Optimization{Objective: "Minimize installed W at fixed lighting metrics", AdjustableInputs: []string{"fixture position"}, FixedConstraints: []string{"same photometry and scene"}, StopCondition: "stop when no candidate improves W", MaxCandidates: 26, MaxMinutes: 45, CheckpointID: "backup"}
	brief.Approvals = append(brief.Approvals, Approval{Action: "run_optimization", ScopeRevision: brief.ScopeRevision, ApprovedBy: "Synthetic reviewer", ApprovedAt: "2026-12-10T21:00:00Z", RecordEvidenceID: "authorization"})
	out, err := Validate(brief)
	if err != nil || out.NextStage != "optimize" || !issueCodes(out)["optimization_candidate_budget_invalid"] {
		t.Fatalf("expected bounded optimization: %+v, %v", out, err)
	}
	brief.Optimization.MaxCandidates = 12
	out, err = Validate(brief)
	if err != nil || out.Status != "ready" {
		t.Fatalf("expected ready optimization: %+v, %v", out, err)
	}
}

func TestReleaseBindingAndScope(t *testing.T) {
	brief := fixture(t, "ready-for-calculation")
	brief.TargetStage = "release"
	digest := strings.Repeat("a", 64)
	brief.Artifacts = append(brief.Artifacts, Artifact{ID: "result", Role: "result", Locator: "fixture://results/model-pdf", SHA256: digest}, Artifact{ID: "review", Role: "qa", Locator: "fixture://qa/completed-notes", SHA256: strings.Repeat("b", 64)})
	brief.Review = &Review{Engine: "DIALux evo", ResultEvidenceID: "result", QARecordEvidenceID: "review", ResultProjectSHA256: brief.Calculation.InputProjectSHA256, Mode: brief.Calculation.Mode, SceneIDs: []string{"S1"}, RoomIDs: []string{"O1"}, Completed: pointer(true), AllRequiredSurfacesChecked: pointer(true), OpenBlockingIssues: pointer(0)}
	brief.Approvals = append(brief.Approvals, Approval{Action: "release_report", ScopeRevision: brief.ScopeRevision, ApprovedBy: "Synthetic reviewer", ApprovedAt: "2026-12-10T21:00:00Z", RecordEvidenceID: "authorization", ResultSHA256: digest})
	out, err := Validate(brief)
	if err != nil || out.Status != "ready" || out.Gates[3].Status != "not_requested" {
		t.Fatalf("release should allow an approved calculation without optimization: %+v, %v", out, err)
	}
	brief.Approvals[1].ResultSHA256 = strings.Repeat("3", 64)
	brief.Review.RoomIDs = []string{"different-room"}
	out, err = Validate(brief)
	if err != nil || out.NextStage != "release" {
		t.Fatalf("expected review blocked: %+v, %v", out, err)
	}
	for _, code := range []string{"review_scope_mismatch", "review_room_coverage_missing", "approval_missing_or_stale"} {
		if !issueCodes(out)[code] {
			t.Errorf("missing %s", code)
		}
	}
}

func TestBriefRejectsUnsupportedContract(t *testing.T) {
	for _, b := range []Brief{{SchemaVersion: 99, TargetStage: "inventory"}, {SchemaVersion: 1, TargetStage: "run-anything"}} {
		if _, err := Validate(b); err == nil {
			t.Fatalf("accepted unknown brief contract: %+v", b)
		}
	}
}

func TestSavedSchemasMatchRuntimeTypes(t *testing.T) {
	for _, tc := range []struct {
		filename string
		typ      reflect.Type
	}{
		{"project-brief.schema.json", reflect.TypeFor[Brief]()}, {"brief-validation.schema.json", reflect.TypeFor[Result]()},
	} {
		schema, err := jsonschema.ForType(tc.typ, nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := json.MarshalIndent(schema, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, '\n')
		path := filepath.Join("schemas", tc.filename)
		// An explicit opt-in regenerates tracked schema artifacts after an intentional type change.
		if os.Getenv("DIALUX_UPDATE_BRIEF_SCHEMAS") == "1" {
			if err = os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(want) {
			t.Errorf("%s differs from runtime types; regenerate with DIALUX_UPDATE_BRIEF_SCHEMAS=1: %v", path, err)
		}
	}
}

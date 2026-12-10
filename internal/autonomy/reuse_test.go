package autonomy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReuseChecksBasisAndSavedEvidence(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	sha := func(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
	source := []byte("test project state")
	result := []byte("test saved result")
	interreflection := true
	in := ReuseRequest{Basis: ReuseBasis{
		InputProjectPath: write("input.evo", source),
		VendorBuild:      "5.14.1.2", ToolContractSHA256: strings.Repeat("a", 64),
		Mode: "full_project", InterreflectionRequired: &interreflection,
		RoomIDs: []string{"room-B", "room-A"}, SurfaceIDs: []string{"surface-1"}, SceneIDs: []string{"scene-1"},
		LightingInputsSHA256: sha([]byte("manifest")), CalculationSettingsSHA256: sha([]byte("settings")),
		CriteriaSHA256: sha([]byte("criteria")),
	}}
	check := func(req ReuseRequest, want string, reason string) ReuseDecision {
		t.Helper()
		got, err := CheckReuse(ctx, req)
		if err != nil || got.Status != want || (reason != "" && !slices.Contains(got.Reasons, reason)) {
			t.Fatalf("want %q %q, got %+v (%v)", want, reason, got, err)
		}
		return got
	}
	initial := check(in, "fingerprinted", "")
	moved := in
	moved.Basis.InputProjectPath = write("same-bytes.evo", source)
	moved.Basis.RoomIDs = []string{"room-A", "room-B"}
	moved.Basis.ToolContractSHA256 = strings.ToUpper(in.Basis.ToolContractSHA256)
	if same := check(moved, "fingerprinted", ""); initial.BasisSHA256 != same.BasisSHA256 ||
		initial.InputProjectSHA256 != sha(source) || in.Basis.RoomIDs[0] != "room-B" {
		t.Fatal("fingerprint should ignore casing, order and path, and retain the request order")
	}
	qaRecord := map[string]any{
		"schema_version": 1, "calculation_basis_sha256": initial.BasisSHA256,
		"scope": "full_project", "overall": "pass",
		"runtime": map[string]string{"dialux_version": in.Basis.VendorBuild, "contract_sha256": in.Basis.ToolContractSHA256},
		"checks":  []any{map[string]any{"status": "pass", "evidence": []any{map[string]string{"sha256": sha(result)}}}},
	}
	qaData, err := json.Marshal(qaRecord)
	if err != nil {
		t.Fatal(err)
	}
	prior := SavedRun{BasisSHA256: initial.BasisSHA256, Completed: true, CoverageVerified: true, QAStatus: "pass",
		ResultPath: write("saved.evo", result), ResultSHA256: sha(result),
		QAPath: write("qa.json", qaData), QASHA256: sha(qaData)}
	in.Prior = &prior
	check(in, "reusable", "")
	moved.Prior = &prior
	check(moved, "reusable", "")
	for name, change := range map[string]func(*ReuseBasis){
		"criteria":        func(b *ReuseBasis) { b.CriteriaSHA256 = sha([]byte("new criteria")) },
		"surface":         func(b *ReuseBasis) { b.SurfaceIDs = []string{"surface-2"} },
		"runtime":         func(b *ReuseBasis) { b.VendorBuild = "other" },
		"interreflection": func(b *ReuseBasis) { different := false; b.InterreflectionRequired = &different },
		"project":         func(b *ReuseBasis) { b.InputProjectPath = write("revised.evo", []byte("revision")) },
	} {
		t.Run(name, func(t *testing.T) {
			stale := in
			change(&stale.Basis)
			check(stale, "recalculate", "basis_changed")
		})
	}
	incomplete := prior
	incomplete.CoverageVerified = false
	in.Prior = &incomplete
	check(in, "recalculate", "prior_native_completion_or_qa_unverified")
	in.Prior = &prior
	write("saved.evo", []byte("new bytes"))
	check(in, "recalculate", "saved_result_changed")
	write("saved.evo", result)
	write("qa.json", []byte("damaged"))
	check(in, "recalculate", "qa_record_unavailable_or_inconsistent")
	qaRecord["calculation_basis_sha256"] = sha([]byte("unrelated"))
	unrelated, _ := json.Marshal(qaRecord)
	write("qa.json", unrelated)
	prior.QASHA256 = sha(unrelated)
	check(in, "recalculate", "qa_record_unavailable_or_inconsistent")
}

func TestReuseRejectsInvalidScopeAndPath(t *testing.T) {
	yes := true
	key := strings.Repeat("a", 64)
	b := ReuseBasis{InputProjectPath: "relative.evo", VendorBuild: "5.14.1.2", ToolContractSHA256: key,
		LightingInputsSHA256: key, CriteriaSHA256: key, CalculationSettingsSHA256: key, Mode: "full_project",
		InterreflectionRequired: &yes, RoomIDs: []string{"r"}, SceneIDs: []string{"a"}, SurfaceIDs: []string{"w"}}
	for _, tc := range []struct {
		name string
		edit func(*ReuseBasis)
	}{
		{"relative path", func(b *ReuseBasis) {}},
		{"room mode exchanges light", func(b *ReuseBasis) { b.Mode = "room_independent" }},
		{"ambiguous room ids", func(b *ReuseBasis) { b.RoomIDs = []string{"r", "r"} }},
		{"null light exchange", func(b *ReuseBasis) { b.InterreflectionRequired = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := b
			tc.edit(&copy)
			if _, err := CheckReuse(context.Background(), ReuseRequest{Basis: copy}); err == nil {
				t.Fatal("unexpected acceptance")
			}
		})
	}
}

package autonomy

import (
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"
)

const SchemaVersion = 1

var stages = [...]string{"inventory", "design", "calculate", "optimize", "release"}

// Validate evaluates declared evidence and returns missing or conflicting inputs as data.
// It never opens a project, grants authority, or attests to the truth of an evidence record.
func Validate(b Brief) (Result, error) {
	if b.SchemaVersion != SchemaVersion {
		return Result{}, fmt.Errorf("unsupported brief schema_version %d; expected %d", b.SchemaVersion, SchemaVersion)
	}
	target := -1
	for i, stage := range stages {
		if b.TargetStage == stage {
			target = i
			break
		}
	}
	if target < 0 {
		return Result{}, fmt.Errorf("unknown target_stage %q; choose %s", b.TargetStage, strings.Join(stages[:], ", "))
	}
	v := validator{brief: b, artifacts: map[string]Artifact{}, rooms: map[string]bool{}}
	for _, room := range b.Rooms {
		if present(room.ID) {
			v.rooms[room.ID] = true
		}
	}
	out := Result{SchemaVersion: SchemaVersion, TargetStage: b.TargetStage, Status: "ready", Gates: []Gate{},
		EvidenceBoundary: "Readiness is based on declared evidence only. The tool does not verify files, results, identity or authority, and it does not establish compliance or authorize an action."}
	checks := []func(*gateCheck){v.inventory, v.design, v.calculate, v.optimize, v.release}
	for i, stage := range stages {
		required := i <= target && !(stage == "optimize" && target == 4)
		g := Gate{Stage: stage, RequiredForTarget: required, Status: "not_requested", Issues: []Issue{}}
		if required {
			check := gateCheck{gate: &g, artifacts: v.artifacts}
			checks[i](&check)
			switch {
			case len(g.Issues) > 0:
				g.Status = "blocked"
				if out.NextStage == "" {
					out.Status, out.NextStage = "blocked", stage
				}
			case out.NextStage != "":
				g.Status = "waiting_for_prior_stage"
			default:
				g.Status = "ready"
			}
		}
		out.Gates = append(out.Gates, g)
	}
	return out, nil
}

type validator struct {
	brief     Brief
	artifacts map[string]Artifact
	rooms     map[string]bool
}

type gateCheck struct {
	gate      *Gate
	artifacts map[string]Artifact
}

func present(s string) bool  { return strings.TrimSpace(s) != "" }
func confirmed(b *bool) bool { return b != nil && *b }
func digest(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func finite(v *float64) bool   { return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) }
func positive(v *float64) bool { return finite(v) && *v > 0 }
func fraction(v *float64) bool { return finite(v) && *v >= 0 && *v <= 1 }
func (g *gateCheck) need(ok bool, code, path, message string) {
	if !ok {
		g.gate.Issues = append(g.gate.Issues, Issue{Code: code, Path: path, Message: message})
	}
}
func (g *gateCheck) artifact(id, path string, hashed bool) Artifact {
	a, found := g.artifacts[id]
	g.need(found, "evidence_missing", path, "Reference an existing artifact ID with an auditable locator.")
	if hashed && found {
		g.need(digest(a.SHA256), "evidence_digest_missing", path, "Provide the SHA-256 of the referenced evidence artifact.")
	}
	return a
}
func checkEntry(path string, i int) string { return fmt.Sprintf("%s/%d", path, i) }

func (v validator) inventory(g *gateCheck) {
	g.need(present(v.brief.ProjectID), "project_id_missing", "/project_id", "Identify the project.")
	g.need(len(v.brief.Artifacts) > 0, "artifacts_missing", "/artifacts", "Supply a source drawing, model, report or equivalent source evidence.")
	seen := map[string]bool{}
	for i, a := range v.brief.Artifacts {
		p := checkEntry("/artifacts", i)
		g.need(present(a.ID) && strings.TrimSpace(a.ID) == a.ID, "artifact_id_invalid", p+"/id", "Supply an artifact ID without leading or trailing spaces.")
		g.need(!seen[a.ID], "artifact_id_duplicate", p+"/id", "Give each artifact a unique ID.")
		g.need(present(a.Role), "artifact_role_missing", p+"/role", "Describe what the artifact establishes.")
		g.need(present(a.Locator), "artifact_locator_missing", p+"/locator", "Provide a file path, URL or auditable record locator.")
		g.need(a.SHA256 == "" || digest(a.SHA256), "artifact_digest_invalid", p+"/sha256", "Use a 64-character hexadecimal SHA-256.")
		if present(a.ID) && present(a.Locator) && !seen[a.ID] {
			v.artifacts[a.ID] = a
		}
		seen[a.ID] = true
	}
}

func (v validator) design(g *gateCheck) {
	g.need(present(v.brief.ScopeRevision), "scope_revision_missing", "/scope_revision", "Identify the revision to which the evidence, scope and approvals apply.")
	if x := v.brief.Geometry; x != nil {
		checkGeometry(g, *x)
	} else {
		g.need(false, "geometry_missing", "/geometry", "Record units, independent scale check, coordinate alignment and reviewed room topology.")
	}
	if a := v.brief.Applicability; a != nil {
		g.need(confirmed(a.Confirmed), "applicability_unconfirmed", "/applicability/confirmed", "Confirm the requirements applicable to this project; catalog presence or a software preset is insufficient.")
		g.need(present(a.Jurisdiction), "jurisdiction_missing", "/applicability/jurisdiction", "Name the project jurisdiction.")
		g.need(present(a.Basis), "applicability_basis_missing", "/applicability/basis", "Identify the authority, tender, contract or other project basis for applicability.")
		g.need(present(a.StandardEdition), "standard_edition_missing", "/applicability/standard_edition", "Provide the exact standard edition or explicitly identify the sourced project-specific requirements.")
		g.artifact(a.EvidenceID, "/applicability/evidence_id", false)
	} else {
		g.need(false, "applicability_missing", "/applicability", "Provide confirmed project-specific applicability and the cited standard edition or project requirements.")
	}
	g.need(len(v.brief.Rooms) > 0, "rooms_missing", "/rooms", "Provide the in-scope room IDs, activities and boundaries.")
	seen := map[string]bool{}
	for i, room := range v.brief.Rooms {
		p := checkEntry("/rooms", i)
		g.need(present(room.ID) && !seen[room.ID], "room_id_invalid", p+"/id", "Give each room a unique nonempty ID.")
		seen[room.ID] = true
		g.need(present(room.FloorID) && present(room.Use), "room_use_or_floor_missing", p, "Identify the floor and verified activity for this room.")
		g.artifact(room.BoundaryEvidenceID, p+"/boundary_evidence_id", false)
		checkSurfaces(g, p, room)
	}
}

func checkGeometry(g *gateCheck, x Geometry) {
	model := g.artifact(x.ModelEvidenceID, "/geometry/model_evidence_id", true)
	factors := map[string]float64{"m": 1, "cm": .01, "mm": .001, "ft": .3048, "in": .0254}
	factor, known := factors[x.SourceLengthUnit]
	validScale := known && positive(x.MetersPerSourceUnit) && math.Abs(*x.MetersPerSourceUnit-factor) <= factor*1e-9
	g.need(validScale, "unit_scale_conflict", "/geometry/meters_per_source_unit", "Provide a supported source unit and its exact conversion to meters (m, cm, mm, ft or in).")
	g.need(present(x.CoordinateBasis) && confirmed(x.AlignmentConfirmed), "alignment_unconfirmed", "/geometry/coordinate_basis", "Document origin, axes and orientation and confirm model alignment against a control reference.")
	g.artifact(x.AlignmentEvidenceID, "/geometry/alignment_evidence_id", false)
	g.need(confirmed(x.TopologyConfirmed), "topology_unconfirmed", "/geometry/topology_confirmed", "Review boundaries, levels, openings and duplicates before calculation.")
	g.artifact(x.TopologyEvidenceID, "/geometry/topology_evidence_id", false)
	k := x.KnownDimension
	if k == nil {
		g.need(false, "dimension_check_missing", "/geometry/known_dimension", "Supply an independently known dimension and the measurement from the model.")
		return
	}
	ref := g.artifact(k.ReferenceEvidenceID, "/geometry/known_dimension/reference_evidence_id", false)
	if present(model.Locator) && present(ref.Locator) {
		g.need(!sameLocator(model.Locator, ref.Locator) && model.ID != ref.ID && (model.SHA256 == "" || !strings.EqualFold(model.SHA256, ref.SHA256)), "dimension_not_independent", "/geometry/known_dimension/reference_evidence_id", "Use a separate source such as a site survey or approved control dimension; the geometry file cannot validate its own scale.")
	}
	valid := present(k.CheckLocation) && positive(k.ExpectedM) && positive(k.ObservedSourceUnits) && finite(k.ToleranceM) && *k.ToleranceM >= 0 && *k.ToleranceM < *k.ExpectedM
	g.need(valid, "dimension_check_incomplete", "/geometry/known_dimension", "Record the check location, positive reference and observed lengths, and explicit nonnegative tolerance smaller than the reference.")
	if valid && validScale {
		delta := math.Abs(*k.ExpectedM - *k.ObservedSourceUnits*factor)
		g.need(delta <= *k.ToleranceM+*k.ExpectedM*1e-12, "known_dimension_mismatch", "/geometry/known_dimension", fmt.Sprintf("Converted dimension differs by %.6g m; permitted tolerance is %.6g m. Correct scale or alignment before proceeding.", delta, *k.ToleranceM))
	}
}

func sameLocator(a, b string) bool {
	return strings.EqualFold(filepath.Clean(strings.TrimSpace(a)), filepath.Clean(strings.TrimSpace(b)))
}

func checkSurfaces(g *gateCheck, p string, room Room) {
	g.need(len(room.Surfaces) > 0, "surfaces_missing", p+"/surfaces", "Specify task, evaluation or observer surfaces with their physical extent.")
	surfaces := map[string]string{}
	for i, s := range room.Surfaces {
		sp := checkEntry(p+"/surfaces", i)
		_, duplicate := surfaces[s.ID]
		g.need(present(s.ID) && !duplicate, "surface_id_invalid", sp+"/id", "Use a unique nonempty surface ID in this room.")
		surfaces[s.ID] = s.Kind
		requiresMargin := s.Kind == "horizontal" || s.Kind == "floor" || s.Kind == "ceiling"
		switch s.Kind {
		case "horizontal", "floor", "ceiling":
		case "vertical", "cylindrical", "wall", "observer", "other":
		default:
			g.need(false, "surface_kind_invalid", sp+"/kind", "Identify the type of evaluation surface or observer.")
		}
		g.need((!requiresMargin && s.MarginalBandM == nil) || finite(s.MarginalBandM) && *s.MarginalBandM >= 0, "surface_margin_invalid", sp+"/marginal_band_m", "Provide a finite, nonnegative excluded margin for horizontal, floor and ceiling surfaces; set zero explicitly if there is none.")
		g.need(finite(s.HeightM) && *s.HeightM >= 0 && (room.HeightM == nil || *s.HeightM <= *room.HeightM), "surface_height_invalid", sp+"/height_m", "Give a nonnegative working or observer height within the room.")
		g.need(s.Kind != "floor" || s.HeightM != nil && *s.HeightM == 0, "floor_surface_height", sp+"/height_m", "A floor surface is zero above the finished floor.")
		g.artifact(s.ExtentEvidenceID, sp+"/extent_evidence_id", false)
	}
	g.need(len(room.Criteria) > 0, "criteria_missing", p+"/criteria", "Supply the applicable cited limits and identify the surfaces they apply to.")
	seen := map[[2]string]bool{}
	for i, c := range room.Criteria {
		cp := checkEntry(p+"/criteria", i)
		kind, found := surfaces[c.SurfaceID]
		g.need(found && present(c.SurfaceID), "criterion_surface_missing", cp+"/surface_id", "Associate this criterion with an identified surface in the room.")
		key := [2]string{c.SurfaceID, c.Metric}
		g.need(!seen[key], "criterion_duplicate", cp, "Use one criterion per metric and surface, with its context established.")
		seen[key] = true
		g.need(present(c.Metric) && present(c.Unit) && finite(c.Limit) && *c.Limit >= 0 && (c.Direction == "minimum" || c.Direction == "maximum"), "criterion_invalid", cp, "Provide a named metric, unit, nonnegative numerical limit and minimum or maximum direction.")
		g.need(present(c.Citation), "criterion_citation_missing", cp+"/citation", "Cite the applicable edition and exact clause/table/row or project requirement.")
		g.artifact(c.EvidenceID, cp+"/evidence_id", false)
		switch c.Metric {
		case "average_lx", "minimum_lx":
			g.need(c.Unit == "lx" && c.Direction == "minimum", "criterion_metric_units", cp, "Use lux and a minimum limit for maintained illuminance.")
		case "uniformity_u0", "daylight_autonomy":
			g.need(c.Unit == "ratio" && c.Direction == "minimum" && fraction(c.Limit), "criterion_metric_units", cp, "Use a minimum ratio between zero and one.")
		case "ugr":
			g.need(c.Unit == "index" && c.Direction == "maximum", "criterion_metric_units", cp, "Use a maximum glare index, with sourced viewing conditions.")
			g.need(!found || kind == "observer", "glare_observer_missing", cp+"/surface_id", "Link UGR to the appropriate observer or viewing geometry.")
		case "ra":
			g.need(c.Unit == "index" && c.Direction == "minimum" && finite(c.Limit) && *c.Limit <= 100, "criterion_metric_units", cp, "Use a minimum color-rendering index up to 100.")
		}
	}
}

func (v validator) calculate(g *gateCheck) {
	c := v.brief.Calculation
	if c == nil {
		g.need(false, "calculation_missing", "/calculation", "State native mode, scene and room scope, light exchange assumption, compatibility and project backup evidence.")
	} else {
		p := "/calculation"
		g.need(c.Mode == "full_project" || c.Mode == "room_independent", "calculation_mode_invalid", p+"/mode", "Choose full_project or room_independent.")
		g.need(c.InterreflectionRequired != nil, "interreflection_unconfirmed", p+"/interreflection_required", "State whether cross-room light exchange is material.")
		g.need(c.Mode != "room_independent" || c.InterreflectionRequired == nil || !*c.InterreflectionRequired, "interreflection_requires_full_project", p+"/mode", "Use full_project when cross-room light exchange is required.")
		g.need(uniqueIDs(c.SceneIDs), "scenes_invalid", p+"/scene_ids", "Provide an explicit list of unique, nonempty scene IDs.")
		g.need(uniqueIDs(c.RoomIDs), "calculation_rooms_invalid", p+"/room_ids", "Provide an explicit list of unique, nonempty room IDs.")
		for i, id := range c.RoomIDs {
			g.need(v.rooms[id], "calculation_room_unknown", checkEntry(p+"/room_ids", i), "Reference a room defined in the brief.")
		}
		if c.Mode == "full_project" {
			g.need(len(c.RoomIDs) == len(v.rooms), "full_project_room_scope_incomplete", p+"/room_ids", "Include all brief rooms in the full-project calculation scope.")
		}
		g.artifact(c.ScopeEvidenceID, p+"/scope_evidence_id", false)
		g.need(digest(c.ExpectedToolSchemaSHA256) && digest(c.ObservedToolSchemaSHA256) && strings.EqualFold(c.ExpectedToolSchemaSHA256, c.ObservedToolSchemaSHA256), "mcp_schema_unverified", p+"/observed_tool_schema_sha256", "Capture live tools/list and compare its canonical hash with the approved baseline before native operation.")
		g.need(present(c.ExpectedVendorBuild) && c.ExpectedVendorBuild == c.ObservedVendorBuild, "vendor_build_unverified", p+"/observed_vendor_build", "Match the observed DIALux vendor build to the verified baseline before native operation.")
		g.need(digest(c.InputProjectSHA256), "input_project_digest_missing", p+"/input_project_sha256", "Record the digest of the input project revision.")
		input := g.artifact(c.InputProjectEvidenceID, p+"/input_project_evidence_id", true)
		g.need(!present(input.ID) || strings.EqualFold(c.InputProjectSHA256, input.SHA256), "input_project_digest_mismatch", p+"/input_project_evidence_id", "The input artifact and declared project revision must have the same SHA-256.")
		backup := g.artifact(c.BackupEvidenceID, p+"/backup_evidence_id", true)
		g.need(!present(backup.ID) || strings.EqualFold(c.InputProjectSHA256, backup.SHA256), "backup_digest_mismatch", p+"/backup_evidence_id", "Retain a byte-identical, separate backup for this input project revision.")
		g.need(!present(backup.Locator) || !present(input.Locator) || !sameLocator(input.Locator, backup.Locator), "backup_not_separate", p+"/backup_evidence_id", "Record a backup at a separate destination from the input project.")
	}
	v.checkLuminaires(g)
	v.requireApproval(g, "run_calculation", "")
}

func uniqueIDs(ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !present(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (v validator) checkLuminaires(g *gateCheck) {
	products := map[string]bool{}
	g.need(len(v.brief.Luminaires) > 0, "luminaires_missing", "/luminaires", "Record the approved products and associated photometry.")
	for i, l := range v.brief.Luminaires {
		p := checkEntry("/luminaires", i)
		g.need(present(l.ID) && !products[l.ID], "luminaire_id_invalid", p+"/id", "Give each luminaire type a unique nonempty ID.")
		products[l.ID] = true
		g.need(present(l.Manufacturer) && present(l.Article) && present(l.Variant), "luminaire_variant_unconfirmed", p, "Identify the exact manufacturer, product article and photometric variant.")
		g.need(l.PhotometryFormat == "ies" || l.PhotometryFormat == "ldt" || l.PhotometryFormat == "uld" || l.PhotometryFormat == "native_project", "photometry_format_unverified", p+"/photometry_format", "Identify the actual photometry or verified native-project source. Confirm the selected tool supports its format.")
		g.artifact(l.PhotometryEvidenceID, p+"/photometry_evidence_id", true)
		g.artifact(l.AssignmentEvidenceID, p+"/assignment_evidence_id", false)
	}
	for i, room := range v.brief.Rooms {
		p := checkEntry("/rooms", i)
		g.need(positive(room.HeightM), "room_height_missing", p+"/height_m", "Provide the verified finished room height in meters.")
		g.need(fraction(room.MaintenanceFactor) && *room.MaintenanceFactor > 0, "maintenance_factor_invalid", p+"/maintenance_factor", "Provide a sourced maintenance factor greater than zero and at most one.")
		r := room.Reflectance
		g.need(r != nil && fraction(r.Ceiling) && fraction(r.Walls) && fraction(r.Floor), "reflectance_invalid", p+"/reflectance", "Provide sourced ceiling, wall and floor reflectances as fractions between zero and one.")
		g.artifact(room.PhysicalEvidenceID, p+"/physical_evidence_id", false)
		g.need(uniqueIDs(room.LuminaireIDs), "room_fixture_list_invalid", p+"/luminaire_ids", "List unique verified luminaire types for this room.")
		for j, id := range room.LuminaireIDs {
			g.need(products[id], "room_fixture_unknown", checkEntry(p+"/luminaire_ids", j), "Reference a defined luminaire with actual photometry.")
		}
		g.artifact(room.PlacementEvidenceID, p+"/placement_evidence_id", false)
	}
}

func (v validator) requireApproval(g *gateCheck, action, resultDigest string) {
	for _, a := range v.brief.Approvals {
		_, err := time.Parse(time.RFC3339, a.ApprovedAt)
		evidence := v.artifacts[a.RecordEvidenceID]
		if a.Action == action && a.ScopeRevision == v.brief.ScopeRevision && present(a.ScopeRevision) &&
			present(a.ApprovedBy) && err == nil && present(evidence.Locator) && digest(evidence.SHA256) &&
			(action != "release_report" || digest(resultDigest) && strings.EqualFold(a.ResultSHA256, resultDigest)) {
			return
		}
	}
	g.need(false, "approval_missing_or_stale", "/approvals", "Record human approval for "+action+" with the current scope revision, approver, RFC3339 time and hashed approval evidence; release must also name the reviewed result digest.")
}

func (v validator) optimize(g *gateCheck) {
	o := v.brief.Optimization
	if o == nil {
		g.need(false, "optimization_missing", "/optimization", "Provide an explicit objective, editable parameters, fixed constraints, checkpoint and iteration/time limits.")
	} else {
		p := "/optimization"
		g.need(present(o.Objective) && present(o.StopCondition), "optimization_objective_or_stop_missing", p, "Name a measurable objective and deterministic stop condition.")
		g.need(uniqueIDs(o.AdjustableInputs) && uniqueIDs(o.FixedConstraints), "optimization_bounds_missing", p, "List allowed changes and hard constraints explicitly.")
		g.need(o.MaxCandidates >= 1 && o.MaxCandidates <= 25, "optimization_candidate_budget_invalid", p+"/max_candidates", "Set a candidate budget from 1 to 25; larger studies require a separately scoped run.")
		g.need(o.MaxMinutes >= 1 && o.MaxMinutes <= 120, "optimization_time_budget_invalid", p+"/max_minutes", "Set an elapsed-time budget from 1 to 120 minutes.")
		g.artifact(o.CheckpointID, p+"/checkpoint_id", true)
	}
	v.requireApproval(g, "run_optimization", "")
}

func (v validator) release(g *gateCheck) {
	r := v.brief.Review
	if r == nil {
		g.need(false, "review_missing", "/review", "Record native calculation completion, evaluated project/scene/room scope, checked surfaces and QA evidence.")
		v.requireApproval(g, "release_report", "")
		return
	}
	p := "/review"
	g.need(r.Engine == "DIALux evo" && confirmed(r.Completed), "native_result_unconfirmed", p, "Confirm completed DIALux evo engine results; a launch, report cover page or lumen-method estimate is insufficient.")
	g.need(confirmed(r.AllRequiredSurfacesChecked), "review_surfaces_unconfirmed", p+"/all_required_surfaces_checked", "Confirm all required evaluation surfaces and viewing conditions were checked.")
	g.need(r.OpenBlockingIssues != nil && *r.OpenBlockingIssues == 0, "review_blockers_open", p+"/open_blocking_issues", "Resolve all blocking QA findings before release.")
	result := g.artifact(r.ResultEvidenceID, p+"/result_evidence_id", true)
	g.artifact(r.QARecordEvidenceID, p+"/qa_record_evidence_id", true)
	if c := v.brief.Calculation; c != nil {
		g.need(digest(r.ResultProjectSHA256) && strings.EqualFold(r.ResultProjectSHA256, c.InputProjectSHA256), "review_project_revision_mismatch", p+"/result_project_sha256", "Tie the result evidence to the exact input model revision.")
		g.need(r.Mode == c.Mode && sameIDs(r.SceneIDs, c.SceneIDs) && sameIDs(r.RoomIDs, c.RoomIDs), "review_scope_mismatch", p, "Match the actual calculation mode, scenes and rooms to the reviewed scope.")
	}
	g.need(sameRoomSet(r.RoomIDs, v.rooms), "review_room_coverage_missing", p+"/room_ids", "Include results for every room in the brief's release scope.")
	v.requireApproval(g, "release_report", result.SHA256)
}

func sameIDs(a, b []string) bool {
	if !uniqueIDs(b) {
		return false
	}
	ids := make(map[string]bool, len(b))
	for _, id := range b {
		ids[id] = true
	}
	return sameRoomSet(a, ids)
}

func sameRoomSet(ids []string, ref map[string]bool) bool {
	if len(ids) != len(ref) || !uniqueIDs(ids) {
		return false
	}
	for _, id := range ids {
		if !ref[id] {
			return false
		}
	}
	return true
}

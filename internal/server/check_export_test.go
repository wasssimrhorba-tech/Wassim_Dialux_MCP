package server

import "testing"

func TestExportAssessmentRequiresComparableEvidence(t *testing.T) {
	band := 0.5
	for _, tc := range []struct {
		name            string
		mean            any
		margin          any
		criterion, want string
	}{
		{"rounded report meets required level", 600.0, 0.6, "required", "pass_for_checked_metrics"},
		{"wrong surface cannot pass even with high illuminance", 900.0, 0.1, "required", "cannot_assess"},
		{"missing mean cannot pass", nil, 0.6, "required", "cannot_assess"},
		{"modified criterion remains binding", 600.0, 0.6, "modified", "fail"},
		{"both criteria include the modified limit", 600.0, 0.6, "both", "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			room := map[string]any{"name": "Room 1", "luminaires": 4, "calculation_margin_m": tc.margin, "results": map[string]any{"e_mean_lx": tc.mean, "u0": 0.6}}
			required := map[string]any{"Em_required_lx": 500.0, "Em_modified_lx": 750.0, "Uo": 0.4}
			result := assessExportRoom(room, required, ExportCheckInput{Criterion: tc.criterion, MarginalBandM: &band})
			if result["status"] != tc.want {
				t.Fatalf("status=%v; want %s", result["status"], tc.want)
			}
		})
	}
}

func TestExportReferenceDoesNotConfuseNumberedRooms(t *testing.T) {
	refs := map[string]string{"Room 1": "34.2", "Room 10": "34.7"}
	if got := exportReference("Room 10", "", refs); got != "34.7" {
		t.Fatalf("Room 10 got reference %q", got)
	}
	if got := exportReference("Room 10 [Floor 2]", "", refs); got != "" {
		t.Fatalf("ambiguous substring mapping selected %q", got)
	}
}

func TestExportUtilizationUsesEveryPlacedType(t *testing.T) {
	room := map[string]any{"area_m2": 10.0, "luminaires": 2, "results": map[string]any{"e_mean_lx": 100.0}, "placed_luminaires": []map[string]any{{"type": "Luminaire 1"}, {"type": "Luminaire 2"}}}
	types := []map[string]any{{"index": "1", "flux_lm": 1000.0, "depreciation_factor": 0.8}, {"index": "2", "flux_lm": 2000.0, "depreciation_factor": 0.8}}
	if value, ok := exportUtilization(room, types); !ok || value != 0.417 {
		t.Fatalf("mixed-type utilization = %v, %t; want 0.417", value, ok)
	}
	delete(types[1], "flux_lm")
	if _, ok := exportUtilization(room, types); ok {
		t.Fatal("missing photometric data produced an inferred utilization")
	}
}

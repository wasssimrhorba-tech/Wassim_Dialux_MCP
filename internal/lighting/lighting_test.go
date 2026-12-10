package lighting

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHeader = "IESNA:LM-63-2002\n[TEST] parser-fixture\n[TESTLAB] format-test-lab\n[ISSUEDATE] 2026-10-24\n[MANUFAC] Fixture Manufacturer\n[LUMINAIRE] Panel 830\n[LUMCAT] TEST-001\n"
const absoluteBody = "1 -1 2 3 1 1 1 -2 -2 0\n0.8 1 20\n0 45 90\n0\n100 80 20\n"

func photometryFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func ptr(v float64) *float64 { return &v }

func TestInspectAbsoluteIESPreservesEvidence(t *testing.T) {
	content := testHeader + "TILT=NONE\n" + absoluteBody
	path := photometryFile(t, "absolute.ies", content)
	out, err := InspectPhotometry(PhotometryInput{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if out.PhotometryMode != "absolute" || out.LumensPerLamp != nil || out.DeclaredLampFluxLM != nil {
		t.Fatalf("absolute photometry must not invent total flux: %+v", out)
	}
	if out.Name != "Panel 830" || out.Manufacturer != "Fixture Manufacturer" || out.CatalogNumber != "TEST-001" {
		t.Fatalf("metadata lost: %+v", out)
	}
	if out.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(content))) || out.Provenance != PhotometrySpecification {
		t.Fatalf("missing source provenance: %+v", out)
	}
	if out.InputPowerW == nil || *out.InputPowerW != 20 || out.Units != "feet" || math.Abs(out.LuminousDimensionsM[0]+0.6096) > 1e-12 {
		t.Fatalf("incorrect declared power or signed dimension conversion: %+v", out)
	}
	if len(out.Candela) != 1 || len(out.Candela[0]) != 3 || out.Candela[0][0] != 160 || out.Candela[0][2] != 32 {
		t.Fatalf("file and ballast multipliers were not applied correctly: %v", out.Candela)
	}
}

func TestRelativeIESAndTilt(t *testing.T) {
	body := "2 1000 1 2 1 1 2 0.6 0.6 0\n1 1 0\n0,90\n0\n100,0\n"
	out, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, "relative.ies", testHeader+"[LAMPPOSITION] 45 90\nTILT=INCLUDE\n1 3\n0 45 90\n1 .9 .8\n"+body)})
	if err != nil {
		t.Fatal(err)
	}
	if out.DeclaredLampFluxLM == nil || *out.DeclaredLampFluxLM != 2000 || out.PhotometryMode != "relative" || out.InputPowerW != nil {
		t.Fatalf("relative lamp flux or unknown power mishandled: %+v", out)
	}
	if out.Tilt == nil || out.Tilt.Factors[2] != 0.8 || out.Candela[0][0] != 100 {
		t.Fatalf("tilt must be parsed without applying an assumed orientation: %+v", out)
	}
	if len(out.LampPositionDeg) != 2 || out.LampPositionDeg[0] != 45 || out.LampPositionDeg[1] != 90 {
		t.Fatalf("declared lamp position was lost: %+v", out)
	}
	tiltPath := photometryFile(t, "fixture.tlt", "1 2\n0 180\n1 .5\n")
	iesPath := photometryFile(t, "external.ies", testHeader+"TILT=fixture.tlt\n"+body)
	if _, err := InspectPhotometry(PhotometryInput{Path: iesPath}); err == nil {
		t.Fatal("external TILT must require an explicit file path")
	}
	out, err = InspectPhotometry(PhotometryInput{Path: iesPath, TiltPath: tiltPath})
	if err != nil {
		t.Fatal(err)
	}
	if out.Tilt == nil || out.Tilt.Path != tiltPath || len(out.Tilt.SHA256) != 64 {
		t.Fatalf("external tilt provenance missing: %+v", out)
	}
}

func TestMalformedPhotometry(t *testing.T) {
	valid := testHeader + "TILT=NONE\n" + absoluteBody
	cases := map[string]string{
		"missing_required_keyword": strings.Replace(valid, "[TESTLAB] format-test-lab\n", "", 1),
		"invalid_lamp_position":    testHeader + "[LAMPPOSITION] 360 90\nTILT=NONE\n" + absoluteBody,
		"decimal_count":            strings.Replace(valid, "1 -1 2 3 1", "1.0 -1 2 3 1", 1),
		"exponent_count":           strings.Replace(valid, "1 -1 2 3 1", "1e0 -1 2 3 1", 1),
		"unsupported_units":        strings.Replace(valid, "3 1 1 1 -2", "3 1 1 3 -2", 1),
		"invalid_negative_flux":    strings.Replace(valid, "1 -1 2", "1 -2 2", 1),
		"nonfinite":                strings.Replace(valid, "1 -1 2", "1 -1 NaN", 1),
		"overflow":                 strings.Replace(valid, "100 80 20", "1e309 80 20", 1),
		"negative_candela":         strings.Replace(valid, "100 80 20", "100 -80 20", 1),
		"wrong_angle_order":        strings.Replace(valid, "0 45 90", "0 90 45", 1),
		"invalid_angle_endpoint":   strings.Replace(valid, "0 45 90", "0 45 89", 1),
		"truncated_matrix":         strings.TrimSuffix(valid, "20\n"),
		"trailing_data":            valid + "42\n",
		"oversize_matrix":          testHeader + "TILT=NONE\n1 -1 1 4096 4096 1 2 0 0 0\n1 1 20\n",
		"invalid_tilt":             testHeader + "TILT=INCLUDE\n1 2\n0 80\n1 1\n" + absoluteBody,
		"unknown_revision":         strings.Replace(valid, "LM-63-2002", "LM-63-2019", 1),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, name+".ies", content)}); err == nil {
				t.Fatalf("accepted malformed IES: %s", content)
			}
		})
	}
	if _, err := InspectPhotometry(PhotometryInput{Path: "not-read.ldt"}); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("LDT must be explicitly unsupported, got %v", err)
	}
}

func estimateFixture() EstimateInput {
	return EstimateInput{
		AreaM2: 10, TargetAverageLX: 300, TargetSource: "exercise requirement",
		LuminaireFluxLM: 1000, FluxSource: "manufacturer luminaire photometry",
		UtilizationFactor: 0.6, UtilizationFactorSource: "manufacturer utilization table for this room",
		MaintenanceFactor: 0.8, MaintenanceFactorSource: "exercise maintenance factor", PowerPerLuminaireW: ptr(20),
	}
}

func TestEstimateRoundsUpAndUsesExplicitFactors(t *testing.T) {
	in := estimateFixture()
	out, err := Estimate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 7 || out.EstimatedAverageLX != 336 || out.PowerDensityWM2 == nil || *out.PowerDensityWM2 != 14 {
		t.Fatalf("expected ceil(6.25)=7, 336 lx and 14 W/m2, got %+v", out)
	}
	in.TargetAverageLX = 288
	out, err = Estimate(in)
	if err != nil || out.Count != 6 {
		t.Fatalf("exact count must not gain a luminaire: %+v, %v", out, err)
	}
	for _, modify := range []func(*EstimateInput){
		func(v *EstimateInput) { v.UtilizationFactorSource = "" },
		func(v *EstimateInput) { v.TargetSource = "" },
		func(v *EstimateInput) { v.MaintenanceFactor = 0 },
		func(v *EstimateInput) { v.UtilizationFactor = 1.1 },
		func(v *EstimateInput) { v.LuminaireFluxLM = math.NaN() },
	} {
		in = estimateFixture()
		modify(&in)
		if _, err := Estimate(in); err == nil {
			t.Fatal("accepted missing evidence or invalid factor")
		}
	}
}

func checkFixture() CheckInput {
	return CheckInput{
		MeasurementSource: "DIALux report, room A, workplane results",
		AverageLX:         ptr(500), MinimumLX: ptr(300), UGR: ptr(19), Ra: ptr(80),
		Criteria:           Criteria{Source: "exercise supplied criteria", MinimumAverageLX: ptr(500), MinimumUniformityU0: ptr(0.6), MaximumUGR: ptr(19), MinimumRa: ptr(80)},
		ExpectedWorkplaneM: ptr(0.8), ActualWorkplaneM: ptr(0.8), ExpectedMarginalBandM: ptr(0.5), ActualMarginalBandM: ptr(0.5),
	}
}

func TestCheckResultsDirectionsAndMissingEvidence(t *testing.T) {
	in := checkFixture()
	out, err := CheckResults(in)
	if err != nil || out.Status != "pass" {
		t.Fatalf("equal limits and derived U0 must pass supplied criteria: %+v, %v", out, err)
	}
	for name, modify := range map[string]func(*CheckInput){
		"mean_below_minimum":       func(v *CheckInput) { v.Criteria.MinimumAverageLX = ptr(501) },
		"point_below_minimum":      func(v *CheckInput) { v.Criteria.MinimumLX = ptr(301) },
		"uniformity_below_minimum": func(v *CheckInput) { v.Criteria.MinimumUniformityU0 = ptr(0.61) },
		"glare_above_maximum":      func(v *CheckInput) { v.UGR = ptr(20) },
		"ra_below_minimum":         func(v *CheckInput) { v.Ra = ptr(79) },
	} {
		t.Run(name, func(t *testing.T) {
			in := checkFixture()
			modify(&in)
			out, err := CheckResults(in)
			if err != nil || out.Status != "fail" {
				t.Fatalf("wrong comparison direction: %+v, %v", out, err)
			}
		})
	}
	for name, modify := range map[string]func(*CheckInput){
		"unknown_criteria":         func(v *CheckInput) { v.Criteria = Criteria{} },
		"uncited_criteria":         func(v *CheckInput) { v.Criteria.Source = "" },
		"unidentified_measurement": func(v *CheckInput) { v.MeasurementSource = "" },
		"missing_measurement":      func(v *CheckInput) { v.UGR = nil },
		"missing_surface":          func(v *CheckInput) { v.ActualWorkplaneM = nil },
		"workplane_mismatch":       func(v *CheckInput) { v.ActualWorkplaneM = ptr(0) },
		"marginal_band_mismatch":   func(v *CheckInput) { v.ActualMarginalBandM = ptr(0) },
	} {
		t.Run(name, func(t *testing.T) {
			in := checkFixture()
			modify(&in)
			out, err := CheckResults(in)
			if err != nil || out.Status != "inconclusive" {
				t.Fatalf("missing evidence or wrong surface must be inconclusive: %+v, %v", out, err)
			}
		})
	}
}

package lighting

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Synthetic records with four C-planes, three gamma samples, and deliberately
// different emitting and housing dimensions. Positions 26a–f are supplied per test.
func ldtFixture(sym int, lamps []string, values string) string {
	return fmt.Sprintf("Example\n2\n%d\n4\n90\n3\n45\nT001\nPanel 930\nP001\n\n2026-01-01\n230\n0\n89\n175\n0\n0\n0\n0\n0\n100\n95\n0.5\n0\n%d\n", sym, len(lamps)) +
		strings.Join(lamps, "\n") + "\n" + strings.Repeat("0.65\n", 10) + "0\n90\n180\n270\n0\n45\n90\n" + values
}

const ldtLamp = "2\nLED\n3000\n4000 K\n80\n24"
const ldtIntensities = "1000\n500\n0\n"

func TestLDTInspection(t *testing.T) {
	file := ldtFixture(1, []string{ldtLamp}, ldtIntensities)
	file = strings.ReplaceAll("\ufeff"+file, "\n", "\r\n")
	out, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, "fixture.LDT", file)})
	if err != nil {
		t.Fatal(err)
	}
	if out.Format != "EULUMDAT" || out.Name != "Panel 930" || out.TestID != "T001" || out.CatalogNumber != "P001" || out.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(file))) {
		t.Fatalf("metadata: %+v", out)
	}
	if *out.CRI != 80 || *out.ColorTemperatureK != 4000 || *out.InputPowerW != 24 || *out.DeclaredLampFluxLM != 3000 || out.LampCount != 2 || out.PhotometryMode != "relative" {
		t.Fatalf("lamp fields: %+v", out)
	}
	if out.LDT.DeclaredPlanes != 4 || !slices.Equal(out.LDT.HousingDimensionsM, []float64{0, .23, .089}) || !slices.Equal(out.LuminousDimensionsM, []float64{0, .175, 0}) {
		t.Fatalf("geometry: %+v", out)
	}
	if len(out.Candela) != 1 || !slices.Equal(out.Candela[0], []float64{1500, 750, 0}) {
		t.Fatalf("cd/klm conversion: %v", out.Candela)
	}
}

func TestLDTSymmetries(t *testing.T) {
	for sym, angles := range [][]float64{{0, 90, 180, 270}, {0}, {0, 90, 180}, {270, 0, 90}, {0, 90}} {
		values := ""
		for i := range angles {
			values += fmt.Sprintf("%d\n50\n0\n", 100+i)
		}
		f := ldtFixture(sym, []string{ldtLamp}, values)
		out, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, "sample.ldt", f)})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(out.HorizontalAnglesDeg, angles) || len(out.Candela) != len(angles) {
			t.Fatalf("symmetry %d: %v", sym, out.HorizontalAnglesDeg)
		}
		for i := range angles {
			if out.Candela[i][0] != 1.5*float64(100+i) {
				t.Fatalf("symmetry %d, row %d", sym, i)
			}
		}
	}
}

func TestLDTAbsolute(t *testing.T) {
	f := ldtFixture(1, []string{"-3\nLED\n1000\nneutral\n>80\n13.4"}, ldtIntensities)
	out, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, "absolute.ldt", f)})
	if err != nil {
		t.Fatal(err)
	}
	if out.PhotometryMode != "absolute" || out.DeclaredLampFluxLM != nil || *out.LDT.DeclaredLuminaireFluxLM != 1000 || out.LampCount != 3 || out.Candela[0][0] != 500 {
		t.Fatalf("absolute flux: %+v", out)
	}
	if out.CRI != nil || out.ColorTemperatureK != nil || out.LDT.CRIText != ">80" || out.LDT.CCTText != "neutral" {
		t.Fatalf("inferred color data: %+v", out)
	}
}

func TestLDTSets(t *testing.T) {
	f := ldtFixture(1, []string{ldtLamp, "1\nLED2\n2000\n2700\n92\n14"}, ldtIntensities)
	in := PhotometryInput{Path: photometryFile(t, "sets.ldt", f), LDTLampSet: 2}
	out, err := InspectPhotometry(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.LDT.SelectedSet != 2 || out.LDT.LampSets != 2 || out.LDT.LampType != "LED2" || *out.CRI != 92 || *out.ColorTemperatureK != 2700 || out.Candela[0][0] != 1000 {
		t.Fatalf("lamp set: %+v", out)
	}
	in.LDTLampSet = 3
	if _, err = InspectPhotometry(in); err == nil {
		t.Fatal("accepted missing lamp set")
	}
	in.LDTLampSet = 1
	in.TiltPath = "other.tlt"
	if _, err = InspectPhotometry(in); err == nil {
		t.Fatal("accepted IES tilt path for an LDT")
	}
}

func TestLDTMalformed(t *testing.T) {
	f := ldtFixture(1, []string{ldtLamp}, ldtIntensities)
	for label, bad := range map[string]string{
		"truncated": strings.TrimSuffix(f, "0\n"),
		"trailing":  f + "42\n",
		"nonfinite": strings.Replace(f, "500\n", "NaN\n", 1),
		"negative":  strings.Replace(f, "500\n", "-50\n", 1),
		"angles":    strings.Replace(f, "0\n45\n90\n", "0\n0\n90\n", 1),
		"overflow":  strings.Replace(f, "\n4\n90\n", "\n999999999999\n90\n", 1),
		"ra":        strings.Replace(f, "\n80\n", "\n108\n", 1),
		"symmetry":  ldtFixture(5, []string{ldtLamp}, ldtIntensities),
		"mixed":     ldtFixture(1, []string{ldtLamp, "-1\nLED\n1000\n3000\n80\n12"}, ldtIntensities),
	} {
		if _, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, label+".ldt", bad)}); err == nil {
			t.Errorf("accepted %s", label)
		}
	}
}

func TestIESBlankTestLab(t *testing.T) {
	f := strings.Replace(testHeader, "[TESTLAB] format-test-lab", "[TESTLAB]", 1) + "TILT=NONE\n" + absoluteBody
	out, err := InspectPhotometry(PhotometryInput{Path: photometryFile(t, "sample.ies", f)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(out.Warnings, " "), "[TESTLAB]") || out.CRI != nil || out.ColorTemperatureK != nil || out.TestID != "parser-fixture" {
		t.Fatalf("test lab warning or color metadata: %+v", out)
	}
}

// Optional local check. No third-party manufacturer files are bundled in tests.
func TestDN510BPair(t *testing.T) {
	dir := os.Getenv("DIALUX_DN510B_FIXTURES")
	if dir == "" {
		t.Skip("set DIALUX_DN510B_FIXTURES to the directory with both original manufacturer files")
	}
	get := func(ext string) PhotometryResult {
		out, err := InspectPhotometry(PhotometryInput{Path: filepath.Join(dir, "Philips-DN510B-910505105014."+ext)})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	ies, ldt := get("ies"), get("ldt")
	if ies.SHA256 != "a42f02ca0e8758258cb8c6e4aafa5cc57b6679fc9f14c3f34f7592cb862ae649" || ldt.SHA256 != "aa62759ea8566a7c9017db7f4b75794b70d31aacf8827751fbfba06efc0d4efa" {
		t.Fatal("unexpected source bytes")
	}
	if ies.TestID != "LVT0455000" || ies.TestID != ldt.TestID || ies.CatalogNumber != ldt.CatalogNumber || ies.Name != ldt.Name || *ldt.CRI != 80 || *ldt.ColorTemperatureK != 4000 || *ldt.InputPowerW != 13.4 || *ldt.DeclaredLampFluxLM != 2001 {
		t.Fatal("source fields differ")
	}
	if !slices.Equal(ies.VerticalAnglesDeg, ldt.VerticalAnglesDeg) || len(ies.Candela) != 1 || len(ldt.Candela) != 1 || len(ldt.Candela[0]) != 37 {
		t.Fatal("measurement grid mismatch")
	}
	for i, v := range ies.Candela[0] {
		if math.Abs(v-ldt.Candela[0][i]) > .05 {
			t.Errorf("different distributions at sample %d: %v vs %v", i, v, ldt.Candela[0][i])
		}
	}
}

package desktop

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func nativeTestFiles(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for file, data := range map[string]string{
		"in.stf":        "",
		"source.IES":    "",
		"lamp.ldt":      "",
		"rows.json":     `{"luminaires":[{"id":"A","photometry_id":"wide"},{"id":"B","photometry_id":"spot"}]}`,
		"single.json":   `{"luminaires":[{"id":"A"}]}`,
		"embedded.json": `{"luminaires":[{"id":"A"}],"observers":[{"id":"O","position_m":[0,1,1.2]}]}`,
		"bad.json":      `{"luminaires":[],"observers":[{"id":"O","position_m":[0,1]}]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.ldt"), 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNativeInputs(t *testing.T) {
	root := nativeTestFiles(t)
	digest := strings.Repeat("fa", 32)
	sources := []NativePhotometry{
		{ID: "wide", Path: "source.IES", SHA256: digest, LampDataLDT: "lamp.ldt", LampDataSHA256: digest},
		{ID: "spot", Path: "lamp.ldt"},
	}
	step := 45
	observers := []NativeObserver{{ID: "O", PositionM: []float64{1, 2, 1.2}, AzimuthStepDeg: &step}}
	for name, in := range map[string]NativeInput{
		"STF only":                       {},
		"observers only":                 {Observers: observers},
		"legacy":                         {LayoutPath: "single.json", DownlightIESPath: "source.IES", SpotlightIESPath: "source.IES", Calculate: true},
		"one LDT with embedded observer": {LayoutPath: "embedded.json", Photometry: sources[1:]},
		"one IES with lamp data":         {LayoutPath: "single.json", Photometry: sources[:1]},
		"mixed types with observers":     {LayoutPath: "rows.json", Photometry: sources, Observers: observers, Calculate: true},
	} {
		t.Run(name, func(t *testing.T) {
			in.STFPath = "in.stf"
			in.OutputPath = "new.evo"
			if err := in.resolveFiles(root); err != nil {
				t.Fatal(err)
			}
			paths := []string{in.STFPath, in.OutputPath, in.LayoutPath, in.DownlightIESPath, in.SpotlightIESPath}
			for _, src := range in.Photometry {
				paths = append(paths, src.Path, src.LampDataLDT)
			}
			for _, p := range paths {
				if p != "" && (!filepath.IsAbs(p) || filepath.Dir(p) != root) {
					t.Errorf("unresolved path %q", p)
				}
			}
			if len(in.Photometry) == 2 {
				wire, err := json.Marshal(in)
				if err != nil {
					t.Fatal(err)
				}
				for _, key := range []string{`"photometry"`, `"lamp_data_sha256"`, `"lamp_data_ldt"`, `"observers"`, `"azimuth_step_deg":45`, `"position_m":[1,2,1.2]`} {
					if !strings.Contains(string(wire), key) {
						t.Errorf("native payload missing %s: %s", key, wire)
					}
				}
			}
		})
	}
	if sources[0].Path != "source.IES" || sources[0].LampDataLDT != "lamp.ldt" {
		t.Fatal("resolution changed caller's photometry")
	}
}

func TestRejectInvalidNativeInputs(t *testing.T) {
	root := nativeTestFiles(t)
	ies := NativePhotometry{ID: "wide", Path: "source.IES"}
	ldt := NativePhotometry{ID: "spot", Path: "lamp.ldt"}
	for name, in := range map[string]NativeInput{
		"missing layout":          {Photometry: []NativePhotometry{ies}},
		"missing photometry":      {Calculate: true},
		"incomplete legacy":       {LayoutPath: "rows.json", DownlightIESPath: "source.IES"},
		"mixed source modes":      {LayoutPath: "single.json", DownlightIESPath: "source.IES", Photometry: []NativePhotometry{ies}},
		"missing id":              {LayoutPath: "single.json", Photometry: []NativePhotometry{{Path: "lamp.ldt"}}},
		"duplicate id":            {LayoutPath: "single.json", Photometry: []NativePhotometry{ies, ies}},
		"missing source":          {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "missing.ldt"}}},
		"bad extension":           {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "in.stf"}}},
		"folder":                  {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "folder.ldt"}}},
		"bad digest":              {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "source.IES", SHA256: strings.Repeat("Z", 64)}}},
		"orphan lamp digest":      {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "source.IES", LampDataSHA256: strings.Repeat("a", 64)}}},
		"lamp data wrong type":    {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "source.IES", LampDataLDT: "source.IES"}}},
		"non-IES with supplement": {LayoutPath: "single.json", Photometry: []NativePhotometry{{ID: "wide", Path: "lamp.ldt", LampDataLDT: "lamp.ldt"}}},
		"unknown layout source":   {LayoutPath: "rows.json", Photometry: []NativePhotometry{ldt}},
		"ambiguous layout source": {LayoutPath: "single.json", Photometry: []NativePhotometry{ies, ldt}},
		"two observer sources":    {LayoutPath: "embedded.json", Photometry: []NativePhotometry{ies}, Observers: []NativeObserver{{ID: "B", PositionM: []float64{0, 0, 1}}}},
		"invalid layout observer": {LayoutPath: "bad.json", Photometry: []NativePhotometry{ldt}},
	} {
		t.Run(name, func(t *testing.T) {
			in.STFPath = "in.stf"
			in.OutputPath = "new.evo"
			if err := in.resolveFiles(root); err == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
}

func TestNativeObserverChecks(t *testing.T) {
	o := NativeObserver{ID: "CP1", PositionM: []float64{1.5, 1, 1.2}}
	for _, step := range []int{-1, 0, 1, 12, 45, 60, 75, 90, 180, 360} {
		o.AzimuthStepDeg = &step
		expected := step == 1 || step == 12 || step == 45 || step == 60 || step == 90 || step == 180
		if ok := validateNativeObservers([]NativeObserver{o}) == nil; ok != expected {
			t.Errorf("step %d accepted=%v", step, ok)
		}
	}
	o.AzimuthStepDeg = nil
	if err := validateNativeObservers([]NativeObserver{o}); err != nil {
		t.Fatal(err)
	}
	for _, list := range [][]NativeObserver{{o, o}, {{ID: "", PositionM: o.PositionM}}, {{ID: "A", PositionM: []float64{1, 2}}}, {{ID: "X", PositionM: []float64{0, 0, math.Inf(1)}}}} {
		if err := validateNativeObservers(list); err == nil {
			t.Errorf("invalid observers accepted: %v", list)
		}
	}
}

package cad

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareProjectsKeepsMissingValuesAndMatchesXYOnce(t *testing.T) {
	roomA := map[string]any{"name": "Room 1", "source_name": "Office", "height_m": 3.0, "workplane_height_m": .85, "area_m2": 24.0, "luminaires": 2, "placed_luminaires": []map[string]any{{"position_m": [3]float64{1, 1, 3}}, {"position_m": [3]float64{2, 1, 3}}}}
	roomB := map[string]any{"name": "Room 1", "source_name": "Office", "height_m": nil, "workplane_height_m": nil, "area_m2": 24.0, "luminaires": 2, "placed_luminaires": []map[string]any{{"position_m": [2]float64{1.02, 1}}, {"position_m": [2]float64{2, 1}}}, "results": map[string]any{"e_mean_lx": 0.0}}
	a := map[string]any{"file": "a.stf", "rooms": []map[string]any{roomA}}
	b := map[string]any{"file": "b.dxf", "rooms": []map[string]any{roomB}}
	out := compareProjectData(a, b)
	if len(exportMaps(out["with_differences"])) != 0 || len(exportStrings(out["identical"])) != 1 {
		t.Fatalf("unknown values treated as unequal: %#v", out)
	}
	missing := strings.Join(exportStrings(out["not_compared"]), ",")
	if !strings.Contains(missing, "height") || !strings.Contains(missing, "mean illuminance") {
		t.Fatalf("absent fields or measured zero not accounted for: %#v", out)
	}
	positions := exportMaps(out["luminaires"])
	if len(positions) != 1 || positions[0]["at_same_position"] != 2 || positions[0]["maximum_deviation_m"] != .02 {
		t.Fatalf("XY matching or deviation wrong: %#v", positions)
	}
	roomB["placed_luminaires"] = []map[string]any{{"position_m": [2]float64{1, 1}}, {"position_m": [2]float64{1, 1}}}
	if lum := compareLuminairePositions(roomA, roomB); lum["at_same_position"] != 1 {
		t.Fatalf("one fixture matched more than once: %#v", lum)
	}
}

func TestCompareRoomsMatchesSourceNamesBeforeAreaAndIgnoresOpenings(t *testing.T) {
	a := map[string]any{"file": "a.stf", "rooms": []map[string]any{
		{"name": "Room 1", "source_name": "A", "area_m2": 10.0, "objects": []map[string]any{{"source_name": "column"}}, "furniture": []map[string]any{{"type": "door"}}},
		{"name": "Room 2", "source_name": "B", "area_m2": 20.0},
		{"name": "Room 3", "source_name": "Unpaired", "area_m2": 30.0},
	}}
	b := map[string]any{"file": "b.dxf", "rooms": []map[string]any{
		{"name": "Room 1", "source_name": "B renamed", "area_m2": 20.0},
		{"name": "Room 2", "source_name": "A", "area_m2": 11.0, "objects": []map[string]any{{"source_name": "column"}}},
		{"name": "Room 3", "source_name": "New room", "area_m2": 40.0},
	}}
	out := compareProjectData(a, b)
	diff := exportMaps(out["with_differences"])
	if len(diff) != 2 {
		t.Fatalf("wrong pairing: %#v", out)
	}
	first := exportMaps(diff[0]["differences"])
	if len(first) != 1 || first[0]["field"] != "area" {
		t.Fatalf("source name failed or opening counted as column: %#v", first)
	}
	second := exportMaps(diff[1]["differences"])
	if len(second) != 1 || second[0]["field"] != "name" {
		t.Fatalf("area fallback did not expose renaming: %#v", second)
	}
	if len(exportStrings(out["only_in_a"])) != 1 || len(exportStrings(out["only_in_b"])) != 1 {
		t.Fatalf("unpaired rooms disappeared: %#v", out)
	}
}

func TestCompareProjectsReadsSTFAndReportsChangedHeight(t *testing.T) {
	root := t.TempDir()
	stf := "[Project]\nName=Example\nNrRooms=1\nRoom1=Room.R1\n[Room.R1]\nName=Office\nNrPoints=4\nPoint1=0 0\nPoint2=6 0\nPoint3=6 4\nPoint4=0 4\nHeight=3\nWorkingPlane=0.85\nMF=0.8\nNrLums=0\nNrFurns=0\n"
	if err := os.WriteFile(filepath.Join(root, "a.stf"), []byte(stf), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.stf"), []byte(strings.Replace(stf, "Height=3", "Height=4", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := CompareProjects(context.Background(), root, "a.stf", "b.stf")
	if err != nil {
		t.Fatal(err)
	}
	diff := exportMaps(out["with_differences"])
	if len(diff) != 1 {
		t.Fatalf("changed STF height not found: %#v", out)
	}
	fields := exportMaps(diff[0]["differences"])
	if len(fields) != 1 || fields[0]["field"] != "height" || fields[0]["in_a"] != float64(3) || fields[0]["in_b"] != float64(4) {
		t.Fatalf("wrong changed field: %#v", fields)
	}
}

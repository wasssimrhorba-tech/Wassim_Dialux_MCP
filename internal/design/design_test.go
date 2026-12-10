package design

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func value(v float64) *float64 { return &v }
func rectangle(x, y, w, h float64) [][2]float64 {
	return [][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
}
func room(name, floor string, p [][2]float64) Room {
	return Room{Name: name, Floor: floor, ContourM: p, HeightM: value(3), WorkplaneM: value(.85), MaintenanceFactor: value(.7), ReflectanceCeiling: value(.7), ReflectanceWalls: value(.5), ReflectanceFloor: value(.2)}
}
func building(t *testing.T, rooms ...Room) BuildingInput {
	t.Helper()
	return BuildingInput{Project: "Prueba", Author: "Marcos", OutputPath: filepath.Join(t.TempDir(), "building.stf"), Rooms: rooms}
}

func TestLayoutClipsLAndExcludesBoundary(t *testing.T) {
	p := [][2]float64{{0, 0}, {6, 0}, {6, 2}, {2, 2}, {2, 6}, {0, 6}}
	out, err := Layout(LayoutInput{ContourM: p, Count: 9, MountingHeightM: value(3), WorkplaneM: value(.85)})
	if err != nil {
		t.Fatal(err)
	}
	if out.Actual != 5 || out.Removed != 4 || out.GridX != 3 || out.GridY != 3 {
		t.Fatalf("incorrect L clipping: %+v", out)
	}
	if pointLocation([2]float64{2, 3}, p) != 0 || pointLocation([2]float64{3, 3}, p) != -1 || pointLocation([2]float64{1, 3}, p) != 1 {
		t.Fatal("polygon boundary/inside/outside distinction lost")
	}
	for _, q := range out.PositionsM {
		if pointLocation([2]float64{q[0], q[1]}, p) != 1 {
			t.Fatalf("position outside L: %v", q)
		}
	}
	if math.Abs(out.SpacingHeightRatio-2/2.15) > 1e-12 {
		t.Fatal("wrong spacing/useful-height ratio")
	}
	thin, err := Layout(LayoutInput{ContourM: rectangle(0, 0, .018, 1), Count: 1, MountingHeightM: value(3), WorkplaneM: value(0)})
	if err != nil {
		t.Fatal(err)
	}
	if thin.Actual != 0 || thin.Removed != 1 {
		t.Fatal("one-centimeter boundary exclusion not enforced")
	}
}

func TestSTFNeighborJoinAndPhysicalFields(t *testing.T) {
	in := building(t, room("Left", "First", rectangle(0, 0, 3, 4)), room("Right", "First", rectangle(3, 0, 5, 4)), room("Corridor", "First", rectangle(0, 4, 8, 2)))
	in.Rooms[2].WorkplaneM = value(0)
	in.Rooms[2].ReflectanceFloor = value(0)
	out, err := WriteSTF(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(out.Warnings, " "), "0.85") {
		t.Fatal("zero workplane evo replacement requires a warning")
	}
	read, err := ReadSTF(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	corridor := read.Rooms[2]
	if len(corridor.ContourM) != 5 {
		t.Fatalf("neighbor T join missing: %v", corridor.ContourM)
	}
	found := false
	for _, p := range corridor.ContourM {
		if p == [2]float64{3, 4} {
			found = true
		}
	}
	if !found {
		t.Fatal("missing wall junction (3,4)")
	}
	if corridor.WorkplaneM == nil || *corridor.WorkplaneM != 0 || corridor.ReflectanceFloor == nil || *corridor.ReflectanceFloor != 0 {
		t.Fatal("explicit zero values lost")
	}
	if len(in.Rooms[2].ContourM) != 4 {
		t.Fatal("writer mutated caller contour")
	}
	data, err := os.ReadFile(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("MF=0.7\r\n")) || !bytes.Contains(data, []byte("R_Wall5=0.5\r\n")) {
		t.Fatal("missing physical fields or per-segment wall reflectance")
	}
}

func TestRejectInvalidPhysicalAndContours(t *testing.T) {
	base := room("Room", "First", rectangle(0, 0, 4, 4))
	cases := []struct {
		name   string
		change func(*Room)
	}{
		{"missing maintenance", func(r *Room) { r.MaintenanceFactor = nil }},
		{"zero maintenance", func(r *Room) { r.MaintenanceFactor = value(0) }},
		{"evo MF boundary", func(r *Room) { r.MaintenanceFactor = value(.01) }},
		{"negative workplane", func(r *Room) { r.WorkplaneM = value(-1) }},
		{"high workplane", func(r *Room) { r.WorkplaneM = value(3) }},
		{"reflectance above one", func(r *Room) { r.ReflectanceCeiling = value(70) }},
		{"not finite", func(r *Room) { r.HeightM = value(math.NaN()) }},
		{"crossed", func(r *Room) { r.ContourM = [][2]float64{{0, 0}, {4, 4}, {0, 4}, {4, 0}} }},
		{"closed twice", func(r *Room) { r.ContourM = append(append([][2]float64(nil), r.ContourM...), r.ContourM[0]) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := base
			tc.change(&r)
			if _, err := WriteSTF(building(t, r)); err == nil {
				t.Fatal("invalid room accepted")
			}
		})
	}
	for _, p := range []struct{ x, w float64 }{{2, 4}, {0, 4}, {1, 1}} {
		in := building(t, base, room("Other", "First", rectangle(p.x, 0, p.w, 4)))
		if _, err := WriteSTF(in); err == nil {
			t.Fatal("overlapping rooms accepted")
		}
	}
}

func TestSTFEncodingOverwriteAndFloors(t *testing.T) {
	in := building(t, room("Almacén", "First", rectangle(0, 0, 4, 4)), room("Office", "Second", rectangle(0, 0, 4, 4)))
	out, err := WriteSTF(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.FloorDisplacementsM["First"] != 0 || out.FloorDisplacementsM["Second"] != 10 {
		t.Fatalf("wrong floor shifts: %v", out.FloorDisplacementsM)
	}
	data, err := os.ReadFile(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte{'A', 'l', 'm', 'a', 'c', 0xe9, 'n'}) || bytes.Contains(data, []byte("\r\r\n")) || bytes.Contains(bytes.ReplaceAll(data, []byte("\r\n"), nil), []byte("\n")) {
		t.Fatal("STF must use Latin-1 and CRLF exactly once")
	}
	read, err := ReadSTF(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if read.Rooms[1].Floor != "Second" || read.Rooms[1].ContourM[0] != [2]float64{0, 0} {
		t.Fatal("floor shift metadata did not restore original geometry")
	}
	if _, err = WriteSTF(in); err == nil {
		t.Fatal("existing output overwritten without permission")
	}
	after, err := os.ReadFile(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, after) {
		t.Fatal("refused overwrite changed file")
	}
	in.Overwrite = true
	if _, err = WriteSTF(in); err != nil {
		t.Fatal(err)
	}
	in.Rooms[0].Name = "教室"
	if _, err = WriteSTF(in); err == nil || !strings.Contains(err.Error(), "ASCII") {
		t.Fatalf("unsupported name requires actionable ASCII guidance: %v", err)
	}
	after, err = os.ReadFile(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, after) {
		t.Fatal("encoding failure truncated existing file")
	}
}

func TestSTFLuminaireColumnOpeningRoundTrip(t *testing.T) {
	r := room("Room", "First", rectangle(0, 0, 6, 4))
	r.MarginalZoneM = value(.5)
	r.Luminaires = []Luminaire{{TypeID: "Panel", PositionM: [3]float64{2, 2, 3}}}
	r.Columns = []Column{{Name: "column", CenterM: [2]float64{4, 2}, SizeM: [3]float64{.4, .4, 3}}}
	r.Openings = []Opening{{Kind: "door", CenterM: [2]float64{3, 0}, WidthM: value(1), HeightM: value(2.1), SillM: value(0)}}
	in := building(t, r)
	in.LuminaireTypes = []LuminaireType{{ID: "Panel", Name: "Actual panel", Manufacturer: "Actual manufacturer", OrderNumber: "Article", BoxM: &[3]float64{.6, .6, .04}, FluxLM: value(4400), PowerW: value(36)}}
	out, err := WriteSTF(in)
	if err != nil {
		t.Fatal(err)
	}
	read, err := ReadSTF(out.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	got := read.Rooms[0]
	if len(got.Luminaires) != 1 || got.Luminaires[0].PositionM != r.Luminaires[0].PositionM || len(got.Columns) != 1 || got.Columns[0].SizeM != r.Columns[0].SizeM || len(got.Openings) != 1 || *got.Openings[0].SillM != 0 || *got.MarginalZoneM != .5 {
		t.Fatalf("STF room data lost: %+v", got)
	}
	if len(read.LuminaireTypes) != 1 || *read.LuminaireTypes[0].FluxLM != 4400 {
		t.Fatal("actual luminaire data lost")
	}
	if !strings.Contains(strings.Join(out.Warnings, " "), "photometry") || len(out.ManualInstructions) < 4 {
		t.Fatal("missing actual photometry/opening/marginal instructions")
	}
}

func TestReadForeignSTFPreservesMissingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foreign.stf")
	data := "[Project]\r\nName=Foreign\r\nNrRooms=1\r\nRoom1=ROOM.R1\r\n[ROOM.R1]\r\nName=Room\r\nHeight=3\r\nWorkingPlane=0\r\nNrPoints=4\r\nPoint1=0 0\r\nPoint2=4 0\r\nPoint3=4 4\r\nPoint4=0 4\r\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := ReadSTF(path)
	if err != nil {
		t.Fatal(err)
	}
	r := out.Rooms[0]
	if r.Floor != "" || r.MaintenanceFactor != nil || r.ReflectanceWalls != nil || r.WorkplaneM == nil || *r.WorkplaneM != 0 {
		t.Fatal("reader invented missing data or replaced an encoded zero with an evo default")
	}
	if _, err = WriteSTF(out); err == nil {
		t.Fatal("foreign file without explicit floor and physical values was exportable")
	}
}

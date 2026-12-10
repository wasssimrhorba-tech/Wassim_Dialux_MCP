package cad

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FaintGhost/go-dialux-mcp/internal/dxf"
)

func exportTestEntity(kind, layer string, pairs ...dxf.Pair) dxf.Entity {
	return dxf.Entity{Type: kind, Layer: layer, Pairs: pairs}
}
func exportTestLine(layer string, a, b dxf.Point) dxf.Entity {
	return dxf.Entity{Type: "POLYLINE", Layer: layer, Pairs: []dxf.Pair{{Code: 70, Value: "8"}}, Vertices: []dxf.Vertex{{Point: a}, {Point: b}}}
}
func exportTestBox(layer string, x0, y0, x1, y1 float64) []dxf.Entity {
	p := []dxf.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	out := []dxf.Entity{}
	for i, a := range p {
		out = append(out, exportTestLine(layer, a, p[(i+1)%4]))
	}
	return out
}
func exportTestLabel(layer, text string, x, y float64) dxf.Entity {
	return exportTestEntity("TEXT", layer, dxf.Pair{Code: 1, Value: text}, dxf.Pair{Code: 10, Value: fmt.Sprint(x)}, dxf.Pair{Code: 20, Value: fmt.Sprint(y)})
}
func exportTestDocument() *dxf.Document {
	return &dxf.Document{Header: map[string]string{"$INSUNITS": "1"}, Blocks: map[string][]dxf.Entity{}, BlockRecords: map[string]string{}, BlockBases: map[string]dxf.Point{}}
}
func exportTestCells(cells []string) []dxf.Entity {
	out := []dxf.Entity{}
	for _, cell := range cells {
		out = append(out, exportTestEntity("MTEXT", "0", dxf.Pair{Code: 1, Value: cell}))
	}
	return out
}

func TestExport2DUsesRoomWallsSymbolCentersAndTableEvidence(t *testing.T) {
	doc := exportTestDocument()
	// The room wall has a door opening. Two concentric fixture symbols are one
	// panel; its index label deliberately sits at the corner, not the centre.
	doc.Entities = append(doc.Entities, exportTestBox("DLX_FL0_CONT", 0, 0, 10, 8)...)
	doc.Entities = append(doc.Entities, exportTestBox("DLX_FL0_CONT", 20, 0, 30, 8)...)
	doc.Entities = append(doc.Entities, exportTestLabel("DLX_FL0_DESC", "Aula 1 (7,67 W/m²)", 2, 2), exportTestLabel("DLX_FL0_DESC", "Aula 1 (7,67 W/m²)", 22, 2))
	doc.Entities = append(doc.Entities, exportTestBox("DLX_FL0_CALC", .2, .2, 9.8, 7.8)...)
	for _, size := range []float64{.6, .545} {
		doc.Entities = append(doc.Entities, exportTestBox("DLX_FL0_LUM 1", 3-size/2, 4-size/2, 3+size/2, 4+size/2)...)
	}
	doc.Entities = append(doc.Entities, exportTestLabel("DLX_FL0_LUMKEY_IDX", "1", 3.3, 4.3))
	doc.Entities = append(doc.Entities, exportTestBox("DLX_FL2_CONT", 0, 0, 10, 8)...)
	doc.BlockRecords["A1"] = "*T1"
	doc.Blocks["*T1"] = exportTestCells([]string{"Lista de luminarias (Edificación 1)", "Índice", "Fabricante", "Nombre del artículo", "Flujo luminoso", "Factor de degradación", "Potencia de conexión", "Cantidad", "1", "Maker", "Panel 4400lm 830", "4095 lm", "0,80", "35 W", "20"})
	doc.Entities = append(doc.Entities, exportTestEntity("ACAD_TABLE", "0", dxf.Pair{Code: 343, Value: "A1"}))
	doc.Blocks["*T2"] = exportTestCells([]string{"Resultados (Edificación 1)", "#", "Nombre", "Parámetros", "Mín.", "Máx.", "Media", "Mín./medio", "Mín./máx.", "1", "Plano útil (Aula 1)", "E", "318 lx", "900 lx", "596 lx", "0,53", "0,35"})
	doc.Entities = append(doc.Entities, exportTestEntity("ACAD_TABLE", "0", dxf.Pair{Code: 2, Value: "*T2"}))
	out, err := readExportDocument("class.dxf", doc)
	if err != nil {
		t.Fatal(err)
	}
	rooms := exportMaps(out["rooms"])
	if len(rooms) != 1 {
		t.Fatalf("duplicated export or unlabelled roof became rooms: %#v", rooms)
	}
	room := rooms[0]
	if room["source_name"] != "Aula 1" || room["name"] != "Room 1" || room["area_m2"] != float64(80) {
		t.Fatalf("room identity or wall area lost: %#v", room)
	}
	if room["height_m"] != nil || room["workplane_height_m"] != nil {
		t.Fatal("2D export fabricated heights")
	}
	if room["calculation_margin_m"] != .2 || room["calculation_area_m2"] != 72.96 {
		t.Fatalf("wrong grid evidence: %#v", room)
	}
	placed := exportMaps(room["placed_luminaires"])
	if len(placed) != 1 {
		t.Fatalf("concentric fixture counted twice: %#v", placed)
	}
	center, _ := exportXY(placed[0]["position_m"])
	size, _ := exportXY(placed[0]["size_m"])
	if center != [2]float64{3, 4} || size != [2]float64{.6, .6} {
		t.Fatalf("fixture center came from offset label or inner panel: %#v", placed)
	}
	result := room["results"].(map[string]any)
	if result["e_mean_lx"] != float64(596) || result["e_min_lx"] != float64(318) || result["u0"] != .53 {
		t.Fatalf("accented headings shifted result columns: %#v", result)
	}
	types := exportMaps(out["project_luminaires"])
	if len(types) != 1 || types[0]["ra_from_code"] != 80 || types[0]["color_temperature_k"] != 3000 || types[0]["flux_lm"] != float64(4095) {
		t.Fatalf("missing luminaire evidence: %#v", types)
	}
	if types[0]["Ra"] != nil || types[0]["measured"] != nil || !strings.Contains(exportString(types[0]["derivation"]), "not measured") {
		t.Fatal("industry code was misrepresented as measured Ra")
	}
	if len(exportStrings(out["warnings"])) < 3 {
		t.Fatal("missing duplicate/height/margin warnings")
	}
}

func TestExportFixturesWithoutDesignationAndRepeatedInserts(t *testing.T) {
	doc := exportTestDocument()
	doc.Entities = append(doc.Entities, exportTestBox("DLX_FL1_CONT", 0, 0, 6, 4)...)
	doc.Entities = append(doc.Entities, exportTestLabel("DLX_FL1_DESC", "Room A (/)", 1, 1))
	for range 2 {
		doc.Entities = append(doc.Entities, exportTestEntity("INSERT", "DLX_FL1_LUM", dxf.Pair{Code: 2, Value: "panel"}, dxf.Pair{Code: 10, Value: "2"}, dxf.Pair{Code: 20, Value: "2"}))
	}
	doc.Blocks["panel"] = exportTestBox("0", -.3, -.3, .3, .3)
	out, err := readExportDocument("unassigned.dxf", doc)
	if err != nil {
		t.Fatal(err)
	}
	room := exportMaps(out["rooms"])[0]
	placed := exportMaps(room["placed_luminaires"])
	if room["luminaires"] != 1 || len(placed) != 1 || placed[0]["type"] != "Luminaire unassigned" {
		t.Fatalf("undesignated or repeated fixture lost: %#v", room)
	}
	if _, ok := room["specific_power_w_m2"]; ok {
		t.Fatal("uncalculated room gained power")
	}
	if len(exportStrings(out["warnings"])) < 4 {
		t.Fatal("missing table warnings")
	}
}

func TestExport3DMeshWallHeightAndScaledObjects(t *testing.T) {
	doc := exportTestDocument()
	mesh := dxf.Entity{Type: "POLYLINE", Layer: "DLX_CALC", Pairs: []dxf.Pair{{Code: 70, Value: "64"}}}
	for _, p := range []dxf.Point{{X: 0, Y: 0, Z: .85}, {X: 6, Y: 0, Z: .85}, {X: 6, Y: 4, Z: .85}, {X: 0, Y: 4, Z: .85}} {
		mesh.Vertices = append(mesh.Vertices, dxf.Vertex{Point: p, Flags: 192})
	}
	mesh.Vertices = append(mesh.Vertices, dxf.Vertex{Flags: 128, Indices: []int{1, 2, -3}}, dxf.Vertex{Flags: 128, Indices: []int{1, 3, 4}})
	doc.Entities = append(doc.Entities, mesh, exportTestLabel("DLX_DESC", "Office source", 2, 2))
	for _, height := range []float64{3, 3, 3.2} {
		doc.Entities = append(doc.Entities, dxf.Entity{Type: "POLYLINE", Layer: "DLX_CONT", Vertices: []dxf.Vertex{{Point: dxf.Point{X: -.1, Y: -.1}}, {Point: dxf.Point{X: .1, Y: 4.1, Z: height}}}})
	}
	doc.Blocks["column"] = []dxf.Entity{{Type: "POLYLINE", Vertices: []dxf.Vertex{{Point: dxf.Point{X: -.2, Y: -.3}}, {Point: dxf.Point{X: .2, Y: .3, Z: 3}}}}}
	doc.Entities = append(doc.Entities, exportTestEntity("INSERT", "DLX_OBJ", dxf.Pair{Code: 2, Value: "column"}, dxf.Pair{Code: 10, Value: "1"}, dxf.Pair{Code: 20, Value: "1"}, dxf.Pair{Code: 41, Value: "2"}))
	out, err := readExportDocument("mesh.dxf", doc)
	if err != nil {
		t.Fatal(err)
	}
	rooms := exportMaps(out["rooms"])
	if len(rooms) != 1 {
		t.Fatalf("mesh triangles not unioned into one room: %#v", rooms)
	}
	room := rooms[0]
	if room["height_m"] != float64(3) || room["workplane_height_m"] != .85 || room["area_m2"] != float64(24) || room["vertices"] != 4 {
		t.Fatalf("wrong 3D reconstruction: %#v", room)
	}
	objects := exportMaps(room["objects"])
	if len(objects) != 1 || objects[0]["width_x_m"] != .8 || objects[0]["height_m"] != float64(3) {
		t.Fatalf("object bounds/scaling lost: %#v", objects)
	}
}

func TestExportTablesPreserveZeroUnknownColumnsAndCodeBoundaries(t *testing.T) {
	rows := exportTableRows([]string{"Results (Building 1)", "#", "Name", "Parameters", "Min.", "Max.", "Mean", "Min./mean", "New column", "Min./max.", "1", "Workplane (Room 1)", "E", "0 lx", "0 lx", "0 lx", "-", "anything", "-"})
	if len(rows) != 1 || rows[0]["e_mean_lx"] != float64(0) || rows[0]["u0"] != nil || rows[0]["e_min_over_max"] != nil {
		t.Fatalf("unknown column shifted rows or zero disappeared: %#v", rows)
	}
	for _, article := range []string{"Panel 4400lm 60x60", "18300", "9400lm"} {
		if len(exportColor(article)) != 0 {
			t.Fatalf("numeric substring became lamp code: %s", article)
		}
	}
	if exportColor("Panel 940")["ra_from_code"] != 90 {
		t.Fatal("valid industry code lost")
	}
}

func TestReadExportReadsActualDXFPairsAndClosesDoorGap(t *testing.T) {
	// Exercise the shared parser and file entry point, including a wall gap that
	// must close while two separate fixture symbols must remain separate.
	doc := exportTestDocument()
	doc.Entities = append(doc.Entities, exportTestLine("DLX_FL0_CONT", dxf.Point{}, dxf.Point{X: 2}), exportTestLine("DLX_FL0_CONT", dxf.Point{X: 3}, dxf.Point{X: 6}), exportTestLine("DLX_FL0_CONT", dxf.Point{X: 6}, dxf.Point{X: 6, Y: 4}), exportTestLine("DLX_FL0_CONT", dxf.Point{X: 6, Y: 4}, dxf.Point{Y: 4}), exportTestLine("DLX_FL0_CONT", dxf.Point{Y: 4}, dxf.Point{}), exportTestLabel("DLX_FL0_DESC", "Office (/)", 1, 1))
	for _, x := range []float64{1, 3} {
		doc.Entities = append(doc.Entities, exportTestBox("DLX_FL0_LUM 1", x-.3, 1.7, x+.3, 2.3)...)
	}
	var data strings.Builder
	data.WriteString("0\nSECTION\n2\nENTITIES\n")
	for _, e := range doc.Entities {
		fmt.Fprintf(&data, "0\n%s\n8\n%s\n", e.Type, e.Layer)
		for _, pair := range e.Pairs {
			fmt.Fprintf(&data, "%d\n%s\n", pair.Code, pair.Value)
		}
		for _, v := range e.Vertices {
			fmt.Fprintf(&data, "0\nVERTEX\n10\n%g\n20\n%g\n30\n%g\n", v.Point.X, v.Point.Y, v.Point.Z)
		}
		if e.Type == "POLYLINE" {
			data.WriteString("0\nSEQEND\n")
		}
	}
	data.WriteString("0\nENDSEC\n0\nEOF\n")
	root := t.TempDir()
	path := filepath.Join(root, "export.dxf")
	if err := os.WriteFile(path, []byte(data.String()), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := ReadExport(context.Background(), root, "export.dxf")
	if err != nil {
		t.Fatal(err)
	}
	rooms := exportMaps(out["rooms"])
	if len(rooms) != 1 || rooms[0]["area_m2"] != float64(24) || rooms[0]["luminaires"] != 2 {
		t.Fatalf("door closure or independent fixture reconstruction failed: %#v", rooms)
	}
	if out["variant"] != "2D (without heights)" {
		t.Fatal("wrong variant")
	}
}

func TestReadRealDIALuxExports(t *testing.T) {
	root := filepath.Join("..", "..")
	t.Run("2D classroom measurements", func(t *testing.T) {
		path := filepath.Join("material", "exports", "classroom-2d.dwg")
		if _, err := os.Stat(filepath.Join(root, path)); os.IsNotExist(err) {
			t.Skip("private classroom export is unavailable")
		} else if err != nil {
			t.Fatal(err)
		}
		out, err := ReadExport(context.Background(), root, path)
		if err != nil {
			t.Fatal(err)
		}
		rooms := exportMaps(out["rooms"])
		if len(rooms) != 15 {
			t.Fatalf("expected 15 measured rooms, got %d", len(rooms))
		}
		var classroom map[string]any
		for _, room := range rooms {
			if room["source_name"] == "Aula 1" {
				classroom = room
			}
		}
		if classroom == nil {
			t.Fatal("classroom source label is missing")
		}
		if classroom["area_m2"] != 91.23 || classroom["calculation_area_m2"] != 83.24 || classroom["calculation_margin_m"] != .195 || classroom["luminaires"] != 20 {
			t.Fatalf("measured classroom geometry changed: %#v", classroom)
		}
		results := classroom["results"].(map[string]any)
		if results["e_mean_lx"] != float64(596) || results["e_min_lx"] != float64(318) || results["u0"] != .53 {
			t.Fatalf("measured classroom results changed: %#v", results)
		}
		placed := exportMaps(classroom["placed_luminaires"])
		if size, _ := exportXY(placed[0]["size_m"]); size != [2]float64{.595, .595} {
			t.Fatalf("measured panel size changed: %#v", placed[0])
		}
	})
	t.Run("3D room and column measurements", func(t *testing.T) {
		path := filepath.Join("material", "exports", "rooms-3d.dwg")
		if _, err := os.Stat(filepath.Join(root, path)); os.IsNotExist(err) {
			t.Skip("private 3D export is unavailable")
		} else if err != nil {
			t.Fatal(err)
		}
		out, err := ReadExport(context.Background(), root, path)
		if err != nil {
			t.Fatal(err)
		}
		rooms := exportMaps(out["rooms"])
		if len(rooms) != 4 {
			t.Fatalf("expected 4 measured rooms, got %d", len(rooms))
		}
		var office map[string]any
		for _, room := range rooms {
			if strings.HasPrefix(exportString(room["source_name"]), "Oficina") {
				office = room
			}
		}
		if office == nil {
			t.Fatal("office source label is missing")
		}
		if office["width_x_m"] != 8.8 || office["length_y_m"] != 7.8 || office["height_m"] != float64(3) || office["workplane_height_m"] != .85 {
			t.Fatalf("measured office geometry changed: %#v", office)
		}
		objects := exportMaps(office["objects"])
		if len(objects) != 1 || objects[0]["width_x_m"] != .6 || objects[0]["length_y_m"] != .6 || objects[0]["height_m"] != float64(3) {
			t.Fatalf("measured column changed: %#v", objects)
		}
	})
}

func TestExportEnglishTableTitleDoesNotShiftColumns(t *testing.T) {
	rows := exportTableRows([]string{"Results", "#", "Name", "Parameters", "Min.", "Max.", "Mean", "Min./mean", "Min./max", "1", "Useful plane (Office)", "E", "75 lx", "200 lx", "150 lx", "0.5", "0.375"})
	if len(rows) != 1 || rows[0]["source_surface"] != "Useful plane (Office)" || rows[0]["e_mean_lx"] != float64(150) || rows[0]["u0"] != 0.5 {
		t.Fatalf("English result-table columns shifted: %#v", rows)
	}
}

package dxf

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestParserPreservesMeshesBlocksAndTablePointers(t *testing.T) {
	source := "0\nSECTION\n2\nTABLES\n0\nBLOCK_RECORD\n5\nA1\n2\n*Table\n0\nENDSEC\n0\nSECTION\n2\nBLOCKS\n0\nBLOCK\n2\n*Table\n10\n0\n20\n0\n0\nMTEXT\n8\n0\n1\n{\\fArial;First\\PSecond \\U+00F1}\n0\nENDBLK\n0\nENDSEC\n0\nSECTION\n2\nENTITIES\n0\nPOLYLINE\n8\nDLX_CALC\n70\n64\n0\nVERTEX\n70\n192\n10\n1\n20\n2\n30\n3\n0\nVERTEX\n70\n128\n71\n1\n72\n-2\n73\n3\n0\nSEQEND\n0\nACAD_TABLE\n343\nA1\n0\nENDSEC\n0\nEOF\n"
	doc, err := Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if doc.BlockRecords["A1"] != "*Table" {
		t.Fatal(doc.BlockRecords)
	}
	if got := doc.Blocks["*Table"][0].Text(); got != "First\nSecond ñ" {
		t.Fatalf("MTEXT: %q", got)
	}
	mesh := doc.Entities[0]
	if len(mesh.Vertices) != 2 || mesh.Vertices[0].Point.Z != 3 || mesh.Vertices[1].Indices[1] != -2 {
		t.Fatal(mesh.Vertices)
	}
	if doc.Entities[1].Value(343) != "A1" {
		t.Fatal("table block pointer lost")
	}
}
func TestBinaryDXFAndDimension(t *testing.T) {
	var data bytes.Buffer
	data.WriteString("AutoCAD Binary DXF\r\n\x1a\x00")
	text := func(code uint16, s string) {
		_ = binary.Write(&data, binary.LittleEndian, code)
		data.WriteString(s)
		data.WriteByte(0)
	}
	number := func(code uint16, v float64) {
		_ = binary.Write(&data, binary.LittleEndian, code)
		_ = binary.Write(&data, binary.LittleEndian, v)
	}
	text(0, "SECTION")
	text(2, "ENTITIES")
	text(0, "DIMENSION")
	_ = binary.Write(&data, binary.LittleEndian, uint16(70))
	_ = binary.Write(&data, binary.LittleEndian, int16(1))
	number(13, 0)
	number(23, 0)
	number(14, 3)
	number(24, 4)
	text(0, "ENDSEC")
	text(0, "EOF")
	doc, err := Parse(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	value, ok := doc.Entities[0].Measurement()
	if !ok || value != 5 {
		t.Fatalf("dimension: %v %v", value, ok)
	}
}
func TestNestedInsertBaseRotationAndPolylineBulge(t *testing.T) {
	doc := Document{Blocks: map[string][]Entity{"room": {{Type: "LINE", Layer: "0", Pairs: []Pair{{10, "1"}, {20, "0"}, {11, "2"}, {21, "0"}}}}}, BlockBases: map[string]Point{"room": {X: 1}}, Entities: []Entity{{Type: "INSERT", Layer: "walls", Pairs: []Pair{{2, "room"}, {10, "10"}, {20, "20"}, {50, "90"}, {41, "2"}, {42, "2"}}}}}
	entities := doc.ExpandedEntities()
	if len(entities) != 1 || entities[0].Layer != "walls" {
		t.Fatal(entities)
	}
	a, b := entities[0].Point(10), entities[0].Point(11)
	if distance(a, Point{X: 10, Y: 20}) > 1e-9 || distance(b, Point{X: 10, Y: 22}) > 1e-9 {
		t.Fatal(a, b)
	}
	arc := Entity{Type: "LWPOLYLINE", Vertices: []Vertex{{Point: Point{X: 0, Y: 0}, Bulge: 1}, {Point: Point{X: 2, Y: 0}}}}
	path := arc.Path(.01)
	if len(path) < 10 || math.Abs(path[len(path)-1].X-2) > 1e-9 {
		t.Fatal(path)
	}
}
func TestPolygonizeNodesOpenLineworkAndKeepsColumnHole(t *testing.T) {
	p := func(x, y float64) Point { return Point{X: x, Y: y} }
	lines := [][2]Point{{p(0, 0), p(4, 0)}, {p(5, 0), p(10, 0)}, {p(10, 0), p(10, 8)}, {p(10, 8), p(0, 8)}, {p(0, 8), p(0, 0)}, {p(5, -1), p(5, 9)}, {p(0, 0), p(3, 0)}, {p(1, 1), p(2, 1)}, {p(2, 1), p(2, 2)}, {p(2, 2), p(1, 2)}, {p(1, 2), p(1, 1)}}
	polygons, err := Polygonize(lines, true)
	if err != nil {
		t.Fatal(err)
	}
	var area float64
	holes := 0
	for _, polygon := range polygons {
		area += polygon.Area()
		holes += len(polygon.Holes)
	}
	if len(polygons) != 3 || math.Abs(area-80) > 1e-6 || holes != 1 {
		t.Fatalf("faces=%d area=%v holes=%d", len(polygons), area, holes)
	}
	union, err := UnionPolygons(polygons)
	if err != nil {
		t.Fatal(err)
	}
	if len(union) != 1 || math.Abs(union[0].Area()-80) > 1e-6 {
		t.Fatal(union)
	}
}
func TestPolygonizeGapLimit(t *testing.T) {
	lines := [][2]Point{{{X: 0, Y: 0}, {X: 3, Y: 0}}, {{X: 6, Y: 0}, {X: 10, Y: 0}}, {{X: 10, Y: 0}, {X: 10, Y: 8}}, {{X: 10, Y: 8}, {X: 0, Y: 8}}, {{X: 0, Y: 8}, {X: 0, Y: 0}}}
	polygons, err := Polygonize(lines, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(polygons) != 0 {
		t.Fatal("a 3m opening must not be closed")
	}
}

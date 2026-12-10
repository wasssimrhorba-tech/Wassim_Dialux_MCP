package cad

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadPlanOpenWallsColumnAndInheritedExercise(t *testing.T) {
	var source strings.Builder
	source.WriteString("0\nSECTION\n2\nHEADER\n9\n$INSUNITS\n70\n6\n0\nENDSEC\n0\nSECTION\n2\nENTITIES\n")
	line := func(x1, y1, x2, y2 float64) {
		fmt.Fprintf(&source, "0\nLINE\n8\nText\n10\n%g\n20\n%g\n11\n%g\n21\n%g\n", x1, y1, x2, y2)
	}
	text := func(x, y float64, value string) {
		fmt.Fprintf(&source, "0\nTEXT\n10\n%g\n20\n%g\n40\n0.3\n1\n%s\n", x, y, value)
	}
	line(438000, 4477000, 438004, 4477000)
	line(438006, 4477000, 438010, 4477000)
	line(438010, 4477000, 438010, 4477008)
	line(438010, 4477008, 438000, 4477008)
	line(438000, 4477008, 438000, 4477000)
	line(438001, 4477001, 438001.6, 4477001)
	line(438001.6, 4477001, 438001.6, 4477001.6)
	line(438001.6, 4477001.6, 438001, 4477001.6)
	line(438001, 4477001.6, 438001, 4477001)
	text(438003, 4477004, "34.2 Office")
	text(438003, 4477003, "Workplane height: 0.85")
	text(438003, 4477002, "Marginal band: 0.5")
	text(438012, 4477008, "Ground floor")
	text(438012, 4477006, "Room height: 3 m")
	text(438012, 4477005.2, "Maintenance factor: 0.8")
	source.WriteString("0\nDIMENSION\n70\n0\n13\n438000\n23\n4477000\n14\n438010\n24\n4477000\n50\n0\n0\nENDSEC\n0\nEOF\n")
	root := t.TempDir()
	path := filepath.Join(root, "open-walls.dxf")
	if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := ReadPlan(context.Background(), root, path)
	if err != nil {
		t.Fatal(err)
	}
	floors := plan["floors"].([]map[string]any)
	if len(floors) != 1 {
		t.Fatal(floors)
	}
	rooms := floors[0]["rooms"].([]map[string]any)
	if len(rooms) != 1 {
		t.Fatal(rooms)
	}
	room := rooms[0]
	if room["width_x_m"] != 10.0 || room["length_y_m"] != 8.0 || room["area_m2"] != 79.64 || room["room_height_m"] != 3.0 || room["maintenance_factor"] != .8 {
		t.Fatal(room)
	}
	if _, missing := room["missing"]; missing {
		t.Fatal(room)
	}
	if len(room["obstacles"].([]map[string]any)) != 1 {
		t.Fatal(room)
	}
	openings := room["openings"].([]map[string]any)
	if len(openings) != 1 || openings[0]["type"] != "window" || openings[0]["width_m"] != 2.0 {
		t.Fatal(openings)
	}
	if plan["dimensions"].(map[string]any)["matched"] != "1 of 1" {
		t.Fatal(plan["dimensions"])
	}
}
func TestExerciseSourceNotesAndMissingActivityRemainExplicit(t *testing.T) {
	data := interpretExercise([]planText{{content: "Altura de sala 3 m / espesor de pared: variable"}, {content: "Altura del plano de trabajo: 0,75"}, {content: "Zona marginal: 0,2"}, {content: "Factor de mantenimiento: 0,85"}, {content: "Sala para actividad sanitaria (iluminación general)"}})
	if data["room_height_m"] != 3.0 || data["wall_thickness_m"] != "variable" || data["workplane_height_m"] != .75 || data["maintenance_factor"] != .85 {
		t.Fatal(data)
	}
	if _, invented := data["standard_reference"]; invented {
		t.Fatal("activity reference must not be inferred")
	}
	if len(data["source_notes"].([]string)) != 1 {
		t.Fatal(data)
	}
	targeted := exerciseBlocks([]planText{{x: 0, y: 4, height: .3, content: "Sobre los baños"}, {x: 0, y: 3.2, height: .3, content: "Zona marginal: 0,1"}, {x: 0, y: 2.4, height: .3, content: "Factor de mantenimiento: 0,8"}})
	if len(targeted) != 1 || len(targeted[0]) != 3 || targetHeading.FindStringSubmatch(normalizePlanText(targeted[0][0].content))[1] != "banos" {
		t.Fatal(targeted)
	}
}

func TestReadPlanNormalizesMetricUnitsBeforeClosingOpenings(t *testing.T) {
	for _, unit := range []struct {
		code  int
		scale float64
	}{{4, 1000}, {5, 100}} {
		t.Run(fmt.Sprint(unit.code), func(t *testing.T) {
			var drawing strings.Builder
			fmt.Fprintf(&drawing, "0\nSECTION\n2\nHEADER\n9\n$INSUNITS\n70\n%d\n0\nENDSEC\n0\nSECTION\n2\nENTITIES\n", unit.code)
			for _, segment := range [][4]float64{{0, 0, 1, 0}, {3, 0, 5, 0}, {5, 0, 5, 4}, {5, 4, 0, 4}, {0, 4, 0, 0}} {
				fmt.Fprintf(&drawing, "0\nLINE\n10\n%g\n20\n%g\n11\n%g\n21\n%g\n", segment[0]*unit.scale, segment[1]*unit.scale, segment[2]*unit.scale, segment[3]*unit.scale)
			}
			drawing.WriteString("0\nENDSEC\n0\nEOF\n")
			root := t.TempDir()
			path := filepath.Join(root, "metric.dxf")
			if err := os.WriteFile(path, []byte(drawing.String()), 0600); err != nil {
				t.Fatal(err)
			}
			plan, err := ReadPlan(context.Background(), root, path)
			if err != nil {
				t.Fatal(err)
			}
			room := plan["floors"].([]map[string]any)[0]["rooms"].([]map[string]any)[0]
			if room["width_x_m"] != 5.0 || room["length_y_m"] != 4.0 || room["area_m2"] != 20.0 {
				t.Fatal(room)
			}
			if len(room["missing"].([]string)) != 5 {
				t.Fatal(room)
			}
			opening := room["openings"].([]map[string]any)[0]
			if opening["width_m"] != 2.0 {
				t.Fatal(opening)
			}
		})
	}
}

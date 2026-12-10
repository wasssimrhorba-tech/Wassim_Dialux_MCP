package cad

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/dxf"
)

// The January exam's thickest wall has mean width about 0.55 m; the
// smallest usable room (June's lift) has mean width about 0.85 m.
const minimumRoomWidth = .7

// June's 6 cm door leaf is drawing detail; its smallest column has mean
// width about 0.32 m, so only holes at least 0.15 m thick remain obstacles.
const minimumObstacleWidth = .15

var requiredPlanFields = []struct{ key, label string }{
	{"room_height_m", "room height"}, {"workplane_height_m", "workplane height"}, {"marginal_band_m", "marginal band"}, {"maintenance_factor", "maintenance factor"}, {"standard_reference", "activity reference in UNE-EN 12464-1"},
}

func planRound(v float64) float64 { return math.RoundToEven(v*1000) / 1000 }
func planArea(v float64) float64  { return math.RoundToEven(v*100) / 100 }
func polygonWidth(p dxf.Polygon) float64 {
	if p.Perimeter() == 0 {
		return 0
	}
	return 2 * p.Area() / p.Perimeter()
}
func cleanPlanRoom(p dxf.Polygon) dxf.Polygon {
	q := dxf.Polygon{Exterior: dxf.SimplifyRing(p.Exterior, .001)}
	for _, h := range p.Holes {
		hole := dxf.Polygon{Exterior: h}
		if polygonWidth(hole) >= minimumObstacleWidth {
			q.Holes = append(q.Holes, dxf.SimplifyRing(h, .001))
		}
	}
	return q
}

// ReadPlan reconstructs rooms from the noded wall network, including open door/window gaps.
func ReadPlan(ctx context.Context, root, path string) (map[string]any, error) {
	document, err := dxf.Open(ctx, root, path)
	if err != nil {
		return nil, err
	}
	entities := document.ExpandedEntities()
	warnings := []string{}
	code, _ := strconv.Atoi(strings.TrimSpace(document.Header["$INSUNITS"]))
	factor := 1.
	switch code {
	case 4:
		factor = .001
	case 5:
		factor = .01
	case 6:
		factor = 1
	default:
		warnings = append(warnings, fmt.Sprintf("The drawing declares unsupported units ($INSUNITS=%d). Metres were assumed. Check reconstructed measurements against the drawing dimensions.", code))
	}
	var lines [][2]dxf.Point
	for _, e := range entities {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch e.Type {
		case "LINE", "LWPOLYLINE", "POLYLINE", "ARC":
		default:
			continue
		}
		points := e.Path(.01 / factor)
		for i := 1; i < len(points); i++ {
			a, b := points[i-1], points[i]
			a = dxf.Point{X: planRound(a.X * factor), Y: planRound(a.Y * factor)}
			b = dxf.Point{X: planRound(b.X * factor), Y: planRound(b.Y * factor)}
			if math.Hypot(a.X-b.X, a.Y-b.Y) > dxf.WallTolerance {
				lines = append(lines, [2]dxf.Point{a, b})
			}
		}
	}
	faces, err := dxf.Polygonize(lines, true)
	if err != nil {
		return nil, err
	}
	var rooms []dxf.Polygon
	for _, face := range faces {
		if polygonWidth(face) >= minimumRoomWidth {
			rooms = append(rooms, cleanPlanRoom(face))
		}
	}
	if len(rooms) == 0 {
		return nil, fmt.Errorf("no rooms could be reconstructed from the drawing wall network; inspect drawing units and open wall gaps")
	}
	floors, err := dxf.UnionPolygons(faces)
	if err != nil {
		return nil, err
	}
	for i := range floors {
		floors[i].Holes = nil
	}
	sort.SliceStable(floors, func(i, j int) bool {
		a, b, _, _ := floors[i].Bounds()
		c, d, _, _ := floors[j].Bounds()
		if math.Abs(a-c) > .001 {
			return a < c
		}
		return b < d
	})
	gaps := dxf.CloseGaps(lines)
	texts := collectPlanTexts(entities, factor)
	roomTexts := make([][]planText, len(rooms))
	loose := []planText{}
	for _, t := range texts {
		inside := -1
		for i, room := range rooms {
			if room.Contains(dxf.Point{X: t.x, Y: t.y}) {
				inside = i
				break
			}
		}
		if inside < 0 {
			loose = append(loose, t)
		} else {
			roomTexts[inside] = append(roomTexts[inside], t)
		}
	}
	roomData := make([]map[string]any, len(rooms))
	roomNames := make([]string, len(rooms))
	for i, ts := range roomTexts {
		data := interpretExercise(ts)
		roomData[i] = data
		name, _ := data["source_use"].(string)
		if name == "" {
			if lines := exerciseLines(ts); len(lines) > 0 {
				name = lines[0]
			}
		}
		roomNames[i] = name
	}
	general := make([][]planText, len(floors))
	for _, block := range exerciseBlocks(loose) {
		if target := targetHeading.FindStringSubmatch(normalizePlanText(block[0].content)); target != nil {
			runes := []rune(target[1])
			if len(runes) > 4 {
				runes = runes[:4]
			}
			chosen := -1
			for i, name := range roomNames {
				if strings.Contains(normalizePlanText(name), string(runes)) {
					chosen = i
					break
				}
			}
			if chosen >= 0 {
				extra := interpretExercise(block[1:])
				for k, v := range extra {
					if _, exists := roomData[chosen][k]; !exists {
						roomData[chosen][k] = v
					}
				}
				continue
			}
		}
		nearest := 0
		dist := math.Inf(1)
		point := dxf.Point{X: block[0].x, Y: block[0].y}
		for i, floor := range floors {
			if d := floor.Distance(point); d < dist {
				nearest, dist = i, d
			}
		}
		general[nearest] = append(general[nearest], block...)
	}
	resultFloors := make([]map[string]any, 0, len(floors))
	for j, floor := range floors {
		minX, minY, maxX, maxY := floor.Bounds()
		sourceName := ""
		var commonTexts []planText
		for _, t := range general[j] {
			n := normalizePlanText(t.content)
			if strings.Contains(n, "planta") || strings.Contains(n, "floor") {
				if sourceName == "" {
					sourceName = strings.TrimSpace(t.content)
				}
			} else {
				commonTexts = append(commonTexts, t)
			}
		}
		common := interpretExercise(commonTexts)
		floorName := planDisplayName(sourceName, fmt.Sprintf("Floor %d", j+1))
		list := []map[string]any{}
		for i, room := range rooms {
			if !floor.Contains(room.InteriorPoint()) {
				continue
			}
			data := map[string]any{}
			for k, v := range roomData[i] {
				data[k] = v
			}
			inherited := []string{}
			for _, field := range requiredPlanFields {
				if field.key == "standard_reference" {
					continue
				}
				if value, exists := common[field.key]; exists {
					if _, own := data[field.key]; !own {
						data[field.key] = value
						inherited = append(inherited, field.key)
					}
				}
			}
			x0, y0, x1, y1 := room.Bounds()
			name := planDisplayName(roomNames[i], fmt.Sprintf("Room %d", i+1))
			entry := map[string]any{"name": name, "area_m2": planArea(room.Area()), "width_x_m": planRound(x1 - x0), "length_y_m": planRound(y1 - y0), "rectangular": math.Abs(math.Abs(dxf.RingArea(room.Exterior))-(x1-x0)*(y1-y0)) < .01, "boundary_m": relativeRing(room.Exterior, minX, minY), "obstacles": planObstacles(room.Holes, minX, minY)}
			if roomNames[i] != "" {
				entry["source_name"] = roomNames[i]
			}
			for k, v := range data {
				entry[k] = v
			}
			if source, ok := data["source_use"].(string); ok {
				entry["use"] = planDisplayName(source, "Activity requires source review")
			}
			if openings := planOpenings(room, gaps, floor, minX, minY, texts); len(openings) > 0 {
				entry["openings"] = openings
			}
			if len(inherited) > 0 {
				entry["inherited_parameters"] = inherited
			}
			if skip, _ := data["do_not_light"].(bool); !skip {
				missing := []string{}
				for _, field := range requiredPlanFields {
					if _, exists := data[field.key]; !exists {
						missing = append(missing, field.label)
					}
				}
				if len(missing) > 0 {
					entry["missing"] = missing
				}
			}
			list = append(list, entry)
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i]["area_m2"].(float64) > list[j]["area_m2"].(float64) })
		entry := map[string]any{"name": floorName, "exterior_width_x_m": planRound(maxX - minX), "exterior_length_y_m": planRound(maxY - minY), "rooms": list}
		if sourceName != "" {
			entry["source_name"] = sourceName
		}
		if notes, ok := common["source_notes"]; ok {
			entry["source_notes"] = notes
		}
		resultFloors = append(resultFloors, entry)
	}
	return map[string]any{"file": filepath.Base(path), "floors": resultFloors, "dimensions": checkPlanDimensions(entities, factor, resultFloors), "warnings": warnings}, nil
}
func relativeRing(r []dxf.Point, x0, y0 float64) [][2]float64 {
	out := make([][2]float64, len(r))
	for i, p := range r {
		out[i] = [2]float64{planRound(p.X - x0), planRound(p.Y - y0)}
	}
	return out
}
func planObstacles(holes [][]dxf.Point, x0, y0 float64) []map[string]any {
	out := []map[string]any{}
	for _, h := range holes {
		p := dxf.Polygon{Exterior: h}
		a, b, c, d := p.Bounds()
		center := dxf.RingCentroid(h)
		out = append(out, map[string]any{"width_x_m": planRound(c - a), "length_y_m": planRound(d - b), "center_m": [2]float64{planRound(center.X - x0), planRound(center.Y - y0)}})
	}
	return out
}
func planOpenings(room dxf.Polygon, gaps [][2]dxf.Point, floor dxf.Polygon, x0, y0 float64, texts []planText) []map[string]any {
	out := []map[string]any{}
	for i, a := range room.Exterior {
		b := room.Exterior[(i+1)%len(room.Exterior)]
		dx, dy := b.X-a.X, b.Y-a.Y
		length := math.Hypot(dx, dy)
		if length == 0 {
			continue
		}
		ux, uy := dx/length, dy/length
		for _, gap := range gaps {
			c, d := gap[0], gap[1]
			if math.Abs((c.X-a.X)*uy-(c.Y-a.Y)*ux) > dxf.WallTolerance || math.Abs((d.X-a.X)*uy-(d.Y-a.Y)*ux) > dxf.WallTolerance {
				continue
			}
			t1, t2 := (c.X-a.X)*ux+(c.Y-a.Y)*uy, (d.X-a.X)*ux+(d.Y-a.Y)*uy
			lo, hi := math.Max(0, math.Min(t1, t2)), math.Min(length, math.Max(t1, t2))
			if hi-lo < .2 {
				continue
			}
			center := dxf.Point{X: a.X + (lo+hi)/2*ux, Y: a.Y + (lo+hi)/2*uy}
			onFacade := floor.BoundaryDistance(center) <= .35
			kind := "door"
			label := ""
			for _, t := range texts {
				n := normalizePlanText(t.content)
				if math.Hypot(center.X-t.x, center.Y-t.y) < 2 && (strings.Contains(n, "ventana") || strings.Contains(n, "puerta") || strings.Contains(n, "window") || strings.Contains(n, "door")) {
					label = n
					break
				}
			}
			if strings.Contains(label, "ventana") || strings.Contains(label, "window") {
				kind = "window"
			} else if strings.Contains(label, "puerta") || strings.Contains(label, "door") {
				kind = "door"
			} else if onFacade && hi-lo > 1.6 {
				kind = "window"
			}
			out = append(out, map[string]any{"type": kind, "wall": i + 1, "width_m": planRound(hi - lo), "center_m": [2]float64{planRound(center.X - x0), planRound(center.Y - y0)}, "on_facade": onFacade})
		}
	}
	return out
}
func checkPlanDimensions(entities []dxf.Entity, factor float64, floors []map[string]any) map[string]any {
	type measurement struct {
		value float64
		label string
	}
	var measured []measurement
	for _, f := range floors {
		name := f["name"].(string)
		measured = append(measured, measurement{f["exterior_width_x_m"].(float64), name + ": exterior width"}, measurement{f["exterior_length_y_m"].(float64), name + ": exterior length"})
		for _, r := range f["rooms"].([]map[string]any) {
			prefix := name + " / " + r["name"].(string)
			measured = append(measured, measurement{r["width_x_m"].(float64), prefix + ": width"}, measurement{r["length_y_m"].(float64), prefix + ": length"})
		}
	}
	details := []map[string]any{}
	matched := 0
	for _, e := range entities {
		if e.Type != "DIMENSION" {
			continue
		}
		value, ok := e.Measurement()
		if !ok {
			continue
		}
		value *= factor
		matches := []string{}
		for _, m := range measured {
			if math.Abs(m.value-value) <= .006 {
				matches = append(matches, m.label)
			}
		}
		if len(matches) > 0 {
			matched++
		}
		details = append(details, map[string]any{"dimension_m": planArea(value), "matches": matches})
	}
	return map[string]any{"matched": fmt.Sprintf("%d of %d", matched, len(details)), "details": details}
}

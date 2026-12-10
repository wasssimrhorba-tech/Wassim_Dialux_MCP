package cad

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/design"
)

// CompareProjects compares values actually stored in STF and DIALux DWG/DXF exports.
// Missing values remain uncomparable; they never become defaults or differences.
func CompareProjects(ctx context.Context, root, pathA, pathB string) (map[string]any, error) {
	a, err := readComparisonProject(ctx, root, pathA)
	if err != nil {
		return nil, fmt.Errorf("read first project: %w", err)
	}
	b, err := readComparisonProject(ctx, root, pathB)
	if err != nil {
		return nil, fmt.Errorf("read second project: %w", err)
	}
	return compareProjectData(a, b), nil
}

func readComparisonProject(ctx context.Context, root, path string) (map[string]any, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dwg", ".dxf":
		return ReadExport(ctx, root, path)
	case ".stf":
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		building, err := design.ReadSTF(path)
		if err != nil {
			return nil, err
		}
		rooms := make([]map[string]any, 0, len(building.Rooms))
		for i, r := range building.Rooms {
			room := exportRoomGeometry(r.ContourM)
			room["name"], room["source_name"] = fmt.Sprintf("Room %d", i+1), r.Name
			if r.Floor != "" {
				room["floor"] = r.Floor
			}
			for _, item := range []struct {
				key   string
				value *float64
			}{
				{"height_m", r.HeightM}, {"workplane_height_m", r.WorkplaneM},
				{"maintenance_factor", r.MaintenanceFactor}, {"ceiling_reflectance", r.ReflectanceCeiling},
				{"floor_reflectance", r.ReflectanceFloor}, {"wall_reflectance", r.ReflectanceWalls},
			} {
				if item.value != nil {
					room[item.key] = *item.value
				} else {
					room[item.key] = nil
				}
			}
			room["luminaires"] = len(r.Luminaires)
			placed := make([]map[string]any, 0, len(r.Luminaires))
			for _, l := range r.Luminaires {
				placed = append(placed, map[string]any{"type": l.TypeID, "position_m": l.PositionM})
			}
			room["placed_luminaires"] = placed
			objects := make([]map[string]any, 0, len(r.Columns))
			for _, c := range r.Columns {
				objects = append(objects, map[string]any{"source_name": c.Name, "center_m": c.CenterM, "size_m": c.SizeM})
			}
			room["objects"] = objects
			rooms = append(rooms, room)
		}
		return map[string]any{"file": filepath.Base(path), "project": "STF project", "source_project": building.Project, "rooms": rooms}, nil
	default:
		return nil, fmt.Errorf("unsupported project extension %q; use .stf, .dwg, or .dxf", filepath.Ext(path))
	}
}

var comparisonFields = []struct{ key, label string }{
	{"height_m", "height"}, {"workplane_height_m", "workplane height"}, {"maintenance_factor", "maintenance factor"},
	{"area_m2", "area"}, {"width_x_m", "width"}, {"length_y_m", "length"},
	{"ceiling_reflectance", "ceiling reflectance"}, {"floor_reflectance", "floor reflectance"}, {"wall_reflectance", "wall reflectance"},
	{"luminaires", "luminaire count"}, {"results.e_mean_lx", "mean illuminance"}, {"results.e_min_lx", "minimum illuminance"},
	{"results.u0", "uniformity U0"}, {"specific_power_w_m2", "specific power"},
}

func compareProjectData(a, b map[string]any) map[string]any {
	ar, br := exportMaps(a["rooms"]), exportMaps(b["rooms"])
	used := make([]bool, len(br))
	identical, onlyA, onlyB := []string{}, []string{}, []string{}
	differences, luminaires := []map[string]any{}, []map[string]any{}
	missing := map[string]bool{}
	for _, ra := range ar {
		j := -1
		for k, rb := range br {
			if !used[k] && comparisonRoomName(ra) == comparisonRoomName(rb) {
				j = k
				break
			}
		}
		if j < 0 {
			areaA, okA := exportNumber(ra["area_m2"])
			for k, rb := range br {
				areaB, okB := exportNumber(rb["area_m2"])
				if !used[k] && okA && okB && math.Abs(areaA-areaB) < .01 {
					j = k
					break
				}
			}
		}
		if j < 0 {
			onlyA = append(onlyA, exportString(ra["name"]))
			continue
		}
		used[j] = true
		rb := br[j]
		diff := []map[string]any{}
		for _, field := range comparisonFields {
			va, oka := exportNumber(comparisonValue(ra, field.key))
			vb, okb := exportNumber(comparisonValue(rb, field.key))
			if !oka || !okb {
				if oka != okb {
					missing[field.label] = true
				}
				continue
			}
			if math.Abs(va-vb) > .010000001 {
				diff = append(diff, map[string]any{"field": field.label, "in_a": va, "in_b": vb})
			}
		}
		ca, cb := comparisonObjectCount(ra), comparisonObjectCount(rb)
		if ca != cb {
			diff = append(diff, map[string]any{"field": "column or object count", "in_a": ca, "in_b": cb})
		}
		if lum := compareLuminairePositions(ra, rb); lum != nil {
			lum["room"] = ra["name"]
			lum["source_room"] = comparisonRoomName(ra)
			luminaires = append(luminaires, lum)
			if lum["at_same_position"].(int) < max(lum["in_a"].(int), lum["in_b"].(int)) {
				diff = append(diff, map[string]any{"field": "luminaire positions", "in_a": lum["in_a"], "in_b": lum["in_b"], "details": fmt.Sprintf("%d at the same position (tolerance 0.05 m)", lum["at_same_position"])})
			}
		}
		if comparisonRoomName(ra) != comparisonRoomName(rb) {
			diff = append(diff, map[string]any{"field": "name", "in_a": ra["name"], "in_b": rb["name"], "source_in_a": comparisonRoomName(ra), "source_in_b": comparisonRoomName(rb)})
		}
		if len(diff) == 0 {
			identical = append(identical, exportString(ra["name"]))
		} else {
			differences = append(differences, map[string]any{"room": ra["name"], "source_room": comparisonRoomName(ra), "differences": diff})
		}
	}
	for j, room := range br {
		if !used[j] {
			onlyB = append(onlyB, exportString(room["name"]))
		}
	}
	notCompared := make([]string, 0, len(missing))
	for field := range missing {
		notCompared = append(notCompared, field)
	}
	sort.Strings(notCompared)
	warnings := []string{}
	for _, project := range []map[string]any{a, b} {
		for _, warning := range exportStrings(project["warnings"]) {
			warnings = append(warnings, fmt.Sprintf("%s: %s", project["file"], warning))
		}
	}
	summary := fmt.Sprintf("%d identical room(s), %d with differences, %d only in the first project, and %d only in the second.", len(identical), len(differences), len(onlyA), len(onlyB))
	if len(notCompared) > 0 {
		summary += " Not compared because one file does not store the value: " + strings.Join(notCompared, ", ") + "."
	}
	return map[string]any{"a": comparisonSummary(a), "b": comparisonSummary(b), "identical": identical, "with_differences": differences, "only_in_a": onlyA, "only_in_b": onlyB, "luminaires": luminaires, "not_compared": notCompared, "warnings": warnings, "summary": summary}
}

func comparisonRoomName(room map[string]any) string {
	if source := exportString(room["source_name"]); source != "" {
		return source
	}
	return exportString(room["name"])
}
func comparisonValue(room map[string]any, key string) any {
	var value any = room
	for _, part := range strings.Split(key, ".") {
		m, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = m[part]
	}
	return value
}
func comparisonObjectCount(room map[string]any) int {
	if objects := exportMaps(room["objects"]); len(objects) > 0 {
		return len(objects)
	}
	n := 0
	for _, f := range exportMaps(room["furniture"]) {
		if f["type"] == "object" {
			n++
		}
	}
	return n
}
func comparisonSummary(project map[string]any) map[string]any {
	out := map[string]any{"file": project["file"], "rooms": len(exportMaps(project["rooms"]))}
	for _, key := range []string{"variant", "floors"} {
		if value, ok := project[key]; ok {
			out[key] = value
		}
	}
	return out
}
func compareLuminairePositions(a, b map[string]any) map[string]any {
	la, lb := exportMaps(a["placed_luminaires"]), exportMaps(b["placed_luminaires"])
	if len(la) == 0 || len(lb) == 0 {
		return nil
	}
	used := make([]bool, len(lb))
	matches, deviation := 0, 0.0
	for _, l := range la {
		pa, ok := exportXY(l["position_m"])
		if !ok {
			continue
		}
		best, bestD := -1, math.Inf(1)
		for j, other := range lb {
			pb, valid := exportXY(other["position_m"])
			if used[j] || !valid {
				continue
			}
			if d := math.Hypot(pa[0]-pb[0], pa[1]-pb[1]); d < bestD {
				best, bestD = j, d
			}
		}
		if best >= 0 && bestD <= .050000001 {
			used[best] = true
			matches++
			deviation = math.Max(deviation, bestD)
		}
	}
	return map[string]any{"in_a": len(la), "in_b": len(lb), "at_same_position": matches, "maximum_deviation_m": exportRound(deviation, 3)}
}

package cad

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/FaintGhost/go-dialux-mcp/internal/dxf"
)

var exportFloorLayer = regexp.MustCompile(`(?i)^DLX_FL(\d+)_(CALC|CONT|DESC|OBJ)$`)
var exportLuminaireLayer = regexp.MustCompile(`(?i)^DLX_FL(\d+)_LUM(?:\s*(\d+))?$`)
var exportRoomPower = regexp.MustCompile(`^(.*?)\s*\(([\d.,]+)\s*W/m[²2]\)\s*$`)
var exportRoomUncalculated = regexp.MustCompile(`^(.*?)\s*\(/\)\s*$`)

// ReadExport reads the actual geometry, symbols and result tables in either evo
// export variant. DIALux declares inches even when exporting metres; coordinates
// are consequently interpreted as the metre export selected in DIALux.
func ReadExport(ctx context.Context, root, path string) (map[string]any, error) {
	doc, err := dxf.Open(ctx, root, path)
	if err != nil {
		return nil, err
	}
	return readExportDocument(path, doc)
}

func readExportDocument(path string, doc *dxf.Document) (map[string]any, error) {
	entities := doc.ExpandedEntities()
	for _, entity := range entities {
		if strings.EqualFold(entity.Layer, "DLX_CALC") && (entity.Type == "POLYLINE" || entity.Type == "3DFACE") {
			return exportRead3D(path, doc, entities)
		}
	}
	floorSet := map[int]bool{}
	for _, e := range doc.Entities {
		m := exportFloorLayer.FindStringSubmatch(e.Layer)
		if m == nil {
			m = exportLuminaireLayer.FindStringSubmatch(e.Layer)
		}
		if m != nil {
			n, _ := strconv.Atoi(m[1])
			floorSet[n] = true
		}
	}
	for _, e := range entities {
		if m := exportFloorLayer.FindStringSubmatch(e.Layer); m != nil {
			n, _ := strconv.Atoi(m[1])
			floorSet[n] = true
		}
	}
	if len(floorSet) == 0 {
		return nil, fmt.Errorf("%s has no DIALux calculation meshes or DLX_FL<floor> export layers; enable calculation points and surfaces when exporting", filepath.Base(path))
	}
	floors := make([]int, 0, len(floorSet))
	for n := range floorSet {
		floors = append(floors, n)
	}
	sort.Ints(floors)
	return exportRead2D(path, doc, entities, floors)
}

func exportBase(path, variant string, rooms []map[string]any) map[string]any {
	return map[string]any{"file": filepath.Base(path), "project": "DIALux project", "source_project": strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), "written_by": "DIALux evo (DWG export)", "variant": variant, "rooms": rooms}
}
func exportRead3D(path string, doc *dxf.Document, entities []dxf.Entity) (map[string]any, error) {
	rooms := []map[string]any{}
	objects := exportObjects(doc, "DLX_OBJ")
	for _, mesh := range entities {
		if !strings.EqualFold(mesh.Layer, "DLX_CALC") {
			continue
		}
		faces := exportMeshFaces(mesh)
		if len(faces) == 0 {
			continue
		}
		polygons, err := dxf.UnionPolygons(faces)
		if err != nil {
			return nil, fmt.Errorf("union calculation mesh: %w", err)
		}
		if len(polygons) == 0 {
			continue
		}
		polygon := polygons[0]
		for _, p := range polygons[1:] {
			if p.Area() > polygon.Area() {
				polygon = p
			}
		}
		polygon.Exterior = exportSimplifyRing(polygon.Exterior, .001)
		room := exportPolygonGeometry(polygon)
		room["name"] = fmt.Sprintf("Room %d", len(rooms)+1)
		for _, label := range entities {
			if strings.EqualFold(label.Layer, "DLX_DESC") && (label.Type == "TEXT" || label.Type == "MTEXT") && polygon.Contains(exportTextPosition(label)) {
				room["source_name"] = label.Text()
				break
			}
		}
		room["height_m"] = exportWallHeight(entities, polygon)
		var workplane any
		minZ := math.Inf(1)
		for _, vertex := range mesh.Vertices {
			if len(vertex.Indices) == 0 && (vertex.Flags&64 != 0 || vertex.Flags&128 == 0) {
				minZ = math.Min(minZ, vertex.Point.Z)
			}
		}
		if mesh.Type == "3DFACE" {
			for code := 10; code <= 13; code++ {
				minZ = math.Min(minZ, mesh.Point(code).Z)
			}
		}
		if !math.IsInf(minZ, 1) {
			workplane = exportRound(minZ, 3)
		}
		room["workplane_height_m"] = workplane
		inside := []map[string]any{}
		for _, object := range objects {
			center, _ := exportXY(object["center_m"])
			if polygon.Contains(dxf.Point{X: center[0], Y: center[1]}) {
				inside = append(inside, object)
			}
		}
		room["objects"] = inside
		rooms = append(rooms, room)
	}
	if len(rooms) == 0 {
		return nil, fmt.Errorf("%s contains no readable nonempty DIALux calculation mesh faces", filepath.Base(path))
	}
	out := exportBase(path, "3D", rooms)
	out["warnings"] = []string{"Wall heights use the most frequent touching wall height; a single room's exterior walls may include slab thickness. This export does not establish photometry, lamp Ra, or color temperature."}
	return out, nil
}

func exportMeshFaces(entity dxf.Entity) []dxf.Polygon {
	faces := []dxf.Polygon{}
	appendFace := func(points []dxf.Point) {
		ring := []dxf.Point{}
		for _, p := range points {
			found := false
			for _, q := range ring {
				if p.X == q.X && p.Y == q.Y {
					found = true
					break
				}
			}
			if !found {
				ring = append(ring, p)
			}
		}
		polygon := dxf.Polygon{Exterior: ring}
		if len(ring) >= 3 && polygon.Area() > 1e-6 {
			faces = append(faces, polygon)
		}
	}
	if entity.Type == "3DFACE" {
		appendFace([]dxf.Point{entity.Point(10), entity.Point(11), entity.Point(12), entity.Point(13)})
		return faces
	}
	if entity.Type != "POLYLINE" {
		return faces
	}
	coordinates := []dxf.Point{}
	for _, v := range entity.Vertices {
		if len(v.Indices) == 0 && (v.Flags&64 != 0 || v.Flags&128 == 0) {
			coordinates = append(coordinates, v.Point)
		}
	}
	for _, v := range entity.Vertices {
		if len(v.Indices) == 0 {
			continue
		}
		points := []dxf.Point{}
		for _, index := range v.Indices {
			if index < 0 {
				index = -index
			}
			if index > 0 && index <= len(coordinates) {
				points = append(points, coordinates[index-1])
			}
		}
		appendFace(points)
	}
	return faces
}
func exportWallHeight(entities []dxf.Entity, room dxf.Polygon) any {
	counts := map[float64]int{}
	for _, wall := range entities {
		if !strings.EqualFold(wall.Layer, "DLX_CONT") || wall.Type != "POLYLINE" {
			continue
		}
		points := []dxf.Point{}
		height := 0.0
		for _, v := range wall.Vertices {
			if len(v.Indices) == 0 {
				points = append(points, v.Point)
				height = math.Max(height, v.Point.Z)
			}
		}
		if len(points) == 0 || height <= 0 {
			continue
		}
		x0, y0, x1, y1 := exportBounds(points)
		if (x1-x0)*(y1-y0) > 1e-9 && exportRectangleIntersects(room, x0, y0, x1, y1) {
			counts[exportRound(height, 3)]++
		}
	}
	var result any
	bestCount, bestHeight := 0, math.Inf(1)
	for height, count := range counts {
		if count > bestCount || (count == bestCount && height < bestHeight) {
			bestCount, bestHeight = count, height
			result = height
		}
	}
	return result
}
func exportObjects(doc *dxf.Document, layer string) []map[string]any {
	objects := []map[string]any{}
	for _, insertion := range doc.Entities {
		if insertion.Type != "INSERT" || !strings.EqualFold(insertion.Layer, layer) {
			continue
		}
		block := doc.Blocks[insertion.Value(2)]
		points := []dxf.Point{}
		for _, piece := range block {
			for _, v := range piece.Vertices {
				if len(v.Indices) == 0 {
					points = append(points, v.Point)
				}
			}
		}
		if len(points) == 0 {
			continue
		}
		x0, y0, x1, y1 := exportBounds(points)
		z0, z1 := points[0].Z, points[0].Z
		for _, p := range points {
			z0 = math.Min(z0, p.Z)
			z1 = math.Max(z1, p.Z)
		}
		position := insertion.Point(10)
		sx, sy, sz := exportScale(insertion, 41), exportScale(insertion, 42), exportScale(insertion, 43)
		objects = append(objects, map[string]any{"center_m": [2]float64{exportRound(position.X, 3), exportRound(position.Y, 3)}, "width_x_m": exportRound(math.Abs((x1-x0)*sx), 3), "length_y_m": exportRound(math.Abs((y1-y0)*sy), 3), "height_m": exportRound(math.Abs((z1-z0)*sz), 3), "base_z_m": exportRound(position.Z, 3)})
	}
	return objects
}
func exportScale(entity dxf.Entity, code int) float64 {
	if entity.Value(code) == "" {
		return 1
	}
	return entity.Float(code)
}

func exportRead2D(path string, doc *dxf.Document, entities []dxf.Entity, floorIDs []int) (map[string]any, error) {
	types, results := exportTables(doc)
	rooms, warnings := []map[string]any{}, []string{}
	floors := []string{}
	for _, floorID := range floorIDs {
		floor := strconv.Itoa(floorID)
		floorName := "Floor " + floor
		floors = append(floors, floorName)
		luminaires, err := exportLuminaires2D(doc, entities, floor)
		if err != nil {
			return nil, err
		}
		calculation, err := dxf.Polygonize(exportSegments(entities, "DLX_FL"+floor+"_CALC"), true)
		if err != nil {
			return nil, fmt.Errorf("reconstruct %s calculation surfaces: %w", floorName, err)
		}
		polygons, err := dxf.Polygonize(exportSegments(entities, "DLX_FL"+floor+"_CONT"), true)
		if err != nil {
			return nil, fmt.Errorf("reconstruct %s rooms: %w", floorName, err)
		}
		candidates := []dxf.Polygon{}
		for _, p := range polygons {
			if p.Area() > .5 && p.Perimeter() > 0 && 2*p.Area()/p.Perimeter() >= .25 {
				candidates = append(candidates, p)
			}
		}
		polygons = nil
		for i, p := range candidates {
			envelope := dxf.Polygon{Exterior: p.Exterior}
			enclosing := false
			for j, q := range candidates {
				if i != j && p.Area() > q.Area() && envelope.Contains(exportInteriorPoint(q)) {
					enclosing = true
					break
				}
			}
			if !enclosing {
				polygons = append(polygons, p)
			}
		}
		type roomLabel struct {
			point dxf.Point
			text  string
		}
		labels := []roomLabel{}
		seen := map[string]bool{}
		labelCount := 0
		for _, e := range entities {
			if (e.Type == "TEXT" || e.Type == "MTEXT") && strings.EqualFold(e.Layer, "DLX_FL"+floor+"_DESC") {
				text := e.Text()
				labelCount++
				if !seen[text] {
					seen[text] = true
					labels = append(labels, roomLabel{exportTextPosition(e), text})
				}
			}
		}
		if len(labels) < labelCount {
			warnings = append(warnings, fmt.Sprintf("%s is drawn approximately %d times; only the first copy of each room label was read.", floorName, int(math.Round(float64(labelCount)/float64(max(len(labels), 1))))))
		}
		used := make([]bool, len(polygons))
		assigned := make([]int, len(labels))
		for i := range assigned {
			assigned[i] = -1
		}
		for i, label := range labels {
			for j, p := range polygons {
				if !used[j] && p.Contains(label.point) && (assigned[i] < 0 || p.Area() < polygons[assigned[i]].Area()) {
					assigned[i] = j
				}
			}
			if assigned[i] >= 0 {
				used[assigned[i]] = true
			}
		}
		for i, label := range labels {
			if assigned[i] >= 0 {
				continue
			}
			nearest := math.Inf(1)
			for j, p := range polygons {
				if !used[j] {
					distance := exportPolygonDistance(p, label.point)
					if distance < nearest {
						assigned[i], nearest = j, distance
					}
				}
			}
			if assigned[i] >= 0 {
				used[assigned[i]] = true
			}
		}
		for i, label := range labels {
			if assigned[i] < 0 {
				warnings = append(warnings, fmt.Sprintf("A label in %s could not be assigned to a reconstructed room; inspect the drawing geometry.", floorName))
				continue
			}
			polygon := polygons[assigned[i]]
			name, power := exportRoomName(label.text)
			room := exportPolygonGeometry(polygon)
			room["name"], room["source_name"], room["floor"] = fmt.Sprintf("Room %d", len(rooms)+1), name, floorName
			room["height_m"], room["workplane_height_m"] = nil, nil
			inside := []map[string]any{}
			for _, lum := range luminaires {
				position, _ := exportXY(lum["position_m"])
				if polygon.Contains(dxf.Point{X: position[0], Y: position[1]}) {
					inside = append(inside, lum)
				}
			}
			room["luminaires"], room["placed_luminaires"] = len(inside), inside
			if power != nil {
				room["specific_power_w_m2"] = *power
			}
			if area, margin, ok := exportCalculationMargin(polygon, calculation); ok {
				room["calculation_area_m2"], room["calculation_margin_m"] = area, margin
			}
			if result, ok := results[name]; ok {
				room["results"] = result
			}
			rooms = append(rooms, room)
		}
	}
	warnings = append(warnings, "This 2D export has no room heights or workplane heights. Export in 3D to compare heights.", "Calculation margin is geometric evidence from the exported grid boundary, not a measured marginal-band setting.")
	if len(types) == 0 {
		warnings = append(warnings, "No readable luminaire list was found in the exported tables; lamp properties and photometry are unavailable.")
	}
	if len(results) == 0 {
		warnings = append(warnings, "No readable room result tables were found; illuminance and uniformity cannot be assessed.")
	}
	out := exportBase(path, "2D (without heights)", rooms)
	out["floors"], out["warnings"] = floors, warnings
	if len(types) > 0 {
		out["project_luminaires"] = types
	}
	return out, nil
}
func exportSegments(entities []dxf.Entity, layer string) [][2]dxf.Point {
	segments := [][2]dxf.Point{}
	for _, e := range entities {
		if !strings.EqualFold(e.Layer, layer) {
			continue
		}
		if e.Type != "POLYLINE" && e.Type != "LWPOLYLINE" && e.Type != "LINE" {
			continue
		}
		points := e.Path(.01)
		for i := 1; i < len(points); i++ {
			a, b := points[i-1], points[i]
			a.X, a.Y, b.X, b.Y = exportRound(a.X, 4), exportRound(a.Y, 4), exportRound(b.X, 4), exportRound(b.Y, 4)
			if a.X != b.X || a.Y != b.Y {
				segments = append(segments, [2]dxf.Point{a, b})
			}
		}
	}
	return segments
}
func exportLuminaires2D(doc *dxf.Document, entities []dxf.Entity, floor string) ([]map[string]any, error) {
	layers := map[string]string{}
	for _, e := range append(append([]dxf.Entity{}, doc.Entities...), entities...) {
		if m := exportLuminaireLayer.FindStringSubmatch(e.Layer); m != nil && m[1] == floor {
			index := m[2]
			if index == "" {
				index = "unassigned"
			}
			layers[e.Layer] = index
		}
	}
	layerNames := []string{}
	for name := range layers {
		layerNames = append(layerNames, name)
	}
	sort.Strings(layerNames)
	placed := []map[string]any{}
	add := func(lum map[string]any) {
		p, _ := exportXY(lum["position_m"])
		for _, existing := range placed {
			q, _ := exportXY(existing["position_m"])
			if math.Hypot(p[0]-q[0], p[1]-q[1]) < .1 {
				if size, ok := lum["size_m"]; ok {
					existing["size_m"] = size
				}
				return
			}
		}
		placed = append(placed, lum)
	}
	for _, layer := range layerNames {
		kind := "Luminaire " + layers[layer]
		for _, e := range doc.Entities {
			if e.Type == "INSERT" && e.Layer == layer {
				p := e.Point(10)
				add(map[string]any{"type": kind, "position_m": [2]float64{exportRound(p.X, 3), exportRound(p.Y, 3)}})
			}
		}
		polygons, err := dxf.Polygonize(exportSegments(entities, layer), false)
		if err != nil {
			return nil, fmt.Errorf("reconstruct luminaire symbols: %w", err)
		}
		type symbol struct {
			center         dxf.Point
			x0, y0, x1, y1 float64
		}
		groups := []symbol{}
		for _, p := range polygons {
			if p.Area() <= 1e-6 {
				continue
			}
			x0, y0, x1, y1 := exportBounds(p.Exterior)
			center := exportCentroid(p.Exterior)
			j := -1
			for i, g := range groups {
				if math.Hypot(g.center.X-center.X, g.center.Y-center.Y) < .1 {
					j = i
					break
				}
			}
			if j < 0 {
				groups = append(groups, symbol{center, x0, y0, x1, y1})
			} else {
				g := &groups[j]
				g.x0, g.y0, g.x1, g.y1 = math.Min(g.x0, x0), math.Min(g.y0, y0), math.Max(g.x1, x1), math.Max(g.y1, y1)
			}
		}
		for _, g := range groups {
			add(map[string]any{"type": kind, "position_m": [2]float64{exportRound((g.x0+g.x1)/2, 3), exportRound((g.y0+g.y1)/2, 3)}, "size_m": [2]float64{exportRound(g.x1-g.x0, 3), exportRound(g.y1-g.y0, 3)}})
		}
	}
	sort.Slice(placed, func(i, j int) bool {
		a, _ := exportXY(placed[i]["position_m"])
		b, _ := exportXY(placed[j]["position_m"])
		if a[1] == b[1] {
			return a[0] < b[0]
		}
		return a[1] < b[1]
	})
	return placed, nil
}
func exportRoomName(text string) (string, *float64) {
	if m := exportRoomPower.FindStringSubmatch(text); m != nil {
		value, err := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", "."), 64)
		if err == nil {
			return strings.TrimSpace(m[1]), &value
		}
	}
	if m := exportRoomUncalculated.FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[1]), nil
	}
	return strings.TrimSpace(text), nil
}
func exportTextPosition(entity dxf.Entity) dxf.Point {
	if entity.Type == "TEXT" && (entity.Float(72) != 0 || entity.Float(73) != 0) && entity.Value(11) != "" {
		return entity.Point(11)
	}
	return entity.Point(10)
}
func exportCalculationMargin(room dxf.Polygon, surfaces []dxf.Polygon) (float64, float64, bool) {
	best := -1
	for i, p := range surfaces {
		if p.Area() > .5 && room.Contains(exportInteriorPoint(p)) && (best < 0 || p.Area() > surfaces[best].Area()) {
			best = i
		}
	}
	if best < 0 {
		return 0, 0, false
	}
	p := surfaces[best]
	distances := []float64{}
	for _, point := range p.Exterior {
		distances = append(distances, exportRingDistance(room.Exterior, point))
	}
	if len(distances) == 0 {
		return 0, 0, false
	}
	if p.Exterior[0] != p.Exterior[len(p.Exterior)-1] {
		distances = append(distances, distances[0])
	}
	sort.Float64s(distances)
	n := len(distances)
	median := distances[n/2]
	if n%2 == 0 {
		median = (distances[n/2-1] + median) / 2
	}
	return exportRound(p.Area(), 2), exportRound(median, 3), true
}
func exportPolygonGeometry(polygon dxf.Polygon) map[string]any {
	contour := [][2]float64{}
	for _, p := range polygon.Exterior {
		contour = append(contour, [2]float64{exportRound(p.X, 3), exportRound(p.Y, 3)})
	}
	if len(contour) > 1 && contour[0] == contour[len(contour)-1] {
		contour = contour[:len(contour)-1]
	}
	out := exportRoomGeometry(contour)
	out["area_m2"] = exportRound(polygon.Area(), 2)
	return out
}
func exportRoomGeometry(contour [][2]float64) map[string]any {
	out := map[string]any{"contour_m": contour, "vertices": len(contour)}
	if len(contour) == 0 {
		return out
	}
	area := 0.0
	x0, y0, x1, y1 := contour[0][0], contour[0][1], contour[0][0], contour[0][1]
	for i, p := range contour {
		q := contour[(i+1)%len(contour)]
		area += (p[0]-contour[0][0])*(q[1]-contour[0][1]) - (q[0]-contour[0][0])*(p[1]-contour[0][1])
		x0, y0, x1, y1 = math.Min(x0, p[0]), math.Min(y0, p[1]), math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	out["area_m2"], out["width_x_m"], out["length_y_m"] = exportRound(math.Abs(area)/2, 2), exportRound(x1-x0, 3), exportRound(y1-y0, 3)
	return out
}
func exportBounds(points []dxf.Point) (float64, float64, float64, float64) {
	return (dxf.Polygon{Exterior: points}).Bounds()
}
func exportCentroid(ring []dxf.Point) dxf.Point   { return dxf.RingCentroid(ring) }
func exportInteriorPoint(p dxf.Polygon) dxf.Point { return p.InteriorPoint() }
func exportRingDistance(ring []dxf.Point, p dxf.Point) float64 {
	return (dxf.Polygon{Exterior: ring}).BoundaryDistance(p)
}
func exportPolygonDistance(p dxf.Polygon, point dxf.Point) float64 {
	if p.Contains(point) {
		return 0
	}
	distance := exportRingDistance(p.Exterior, point)
	for _, hole := range p.Holes {
		distance = math.Min(distance, exportRingDistance(hole, point))
	}
	return distance
}
func exportRectangleIntersects(p dxf.Polygon, x0, y0, x1, y1 float64) bool {
	for _, q := range p.Exterior {
		if q.X >= x0 && q.X <= x1 && q.Y >= y0 && q.Y <= y1 {
			return true
		}
	}
	corners := []dxf.Point{{X: x0, Y: y0}, {X: x1, Y: y0}, {X: x1, Y: y1}, {X: x0, Y: y1}}
	for _, q := range corners {
		if p.Contains(q) {
			return true
		}
	}
	for i, a := range p.Exterior {
		b := p.Exterior[(i+1)%len(p.Exterior)]
		for j, c := range corners {
			d := corners[(j+1)%4]
			if exportSegmentsIntersect(a, b, c, d) {
				return true
			}
		}
	}
	return false
}
func exportSegmentsIntersect(a, b, c, d dxf.Point) bool {
	cross := func(p, q, r dxf.Point) float64 { return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X) }
	if math.Max(a.X, b.X) < math.Min(c.X, d.X) || math.Max(c.X, d.X) < math.Min(a.X, b.X) || math.Max(a.Y, b.Y) < math.Min(c.Y, d.Y) || math.Max(c.Y, d.Y) < math.Min(a.Y, b.Y) {
		return false
	}
	return cross(a, b, c)*cross(a, b, d) <= 1e-12 && cross(c, d, a)*cross(c, d, b) <= 1e-12
}
func exportSimplifyRing(ring []dxf.Point, tolerance float64) []dxf.Point {
	if len(ring) > 1 && ring[0] == ring[len(ring)-1] {
		ring = ring[:len(ring)-1]
	}
	return dxf.SimplifyRing(ring, tolerance)
}
func exportRound(value float64, places int) float64 {
	factor := math.Pow10(places)
	return math.Round(value*factor) / factor
}
func exportString(value any) string { text, _ := value.(string); return text }
func exportNumber(value any) (float64, bool) {
	var number float64
	switch v := value.(type) {
	case float64:
		number = v
	case float32:
		number = float64(v)
	case int:
		number = float64(v)
	case int64:
		number = float64(v)
	case json.Number:
		var err error
		number, err = v.Float64()
		if err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	return number, !math.IsNaN(number) && !math.IsInf(number, 0)
}
func exportMaps(value any) []map[string]any {
	switch v := value.(type) {
	case []map[string]any:
		return v
	case []any:
		out := []map[string]any{}
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}
func exportStrings(value any) []string {
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		out := []string{}
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
func exportXY(value any) ([2]float64, bool) {
	switch v := value.(type) {
	case [2]float64:
		return v, true
	case [3]float64:
		return [2]float64{v[0], v[1]}, true
	case []float64:
		if len(v) >= 2 {
			return [2]float64{v[0], v[1]}, true
		}
	case []any:
		if len(v) >= 2 {
			x, okx := exportNumber(v[0])
			y, oky := exportNumber(v[1])
			return [2]float64{x, y}, okx && oky
		}
	}
	return [2]float64{}, false
}

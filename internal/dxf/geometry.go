package dxf

import (
	"fmt"
	"math"
	"sort"

	"github.com/peterstace/simplefeatures/geom"
)

const WallTolerance = .005
const MaximumGap = 2.5

type Polygon struct {
	Exterior []Point
	Holes    [][]Point
}

func RingArea(r []Point) float64 {
	if len(r) < 3 {
		return 0
	}
	origin := r[0]
	var area float64
	for i, a := range r {
		b := r[(i+1)%len(r)]
		area += (a.X-origin.X)*(b.Y-origin.Y) - (b.X-origin.X)*(a.Y-origin.Y)
	}
	return area / 2
}
func RingLength(r []Point) float64 {
	var n float64
	for i, p := range r {
		n += distance(p, r[(i+1)%len(r)])
	}
	return n
}
func (p Polygon) Area() float64 {
	a := math.Abs(RingArea(p.Exterior))
	for _, h := range p.Holes {
		a -= math.Abs(RingArea(h))
	}
	return a
}
func (p Polygon) Perimeter() float64 { return RingLength(p.Exterior) }
func RingContains(r []Point, p Point) bool {
	inside := false
	for i, a := range r {
		b := r[(i+1)%len(r)]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			inside = !inside
		}
	}
	return inside
}
func (p Polygon) Contains(pt Point) bool {
	if !RingContains(p.Exterior, pt) {
		return false
	}
	for _, h := range p.Holes {
		if RingContains(h, pt) {
			return false
		}
	}
	return true
}
func SegmentDistance(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := 0.
	if dx*dx+dy*dy > 0 {
		t = math.Max(0, math.Min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/(dx*dx+dy*dy)))
	}
	return math.Hypot(p.X-a.X-t*dx, p.Y-a.Y-t*dy)
}
func (p Polygon) BoundaryDistance(pt Point) float64 {
	d := math.Inf(1)
	for i, a := range p.Exterior {
		d = math.Min(d, SegmentDistance(pt, a, p.Exterior[(i+1)%len(p.Exterior)]))
	}
	return d
}
func (p Polygon) Distance(pt Point) float64 {
	if p.Contains(pt) {
		return 0
	}
	return p.BoundaryDistance(pt)
}
func (p Polygon) Bounds() (minX, minY, maxX, maxY float64) {
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, v := range p.Exterior {
		minX = math.Min(minX, v.X)
		minY = math.Min(minY, v.Y)
		maxX = math.Max(maxX, v.X)
		maxY = math.Max(maxY, v.Y)
	}
	return
}
func (p Polygon) InteriorPoint() Point {
	for i, a := range p.Exterior {
		b := p.Exterior[(i+1)%len(p.Exterior)]
		dx, dy := b.X-a.X, b.Y-a.Y
		n := math.Hypot(dx, dy)
		if n == 0 {
			continue
		}
		direction := 1.
		if RingArea(p.Exterior) < 0 {
			direction = -1
		}
		for _, epsilon := range []float64{1e-6, 1e-4, .01} {
			q := Point{X: (a.X+b.X)/2 - direction*dy/n*epsilon, Y: (a.Y+b.Y)/2 + direction*dx/n*epsilon}
			if p.Contains(q) {
				return q
			}
		}
	}
	return p.Exterior[0]
}
func RingCentroid(r []Point) Point {
	if len(r) == 0 {
		return Point{}
	}
	o := r[0]
	var x, y, a float64
	for i, p := range r {
		q := r[(i+1)%len(r)]
		px, py, qx, qy := p.X-o.X, p.Y-o.Y, q.X-o.X, q.Y-o.Y
		cross := px*qy - qx*py
		a += cross
		x += (px + qx) * cross
		y += (py + qy) * cross
	}
	if math.Abs(a) < 1e-12 {
		return o
	}
	return Point{X: o.X + x/(3*a), Y: o.Y + y/(3*a)}
}
func SimplifyRing(r []Point, tolerance float64) []Point {
	out := append([]Point(nil), r...)
	for len(out) > 3 {
		changed := false
		for i, p := range out {
			a, b := out[(i+len(out)-1)%len(out)], out[(i+1)%len(out)]
			if SegmentDistance(p, a, b) <= tolerance {
				out = append(out[:i], out[i+1:]...)
				changed = true
				break
			}
		}
		if !changed {
			break
		}
	}
	return out
}

// CloseGaps joins collinear wall intervals. Quantization and 2.5 m limit match the measured exams.
func CloseGaps(lines [][2]Point) [][2]Point {
	type key struct{ angle, offset int64 }
	type interval struct{ a, b float64 }
	type group struct {
		ux, uy, offset float64
		intervals      []interval
	}
	groups := map[key]*group{}
	order := []key{}
	for _, s := range lines {
		a, b := s[0], s[1]
		length := distance(a, b)
		if length <= WallTolerance {
			continue
		}
		ux, uy := (b.X-a.X)/length, (b.Y-a.Y)/length
		if ux < -1e-9 || (math.Abs(ux) < 1e-9 && uy < 0) {
			ux, uy = -ux, -uy
		}
		offset := -uy*a.X + ux*a.Y
		k := key{int64(math.RoundToEven(math.Atan2(uy, ux) * 180 / math.Pi * 2)), int64(math.RoundToEven(offset / WallTolerance))}
		g := groups[k]
		if g == nil {
			g = &group{}
			groups[k] = g
			order = append(order, k)
		}
		g.ux, g.uy, g.offset = ux, uy, offset
		ta, tb := ux*a.X+uy*a.Y, ux*b.X+uy*b.Y
		g.intervals = append(g.intervals, interval{math.Min(ta, tb), math.Max(ta, tb)})
	}
	var out [][2]Point
	for _, k := range order {
		g := groups[k]
		sort.Slice(g.intervals, func(i, j int) bool {
			a, b := g.intervals[i], g.intervals[j]
			if a.a == b.a {
				return a.b < b.b
			}
			return a.a < b.a
		})
		end := g.intervals[0].b
		for _, span := range g.intervals[1:] {
			gap := span.a - end
			if gap > WallTolerance && gap <= MaximumGap {
				out = append(out, [2]Point{{X: end*g.ux - g.offset*g.uy, Y: end*g.uy + g.offset*g.ux}, {X: span.a*g.ux - g.offset*g.uy, Y: span.a*g.uy + g.offset*g.ux}})
			}
			end = math.Max(end, span.b)
		}
	}
	return out
}
func lineGeometry(r []Point, closed bool) geom.LineString {
	values := make([]float64, 0, 2*(len(r)+1))
	for _, p := range r {
		values = append(values, p.X, p.Y)
	}
	if closed && len(r) > 0 && r[0] != r[len(r)-1] {
		values = append(values, r[0].X, r[0].Y)
	}
	return geom.NewLineString(geom.NewSequence(values, geom.DimXY))
}
func sequencePoints(s geom.Sequence, closed bool) []Point {
	n := s.Length()
	if closed && n > 1 && s.GetXY(0) == s.GetXY(n-1) {
		n--
	}
	out := make([]Point, n)
	for i := range n {
		v := s.GetXY(i)
		out[i] = Point{X: v.X, Y: v.Y}
	}
	return out
}
func collectLines(g geom.Geometry, out *[][2]Point) {
	switch g.Type() {
	case geom.TypeLineString:
		s := g.MustAsLineString().Coordinates()
		for i := 1; i < s.Length(); i++ {
			a, b := s.GetXY(i-1), s.GetXY(i)
			*out = append(*out, [2]Point{{X: a.X, Y: a.Y}, {X: b.X, Y: b.Y}})
		}
	case geom.TypeMultiLineString:
		m := g.MustAsMultiLineString()
		for i := range m.NumLineStrings() {
			collectLines(m.LineStringN(i).AsGeometry(), out)
		}
	case geom.TypeGeometryCollection:
		c := g.MustAsGeometryCollection()
		for i := range c.NumGeometries() {
			collectLines(c.GeometryN(i), out)
		}
	}
}
func collectPolygons(g geom.Geometry, out *[]Polygon) {
	switch g.Type() {
	case geom.TypePolygon:
		p := g.MustAsPolygon()
		if p.IsEmpty() {
			return
		}
		polygon := Polygon{Exterior: sequencePoints(p.ExteriorRing().Coordinates(), true)}
		for i := range p.NumInteriorRings() {
			polygon.Holes = append(polygon.Holes, sequencePoints(p.InteriorRingN(i).Coordinates(), true))
		}
		*out = append(*out, polygon)
	case geom.TypeMultiPolygon:
		m := g.MustAsMultiPolygon()
		for i := range m.NumPolygons() {
			collectPolygons(m.PolygonN(i).AsGeometry(), out)
		}
	case geom.TypeGeometryCollection:
		c := g.MustAsGeometryCollection()
		for i := range c.NumGeometries() {
			collectPolygons(c.GeometryN(i), out)
		}
	}
}
func UnionPolygons(polygons []Polygon) ([]Polygon, error) {
	parts := make([]geom.Geometry, 0, len(polygons))
	for _, p := range polygons {
		rings := []geom.LineString{lineGeometry(p.Exterior, true)}
		for _, h := range p.Holes {
			rings = append(rings, lineGeometry(h, true))
		}
		parts = append(parts, geom.NewPolygon(rings).AsGeometry())
	}
	if len(parts) == 0 {
		return nil, nil
	}
	union, err := geom.UnionMany(parts)
	if err != nil {
		return nil, fmt.Errorf("unioning drawing polygons: %w", err)
	}
	var out []Polygon
	collectPolygons(union, &out)
	return out, nil
}

// Polygonize first nodes crossings and overlaps, then walks the planar graph's bounded faces.
// Dangling and bridge edges cannot enclose a face and are removed before walking.
func Polygonize(lines [][2]Point, closeGaps bool) ([]Polygon, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	all := append([][2]Point(nil), lines...)
	if closeGaps {
		all = append(all, CloseGaps(lines)...)
	}
	origin := all[0][0]
	parts := make([]geom.LineString, 0, len(all))
	for _, s := range all {
		if distance(s[0], s[1]) < 1e-10 {
			continue
		}
		r := []Point{{X: s[0].X - origin.X, Y: s[0].Y - origin.Y}, {X: s[1].X - origin.X, Y: s[1].Y - origin.Y}}
		parts = append(parts, lineGeometry(r, false))
	}
	if len(parts) == 0 {
		return nil, nil
	}
	network, err := geom.UnaryUnion(geom.NewMultiLineString(parts).AsGeometry())
	if err != nil {
		return nil, fmt.Errorf("noding drawing linework: %w", err)
	}
	var segments [][2]Point
	collectLines(network, &segments)
	type pointKey struct{ x, y int64 }
	type edge struct{ a, b int }
	points := []Point{}
	lookup := map[pointKey]int{}
	index := func(p Point) int {
		k := pointKey{int64(math.Round(p.X * 1e8)), int64(math.Round(p.Y * 1e8))}
		if i, ok := lookup[k]; ok {
			return i
		}
		i := len(points)
		lookup[k] = i
		points = append(points, p)
		return i
	}
	edges := []edge{}
	adj := [][]int{}
	seen := map[[2]int]bool{}
	for _, s := range segments {
		a, b := index(s[0]), index(s[1])
		if a == b {
			continue
		}
		key := [2]int{min(a, b), max(a, b)}
		if seen[key] {
			continue
		}
		seen[key] = true
		edges = append(edges, edge{a, b})
	}
	adj = make([][]int, len(points))
	for i, e := range edges {
		adj[e.a] = append(adj[e.a], i)
		adj[e.b] = append(adj[e.b], i)
	}
	discovery, low := make([]int, len(points)), make([]int, len(points))
	bridges := make([]bool, len(edges))
	clock := 0
	var dfs func(int, int)
	dfs = func(v, parentEdge int) {
		clock++
		discovery[v], low[v] = clock, clock
		for _, id := range adj[v] {
			if id == parentEdge {
				continue
			}
			e := edges[id]
			w := e.a
			if w == v {
				w = e.b
			}
			if discovery[w] == 0 {
				dfs(w, id)
				low[v] = min(low[v], low[w])
				if low[w] > discovery[v] {
					bridges[id] = true
				}
			} else {
				low[v] = min(low[v], discovery[w])
			}
		}
	}
	for v := range points {
		if discovery[v] == 0 {
			dfs(v, -1)
		}
	}
	neighbors := make([][]int, len(points))
	for i, e := range edges {
		if !bridges[i] {
			neighbors[e.a] = append(neighbors[e.a], e.b)
			neighbors[e.b] = append(neighbors[e.b], e.a)
		}
	}
	for i := range neighbors {
		p := points[i]
		sort.Slice(neighbors[i], func(a, b int) bool {
			x, y := points[neighbors[i][a]], points[neighbors[i][b]]
			return math.Atan2(x.Y-p.Y, x.X-p.X) < math.Atan2(y.Y-p.Y, y.X-p.X)
		})
	}
	visited := map[[2]int]bool{}
	var positive, negative [][]Point
	for from := range neighbors {
		for _, to := range neighbors[from] {
			start := [2]int{from, to}
			if visited[start] {
				continue
			}
			a, b := from, to
			var ring []Point
			for {
				if visited[[2]int{a, b}] {
					break
				}
				visited[[2]int{a, b}] = true
				ring = append(ring, points[a])
				ns := neighbors[b]
				at := 0
				for ns[at] != a {
					at++
				}
				next := ns[(at+len(ns)-1)%len(ns)]
				a, b = b, next
				if a == from && b == to {
					break
				}
			}
			if len(ring) < 3 {
				continue
			}
			area := RingArea(ring)
			if area > 1e-6 {
				positive = append(positive, ring)
			} else if area < -1e-6 {
				negative = append(negative, ring)
			}
		}
	}
	out := make([]Polygon, len(positive))
	for i, r := range positive {
		out[i].Exterior = r
	}
	for _, hole := range negative {
		area := math.Abs(RingArea(hole))
		best := -1
		bestArea := math.Inf(1)
		for i, r := range positive {
			a := RingArea(r)
			if a <= area+1e-7 || a >= bestArea {
				continue
			}
			if RingContains(r, hole[0]) {
				best, bestArea = i, a
			}
		}
		if best >= 0 {
			out[best].Holes = append(out[best].Holes, hole)
		}
	}
	for i := range out {
		for j, p := range out[i].Exterior {
			out[i].Exterior[j] = Point{X: p.X + origin.X, Y: p.Y + origin.Y}
		}
		for k := range out[i].Holes {
			for j, p := range out[i].Holes[k] {
				out[i].Holes[k][j] = Point{X: p.X + origin.X, Y: p.Y + origin.Y}
			}
		}
	}
	return out, nil
}

package dxf

import (
	"math"
	"strconv"
)

func distance(a, b Point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }
func arcPoints(center Point, radius, start, sweep, tolerance float64) []Point {
	if radius <= 0 {
		return nil
	}
	if tolerance <= 0 {
		tolerance = .01
	}
	step := 2 * math.Acos(math.Max(-1, math.Min(1, 1-tolerance/radius)))
	if step <= 0 || math.IsNaN(step) {
		step = math.Pi / 32
	}
	n := int(math.Ceil(math.Abs(sweep) / step))
	if n < 1 {
		n = 1
	}
	out := make([]Point, n+1)
	for i := range out {
		a := start + sweep*float64(i)/float64(n)
		out[i] = Point{center.X + radius*math.Cos(a), center.Y + radius*math.Sin(a), center.Z}
	}
	return out
}
func bulgePoints(a, b Point, bulge, tolerance float64) []Point {
	if math.Abs(bulge) < 1e-12 {
		return []Point{a, b}
	}
	chord := distance(a, b)
	if chord < 1e-12 {
		return []Point{a, b}
	}
	cx, cy := (a.X+b.X)/2, (a.Y+b.Y)/2
	offset := chord * (1 - bulge*bulge) / (4 * bulge)
	cx -= (b.Y - a.Y) * offset / chord
	cy += (b.X - a.X) * offset / chord
	center := Point{cx, cy, a.Z}
	return arcPoints(center, distance(center, a), math.Atan2(a.Y-cy, a.X-cx), 4*math.Atan(bulge), tolerance)
}

// Path flattens CAD linework with a maximum chord deviation in drawing units.
func (e Entity) Path(tolerance float64) []Point {
	var result []Point
	switch e.Type {
	case "LINE":
		return []Point{e.Point(10), e.Point(11)}
	case "LWPOLYLINE", "POLYLINE":
		if e.Int(70)&64 != 0 {
			return nil
		}
		n := len(e.Vertices)
		if n == 0 {
			return nil
		}
		closed := e.Int(70)&1 != 0
		end := n - 1
		if closed {
			end = n
		}
		result = append(result, e.Vertices[0].Point)
		for i := range end {
			a, b := e.Vertices[i], e.Vertices[(i+1)%n]
			points := bulgePoints(a.Point, b.Point, a.Bulge, tolerance)
			result = append(result, points[1:]...)
		}
		if e.Type == "LWPOLYLINE" || e.Int(70)&8 == 0 {
			for i, p := range result {
				result[i] = e.ocs(p)
			}
		}
	case "ARC", "CIRCLE":
		start := e.Float(50) * math.Pi / 180
		sweep := (e.Float(51) - e.Float(50)) * math.Pi / 180
		if e.Type == "CIRCLE" {
			start = 0
			sweep = 2 * math.Pi
		} else {
			for sweep <= 0 {
				sweep += 2 * math.Pi
			}
		}
		result = arcPoints(e.Point(10), e.Float(40), start, sweep, tolerance)
		for i, p := range result {
			result[i] = e.ocs(p)
		}
	case "ELLIPSE":
		c, m := e.Point(10), e.Point(11)
		a, b := e.Float(41), e.Float(42)
		if b <= a {
			b += 2 * math.Pi
		}
		r := math.Hypot(m.X, m.Y)
		points := arcPoints(Point{}, r, a, b-a, tolerance)
		ratio := e.Float(40)
		for _, p := range points {
			result = append(result, Point{c.X + p.X*m.X/r - p.Y*ratio*m.Y/r, c.Y + p.X*m.Y/r + p.Y*ratio*m.X/r, c.Z})
		}
	case "3DFACE", "SOLID", "TRACE":
		for code := 10; code <= 13; code++ {
			p := e.Point(code)
			if len(result) == 0 || p != result[len(result)-1] {
				result = append(result, p)
			}
		}
		if len(result) > 0 {
			result = append(result, result[0])
		}
	}
	return result
}
func cross(a, b Point) Point { return Point{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X} }
func unit(p Point) Point {
	n := math.Sqrt(p.X*p.X + p.Y*p.Y + p.Z*p.Z)
	if n == 0 {
		return Point{Z: 1}
	}
	return Point{p.X / n, p.Y / n, p.Z / n}
}
func (e Entity) ocs(p Point) Point {
	n := e.Point(210)
	if n == (Point{}) || n == (Point{Z: 1}) {
		return p
	}
	n = unit(n)
	var x Point
	if math.Abs(n.X) < 1.0/64 && math.Abs(n.Y) < 1.0/64 {
		x = unit(cross(Point{Y: 1}, n))
	} else {
		x = unit(cross(Point{Z: 1}, n))
	}
	y := cross(n, x)
	return Point{x.X*p.X + y.X*p.Y + n.X*p.Z, x.Y*p.X + y.Y*p.Y + n.Y*p.Z, x.Z*p.X + y.Z*p.Y + n.Z*p.Z}
}

type transform [16]float64

func identity() transform { return transform{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }
func (a transform) point(p Point) Point {
	return Point{a[0]*p.X + a[1]*p.Y + a[2]*p.Z + a[3], a[4]*p.X + a[5]*p.Y + a[6]*p.Z + a[7], a[8]*p.X + a[9]*p.Y + a[10]*p.Z + a[11]}
}
func (a transform) mul(b transform) transform {
	var c transform
	for i := range 4 {
		for j := range 4 {
			for k := range 4 {
				c[i*4+j] += a[i*4+k] * b[k*4+j]
			}
		}
	}
	return c
}
func (e Entity) insertTransform(base Point, column, row int) transform {
	sx, sy, sz := e.Float(41), e.Float(42), e.Float(43)
	if e.Value(41) == "" {
		sx = 1
	}
	if e.Value(42) == "" {
		sy = 1
	}
	if e.Value(43) == "" {
		sz = 1
	}
	angle := e.Float(50) * math.Pi / 180
	c, s := math.Cos(angle), math.Sin(angle)
	p := e.Point(10)
	t := identity()
	t[0], t[1], t[4], t[5], t[10] = c*sx, -s*sy, s*sx, c*sy, sz
	t[3] = p.X - t[0]*base.X - t[1]*base.Y + c*float64(column)*e.Float(44) - s*float64(row)*e.Float(45)
	t[7] = p.Y - t[4]*base.X - t[5]*base.Y + s*float64(column)*e.Float(44) + c*float64(row)*e.Float(45)
	t[11] = p.Z - sz*base.Z
	x, y, z := e.ocs(Point{X: 1}), e.ocs(Point{Y: 1}), e.ocs(Point{Z: 1})
	basis := identity()
	basis[0], basis[4], basis[8] = x.X, x.Y, x.Z
	basis[1], basis[5], basis[9] = y.X, y.Y, y.Z
	basis[2], basis[6], basis[10] = z.X, z.Y, z.Z
	return basis.mul(t)
}

// ExpandedEntities resolves nested INSERTs, array inserts, block bases, and layer-0 inheritance.
func (d *Document) ExpandedEntities() []Entity {
	var out []Entity
	var expand func([]Entity, transform, string, map[string]bool)
	expand = func(entities []Entity, t transform, layer string, active map[string]bool) {
		for _, e := range entities {
			if e.Layer == "0" && layer != "" {
				e.Layer = layer
			}
			if e.Type == "INSERT" {
				name := e.Value(2)
				if active[name] {
					continue
				}
				block, ok := d.Blocks[name]
				if !ok {
					continue
				}
				active[name] = true
				columns, rows := max(1, e.Int(70)), max(1, e.Int(71))
				for row := range rows {
					for col := range columns {
						expand(block, t.mul(e.insertTransform(d.BlockBases[name], col, row)), e.Layer, active)
					}
				}
				delete(active, name)
				continue
			}
			if t != identity() {
				e = transformEntity(e, t)
			}
			out = append(out, e)
		}
	}
	expand(d.Entities, identity(), "", map[string]bool{})
	return out
}
func transformEntity(e Entity, t transform) Entity {
	e.Pairs = append([]Pair(nil), e.Pairs...)
	e.Vertices = append([]Vertex(nil), e.Vertices...)
	if e.Type == "ARC" || e.Type == "CIRCLE" || e.Type == "ELLIPSE" || ((e.Type == "LWPOLYLINE" || e.Type == "POLYLINE") && e.Int(70)&64 == 0) {
		points := e.Path(.001)
		e.Type = "POLYLINE"
		e.Vertices = nil
		for _, p := range points {
			e.Vertices = append(e.Vertices, Vertex{Point: t.point(p)})
		}
		pairs := []Pair{}
		for _, p := range e.Pairs {
			if p.Code != 70 && p.Code != 210 && p.Code != 220 && p.Code != 230 {
				pairs = append(pairs, p)
			}
		}
		e.Pairs = append(pairs, Pair{70, "8"})
		return e
	}
	for i := range e.Vertices {
		e.Vertices[i].Point = t.point(e.Vertices[i].Point)
	}
	// Coordinate group triples are not contiguous for every DXF entity.
	for code := 10; code <= 18; code++ {
		if e.Value(code) == "" {
			continue
		}
		point := t.point(e.Point(code))
		for _, coordinate := range []struct {
			code  int
			value float64
		}{{code, point.X}, {code + 10, point.Y}, {code + 20, point.Z}} {
			found := false
			for i := range e.Pairs {
				if e.Pairs[i].Code == coordinate.code {
					e.Pairs[i].Value = strconv.FormatFloat(coordinate.value, 'g', -1, 64)
					found = true
				}
			}
			if !found && coordinate.value != 0 {
				e.Pairs = append(e.Pairs, Pair{coordinate.code, strconv.FormatFloat(coordinate.value, 'g', -1, 64)})
			}
		}
	}
	if e.Type == "TEXT" || e.Type == "ATTRIB" || e.Type == "DIMENSION" {
		angle := e.Float(50) * math.Pi / 180
		dx, dy := math.Cos(angle), math.Sin(angle)
		rotation := math.Atan2(t[4]*dx+t[5]*dy, t[0]*dx+t[1]*dy) * 180 / math.Pi
		found := false
		for i := range e.Pairs {
			if e.Pairs[i].Code == 50 {
				e.Pairs[i].Value = strconv.FormatFloat(rotation, 'g', -1, 64)
				found = true
			}
		}
		if !found {
			e.Pairs = append(e.Pairs, Pair{50, strconv.FormatFloat(rotation, 'g', -1, 64)})
		}
	}
	if e.Type == "TEXT" || e.Type == "MTEXT" || e.Type == "ATTRIB" {
		scale := math.Hypot(t[0], t[4])
		for i, p := range e.Pairs {
			if p.Code == 40 {
				v, _ := strconv.ParseFloat(p.Value, 64)
				e.Pairs[i].Value = strconv.FormatFloat(v*scale, 'g', -1, 64)
			}
		}
	}
	return e
}

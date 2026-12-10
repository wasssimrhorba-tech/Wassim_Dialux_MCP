package design

import (
	"fmt"
	"math"
)

const (
	maxVertices       = 512
	maxRooms          = 200
	maxCount          = 10000
	maxCoordinate     = 10000000.0
	geometryTolerance = 1e-8
)

type LayoutInput struct {
	ContourM        [][2]float64 `json:"contour_m" jsonschema:"Simple room polygon in meters without a repeated closing point"`
	Count           int          `json:"count" jsonschema:"Requested luminaire count from an independent lighting calculation; 1 to 10000"`
	MountingHeightM *float64     `json:"mounting_height_m" jsonschema:"Explicit mounting height above floor in meters"`
	WorkplaneM      *float64     `json:"workplane_m" jsonschema:"Explicit calculation plane height above floor in meters; zero is valid"`
	MarginalZoneM   *float64     `json:"marginal_zone_m,omitempty" jsonschema:"Optional marginal zone in meters; advisory only and does not clip luminaire positions"`
}

type LayoutResult struct {
	Requested          int          `json:"requested" jsonschema:"Requested count"`
	Actual             int          `json:"actual" jsonschema:"Positions remaining inside the polygon"`
	Removed            int          `json:"removed" jsonschema:"Grid positions rejected outside or within one centimeter of the boundary"`
	GridX              int          `json:"grid_x" jsonschema:"Grid columns"`
	GridY              int          `json:"grid_y" jsonschema:"Grid rows"`
	SpacingXM          float64      `json:"spacing_x_m" jsonschema:"Grid spacing in X in meters"`
	SpacingYM          float64      `json:"spacing_y_m" jsonschema:"Grid spacing in Y in meters"`
	WallDistanceXM     float64      `json:"wall_distance_x_m" jsonschema:"Half X spacing to the bounding rectangle"`
	WallDistanceYM     float64      `json:"wall_distance_y_m" jsonschema:"Half Y spacing to the bounding rectangle"`
	UsefulHeightM      float64      `json:"useful_height_m" jsonschema:"Mounting height minus workplane height"`
	SpacingHeightRatio float64      `json:"spacing_height_ratio" jsonschema:"Largest spacing divided by useful height; acceptability requires actual photometry"`
	PositionsM         [][3]float64 `json:"positions_m" jsonschema:"Absolute XYZ positions in meters"`
	Warnings           []string     `json:"warnings" jsonschema:"Layout limitations; no illuminance uniformity or glare result is calculated"`
}

// Layout ports dialux/luminarias.py: squarest cell-center grid, then polygon clipping.
func Layout(in LayoutInput) (LayoutResult, error) {
	var out LayoutResult
	p, err := polygon(in.ContourM)
	if err != nil {
		return out, err
	}
	if in.Count < 1 || in.Count > maxCount {
		return out, fmt.Errorf("count must be between 1 and %d", maxCount)
	}
	if err = physical("mounting_height_m", in.MountingHeightM, 0, 1000, false); err != nil {
		return out, err
	}
	if err = physical("workplane_m", in.WorkplaneM, 0, 1000, true); err != nil {
		return out, err
	}
	h := *in.MountingHeightM - *in.WorkplaneM
	if h <= 0 {
		return out, fmt.Errorf("mounting_height_m must exceed workplane_m")
	}
	if in.MarginalZoneM != nil {
		if err = physical("marginal_zone_m", in.MarginalZoneM, 0, maxCoordinate, true); err != nil {
			return out, err
		}
	}
	x0, y0, x1, y1 := bounds(p)
	best, nx, ny := math.Inf(1), 0, 0
	for x := 1; x <= in.Count; x++ {
		y := (in.Count + x - 1) / x
		ex, ey := (x1-x0)/float64(x), (y1-y0)/float64(y)
		cost := float64(x*y) / float64(in.Count) * math.Max(ex, ey) / math.Min(ex, ey)
		if cost < best-1e-9 {
			best, nx, ny = cost, x, y
		}
	}
	ex, ey := (x1-x0)/float64(nx), (y1-y0)/float64(ny)
	if !finite(math.Max(ex, ey) / h) {
		return LayoutResult{}, fmt.Errorf("mounting height and workplane are too close to produce a finite spacing/height ratio")
	}
	out = LayoutResult{Requested: in.Count, GridX: nx, GridY: ny, SpacingXM: ex, SpacingYM: ey, WallDistanceXM: ex / 2, WallDistanceYM: ey / 2, UsefulHeightM: h, SpacingHeightRatio: math.Max(ex, ey) / h, PositionsM: make([][3]float64, 0, nx*ny), Warnings: []string{"Geometric placement only: no Em, U0 or UGR calculation. Check spacing using the luminaire photometry in DIALux."}}
	for y := range ny {
		for x := range nx {
			q := [2]float64{roundMM(x0 + (float64(x)+.5)*ex), roundMM(y0 + (float64(y)+.5)*ey)}
			if pointLocation(q, p) == 1 && boundaryDistance(q, p) > .01 {
				out.PositionsM = append(out.PositionsM, [3]float64{q[0], q[1], *in.MountingHeightM})
			} else {
				out.Removed++
			}
		}
	}
	out.Actual = len(out.PositionsM)
	if nx*ny != in.Count {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Requested %d; the original square-cell grid contains %d positions before polygon clipping. Recalculate lighting with the actual count %d.", in.Count, nx*ny, out.Actual))
	}
	if out.Removed > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Removed %d grid positions outside or within 0.01 m of the contour; %d remain. Inspect the irregular distribution in DIALux.", out.Removed, out.Actual))
	}
	if in.MarginalZoneM != nil && math.Min(ex, ey)/2 < *in.MarginalZoneM {
		out.Warnings = append(out.Warnings, "Edge luminaires lie within the marginal zone. The zone excludes calculation surface, not luminaires; set it manually in DIALux.")
	}
	return out, nil
}

func roundMM(v float64) float64 { return math.Round(v*1000) / 1000 }
func finite(v float64) bool     { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func physical(name string, v *float64, min, max float64, includeMin bool) error {
	if v == nil {
		return fmt.Errorf("%s is required; supply the actual exercise value (zero must be explicit)", name)
	}
	if !finite(*v) || *v > max || *v < min || (!includeMin && *v == min) {
		return fmt.Errorf("%s must be finite and within %g to %g (lower bound inclusive: %t)", name, min, max, includeMin)
	}
	return nil
}
func cross(a, b, c [2]float64) float64 { return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]) }
func distance(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
func segmentDistance(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	d := dx*dx + dy*dy
	if d == 0 {
		return distance(p, a)
	}
	t := math.Max(0, math.Min(1, ((p[0]-a[0])*dx+(p[1]-a[1])*dy)/d))
	return math.Hypot(p[0]-a[0]-t*dx, p[1]-a[1]-t*dy)
}
func onSegment(p, a, b [2]float64) bool { return segmentDistance(p, a, b) <= geometryTolerance }
func properCross(a, b, c, d [2]float64) bool {
	x, y, z, w := cross(a, b, c), cross(a, b, d), cross(c, d, a), cross(c, d, b)
	return ((x > geometryTolerance && y < -geometryTolerance) || (x < -geometryTolerance && y > geometryTolerance)) && ((z > geometryTolerance && w < -geometryTolerance) || (z < -geometryTolerance && w > geometryTolerance))
}
func segmentsMeet(a, b, c, d [2]float64) bool {
	return properCross(a, b, c, d) || onSegment(a, c, d) || onSegment(b, c, d) || onSegment(c, a, b) || onSegment(d, a, b)
}
func polygon(points [][2]float64) ([][2]float64, error) {
	if len(points) < 3 || len(points) > maxVertices {
		return nil, fmt.Errorf("contour must contain 3 to %d vertices", maxVertices)
	}
	p := append([][2]float64(nil), points...)
	area := 0.0
	for i, a := range p {
		if !finite(a[0]) || !finite(a[1]) || math.Abs(a[0]) > maxCoordinate || math.Abs(a[1]) > maxCoordinate {
			return nil, fmt.Errorf("contour coordinates must be finite and within +/- %g meters", maxCoordinate)
		}
		b, c := p[(i+1)%len(p)], p[(i+2)%len(p)]
		if distance(a, b) < .001 {
			return nil, fmt.Errorf("contour edges must be at least 0.001 m; omit a repeated closing vertex")
		}
		if onSegment(c, a, b) || onSegment(a, b, c) {
			return nil, fmt.Errorf("contour doubles back at vertex %d", (i+1)%len(p))
		}
		area += cross(p[0], a, b)
		for j := i + 1; j < len(p); j++ {
			if j == i+1 || (i == 0 && j == len(p)-1) {
				continue
			}
			if segmentsMeet(a, b, p[j], p[(j+1)%len(p)]) {
				return nil, fmt.Errorf("contour self-intersects at edges %d and %d", i+1, j+1)
			}
		}
	}
	if math.Abs(area) < 1e-6 {
		return nil, fmt.Errorf("contour has zero or negligible area")
	}
	if area < 0 {
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
	}
	return p, nil
}
func bounds(p [][2]float64) (float64, float64, float64, float64) {
	x0, y0, x1, y1 := p[0][0], p[0][1], p[0][0], p[0][1]
	for _, a := range p[1:] {
		x0 = math.Min(x0, a[0])
		y0 = math.Min(y0, a[1])
		x1 = math.Max(x1, a[0])
		y1 = math.Max(y1, a[1])
	}
	return x0, y0, x1, y1
}

// pointLocation returns -1 outside, 0 on boundary, 1 strictly inside.
func pointLocation(q [2]float64, p [][2]float64) int {
	inside := false
	for i, a := range p {
		b := p[(i+1)%len(p)]
		if onSegment(q, a, b) {
			return 0
		}
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	if inside {
		return 1
	}
	return -1
}
func boundaryDistance(q [2]float64, p [][2]float64) float64 {
	d := math.Inf(1)
	for i, a := range p {
		d = math.Min(d, segmentDistance(q, a, p[(i+1)%len(p)]))
	}
	return d
}
func polygonsOverlap(a, b [][2]float64) bool {
	for i, p := range a {
		q := a[(i+1)%len(a)]
		if pointLocation(p, b) == 1 || pointLocation([2]float64{(p[0] + q[0]) / 2, (p[1] + q[1]) / 2}, b) == 1 {
			return true
		}
		for j, r := range b {
			s := b[(j+1)%len(b)]
			if properCross(p, q, r, s) {
				return true
			}
			// Both contours are CCW: shared directed edges with the same direction enclose overlapping interiors.
			if math.Abs(cross(p, q, r)) <= geometryTolerance && math.Abs(cross(p, q, s)) <= geometryTolerance && (q[0]-p[0])*(s[0]-r[0])+(q[1]-p[1])*(s[1]-r[1]) > 0 {
				dx, dy := q[0]-p[0], q[1]-p[1]
				length := dx*dx + dy*dy
				t1 := ((r[0]-p[0])*dx + (r[1]-p[1])*dy) / length
				t2 := ((s[0]-p[0])*dx + (s[1]-p[1])*dy) / length
				if math.Min(1, math.Max(t1, t2))-math.Max(0, math.Min(t1, t2)) > geometryTolerance {
					return true
				}
			}
		}
	}
	for _, q := range b {
		if pointLocation(q, a) == 1 {
			return true
		}
	}
	return false
}

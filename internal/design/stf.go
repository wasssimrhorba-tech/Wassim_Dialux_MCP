package design

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type BuildingInput struct {
	Project        string          `json:"project" jsonschema:"Project name encodable in Latin-1; use an ASCII name for Chinese text"`
	Author         string          `json:"author" jsonschema:"Project author encodable in Latin-1"`
	OutputPath     string          `json:"output_path" jsonschema:"Destination STF file path"`
	Overwrite      bool            `json:"overwrite" jsonschema:"Explicit permission to replace an existing output file"`
	Rooms          []Room          `json:"rooms" jsonschema:"Rooms of one building with explicit physical values"`
	LuminaireTypes []LuminaireType `json:"luminaire_types,omitempty" jsonschema:"Actual manufacturer and article data; STF imports have no photometry"`
}

type Room struct {
	Name               string       `json:"name" jsonschema:"Room name encodable in Latin-1"`
	Floor              string       `json:"floor" jsonschema:"Floor identifier; all floors belong to one building"`
	ContourM           [][2]float64 `json:"contour_m" jsonschema:"Simple polygon in meters without repeated closing point"`
	HeightM            *float64     `json:"height_m" jsonschema:"Explicit room height above floor in meters"`
	WorkplaneM         *float64     `json:"workplane_m" jsonschema:"Explicit working plane height in meters; zero is valid"`
	MaintenanceFactor  *float64     `json:"maintenance_factor" jsonschema:"Explicit maintenance factor in (0.01,1]; evo rejects values at or below 0.01"`
	ReflectanceCeiling *float64     `json:"reflectance_ceiling" jsonschema:"Explicit ceiling reflectance as fraction in [0,1]"`
	ReflectanceWalls   *float64     `json:"reflectance_walls" jsonschema:"Explicit common wall reflectance as fraction in [0,1]"`
	ReflectanceFloor   *float64     `json:"reflectance_floor" jsonschema:"Explicit floor reflectance as fraction in [0,1]"`
	MarginalZoneM      *float64     `json:"marginal_zone_m,omitempty" jsonschema:"Calculation surface exclusion in meters; must be set manually in DIALux evo"`
	Luminaires         []Luminaire  `json:"luminaires,omitempty" jsonschema:"Individual luminaire positions in the room coordinate system"`
	Columns            []Column     `json:"columns,omitempty" jsonschema:"Axis-aligned column boxes inside this room"`
	Openings           []Opening    `json:"openings,omitempty" jsonschema:"Explicit door and window geometry; evo requires manual recreation"`
}

type LuminaireType struct {
	ID           string      `json:"id" jsonschema:"Unique luminaire type identifier referenced by placements"`
	Name         string      `json:"name" jsonschema:"Actual luminaire name"`
	Manufacturer string      `json:"manufacturer" jsonschema:"Actual manufacturer; do not invent"`
	OrderNumber  string      `json:"order_number" jsonschema:"Actual order or article reference; do not invent"`
	FluxLM       *float64    `json:"flux_lm,omitempty" jsonschema:"Optional actual luminous flux in lumens from the product file"`
	PowerW       *float64    `json:"power_w,omitempty" jsonschema:"Optional actual power in watts from the product file"`
	BoxM         *[3]float64 `json:"box_m,omitempty" jsonschema:"Optional actual luminaire XYZ dimensions in meters"`
}

type Luminaire struct {
	TypeID      string     `json:"type_id" jsonschema:"Luminaire type identifier"`
	PositionM   [3]float64 `json:"position_m" jsonschema:"Explicit absolute XYZ location in meters above this floor"`
	RotationDeg [3]float64 `json:"rotation_deg" jsonschema:"XYZ rotations in degrees; zero is unrotated"`
}

type Column struct {
	Name    string     `json:"name" jsonschema:"Column name encodable in Latin-1; reserved door and win names are prohibited"`
	CenterM [2]float64 `json:"center_m" jsonschema:"XY center of column in meters"`
	SizeM   [3]float64 `json:"size_m" jsonschema:"Explicit column width depth and height in meters; base is floor level"`
}

type Opening struct {
	Kind    string     `json:"kind" jsonschema:"door or window"`
	CenterM [2]float64 `json:"center_m" jsonschema:"XY center on a wall in meters"`
	WidthM  *float64   `json:"width_m" jsonschema:"Explicit opening width in meters"`
	HeightM *float64   `json:"height_m" jsonschema:"Explicit opening height in meters"`
	SillM   *float64   `json:"sill_m" jsonschema:"Explicit lower edge above floor in meters; zero is valid"`
}

type BuildingResult struct {
	OutputPath          string             `json:"output_path" jsonschema:"Absolute path of the single generated STF file"`
	RoomCount           int                `json:"room_count" jsonschema:"Number of rooms in this building"`
	FloorDisplacementsM map[string]float64 `json:"floor_displacements_m" jsonschema:"X translation in meters for each floor; subtract this value when arranging levels in evo"`
	ManualInstructions  []string           `json:"manual_instructions" jsonschema:"Required DIALux steps including floors marginal zones openings and photometry"`
	Warnings            []string           `json:"warnings" jsonschema:"Known STF and DIALux limitations"`
}

func latin1(text string) ([]byte, error) {
	out := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 255 {
			return nil, fmt.Errorf("STF uses Latin-1 and cannot encode %q: replace Chinese and other unsupported characters with an ASCII name (for example Room 1 or Floor 2); the filesystem output path may still contain Chinese", r)
		}
		out = append(out, byte(r))
	}
	return out, nil
}
func label(field, value string, required bool) error {
	if len(value) > 512 || (required && strings.TrimSpace(value) == "") {
		return fmt.Errorf("%s must contain 1 to 512 bytes", field)
	}
	if strings.ContainsAny(value, "\r\n\x00=[]") {
		return fmt.Errorf("%s contains an STF delimiter or control character; use a simple name", field)
	}
	for _, r := range value {
		if r < 32 || (r >= 127 && r < 160) {
			return fmt.Errorf("%s contains a control character", field)
		}
	}
	_, err := latin1(value)
	return err
}
func num(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
func triple(v [3]float64) string { return num(v[0]) + " " + num(v[1]) + " " + num(v[2]) }
func validateVector(name string, v [3]float64, max float64, positive bool) error {
	for _, x := range v {
		if !finite(x) || mathAbs(x) > max || (positive && x <= 0) {
			return fmt.Errorf("%s components must be finite, within +/- %g and positive: %t", name, max, positive)
		}
	}
	return nil
}
func mathAbs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
func validateBuilding(in BuildingInput) ([]Room, error) {
	if err := label("project", in.Project, true); err != nil {
		return nil, err
	}
	if err := label("author", in.Author, false); err != nil {
		return nil, err
	}
	if len(in.Rooms) < 1 || len(in.Rooms) > maxRooms {
		return nil, fmt.Errorf("provide 1 to %d rooms", maxRooms)
	}
	if len(in.LuminaireTypes) > maxCount {
		return nil, fmt.Errorf("too many luminaire types")
	}
	types := make(map[string]bool, len(in.LuminaireTypes))
	for _, t := range in.LuminaireTypes {
		if types[t.ID] {
			return nil, fmt.Errorf("duplicate luminaire type %q", t.ID)
		}
		types[t.ID] = true
		for _, f := range []struct{ k, v string }{{"type id", t.ID}, {"luminaire name", t.Name}, {"manufacturer", t.Manufacturer}, {"order_number", t.OrderNumber}} {
			if err := label(f.k, f.v, true); err != nil {
				return nil, err
			}
		}
		for _, f := range []struct {
			k string
			v *float64
		}{{"flux_lm", t.FluxLM}, {"power_w", t.PowerW}} {
			if f.v != nil {
				if err := physical(f.k, f.v, 0, 1e9, false); err != nil {
					return nil, err
				}
			}
		}
		if t.BoxM != nil {
			if err := validateVector("box_m", *t.BoxM, 1000, true); err != nil {
				return nil, err
			}
		}
	}
	rooms := make([]Room, len(in.Rooms))
	totalVertices, totalObjects := 0, 0
	names := map[string]bool{}
	for i, r := range in.Rooms {
		if err := label("room name", r.Name, true); err != nil {
			return nil, err
		}
		if err := label("floor", r.Floor, true); err != nil {
			return nil, err
		}
		key := r.Floor + "\x00" + r.Name
		if names[key] {
			return nil, fmt.Errorf("duplicate room %q on floor %q", r.Name, r.Floor)
		}
		names[key] = true
		p, err := polygon(r.ContourM)
		if err != nil {
			return nil, fmt.Errorf("room %q: %w", r.Name, err)
		}
		r.ContourM = p
		totalVertices += len(p)
		totalObjects += len(r.Luminaires) + len(r.Columns) + len(r.Openings)
		if totalVertices > 10000 || totalObjects > maxCount {
			return nil, fmt.Errorf("building limit: 10000 total contour vertices and 10000 total luminaires/columns/openings")
		}
		for _, f := range []struct {
			k        string
			v        *float64
			min, max float64
			zero     bool
		}{{"height_m", r.HeightM, 0, 1000, false}, {"workplane_m", r.WorkplaneM, 0, 1000, true}, {"maintenance_factor", r.MaintenanceFactor, .01, 1, false}, {"reflectance_ceiling", r.ReflectanceCeiling, 0, 1, true}, {"reflectance_walls", r.ReflectanceWalls, 0, 1, true}, {"reflectance_floor", r.ReflectanceFloor, 0, 1, true}} {
			if err := physical(f.k, f.v, f.min, f.max, f.zero); err != nil {
				return nil, fmt.Errorf("room %q: %w", r.Name, err)
			}
		}
		if *r.WorkplaneM >= *r.HeightM {
			return nil, fmt.Errorf("room %q: workplane_m must be below height_m", r.Name)
		}
		if r.MarginalZoneM != nil {
			if err := physical("marginal_zone_m", r.MarginalZoneM, 0, maxCoordinate, true); err != nil {
				return nil, err
			}
		}
		for _, l := range r.Luminaires {
			if !types[l.TypeID] {
				return nil, fmt.Errorf("room %q references unknown luminaire type %q", r.Name, l.TypeID)
			}
			if err := validateVector("luminaire position_m", l.PositionM, maxCoordinate, false); err != nil {
				return nil, err
			}
			if err := validateVector("luminaire rotation_deg", l.RotationDeg, 360, false); err != nil {
				return nil, err
			}
			if l.PositionM[2] <= *r.WorkplaneM || l.PositionM[2] > *r.HeightM || pointLocation([2]float64{l.PositionM[0], l.PositionM[1]}, p) != 1 {
				return nil, fmt.Errorf("room %q: luminaire must lie strictly inside contour and above workplane but at or below ceiling", r.Name)
			}
		}
		for _, c := range r.Columns {
			if err := label("column name", c.Name, true); err != nil {
				return nil, err
			}
			switch strings.ToLower(c.Name) {
			case "win", "door", "skylight":
				return nil, fmt.Errorf("column name %q is reserved for an opening", c.Name)
			}
			if err := validateVector("column size_m", c.SizeM, 1000, true); err != nil {
				return nil, err
			}
			if c.SizeM[2] > *r.HeightM {
				return nil, fmt.Errorf("column %q exceeds room height", c.Name)
			}
			if !finite(c.CenterM[0]) || !finite(c.CenterM[1]) || mathAbs(c.CenterM[0]) > maxCoordinate || mathAbs(c.CenterM[1]) > maxCoordinate {
				return nil, fmt.Errorf("invalid column center_m")
			}
			x, y, w, d := c.CenterM[0], c.CenterM[1], c.SizeM[0]/2, c.SizeM[1]/2
			box := [][2]float64{{x - w, y - d}, {x + w, y - d}, {x + w, y + d}, {x - w, y + d}}
			for j, q := range box {
				if pointLocation(q, p) < 0 {
					return nil, fmt.Errorf("column %q extends outside room", c.Name)
				}
				for k, a := range p {
					if properCross(q, box[(j+1)%4], a, p[(k+1)%len(p)]) {
						return nil, fmt.Errorf("column %q crosses room boundary", c.Name)
					}
				}
			}
		}
		for _, o := range r.Openings {
			if o.Kind != "door" && o.Kind != "window" {
				return nil, fmt.Errorf("opening kind must be door or window")
			}
			for _, f := range []struct {
				k    string
				v    *float64
				zero bool
			}{{"opening width_m", o.WidthM, false}, {"opening height_m", o.HeightM, false}, {"opening sill_m", o.SillM, true}} {
				if err := physical(f.k, f.v, 0, 1000, f.zero); err != nil {
					return nil, err
				}
			}
			if *o.SillM+*o.HeightM > *r.HeightM {
				return nil, fmt.Errorf("opening extends above room ceiling")
			}
			if !finite(o.CenterM[0]) || !finite(o.CenterM[1]) || boundaryDistance(o.CenterM, p) > .001 {
				return nil, fmt.Errorf("opening center_m must lie on a room wall")
			}
		}
		rooms[i] = r
	}
	// ponytail: pairwise polygon checks are bounded to 200 rooms and 10000 vertices; add a spatial index only if that ceiling changes.
	for i, a := range rooms {
		for _, b := range rooms[i+1:] {
			if a.Floor == b.Floor && polygonsOverlap(a.ContourM, b.ContourM) {
				return nil, fmt.Errorf("rooms %q and %q overlap on floor %q", a.Name, b.Name, a.Floor)
			}
		}
	}
	return rooms, nil
}

// neighborVertices preserves the joins proven necessary by the original evo 14 import.
func neighborVertices(rooms []Room) {
	points := map[[2]float64]bool{}
	for _, r := range rooms {
		for _, p := range r.ContourM {
			points[p] = true
		}
	}
	for i, r := range rooms {
		out := make([][2]float64, 0, len(r.ContourM))
		for j, a := range r.ContourM {
			b := r.ContourM[(j+1)%len(r.ContourM)]
			out = append(out, a)
			dx, dy := b[0]-a[0], b[1]-a[1]
			length := dx*dx + dy*dy
			type join struct {
				t float64
				p [2]float64
			}
			joins := []join{}
			for p := range points {
				t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / length
				if t > 0 && t < 1 && mathAbs(p[0]-a[0]-t*dx) < .001 && mathAbs(p[1]-a[1]-t*dy) < .001 {
					joins = append(joins, join{t, p})
				}
			}
			sort.Slice(joins, func(i, j int) bool { return joins[i].t < joins[j].t })
			for _, p := range joins {
				out = append(out, p.p)
			}
		}
		rooms[i].ContourM = out
	}
}

// WriteSTF produces one Latin-1/CRLF file, never one building per floor.
func WriteSTF(in BuildingInput) (BuildingResult, error) {
	var result BuildingResult
	rooms, err := validateBuilding(in)
	if err != nil {
		return result, err
	}
	if strings.TrimSpace(in.OutputPath) == "" || !strings.EqualFold(filepath.Ext(in.OutputPath), ".stf") {
		return result, fmt.Errorf("output_path must name an .stf file")
	}
	path, err := filepath.Abs(in.OutputPath)
	if err != nil {
		return result, err
	}
	result = BuildingResult{OutputPath: path, RoomCount: len(rooms), FloorDisplacementsM: map[string]float64{}, ManualInstructions: []string{"In DIALux evo choose File > Import > STF file and import this single file. A later STF import replaces the project. Rename the building and floor in evo."}, Warnings: []string{"STF does not encode building levels. All rooms import at one level; all floors belong to one building.", "No Em, U0 or UGR is calculated by this export."}}
	floors := []string{}
	floorBounds := map[string][2]float64{}
	for _, r := range rooms {
		x0, _, x1, _ := bounds(r.ContourM)
		v, ok := floorBounds[r.Floor]
		if !ok {
			floors = append(floors, r.Floor)
			v = [2]float64{x0, x1}
		} else {
			if x0 < v[0] {
				v[0] = x0
			}
			if x1 > v[1] {
				v[1] = x1
			}
		}
		floorBounds[r.Floor] = v
	}
	previousMax := 0.0
	for i, f := range floors {
		b := floorBounds[f]
		shift := 0.0
		if i > 0 {
			shift = ceilTen(previousMax + 5 - b[0])
		}
		result.FloorDisplacementsM[f] = shift
		previousMax = b[1] + shift
	}
	if len(floors) > 1 {
		result.ManualInstructions = append(result.ManualInstructions, "Keep one building: duplicate the imported floor for each required level, delete rooms belonging to other floors from each copy, then subtract that floor's floor_displacements_m from its X coordinates and set its level manually. Never import a second STF for the next floor.")
	}
	for i, r := range rooms {
		shift := result.FloorDisplacementsM[r.Floor]
		r.Luminaires = append([]Luminaire(nil), r.Luminaires...)
		r.Columns = append([]Column(nil), r.Columns...)
		r.Openings = append([]Opening(nil), r.Openings...)
		for j := range r.ContourM {
			r.ContourM[j][0] += shift
		}
		for j := range r.Luminaires {
			r.Luminaires[j].PositionM[0] += shift
		}
		for j := range r.Columns {
			r.Columns[j].CenterM[0] += shift
		}
		for j := range r.Openings {
			r.Openings[j].CenterM[0] += shift
		}
		if *r.WorkplaneM == 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s [%s]: workplane_m=0 is written explicitly, but evo's STF parser replaces nonpositive working planes with 0.85 m. Set the workplane to 0 m manually after import.", r.Name, r.Floor))
			result.ManualInstructions = append(result.ManualInstructions, fmt.Sprintf("%s [%s]: manually restore workplane to 0 m; evo imports STF zero as 0.85 m.", r.Name, r.Floor))
		}
		if r.MarginalZoneM != nil {
			result.ManualInstructions = append(result.ManualInstructions, fmt.Sprintf("%s [%s]: set the calculation surface marginal zone to %s m manually.", r.Name, r.Floor, num(*r.MarginalZoneM)))
		}
		for _, o := range r.Openings {
			result.ManualInstructions = append(result.ManualInstructions, fmt.Sprintf("%s [%s]: add %s manually at XY (%s, %s) m, width %s m, height %s m, sill %s m; evo ignores STF doors/windows.", r.Name, r.Floor, o.Kind, num(o.CenterM[0]), num(o.CenterM[1]), num(*o.WidthM), num(*o.HeightM), num(*o.SillM)))
		}
		rooms[i] = r
	}
	neighborVertices(rooms)
	for _, r := range rooms {
		if _, err := polygon(r.ContourM); err != nil {
			return BuildingResult{}, fmt.Errorf("neighbor splitting invalidated room %q: %w", r.Name, err)
		}
	}
	lines := []string{"[VERSION]", "STFF=1.0.5", "Progname=dialux-mcp", "Progvers=1", "", "[Project]", "Name=" + in.Project, "Date=" + time.Now().Format("2006-01-02"), "Operator=" + in.Author, "NrRooms=" + strconv.Itoa(len(rooms))}
	for i := range rooms {
		lines = append(lines, fmt.Sprintf("Room%d=ROOM.R%d", i+1, i+1))
	}
	typeIDs := map[string]string{}
	for i, t := range in.LuminaireTypes {
		typeIDs[t.ID] = fmt.Sprintf("LUMINAIRE.L%d", i+1)
	}
	hasLuminaires := false
	materials := []string{}
	for i, r := range rooms {
		name := r.Name
		if len(floors) > 1 {
			name += " (" + r.Floor + ")"
		}
		lines = append(lines, "", fmt.Sprintf("[ROOM.R%d]", i+1), ";dialux-mcp-floor="+r.Floor, ";dialux-mcp-original-name="+r.Name, ";dialux-mcp-shift-x="+num(result.FloorDisplacementsM[r.Floor]), "Name="+name, "Height="+num(*r.HeightM), "WorkingPlane="+num(*r.WorkplaneM), "MF="+num(*r.MaintenanceFactor), "R_Ceiling="+num(*r.ReflectanceCeiling), "R_Floor="+num(*r.ReflectanceFloor), "NrPoints="+strconv.Itoa(len(r.ContourM)))
		if r.MarginalZoneM != nil {
			lines = append(lines, ";dialux-mcp-marginal-zone="+num(*r.MarginalZoneM))
		}
		for j, p := range r.ContourM {
			lines = append(lines, fmt.Sprintf("Point%d=%s %s", j+1, num(p[0]), num(p[1])), fmt.Sprintf("R_Wall%d=%s", j+1, num(*r.ReflectanceWalls)))
		}
		lines = append(lines, "NrLums="+strconv.Itoa(len(r.Luminaires)), "NrStruct=0")
		for j, l := range r.Luminaires {
			hasLuminaires = true
			lines = append(lines, fmt.Sprintf("Lum%d=%s", j+1, typeIDs[l.TypeID]), fmt.Sprintf("Lum%d.Pos=%s", j+1, triple(l.PositionM)), fmt.Sprintf("Lum%d.Rot=%s", j+1, triple(l.RotationDeg)))
		}
		lines = append(lines, "NrFurns="+strconv.Itoa(len(r.Openings)+len(r.Columns)))
		for j, o := range r.Openings {
			kind := "door"
			if o.Kind == "window" {
				kind = "win"
			}
			n := j + 1
			ref := fmt.Sprintf("ROOM.R%d.F%d", i+1, n)
			lines = append(lines, fmt.Sprintf("Furn%d=%s", n, kind), fmt.Sprintf("Furn%d.Ref=%s", n, ref), fmt.Sprintf("Furn%d.Pos=%s", n, triple([3]float64{o.CenterM[0], o.CenterM[1], *o.SillM})), fmt.Sprintf("Furn%d.Rot=0 0 0", n), fmt.Sprintf("Furn%d.Size=%s", n, triple([3]float64{*o.WidthM, *o.HeightM, 0})))
			materials = append(materials, "", "["+ref+"]", "Poly.Color=52 215 164 63")
		}
		for j, c := range r.Columns {
			n := j + len(r.Openings) + 1
			ref := fmt.Sprintf("ROOM.R%d.F%d", i+1, n)
			lines = append(lines, fmt.Sprintf("Furn%d=%s", n, c.Name), fmt.Sprintf("Furn%d.Ref=%s", n, ref), fmt.Sprintf("Furn%d.Pos=%s", n, triple([3]float64{c.CenterM[0], c.CenterM[1], c.SizeM[2] / 2})), fmt.Sprintf("Furn%d.Rot=0 0 0", n), fmt.Sprintf("Furn%d.Size=%s", n, triple(c.SizeM)))
			materials = append(materials, "", "["+ref+"]", "Poly.Color=40 150 150 150")
		}
	}
	for i, t := range in.LuminaireTypes {
		lines = append(lines, "", fmt.Sprintf("[LUMINAIRE.L%d]", i+1), "Name="+t.Name, "Manufacturer="+t.Manufacturer, "OrderNr="+t.OrderNumber)
		if t.BoxM != nil {
			lines = append(lines, "Box="+triple(*t.BoxM))
		}
		if t.FluxLM != nil {
			lines = append(lines, "Flux="+num(*t.FluxLM))
		}
		if t.PowerW != nil {
			lines = append(lines, "Load="+num(*t.PowerW))
		}
	}
	lines = append(lines, materials...)
	if hasLuminaires {
		result.Warnings = append(result.Warnings, "STF luminaires import as dummy markers without photometry. Replace markers with the actual LDT/IES/ULD product in DIALux and calculate there.")
		result.ManualInstructions = append(result.ManualInstructions, "Check every imported luminaire position, replace markers with the actual luminaire photometry, then calculate lighting in DIALux.")
	}
	result.Warnings = append(result.Warnings, "Calculation marginal zones and evo doors/windows require manual entry; box columns are exported as furniture.")
	data, err := latin1(strings.Join(lines, "\r\n") + "\r\n")
	if err != nil {
		return BuildingResult{}, err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if in.Overwrite {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return BuildingResult{}, fmt.Errorf("create STF (existing files require overwrite=true): %w", err)
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return BuildingResult{}, writeErr
	}
	if closeErr != nil {
		return BuildingResult{}, closeErr
	}
	return result, nil
}
func ceilTen(v float64) float64 { return math.Ceil(v/10) * 10 }

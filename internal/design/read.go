package design

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

const maxSTFBytes = 16 * 1024 * 1024

type stfSection map[string]string

func parseSections(data []byte) (map[string]stfSection, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 65536)
	sections := map[string]stfSection{}
	var current stfSection
	for scanner.Scan() {
		var decoded strings.Builder
		decoded.Grow(len(scanner.Bytes()))
		for _, b := range scanner.Bytes() {
			decoded.WriteRune(rune(b))
		}
		line := strings.TrimSpace(decoded.String())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, ";") {
			if !strings.HasPrefix(line, ";dialux-mcp-") {
				continue
			}
			line = strings.TrimPrefix(line, ";")
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			key := strings.ToUpper(strings.TrimSpace(line[1 : len(line)-1]))
			if key == "" {
				return nil, fmt.Errorf("empty STF section")
			}
			if _, ok := sections[key]; ok {
				return nil, fmt.Errorf("duplicate STF section %q", key)
			}
			if len(sections) > 20000 {
				return nil, fmt.Errorf("too many STF sections")
			}
			current = stfSection{}
			sections[key] = current
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || current == nil {
			return nil, fmt.Errorf("invalid STF line %q", line)
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if _, exists := current[key]; exists {
			return nil, fmt.Errorf("duplicate STF key %q", key)
		}
		current[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return sections, nil
}
func readCount(s stfSection, key string, max int, required bool) (int, error) {
	v, ok := s[key]
	if !ok && !required {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > max {
		return 0, fmt.Errorf("%s must be an integer between 0 and %d", key, max)
	}
	return n, nil
}
func readNumber(s stfSection, key string) (*float64, error) {
	v, ok := s[key]
	if !ok {
		return nil, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || !finite(f) {
		return nil, fmt.Errorf("invalid finite STF number %s=%q", key, v)
	}
	return &f, nil
}
func readVector(s stfSection, key string, n int, required bool) ([3]float64, error) {
	var out [3]float64
	v, ok := s[key]
	if !ok && !required {
		return out, nil
	}
	parts := strings.Fields(v)
	if len(parts) != n {
		return out, fmt.Errorf("%s must contain exactly %d coordinates", key, n)
	}
	for i, p := range parts {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil || !finite(f) || mathAbs(f) > maxCoordinate {
			return out, fmt.Errorf("invalid %s coordinate %q", key, p)
		}
		out[i] = f
	}
	return out, nil
}
func readType(s stfSection, id string) (LuminaireType, error) {
	t := LuminaireType{ID: id, Name: s["NAME"], Manufacturer: s["MANUFACTURER"], OrderNumber: s["ORDERNR"]}
	var err error
	t.FluxLM, err = readNumber(s, "FLUX")
	if err != nil {
		return t, err
	}
	t.PowerW, err = readNumber(s, "LOAD")
	if err != nil {
		return t, err
	}
	if _, ok := s["BOX"]; ok {
		v, err := readVector(s, "BOX", 3, true)
		if err != nil {
			return t, err
		}
		if err = validateVector("BOX", v, 1000, true); err != nil {
			return t, err
		}
		t.BoxM = &v
	}
	if t.FluxLM != nil {
		if err = physical("Flux", t.FluxLM, 0, 1e9, false); err != nil {
			return t, err
		}
	}
	if t.PowerW != nil {
		if err = physical("Load", t.PowerW, 0, 1e9, false); err != nil {
			return t, err
		}
	}
	return t, nil
}

// ReadSTF reads actual encoded values, not evo's implicit defaults. Missing physical
// fields remain nil. Floors exist only in this writer's comments; foreign STF has Floor="".
func ReadSTF(path string) (BuildingInput, error) {
	var out BuildingInput
	file, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSTFBytes+1))
	if err != nil {
		return out, err
	}
	if len(data) > maxSTFBytes {
		return out, fmt.Errorf("STF exceeds 16 MiB limit")
	}
	sections, err := parseSections(data)
	if err != nil {
		return out, err
	}
	project := sections["PROJECT"]
	if project == nil {
		return out, fmt.Errorf("STF lacks [Project]")
	}
	n, err := readCount(project, "NRROOMS", maxRooms, true)
	if err != nil {
		return out, err
	}
	if n == 0 {
		return out, fmt.Errorf("STF has no rooms")
	}
	out = BuildingInput{Project: project["NAME"], Author: project["OPERATOR"], OutputPath: path, Rooms: make([]Room, 0, n), LuminaireTypes: []LuminaireType{}}
	types := map[string]bool{}
	seenRooms := map[string]bool{}
	totalVertices, totalObjects := 0, 0
	for i := range n {
		id := strings.ToUpper(project[fmt.Sprintf("ROOM%d", i+1)])
		s := sections[id]
		if s == nil || !strings.HasPrefix(id, "ROOM.") {
			return BuildingInput{}, fmt.Errorf("missing room section for Room%d", i+1)
		}
		if seenRooms[id] {
			return BuildingInput{}, fmt.Errorf("duplicate room reference %q", id)
		}
		seenRooms[id] = true
		r, err := readRoom(s)
		if err != nil {
			return BuildingInput{}, fmt.Errorf("%s: %w", id, err)
		}
		if count, err := readCount(s, "NRSTRUCT", maxCount, false); err != nil || count != 0 {
			return BuildingInput{}, fmt.Errorf("%s: luminaire groups (NrStruct) are unsupported; export individual luminaire positions", id)
		}
		lumCount, err := readCount(s, "NRLUMS", maxCount, false)
		if err != nil {
			return BuildingInput{}, err
		}
		furnCount, err := readCount(s, "NRFURNS", maxCount, false)
		if err != nil {
			return BuildingInput{}, err
		}
		totalVertices += len(r.ContourM)
		totalObjects += lumCount + furnCount
		if totalVertices > 10000 || totalObjects > maxCount {
			return BuildingInput{}, fmt.Errorf("STF exceeds total vertex/object limits")
		}
		shift := 0.0
		if p, err := readNumber(s, "DIALUX-MCP-SHIFT-X"); err != nil {
			return BuildingInput{}, err
		} else if p != nil {
			shift = *p
		}
		if mathAbs(shift) > 2*maxCoordinate {
			return BuildingInput{}, fmt.Errorf("floor displacement exceeds coordinate limits")
		}
		for j := range r.ContourM {
			r.ContourM[j][0] -= shift
		}
		for _, p := range r.ContourM {
			if mathAbs(p[0]) > maxCoordinate {
				return BuildingInput{}, fmt.Errorf("restored floor coordinates exceed +/- %g m", maxCoordinate)
			}
		}
		for j := range lumCount {
			prefix := fmt.Sprintf("LUM%d", j+1)
			typeID := strings.ToUpper(s[prefix])
			tsec := sections[typeID]
			if tsec == nil || !strings.HasPrefix(typeID, "LUMINAIRE.") {
				return BuildingInput{}, fmt.Errorf("%s: unresolved luminaire type %q", id, typeID)
			}
			if !types[typeID] {
				t, err := readType(tsec, typeID)
				if err != nil {
					return BuildingInput{}, err
				}
				out.LuminaireTypes = append(out.LuminaireTypes, t)
				types[typeID] = true
			}
			position, err := readVector(s, prefix+".POS", 3, true)
			if err != nil {
				return BuildingInput{}, err
			}
			rotation, err := readVector(s, prefix+".ROT", 3, false)
			if err != nil {
				return BuildingInput{}, err
			}
			if err = validateVector("luminaire rotation", rotation, 360, false); err != nil {
				return BuildingInput{}, err
			}
			position[0] -= shift
			if pointLocation([2]float64{position[0], position[1]}, r.ContourM) != 1 || position[2] < 0 || (r.HeightM != nil && position[2] > *r.HeightM) {
				return BuildingInput{}, fmt.Errorf("%s: luminaire lies outside room", id)
			}
			r.Luminaires = append(r.Luminaires, Luminaire{TypeID: typeID, PositionM: position, RotationDeg: rotation})
		}
		for j := range furnCount {
			prefix := fmt.Sprintf("FURN%d", j+1)
			name := s[prefix]
			if name == "" {
				return BuildingInput{}, fmt.Errorf("missing %s name", prefix)
			}
			position, err := readVector(s, prefix+".POS", 3, true)
			if err != nil {
				return BuildingInput{}, err
			}
			size, err := readVector(s, prefix+".SIZE", 3, true)
			if err != nil {
				return BuildingInput{}, err
			}
			rotation, err := readVector(s, prefix+".ROT", 3, false)
			if err != nil {
				return BuildingInput{}, err
			}
			if rotation != [3]float64{} {
				return BuildingInput{}, fmt.Errorf("rotated STF furniture %q cannot be represented as an axis-aligned column", name)
			}
			position[0] -= shift
			kind := strings.ToLower(name)
			if kind == "door" || kind == "win" {
				o := Opening{Kind: "door", CenterM: [2]float64{position[0], position[1]}, WidthM: &size[0], HeightM: &size[1], SillM: &position[2]}
				if kind == "win" {
					o.Kind = "window"
				}
				if size[0] <= 0 || size[1] <= 0 || position[2] < 0 {
					return BuildingInput{}, fmt.Errorf("invalid opening dimensions")
				}
				r.Openings = append(r.Openings, o)
			} else {
				if kind == "skylight" {
					return BuildingInput{}, fmt.Errorf("skylight furniture cannot be represented as a door/window or column")
				}
				if err = validateVector("column size", size, 1000, true); err != nil {
					return BuildingInput{}, err
				}
				if mathAbs(position[2]-size[2]/2) > .001 {
					return BuildingInput{}, fmt.Errorf("furniture %q is not a floor-based column", name)
				}
				r.Columns = append(r.Columns, Column{Name: name, CenterM: [2]float64{position[0], position[1]}, SizeM: size})
			}
		}
		out.Rooms = append(out.Rooms, r)
	}
	for i, a := range out.Rooms {
		for _, b := range out.Rooms[i+1:] {
			if a.Floor == b.Floor && polygonsOverlap(a.ContourM, b.ContourM) {
				return BuildingInput{}, fmt.Errorf("STF rooms %q and %q overlap", a.Name, b.Name)
			}
		}
	}
	return out, nil
}
func readRoom(s stfSection) (Room, error) {
	r := Room{Name: s["NAME"], Floor: s["DIALUX-MCP-FLOOR"]}
	if name, ok := s["DIALUX-MCP-ORIGINAL-NAME"]; ok {
		r.Name = name
	}
	if err := label("room name", r.Name, true); err != nil {
		return r, err
	}
	if err := label("floor", r.Floor, false); err != nil {
		return r, err
	}
	n, err := readCount(s, "NRPOINTS", maxVertices, true)
	if err != nil {
		return r, err
	}
	r.ContourM = make([][2]float64, 0, n)
	for i := range n {
		v, err := readVector(s, fmt.Sprintf("POINT%d", i+1), 2, true)
		if err != nil {
			return r, err
		}
		r.ContourM = append(r.ContourM, [2]float64{v[0], v[1]})
	}
	r.ContourM, err = polygon(r.ContourM)
	if err != nil {
		return r, err
	}
	fields := []struct {
		key      string
		dest     **float64
		min, max float64
		zero     bool
	}{{"HEIGHT", &r.HeightM, 0, 1000, false}, {"WORKINGPLANE", &r.WorkplaneM, 0, 1000, true}, {"MF", &r.MaintenanceFactor, 0, 1, false}, {"R_CEILING", &r.ReflectanceCeiling, 0, 1, true}, {"R_FLOOR", &r.ReflectanceFloor, 0, 1, true}, {"DIALUX-MCP-MARGINAL-ZONE", &r.MarginalZoneM, 0, maxCoordinate, true}}
	for _, f := range fields {
		v, err := readNumber(s, f.key)
		if err != nil {
			return r, err
		}
		if v != nil {
			if err = physical(f.key, v, f.min, f.max, f.zero); err != nil {
				return r, err
			}
		}
		*f.dest = v
	}
	if r.WorkplaneM != nil && r.HeightM != nil && *r.WorkplaneM >= *r.HeightM {
		return r, fmt.Errorf("working plane must be below ceiling")
	}
	missing := 0
	for i := range n {
		v, err := readNumber(s, fmt.Sprintf("R_WALL%d", i+1))
		if err != nil {
			return r, err
		}
		if v == nil {
			missing++
			continue
		}
		if err = physical("wall reflectance", v, 0, 1, true); err != nil {
			return r, err
		}
		if r.ReflectanceWalls != nil && *r.ReflectanceWalls != *v {
			return r, fmt.Errorf("different wall reflectances cannot be represented by a common reflectance_walls value")
		}
		r.ReflectanceWalls = v
	}
	if missing > 0 && missing != n {
		return r, fmt.Errorf("incomplete wall reflectances; missing values cannot be inferred")
	}
	return r, nil
}

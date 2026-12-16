package lighting

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The publisher-authored ANSI/IESNA LM-63-2002 text, sections 5.1-5.19,
// section 6, and Annexes A, E and F are the IES parser's primary source.
// EULUMDAT uses a separate positional reader.
const PhotometrySpecification = "ANSI/IESNA LM-63-2002, sections 5.1-5.19, 6 and Annexes A, E and F; https://googlegroups.com/group/spot-users/attach/fc08f708af1f593d/IES.pdf?part=0.1"

const maxPhotometryBytes = 16 << 20
const maxAngles = 4096
const maxCandelaValues = 1_000_000

// InspectPhotometry preserves declared lamp flux separately from luminaire
// output. In particular, -1 means absolute photometry, not negative lumens and
// not a usable declaration of total luminaire flux.
func InspectPhotometry(in PhotometryInput) (PhotometryResult, error) {
	if strings.EqualFold(filepath.Ext(in.Path), ".ldt") {
		return inspectLDT(in)
	}
	if !strings.EqualFold(filepath.Ext(in.Path), ".ies") {
		return PhotometryResult{}, fmt.Errorf("photometric source must be an IES LM-63-2002 (.ies) or EULUMDAT (.ldt) file")
	}
	if in.LDTLampSet != 0 {
		return PhotometryResult{}, fmt.Errorf("ldt_lamp_set applies only to EULUMDAT")
	}
	data, path, err := readPhotometryBytes(in.Path)
	if err != nil {
		return PhotometryResult{}, err
	}
	metadata, tiltName, body, err := iesHeader(data)
	if err != nil {
		return PhotometryResult{}, err
	}
	out := PhotometryResult{
		Path: path, SHA256: digest(data), Format: "IESNA:LM-63-2002", Provenance: PhotometrySpecification,
		Manufacturer: metadata["MANUFAC"], Name: metadata["LUMINAIRE"], CatalogNumber: metadata["LUMCAT"], TestID: metadata["TEST"],
		Warnings: []string{
			"Ra and CCT are not established by the LM-63 numeric data and are never inferred from the product name.",
			"Luminous opening dimensions describe light emission geometry, not the physical housing.",
		},
	}
	if metadata["TESTLAB"] == "" {
		out.Warnings = append(out.Warnings, "The IES [TESTLAB] field is empty. The testing laboratory is unknown.")
	}
	if position, exists := metadata["LAMPPOSITION"]; exists {
		pn := numberReader{data: []byte(position)}
		out.LampPositionDeg = pn.series("lamp position", 2)
		if err := pn.end(); err != nil {
			return PhotometryResult{}, fmt.Errorf("invalid [LAMPPOSITION]: %w", err)
		}
		if out.LampPositionDeg[0] < 0 || out.LampPositionDeg[0] > 359.99 || out.LampPositionDeg[1] < 0 || out.LampPositionDeg[1] > 180 {
			return PhotometryResult{}, fmt.Errorf("[LAMPPOSITION] must contain horizontal angle 0..359.99 and vertical angle 0..180")
		}
	}
	n := numberReader{data: body}
	switch tiltName {
	case "NONE":
		if in.TiltPath != "" {
			return PhotometryResult{}, fmt.Errorf("tilt_path was supplied but TILT=NONE")
		}
	case "INCLUDE":
		if in.TiltPath != "" {
			return PhotometryResult{}, fmt.Errorf("tilt_path was supplied but TILT=INCLUDE")
		}
		out.Tilt, err = parseTilt(&n)
	default:
		if strings.ContainsAny(tiltName, "/\\:") || !strings.EqualFold(filepath.Ext(tiltName), ".tlt") {
			return PhotometryResult{}, fmt.Errorf("external TILT must declare a .tlt filename, without directory components")
		}
		if in.TiltPath == "" {
			return PhotometryResult{}, fmt.Errorf("TILT=%s requires an explicit tilt_path; external tilt files are never loaded implicitly", tiltName)
		}
		if !strings.EqualFold(filepath.Base(in.TiltPath), tiltName) {
			return PhotometryResult{}, fmt.Errorf("tilt_path basename must match the declared TILT filename %q", tiltName)
		}
		var tiltBytes []byte
		var tiltPath string
		tiltBytes, tiltPath, err = readPhotometryBytes(in.TiltPath)
		if err == nil {
			tn := numberReader{data: tiltBytes}
			out.Tilt, err = parseTilt(&tn)
			if err == nil {
				err = tn.end()
			}
			if err == nil {
				out.Tilt.Path, out.Tilt.SHA256 = tiltPath, digest(tiltBytes)
			}
		}
	}
	if err != nil {
		return PhotometryResult{}, fmt.Errorf("invalid TILT data: %w", err)
	}
	if out.Tilt != nil {
		out.Warnings = append(out.Warnings, "Tilt factors are returned but not applied: installation orientation and lamp position must be evaluated before using these intensities.")
	}

	out.LampCount = n.integer("number of lamps", 1, 1_000_000)
	lumens := n.real("lumens per lamp")
	if n.err == nil && lumens != -1 && lumens <= 0 {
		n.err = fmt.Errorf("lumens per lamp must be positive for relative photometry or -1 for absolute photometry")
	}
	out.PhotometryMode = "relative"
	if lumens == -1 {
		out.PhotometryMode = "absolute"
		out.Warnings = append(out.Warnings, "Absolute photometry declares no lamp or luminaire total flux. No flux is invented or derived from the product name.")
	} else {
		total := float64(out.LampCount) * lumens
		if !finite(total) {
			n.err = fmt.Errorf("declared lamp flux overflows the supported numeric range")
		}
		out.LumensPerLamp, out.DeclaredLampFluxLM = &lumens, &total
		out.Warnings = append(out.Warnings, "Declared lamp flux is not luminaire output flux; optical losses are not supplied by multiplying lamp lumens.")
	}
	out.CandelaMultiplier = n.nonnegative("candela multiplier")
	nv := n.integer("number of vertical angles", 2, maxAngles)
	nh := n.integer("number of horizontal angles", 1, maxAngles)
	out.PhotometricType = n.integer("photometric type", 1, 3)
	units := n.integer("units type", 1, 2)
	out.Units = "meters"
	conversion := 1.0
	if units == 1 {
		out.Units, conversion = "feet", 0.3048
	}
	out.LuminousDimensionsM = make([]float64, 3)
	for i, label := range []string{"width", "length", "height"} {
		out.LuminousDimensionsM[i] = n.real(label) * conversion
		if !finite(out.LuminousDimensionsM[i]) {
			n.err = fmt.Errorf("luminous dimension exceeds supported numeric range")
		}
	}
	out.BallastFactor = n.nonnegative("ballast factor")
	future := n.real("future use")
	if n.err == nil && future != 1 {
		n.err = fmt.Errorf("LM-63-2002 future-use field must be 1")
	}
	watts := n.nonnegative("input watts")
	if watts > 0 {
		out.InputPowerW = &watts
	} else {
		out.Warnings = append(out.Warnings, "The input watts field is zero; actual input power is unknown and is not inferred.")
	}
	if n.err != nil {
		return PhotometryResult{}, n.err
	}
	if nv > maxCandelaValues/nh {
		return PhotometryResult{}, fmt.Errorf("candela matrix exceeds %d values", maxCandelaValues)
	}
	out.VerticalAnglesDeg = n.series("vertical angles", nv)
	out.HorizontalAnglesDeg = n.series("horizontal angles", nh)
	if n.err != nil {
		return PhotometryResult{}, n.err
	}
	if err := validateAngles(out.PhotometricType, out.VerticalAnglesDeg, out.HorizontalAnglesDeg); err != nil {
		return PhotometryResult{}, err
	}
	factor := out.CandelaMultiplier * out.BallastFactor
	if !finite(factor) {
		return PhotometryResult{}, fmt.Errorf("candela multiplier times ballast factor overflows")
	}
	// One backing array avoids an allocation per horizontal plane.
	matrix := make([]float64, nv*nh)
	out.Candela = make([][]float64, nh)
	for h := range nh {
		out.Candela[h] = matrix[h*nv : (h+1)*nv]
		for v := range nv {
			cd := n.nonnegative("candela value")
			if n.err != nil {
				return PhotometryResult{}, n.err
			}
			value := cd * factor
			if !finite(value) {
				return PhotometryResult{}, fmt.Errorf("scaled candela value overflows")
			}
			out.Candela[h][v] = value
		}
	}
	if err := n.end(); err != nil {
		return PhotometryResult{}, err
	}
	return out, nil
}

func readPhotometryBytes(path string) ([]byte, string, error) {
	data, absolute, err := readSourceBytes(path)
	if err != nil {
		return nil, "", err
	}
	lineLength := 0
	for _, b := range data {
		if b > 127 || (b < 32 && b != '\r' && b != '\n' && b != '\t') {
			return nil, "", fmt.Errorf("LM-63 source must be ASCII text without control characters")
		}
		if b == '\n' {
			lineLength = 0
		} else {
			lineLength++
		}
		if lineLength > 255 {
			return nil, "", fmt.Errorf("LM-63 source exceeds the 256-character line limit including line ending")
		}
	}
	return data, absolute, nil
}

func readSourceBytes(path string) ([]byte, string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, "", fmt.Errorf("photometric file path is required")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, "", fmt.Errorf("resolve photometric path: %w", err)
	}
	f, err := os.Open(absolute)
	if err != nil {
		return nil, "", fmt.Errorf("open photometric source: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, "", fmt.Errorf("stat photometric source: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("photometric source must be a regular file")
	}
	if info.Size() > maxPhotometryBytes {
		return nil, "", fmt.Errorf("photometric source exceeds %d bytes", maxPhotometryBytes)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxPhotometryBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read photometric source: %w", err)
	}
	if len(data) == 0 || len(data) > maxPhotometryBytes {
		return nil, "", fmt.Errorf("photometric source must contain 1 to %d bytes", maxPhotometryBytes)
	}
	return data, absolute, nil
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func iesHeader(data []byte) (map[string]string, string, []byte, error) {
	metadata := make(map[string]string)
	first, previous := true, ""
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			end = len(data)
		}
		line := strings.TrimRight(string(data[:end]), " \t\r")
		if end == len(data) {
			data = nil
		} else {
			data = data[end+1:]
		}
		if first {
			first = false
			if line != "IESNA:LM-63-2002" {
				return nil, "", nil, fmt.Errorf("unsupported IES revision: expected IESNA:LM-63-2002")
			}
			continue
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "TILT=") {
			for _, required := range []string{"TEST", "TESTLAB", "ISSUEDATE", "MANUFAC"} {
				// Some manufacturer files include [TESTLAB] with no value.
				if value, present := metadata[required]; !present || (required != "TESTLAB" && strings.TrimSpace(value) == "") {
					return nil, "", nil, fmt.Errorf("LM-63-2002 required keyword [%s] is missing or empty", required)
				}
			}
			name := strings.TrimSpace(strings.TrimPrefix(line, "TILT="))
			if name == "" {
				return nil, "", nil, fmt.Errorf("TILT declaration is empty")
			}
			return metadata, name, data, nil
		}
		line = strings.TrimLeft(line, " \t")
		close := strings.IndexByte(line, ']')
		if line[0] != '[' || close < 2 {
			return nil, "", nil, fmt.Errorf("invalid keyword line before TILT")
		}
		key, value := line[1:close], strings.TrimSpace(line[close+1:])
		if strings.ContainsAny(key, "[] \t") || key != strings.ToUpper(key) || len(key) > 18 {
			return nil, "", nil, fmt.Errorf("LM-63 keywords must be uppercase and at most 20 characters including brackets")
		}
		if key == "MORE" {
			if previous == "" {
				return nil, "", nil, fmt.Errorf("[MORE] has no preceding keyword")
			}
			metadata[previous] += " " + value
		} else {
			if old, exists := metadata[key]; exists {
				if key != "OTHER" {
					return nil, "", nil, fmt.Errorf("duplicate LM-63 keyword [%s]; use [MORE] for continuation", key)
				}
				metadata[key] = old + " " + value
			} else {
				metadata[key] = value
			}
			previous = key
		}
	}
	return nil, "", nil, fmt.Errorf("missing TILT declaration")
}

// numberReader reads without allocating an unbounded array of numeric tokens.
type numberReader struct {
	data []byte
	pos  int
	err  error
}

func numericDelimiter(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ','
}

func (n *numberReader) token(label string) []byte {
	if n.err != nil {
		return nil
	}
	for n.pos < len(n.data) && numericDelimiter(n.data[n.pos]) {
		n.pos++
	}
	start := n.pos
	for n.pos < len(n.data) && !numericDelimiter(n.data[n.pos]) {
		n.pos++
	}
	if start == n.pos {
		n.err = fmt.Errorf("missing numeric field: %s", label)
		return nil
	}
	if n.pos-start > 128 {
		n.err = fmt.Errorf("numeric token too long: %s", label)
		return nil
	}
	return n.data[start:n.pos]
}

func (n *numberReader) real(label string) float64 {
	token := n.token(label)
	if n.err != nil {
		return 0
	}
	// LM-63 uses decimal real numbers, not Go's hexadecimal float syntax.
	for _, b := range token {
		if (b < '0' || b > '9') && b != '.' && b != '+' && b != '-' && b != 'e' && b != 'E' {
			n.err = fmt.Errorf("invalid decimal field: %s", label)
			return 0
		}
	}
	v, err := strconv.ParseFloat(string(token), 64)
	if err != nil || !finite(v) {
		n.err = fmt.Errorf("invalid finite number for %s", label)
		return 0
	}
	return v
}

func (n *numberReader) nonnegative(label string) float64 {
	v := n.real(label)
	if n.err == nil && v < 0 {
		n.err = fmt.Errorf("%s must be nonnegative", label)
	}
	return v
}

func (n *numberReader) integer(label string, minimum, maximum int) int {
	token := n.token(label)
	if n.err != nil {
		return 0
	}
	start := 0
	if len(token) > 0 && (token[0] == '+' || token[0] == '-') {
		start = 1
	}
	for _, b := range token[start:] {
		if b < '0' || b > '9' {
			n.err = fmt.Errorf("%s must be a decimal integer without exponent notation", label)
			return 0
		}
	}
	v, err := strconv.Atoi(string(token))
	if err != nil || v < minimum || v > maximum {
		n.err = fmt.Errorf("%s must be an integer between %d and %d", label, minimum, maximum)
		return 0
	}
	return v
}

func (n *numberReader) series(label string, count int) []float64 {
	values := make([]float64, count)
	for i := range values {
		values[i] = n.real(label)
		if n.err != nil {
			return values
		}
	}
	return values
}

func (n *numberReader) end() error {
	if n.err != nil {
		return n.err
	}
	for n.pos < len(n.data) && numericDelimiter(n.data[n.pos]) {
		n.pos++
	}
	if n.pos != len(n.data) {
		return fmt.Errorf("unexpected numeric fields or trailing content after the declared data")
	}
	return nil
}

func increasing(values []float64) bool {
	for i := 1; i < len(values); i++ {
		if values[i] <= values[i-1] {
			return false
		}
	}
	return true
}

func validateAngles(kind int, vertical, horizontal []float64) error {
	if !increasing(vertical) || !increasing(horizontal) {
		return fmt.Errorf("measurement angles must be strictly increasing")
	}
	vfirst, vlast := vertical[0], vertical[len(vertical)-1]
	hfirst, hlast := horizontal[0], horizontal[len(horizontal)-1]
	if kind == 1 {
		if (vfirst != 0 && vfirst != 90) || (vlast != 90 && vlast != 180) {
			return fmt.Errorf("Type C vertical angles must run from 0 or 90 to 90 or 180 degrees")
		}
		if hfirst != 0 || (hlast != 0 && hlast != 90 && hlast != 180 && hlast != 360) {
			return fmt.Errorf("Type C horizontal angles must run from 0 to 0, 90, 180, or 360 degrees")
		}
	} else {
		if (vfirst != -90 && vfirst != 0) || vlast != 90 {
			return fmt.Errorf("Type A/B vertical angles must run from -90 or 0 to 90 degrees")
		}
		if (hfirst != -90 && hfirst != 0) || hlast != 90 {
			return fmt.Errorf("Type A/B horizontal angles must run from -90 or 0 to 90 degrees")
		}
	}
	return nil
}

func parseTilt(n *numberReader) (*TiltData, error) {
	geometry := n.integer("tilt lamp-to-luminaire geometry", 1, 3)
	count := n.integer("number of tilt angles", 2, maxAngles)
	if n.err != nil {
		return nil, n.err
	}
	angles := n.series("tilt angles", count)
	if n.err != nil {
		return nil, n.err
	}
	if !increasing(angles) || angles[0] != 0 || (angles[count-1] != 90 && angles[count-1] != 180) {
		return nil, fmt.Errorf("tilt angles must increase strictly from 0 to 90 or 180 degrees")
	}
	factors := make([]float64, count)
	for i := range factors {
		factors[i] = n.nonnegative("tilt multiplier")
		if n.err != nil {
			return nil, n.err
		}
	}
	return &TiltData{Geometry: geometry, AnglesDeg: angles, Factors: factors}, nil
}

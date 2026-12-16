package lighting

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Positions refer to DIAL's EULUMDAT file layout. In absolute LDT photometry
// the lamp count is negative and the lumen field is luminaire flux.
const ldtSpecification = "EULUMDAT positions 1–30, https://evo.support-en.dial.de/support/solutions/articles/9000074164-description-of-the-eulumdat-format"
const absoluteLDTSupplement = "https://www.agi32.com/Downloads/TechnicalDocs/EULUMDAT%20and%20Absolute%20Photometry.pdf"

type LDTData struct {
	Type                    int       `json:"type"`
	Symmetry                int       `json:"symmetry"`
	DeclaredPlanes          int       `json:"declared_planes"`
	LampSets                int       `json:"lamp_sets"`
	SelectedSet             int       `json:"selected_set"`
	LampType                string    `json:"lamp_type"`
	CCTText                 string    `json:"cct_text"`
	CRIText                 string    `json:"cri_text"`
	HousingDimensionsM      []float64 `json:"housing_dimensions_m" jsonschema:"Width, length or diameter, height. A zero width denotes a round housing"`
	EmittingHeightsM        []float64 `json:"emitting_heights_m" jsonschema:"Emitting heights at C0, C90, C180, C270"`
	DownwardFluxPercent     float64   `json:"downward_flux_percent"`
	LightOutputRatioPercent float64   `json:"light_output_ratio_percent"`
	ConversionFactor        float64   `json:"conversion_factor"`
	MeasurementTiltDeg      float64   `json:"measurement_tilt_deg"`
	DeclaredLuminaireFluxLM *float64  `json:"declared_luminaire_flux_lm,omitempty"`
}

// Empty header records carry positional meaning. Preserve them, bound line
// lengths, and stop on the first invalid field instead of shifting columns.
type ldtReader struct {
	*bufio.Scanner
	line int
	err  error
}

func (r *ldtReader) text() string {
	if r.err != nil {
		return ""
	}
	r.line++
	if !r.Scan() {
		r.err = fmt.Errorf("missing or overlong LDT record at line %d", r.line)
		return ""
	}
	return strings.TrimSpace(r.Text())
}

func (r *ldtReader) real(label string, min, max float64) float64 {
	s := r.text()
	if r.err != nil {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !finite(v) || strings.ContainsAny(s, "_xX") || v < min || v > max {
		r.err = fmt.Errorf("invalid LDT %s at line %d", label, r.line)
		return 0
	}
	return v
}

func (r *ldtReader) integer(label string, min, max int) int {
	s := r.text()
	if r.err != nil {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < min || v > max {
		r.err = fmt.Errorf("invalid LDT %s at line %d", label, r.line)
		return 0
	}
	return v
}

// The two color fields allow text. Preserve nonnumeric descriptors verbatim
// without inferring a CCT or CRI from the lamp code, inequality or range.
func (r *ldtReader) color(s string, max float64) *float64 {
	if r.err != nil {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	if !finite(v) || v < 0 || v > max || strings.ContainsAny(s, "_xX") {
		r.err = fmt.Errorf("invalid LDT color value at line %d", r.line)
		return nil
	}
	if v == 0 {
		return nil
	}
	return &v
}

func inspectLDT(in PhotometryInput) (PhotometryResult, error) {
	if in.TiltPath != "" {
		return PhotometryResult{}, fmt.Errorf("tilt_path is an IES input only")
	}
	data, path, err := readSourceBytes(in.Path)
	if err != nil {
		return PhotometryResult{}, err
	}
	l := &LDTData{SelectedSet: in.LDTLampSet}
	if l.SelectedSet == 0 {
		l.SelectedSet = 1
	}
	out := PhotometryResult{Path: path, SHA256: digest(data), Format: "EULUMDAT", Provenance: ldtSpecification, LDT: l,
		Units: "millimeters", BallastFactor: 1, PhotometricType: 1, Warnings: []string{}}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	for _, b := range data {
		if b < 32 && b != '\t' && b != '\n' && b != '\r' {
			return PhotometryResult{}, fmt.Errorf("LDT contains control bytes")
		}
	}
	if !utf8.Valid(data) {
		data, err = charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return PhotometryResult{}, err
		}
		out.Warnings = append(out.Warnings, "Decoded legacy text as Windows-1252.")
	}
	r := &ldtReader{Scanner: bufio.NewScanner(bytes.NewReader(data))}
	// Positions 1–12, identifiers and sample counts.
	out.Manufacturer = r.text()
	l.Type = r.integer("type", 0, 3)
	l.Symmetry = r.integer("symmetry", 0, 4)
	mc := r.integer("C-plane count", 1, maxAngles)
	l.DeclaredPlanes = mc
	r.real("C-plane spacing", 0, 360)
	ng := r.integer("gamma count", 2, maxAngles)
	r.real("gamma spacing", 0, 180)
	out.TestID, out.Name, out.CatalogNumber = r.text(), r.text(), r.text()
	r.text() // file name
	r.text() // issue date or author
	// Positions 13–25. The emitting diameter and housing are independent.
	mm := func() float64 { return r.real("dimension", 0, 1e9) / 1000 }
	length, width, height := mm(), mm(), mm()
	l.HousingDimensionsM = []float64{width, length, height}
	length, width = mm(), mm()
	l.EmittingHeightsM = []float64{mm(), mm(), mm(), mm()}
	out.LuminousDimensionsM = []float64{width, length, l.EmittingHeightsM[0]}
	l.DownwardFluxPercent = r.real("downward flux", 0, 100)
	l.LightOutputRatioPercent = r.real("light output ratio", 0, 100)
	l.ConversionFactor = r.real("intensity conversion factor", 0, 1e12)
	l.MeasurementTiltDeg = r.real("measurement tilt", -360, 360)
	// Position 26. Do not multiply the declared total by the lamp count.
	l.LampSets = r.integer("lamp set count", 1, 9999)
	if r.err != nil {
		return PhotometryResult{}, r.err
	}
	if l.SelectedSet < 1 || l.SelectedSet > l.LampSets {
		return PhotometryResult{}, fmt.Errorf("ldt_lamp_set must be in 1..%d", l.LampSets)
	}
	if l.LampSets > 1 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("Using lamp set %d of %d for flux, candela, power and color values.", l.SelectedSet, l.LampSets))
	}
	for i := 1; i <= l.LampSets; i++ {
		count := r.integer("lamp count", -1_000_000, 1_000_000)
		name := r.text()
		flux := r.real("total luminous flux", 0, 1e15)
		cct := r.text()
		kelvins := r.color(strings.TrimSpace(strings.TrimSuffix(strings.ToUpper(cct), "K")), 1e6)
		cri := r.text()
		ra := r.color(cri, 100)
		w := r.real("system power", 0, 1e12)
		if r.err != nil {
			return PhotometryResult{}, r.err
		}
		if count == 0 || count < 0 && l.LampSets != 1 || flux == 0 || l.ConversionFactor == 0 {
			return PhotometryResult{}, fmt.Errorf("invalid LDT equipment or flux scaling in lamp set %d", i)
		}
		if i != l.SelectedSet {
			continue
		}
		l.LampType, l.CCTText, l.CRIText = name, cct, cri
		out.ColorTemperatureK, out.CRI = kelvins, ra
		if kelvins == nil || ra == nil {
			out.Warnings = append(out.Warnings, "Missing or nonnumeric lamp color data. Review the LDT color fields before using these ratings.")
		}
		if w > 0 {
			out.InputPowerW = &w
		}
		if count < 0 {
			out.PhotometryMode = "absolute"
			out.Provenance += "; " + absoluteLDTSupplement
			out.LampCount = -count
			l.DeclaredLuminaireFluxLM = &flux
		} else {
			out.PhotometryMode = "relative"
			out.LampCount = count
			out.DeclaredLampFluxLM = &flux
			out.Warnings = append(out.Warnings, "Declared LDT lamp flux is for the complete lamp set and excludes luminaire optical losses.")
		}
		out.CandelaMultiplier = l.ConversionFactor * flux / 1000
	}
	// Positions 27–29, direct ratios and full measured angle grid.
	for range 10 {
		r.real("direct ratio", 0, 1)
	}
	planes := make([]float64, mc)
	for i := range planes {
		planes[i] = r.real("C-plane angle", 0, 360)
	}
	out.VerticalAnglesDeg = make([]float64, ng)
	for i := range out.VerticalAnglesDeg {
		out.VerticalAnglesDeg[i] = r.real("gamma angle", 0, 180)
	}
	if r.err != nil {
		return PhotometryResult{}, r.err
	}
	if planes[0] != 0 || out.VerticalAnglesDeg[0] != 0 || !increasing(planes) || !increasing(out.VerticalAnglesDeg) {
		return PhotometryResult{}, fmt.Errorf("LDT angles must start at zero and increase strictly")
	}
	// Position 30. Preserve the sampled rows instead of inventing reflected
	// C-planes. Symmetry 3 begins at 270 degrees and wraps through zero.
	start, rows := 0, mc
	switch l.Symmetry {
	case 1:
		rows = 1
	case 2:
		rows = mc/2 + 1
	case 3:
		start, rows = 3*mc/4, mc/2+1
	case 4:
		rows = mc/4 + 1
	}
	if l.Symmetry == 2 && mc%2 != 0 || l.Symmetry >= 3 && mc%4 != 0 || rows > maxCandelaValues/ng {
		return PhotometryResult{}, fmt.Errorf("invalid LDT matrix dimensions for symmetry %d", l.Symmetry)
	}
	out.HorizontalAnglesDeg = make([]float64, rows)
	matrix := make([]float64, rows*ng)
	out.Candela = make([][]float64, rows)
	for i := range rows {
		out.HorizontalAnglesDeg[i] = planes[(start+i)%mc]
		out.Candela[i] = matrix[i*ng : (i+1)*ng]
		for j := range ng {
			value := r.real("intensity", 0, 1e100) * out.CandelaMultiplier
			if r.err != nil {
				return PhotometryResult{}, r.err
			}
			out.Candela[i][j] = value
		}
	}
	for r.Scan() {
		if strings.TrimSpace(r.Text()) != "" {
			return PhotometryResult{}, fmt.Errorf("unexpected data after LDT intensities")
		}
	}
	if r.Err() != nil {
		return PhotometryResult{}, r.Err()
	}
	return out, nil
}

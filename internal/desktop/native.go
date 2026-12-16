package desktop

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// NativeInput describes an isolated project built by the installed DIALux assemblies.
type NativeInput struct {
	STFPath          string             `json:"stf_path" jsonschema:"Existing STF containing explicit geometry and luminaire positions"`
	OutputPath       string             `json:"output_path" jsonschema:"New .evo output; existing files are never replaced"`
	LongitudeDegrees *float64           `json:"longitude_degrees" jsonschema:"User-supplied longitude in degrees, east positive"`
	LatitudeDegrees  *float64           `json:"latitude_degrees" jsonschema:"User-supplied latitude in degrees, north positive"`
	Location         string             `json:"location" jsonschema:"User-supplied project location label"`
	TimeZoneID       string             `json:"time_zone_id" jsonschema:"Windows time-zone ID, for example China Standard Time; never inferred"`
	LayoutPath       string             `json:"layout_path,omitempty" jsonschema:"JSON file with luminaires matching STF positions. Each has id, position_m and vertical-down aim_m. Supply photometry_id for multiple sources. Optional observers go here or in the tool input."`
	Photometry       []NativePhotometry `json:"photometry,omitempty" jsonschema:"Manufacturer IES or LDT sources for layout_path. Use this list or the legacy pair of IES paths, never both."`
	DownlightIESPath string             `json:"downlight_ies_path,omitempty" jsonschema:"Legacy IES source for 90 degree fixtures, used with spotlight_ies_path and layout_path"`
	SpotlightIESPath string             `json:"spotlight_ies_path,omitempty" jsonschema:"Legacy IES source for 36 degree fixtures, used with downlight_ies_path and layout_path"`
	Observers        []NativeObserver   `json:"observers,omitempty" jsonschema:"Directional UGR calculation points. Specify observers here or in layout_path, never both. Enable calculate for results."`
	Calculate        bool               `json:"calculate,omitempty" jsonschema:"Run native DIALux calculation. Requires layout_path and assigned photometry."`
}

type NativePhotometry struct {
	ID             string `json:"id" jsonschema:"Unique source ID referenced by luminaire photometry_id"`
	Path           string `json:"path" jsonschema:"Existing .ies or .ldt file. Relative paths resolve against project-root."`
	SHA256         string `json:"sha256,omitempty" jsonschema:"Optional expected SHA-256 of the source file as 64 hex digits"`
	LampDataLDT    string `json:"lamp_data_ldt,omitempty" jsonschema:"Optional matching manufacturer LDT for an IES source, providing declared lamp CRI and color temperature"`
	LampDataSHA256 string `json:"lamp_data_sha256,omitempty" jsonschema:"Optional expected SHA-256 of lamp_data_ldt as 64 hex digits"`
}

type NativeObserver struct {
	ID             string    `json:"id" jsonschema:"Unique observer name"`
	PositionM      []float64 `json:"position_m" jsonschema:"Three coordinates [x, y, eye height] in metres"`
	AzimuthStepDeg *int      `json:"azimuth_step_deg,omitempty" jsonschema:"Horizontal UGR azimuth increment in degrees. Integer divisor of 360 between 1 and 180. Default 90."`
}

// PrepareNative invokes the installed vendor's project, geometry, and calculation code.
func (d Desktop) PrepareNative(ctx context.Context, root string, in NativeInput) (map[string]any, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("native DIALux project creation and calculation require Windows and an installed DIALux build")
	}
	if in.LongitudeDegrees == nil || in.LatitudeDegrees == nil || math.IsNaN(*in.LongitudeDegrees) || math.IsNaN(*in.LatitudeDegrees) || math.IsInf(*in.LongitudeDegrees, 0) || math.IsInf(*in.LatitudeDegrees, 0) || math.Abs(*in.LongitudeDegrees) > 180 || math.Abs(*in.LatitudeDegrees) > 90 {
		return nil, errors.New("explicit finite longitude [-180,180] and latitude [-90,90] in degrees are required")
	}
	if strings.TrimSpace(in.Location) == "" || strings.TrimSpace(in.TimeZoneID) == "" {
		return nil, errors.New("location and Windows time_zone_id are required")
	}
	if err := in.resolveFiles(root); err != nil {
		return nil, err
	}
	return d.runNative(ctx, root, "prepare", []string{in.STFPath, in.OutputPath}, in)
}

// Resolve and validate all paths before starting the native process.
func (in *NativeInput) resolveFiles(root string) error {
	resolve := func(p, extension string, existing bool) (string, error) {
		if strings.TrimSpace(p) == "" {
			return "", errors.New("required native project file path is empty")
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		p, err := filepath.Abs(p)
		if err != nil {
			return "", err
		}
		if extension != "" && !strings.EqualFold(filepath.Ext(p), extension) {
			return "", fmt.Errorf("native project path must have extension %s", extension)
		}
		st, err := os.Stat(p)
		if existing {
			if err != nil {
				return "", err
			}
			if !st.Mode().IsRegular() {
				return "", errors.New("native project input must be a regular file")
			}
		} else if err == nil {
			return "", errors.New("native output already exists; choose a new output_path")
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return p, nil
	}
	var err error
	in.STFPath, err = resolve(in.STFPath, ".stf", true)
	if err != nil {
		return err
	}
	in.OutputPath, err = resolve(in.OutputPath, ".evo", false)
	if err != nil {
		return err
	}
	legacy := in.DownlightIESPath != "" || in.SpotlightIESPath != ""
	if legacy && len(in.Photometry) != 0 {
		return errors.New("photometry cannot be combined with downlight_ies_path or spotlight_ies_path")
	}
	if legacy || len(in.Photometry) != 0 || in.LayoutPath != "" || in.Calculate {
		if in.LayoutPath, err = resolve(in.LayoutPath, ".json", true); err != nil {
			return fmt.Errorf("layout_path: %w", err)
		}
		if len(in.Photometry) == 0 {
			if in.DownlightIESPath == "" || in.SpotlightIESPath == "" {
				return errors.New("supply photometry or both downlight_ies_path and spotlight_ies_path")
			}
			if in.DownlightIESPath, err = resolve(in.DownlightIESPath, ".ies", true); err != nil {
				return fmt.Errorf("downlight_ies_path: %w", err)
			}
			if in.SpotlightIESPath, err = resolve(in.SpotlightIESPath, ".ies", true); err != nil {
				return fmt.Errorf("spotlight_ies_path: %w", err)
			}
		}
	}
	ids := make(map[string]bool)
	in.Photometry = slices.Clone(in.Photometry)
	for i := range in.Photometry {
		source := &in.Photometry[i]
		if !validNativeID(source.ID) || ids[source.ID] {
			return fmt.Errorf("photometry[%d].id must be unique, nonempty and have no surrounding whitespace", i)
		}
		ids[source.ID] = true
		ext := strings.ToLower(filepath.Ext(source.Path))
		if ext != ".ies" && ext != ".ldt" {
			return fmt.Errorf("photometry[%d].path must be .ies or .ldt", i)
		}
		if source.Path, err = resolve(source.Path, ext, true); err != nil {
			return fmt.Errorf("photometry[%d].path: %w", i, err)
		}
		if source.LampDataLDT != "" {
			if ext != ".ies" {
				return fmt.Errorf("photometry[%d].lamp_data_ldt is only valid with an IES source", i)
			}
			if source.LampDataLDT, err = resolve(source.LampDataLDT, ".ldt", true); err != nil {
				return fmt.Errorf("photometry[%d].lamp_data_ldt: %w", i, err)
			}
		} else if source.LampDataSHA256 != "" {
			return fmt.Errorf("photometry[%d].lamp_data_sha256 requires lamp_data_ldt", i)
		}
		if !validOptionalDigest(source.SHA256) || !validOptionalDigest(source.LampDataSHA256) {
			return fmt.Errorf("photometry[%d] SHA-256 digests must be 64 hexadecimal digits", i)
		}
	}
	if in.LayoutPath != "" && (len(in.Observers) > 0 || len(ids) > 0) {
		if err := in.checkLayout(ids); err != nil {
			return err
		}
	}
	return validateNativeObservers(in.Observers)
}

func validOptionalDigest(s string) bool {
	if s == "" {
		return true
	}
	_, err := hex.DecodeString(s)
	return len(s) == 64 && err == nil
}

func validNativeID(s string) bool {
	return s != "" && strings.TrimSpace(s) == s
}

func (in NativeInput) checkLayout(ids map[string]bool) error {
	var layout struct {
		Observers  []NativeObserver `json:"observers"`
		Luminaires []struct {
			PhotometryID string `json:"photometry_id"`
		} `json:"luminaires"`
	}
	data, err := os.ReadFile(in.LayoutPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &layout); err != nil {
		return fmt.Errorf("layout_path: %w", err)
	}
	if len(in.Observers) > 0 && len(layout.Observers) > 0 {
		return errors.New("supply observers in the tool input or the layout, not both")
	}
	if len(ids) > 0 {
		for i, lum := range layout.Luminaires {
			if lum.PhotometryID == "" && len(ids) == 1 {
				continue
			}
			if !ids[lum.PhotometryID] {
				return fmt.Errorf("layout luminaires[%d].photometry_id must identify a supplied source", i)
			}
		}
	}
	return validateNativeObservers(layout.Observers)
}

func validateNativeObservers(observers []NativeObserver) error {
	seen := make(map[string]bool)
	for i, o := range observers {
		if !validNativeID(o.ID) || seen[o.ID] {
			return fmt.Errorf("observers[%d].id must be unique, nonempty and have no surrounding whitespace", i)
		}
		seen[o.ID] = true
		if len(o.PositionM) != 3 {
			return fmt.Errorf("observers[%d].position_m needs three coordinates", i)
		}
		for _, x := range o.PositionM {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return fmt.Errorf("observers[%d].position_m needs finite coordinates", i)
			}
		}
		if s := o.AzimuthStepDeg; s != nil && (*s < 1 || *s > 180 || 360%*s != 0) {
			return fmt.Errorf("observers[%d].azimuth_step_deg must divide 360 and be between 1 and 180", i)
		}
	}
	return nil
}

// ReadNative loads an EVO archive with the vendor's own model and geometry loaders.
func (d Desktop) ReadNative(ctx context.Context, root, path string) (map[string]any, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("native DIALux project reading requires Windows")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".evo") {
		return nil, errors.New("native project reading accepts only .evo archives")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("native project input must be a regular file")
	}
	return d.runNative(ctx, root, "inspect", []string{path}, nil)
}

func (d Desktop) runNative(ctx context.Context, root, operation string, paths []string, in any) (map[string]any, error) {
	exe := d.executable()
	if exe == "" {
		return nil, errors.New("DIALux installation was not found; configure --dialux-path")
	}
	helper := filepath.Join(root, "bin", "dialux-native", "DialuxNativeHost.dll")
	if _, err := os.Stat(helper); err != nil {
		return nil, fmt.Errorf("build native/DialuxNativeHost.csproj with scripts/build.ps1 into bin/dialux-native: %w", err)
	}
	work, err := os.MkdirTemp("", "dialux-mcp-native-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	input, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	args := append([]string{helper, operation, filepath.Dir(exe), filepath.Join(work, "project")}, paths...)
	cmd := exec.CommandContext(ctx, "dotnet", args...)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("native DIALux operation failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decoding native DIALux readback: %w", err)
	}
	out["execution_context"] = "isolated_vendor_host"
	out["uses_current_desktop_instance"] = false
	return out, nil
}

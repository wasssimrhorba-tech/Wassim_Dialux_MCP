package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// NativeInput describes an isolated project built by the installed DIALux assemblies.
type NativeInput struct {
	STFPath          string   `json:"stf_path" jsonschema:"Existing STF containing explicit geometry and luminaire positions"`
	OutputPath       string   `json:"output_path" jsonschema:"New .evo output; existing files are never replaced"`
	LongitudeDegrees *float64 `json:"longitude_degrees" jsonschema:"User-supplied longitude in degrees, east positive"`
	LatitudeDegrees  *float64 `json:"latitude_degrees" jsonschema:"User-supplied latitude in degrees, north positive"`
	Location         string   `json:"location" jsonschema:"User-supplied project location label"`
	TimeZoneID       string   `json:"time_zone_id" jsonschema:"Windows time-zone ID, for example China Standard Time; never inferred"`
	LayoutPath       string   `json:"layout_path,omitempty" jsonschema:"Explicit original-layout JSON for the verified two-type photometry assignment path"`
	DownlightIESPath string   `json:"downlight_ies_path,omitempty"`
	SpotlightIESPath string   `json:"spotlight_ies_path,omitempty"`
	Calculate        bool     `json:"calculate,omitempty" jsonschema:"Execute DIALux native calculation after assigning all photometry; requires all three photometry inputs"`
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
		return nil, err
	}
	in.OutputPath, err = resolve(in.OutputPath, ".evo", false)
	if err != nil {
		return nil, err
	}
	photometry := in.LayoutPath != "" || in.DownlightIESPath != "" || in.SpotlightIESPath != ""
	if photometry || in.Calculate {
		for _, input := range []struct {
			path *string
			ext  string
		}{{&in.LayoutPath, ".json"}, {&in.DownlightIESPath, ".ies"}, {&in.SpotlightIESPath, ".ies"}} {
			*input.path, err = resolve(*input.path, input.ext, true)
			if err != nil {
				return nil, err
			}
		}
	}
	return d.runNative(ctx, root, "prepare", []string{in.STFPath, in.OutputPath}, in)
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

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// NativeRenderInput selects original DIALux view, texture and screenshot APIs.
type NativeRenderInput struct {
	Path                  string `json:"path" jsonschema:"Saved EVO project containing the native model and calculation results"`
	OutputPath            string `json:"output_path" jsonschema:"New PNG destination; existing files are never overwritten"`
	Width                 int    `json:"width,omitempty" jsonschema:"Image width 64..8192; defaults to 1600"`
	Height                int    `json:"height,omitempty" jsonschema:"Image height 64..8192; defaults to 1000. Maximum 32 million pixels"`
	ViewType              string `json:"view_type,omitempty" jsonschema:"Original DIALux ViewType name; default Renderer. FloorPlan provides native plan geometry"`
	ViewMode              string `json:"view_mode,omitempty" jsonschema:"Original DIALux ViewMode name; default Solid for Renderer and Wireframe otherwise"`
	ContextID             *int64 `json:"context_id,omitempty" jsonschema:"Actual native spatial structure ID; default first room"`
	LightSceneID          *int64 `json:"light_scene_id,omitempty" jsonschema:"Actual native light scene ID; default populated scene"`
	FalseColors           bool   `json:"false_colors,omitempty" jsonschema:"Use original calculated false-color shading; requires Renderer, Solid and calculated light textures"`
	FalseColorType        string `json:"false_color_type,omitempty" jsonschema:"Illuminance (lx) or Luminance (cd/m2); default Illuminance"`
	Interpolation         string `json:"interpolation,omitempty" jsonschema:"Original shader palette interpolation: Smooth or Stepped"`
	LightTextures         *bool  `json:"light_textures,omitempty" jsonschema:"Generate original native light textures from saved results; defaults true for solid Renderer. Explicit false renders geometry only"`
	TextureTimeoutSeconds int    `json:"texture_timeout_seconds,omitempty" jsonschema:"Native light-texture deadline 1..180 seconds; default 120"`
}

func (d Desktop) RenderNative(ctx context.Context, root string, in NativeRenderInput) (map[string]any, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("native DIALux rendering requires Windows")
	}
	for _, field := range []struct {
		value     *string
		extension string
		existing  bool
	}{
		{&in.Path, ".evo", true}, {&in.OutputPath, ".png", false},
	} {
		if strings.TrimSpace(*field.value) == "" || !strings.EqualFold(filepath.Ext(*field.value), field.extension) {
			return nil, fmt.Errorf("native render input/output must be nonempty %s paths", field.extension)
		}
		if !filepath.IsAbs(*field.value) {
			*field.value = filepath.Join(root, *field.value)
		}
		path, err := filepath.Abs(*field.value)
		if err != nil {
			return nil, err
		}
		*field.value = path
		st, err := os.Stat(path)
		if field.existing {
			if err != nil {
				return nil, err
			}
			if !st.Mode().IsRegular() {
				return nil, errors.New("native render input must be a regular EVO file")
			}
		} else if err == nil {
			return nil, errors.New("native screenshot output exists; choose a new output_path")
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if in.Width == 0 {
		in.Width = 1600
	}
	if in.Height == 0 {
		in.Height = 1000
	}
	if in.Width < 64 || in.Width > 8192 || in.Height < 64 || in.Height > 8192 || int64(in.Width)*int64(in.Height) > 32_000_000 {
		return nil, errors.New("native screenshot dimensions must be 64..8192 with at most 32 million pixels")
	}
	if in.TextureTimeoutSeconds < 0 || in.TextureTimeoutSeconds > 180 {
		return nil, errors.New("texture_timeout_seconds must be 1..180 or omitted")
	}
	options := map[string]any{"width": in.Width, "height": in.Height, "false_colors": in.FalseColors}
	for key, value := range map[string]string{"view_type": in.ViewType, "view_mode": in.ViewMode, "false_color_type": in.FalseColorType, "interpolation": in.Interpolation} {
		if value != "" {
			options[key] = value
		}
	}
	if in.ContextID != nil {
		options["context_id"] = *in.ContextID
	}
	if in.LightSceneID != nil {
		options["light_scene_id"] = *in.LightSceneID
	}
	if in.LightTextures != nil {
		options["light_textures"] = *in.LightTextures
	}
	if in.TextureTimeoutSeconds != 0 {
		options["texture_timeout_seconds"] = in.TextureTimeoutSeconds
	}
	return d.runNative(ctx, root, "render", []string{in.Path, in.OutputPath}, options)
}

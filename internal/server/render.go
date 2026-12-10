package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addNativeRenderTool(s *mcp.Server, cfg Config) {
	no := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_render_native",
		Description: "Export an original DIALux PNG by invoking installed native view/camera/light-texture/shader APIs and IView.MakeScreenshot. Loads a saved EVO in an isolated native host; no UI Automation, mouse, keyboard, desktop capture, custom heatmap or image repainting. Calculated false colors require native saved results and original light-texture generation. Illuminance is lx; luminance is cd/m2. The returned image is original vendor output without an added legend. Metadata identifies renderer, palette, view and actual context. Source project is not modified; output must be new.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in desktop.NativeRenderInput) (*mcp.CallToolResult, map[string]any, error) {
		out, err := (desktop.Desktop{Executable: cfg.DIALuxPath}).RenderNative(ctx, cfg.Root, in)
		if err != nil {
			return nil, nil, err
		}
		path, ok := out["output_path"].(string)
		if !ok {
			return nil, nil, fmt.Errorf("DIALux returned no native screenshot path")
		}
		image, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		metadata, err := json.Marshal(out)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.TextContent{Text: string(metadata)},
			&mcp.ImageContent{MIMEType: "image/png", Data: image},
		}}, out, nil
	})
}

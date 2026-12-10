package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addNativeSessionTools(s *mcp.Server, cfg Config) {
	no, yes := false, true
	app := desktop.Desktop{Executable: cfg.DIALuxPath}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_session_start",
		Description: "Launch the actual installed evo executable with a process-local .NET startup hook and an internal API pipe. Optional path opens an existing EVO. Returns the actual PID and original registered modules. All later calls execute on this real application's dispatcher and operate its real modules/model; prior desktop instances are preserved. No UI Automation, clicks, mouse, keyboard, global hooks or vendor binary modification.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		Path                  string `json:"path,omitempty" jsonschema:"Optional existing EVO project; omit to start an empty actual application session"`
		StartupTimeoutSeconds int    `json:"startup_timeout_seconds,omitempty" jsonschema:"Startup readiness deadline, 1 to 240 seconds; defaults to 120"`
	}) (*mcp.CallToolResult, map[string]any, error) {
		out, err := app.StartNativeSession(ctx, cfg.Root, in.Path, in.StartupTimeoutSeconds)
		return nil, out, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_session_call",
		Description: "Call original internal APIs inside a real evo session. Use ping/status for actual roots, describe for member signatures, get/set for real members, invoke for real native methods, construct for original types, screenshot for original IView.MakeScreenshot, export_report for original DIALux report creation and Stimulsoft PDF export. Select ambiguous overloads with parameter_types. Pass native object refs as {\"$ref\":\"@1\"}; follow returned refs for inspection. transaction=true uses the original project transaction. A returned Task is a handle with actual state, never proof of completion. Native calculation and report entitlement checks remain authoritative. No custom solver, heatmap, PDF layout, UIA or input synthesis. Explicit mutation calls can change the target project; save through original APIs before closing.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no},
	}, func(ctx context.Context, req *mcp.CallToolRequest, in desktop.NativeSessionCall) (*mcp.CallToolResult, map[string]any, error) {
		if in.Operation == "set" {
			var supplied struct {
				Value json.RawMessage `json:"value"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &supplied); err != nil {
				return nil, nil, err
			}
			if supplied.Value == nil {
				return nil, nil, errors.New("set requires an explicit value; use null only when clearing a nullable native member")
			}
		}
		out, err := app.CallNativeSession(ctx, cfg.Root, in)
		if err != nil {
			return nil, nil, err
		}
		if in.Operation != "screenshot" {
			return nil, out, nil
		}
		result, _ := out["result"].(map[string]any)
		path, _ := result["output_path"].(string)
		image, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		metadata, err := json.Marshal(out)
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(metadata)}, &mcp.ImageContent{MIMEType: "image/png", Data: image}}}, out, nil
	})
}

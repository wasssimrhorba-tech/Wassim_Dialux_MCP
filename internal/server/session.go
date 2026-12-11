package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"

	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var officeProfileReference = regexp.MustCompile(`^34\.[0-9]+(\.[0-9]+)?$`)

type roomProfileInput struct {
	PID              int    `json:"pid" jsonschema:"PID returned by dialux_session_start"`
	RoomID           int64  `json:"room_id" jsonschema:"Positive native room ID from dialux_project_snapshot"`
	ProfileReference string `json:"profile_reference" jsonschema:"Exact installed EN 12464-1:2021 office profile reference, such as 34.5.1"`
	TimeoutSeconds   int    `json:"timeout_seconds,omitempty" jsonschema:"IPC deadline in seconds, 1 to 240. Defaults to 30. Timeout does not undo a native operation"`
}

func addRoomProfile(s *mcp.Server, cfg Config) {
	app := desktop.Desktop{Executable: cfg.DIALuxPath}
	no, yes := false, true
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_set_room_profile",
		Description: "Apply an installed EN 12464-1:2021 office utilisation profile to one room in a live DIALux evo 14.1 project. Use the native room ID from dialux_project_snapshot. Reads back the actual applied profile, effective workplane criteria and calculation-state flags. Applying a new profile changes the project; use a working copy and verify a fresh calculation before exporting. The operation does not calculate, save, or establish compliance.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &yes, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input roomProfileInput) (*mcp.CallToolResult, map[string]any, error) {
		if input.RoomID <= 0 {
			return nil, nil, errors.New("room_id must be a positive native room ID")
		}
		if !officeProfileReference.MatchString(input.ProfileReference) {
			return nil, nil, errors.New("profile_reference must be an exact EN 12464-1:2021 office row number, such as 34.5.1")
		}
		timeout := input.TimeoutSeconds
		if timeout == 0 {
			timeout = 30
		}
		out, err := app.CallNativeSession(ctx, cfg.Root, desktop.NativeSessionCall{
			PID: input.PID, Operation: "set_room_profile", RoomID: input.RoomID,
			ProfileReference: input.ProfileReference, TimeoutSeconds: timeout,
		})
		return nil, out, err
	})
}

func addNativeSessionTools(s *mcp.Server, cfg Config) {
	no, yes := false, true
	app := desktop.Desktop{Executable: cfg.DIALuxPath}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_show_room_results",
		Description: "Show one room and expand its calculated workplane in the live DIALux evo 14.1 results monitor. Returns native average illuminance and uniformity for the active lighting scene. Changes the view only and requires current native results.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &no, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		PID    int   `json:"pid" jsonschema:"PID returned by dialux_session_start"`
		RoomID int64 `json:"room_id" jsonschema:"Native room ID from dialux_project_snapshot"`
	}) (*mcp.CallToolResult, map[string]any, error) {
		if in.RoomID < 1 {
			return nil, nil, errors.New("room_id must be a positive native room ID")
		}
		out, err := app.CallNativeSession(ctx, cfg.Root, desktop.NativeSessionCall{
			PID: in.PID, Operation: "show_room_results", RoomID: in.RoomID, TimeoutSeconds: 20,
		})
		return nil, out, err
	})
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

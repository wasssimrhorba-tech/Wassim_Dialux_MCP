package server

import (
	"context"
	"fmt"

	"github.com/FaintGhost/go-dialux-mcp/internal/desktop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type projectSnapshotInput struct {
	PID            int  `json:"pid" jsonschema:"PID returned by dialux_session_start. Requires a dedicated bridge session"`
	Offset         int  `json:"offset,omitempty" jsonschema:"Zero-based index shared by the independently sorted room and luminaire lists; use next_offset"`
	Limit          *int `json:"limit,omitempty" jsonschema:"Maximum records per list, 1 to 200. Defaults to 50"`
	TimeoutSeconds int  `json:"timeout_seconds,omitempty" jsonschema:"IPC deadline in seconds; defaults to 15"`
}

func addProjectSnapshot(s *mcp.Server, cfg Config) {
	app := desktop.Desktop{Executable: cfg.DIALuxPath}
	no := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_project_snapshot",
		Description: "Read the current original DIALux project, room and luminaire inventory, and active calculation status in one bridge request. Returns stable ID-sorted pages of geometry and installed product identifiers. Does not calculate, assign rooms by proximity, extract numerical results or establish coverage. Requires tested evo 14.1 assembly 5.14.1.2.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &no, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input projectSnapshotInput) (*mcp.CallToolResult, map[string]any, error) {
		if input.Offset < 0 || input.Offset > 2147483647 {
			return nil, nil, fmt.Errorf("offset must be from 0 to 2147483647")
		}
		limit := 50
		if input.Limit != nil {
			limit = *input.Limit
		}
		if limit < 1 || limit > 200 {
			return nil, nil, fmt.Errorf("limit must be from 1 to 200")
		}
		timeout := input.TimeoutSeconds
		if timeout == 0 {
			timeout = 15
		}
		out, err := app.CallNativeSession(ctx, cfg.Root, desktop.NativeSessionCall{
			PID: input.PID, Operation: "project_snapshot", SnapshotOffset: input.Offset, SnapshotLimit: limit, TimeoutSeconds: timeout,
		})
		return nil, out, err
	})
}

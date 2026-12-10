package server

import (
	"context"

	"github.com/FaintGhost/go-dialux-mcp/internal/autonomy"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addAutonomyTools(s *mcp.Server) {
	no := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dialux_check_reuse",
		Description: "Fingerprint a saved EVO and its exact reviewed lighting calculation basis, or assess reuse of a prior scoped QA-passing result by comparing basis, result archive and QA record hashes. Reads local files only. Does not launch, calculate or modify DIALux.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &no, OpenWorldHint: &no},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in autonomy.ReuseRequest) (*mcp.CallToolResult, autonomy.ReuseDecision, error) {
		out, err := autonomy.CheckReuse(ctx, in)
		return nil, out, err
	})
	native(s, "dialux_rank_candidates", "Rank already calculated and scoped-QA-passing candidates by documented installed power. Requires a shared design basis digest and explicit candidate cap. Does not run calculations, verify submitted results, edit a project or accept a design.", true, autonomy.RankCandidates)
	native(s, "dialux_validate_brief", "Validate declared project, engineering, calculation and approval evidence before advancing to inventory, design, calculate, optimize or release. Returns all stage blockers with JSON Pointers. Each gate validates the supplied records and makes no file, model or result changes.", true, autonomy.Validate)
}

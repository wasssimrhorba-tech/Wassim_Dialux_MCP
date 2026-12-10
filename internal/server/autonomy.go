package server

import (
	"github.com/FaintGhost/go-dialux-mcp/internal/autonomy"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addAutonomyTools(s *mcp.Server) {
	native(s, "dialux_rank_candidates", "Rank already calculated and scoped-QA-passing candidates by documented installed power. Requires a shared design basis digest and explicit candidate cap. Does not run calculations, verify submitted results, edit a project or accept a design.", true, autonomy.RankCandidates)
	native(s, "dialux_validate_brief", "Validate declared project, engineering, calculation and approval evidence before advancing to inventory, design, calculate, optimize or release. Returns all stage blockers with JSON Pointers. Each gate validates the supplied records and makes no file, model or result changes.", true, autonomy.Validate)
}

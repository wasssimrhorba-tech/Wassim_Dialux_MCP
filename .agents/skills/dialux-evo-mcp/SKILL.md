---
name: dialux-evo-mcp
description: Plan, audit, calculate, optimize, or document indoor lighting projects with the local DIALux evo MCP using DWG, DXF, PDF, IES, STF, or EVO evidence. Use for native DIALux work, checking lighting requirements, or deciding what project inputs are missing. For a generic lighting question, use the applicable sources without opening a native session.
---

# DIALux evo MCP

For local IES/LDT assignments, manufacturer CRI and native observer UGR, use [the installed extension guide](../../../INTEGRATION.md). Verify the saved margins, color data and all requested directions.

Start at [the autonomy index](../../../docs/autonomy/index.md). Read [the workflow](../../../docs/autonomy/workflow.md) for the requested stage and [the engineering rules](../../../docs/autonomy/engineering.md) before comparing criteria. Use [runtime and recovery](../../../docs/autonomy/runtime.md) when making native calls. In this skill, a calculation means original DIALux output with an identified scene and surface.

1. Inventory the authorized inputs first. Identify the latest corresponding DWG/EVO/results, check revision and calculation coverage, and combine missing information into one request. Prefer read-only evidence before opening a new project.
2. Capture the actual MCP tools and version once for the session. When offered, use `dialux_validate_brief` for the intended stage and `dialux_project_snapshot` to inventory a dedicated live session. A stage validator checks the supplied records, while native results establish what happened.
3. Confirm scale from a known dimension and relate rooms, levels, origins and surfaces before design. Bind each required metric and photometry input to its source. For an approved EN 12464-1:2021 office profile change in a live project, use the room ID from the working copy's snapshot with `dialux_set_room_profile` and check the returned profile and calculation basis. Keep estimates and alternatives separate from the approved design.
4. Read [calculation evidence](../../../docs/autonomy/result-evidence.md) before reusing results. Reuse eligible evidence for the requested scope before opening or recalculating the project. When a fresh native run is required, use a copy and confirm actual completion and result coverage. Treat independently calculated rooms as a separate scope from a whole project.
5. Optimize only within a stated budget and approved bounds. Keep a recoverable best candidate. Read the resulting model back and check the specific surfaces and criteria. Use `dialux_rank_candidates` for already calculated, QA-passing variants on the same design basis when the objective is installed power.
6. Record native evidence and operator decisions at the boundary between calculation and release. Export to new paths. Check the PDF's room coverage, calculation evidence, plotted scales, and revision. Report missing coverage and uncertain data. Route formal compliance and external issuance through human review.

If the required tool is missing, the native build changed, recovery is ambiguous, or a required evidence gate fails, stop that branch and continue independent evidence work. For native tool contracts rely on runtime schema and observed DIALux behavior. [Standards and source hierarchy](../../../docs/autonomy/sources.md) explains where to confirm document editions and what may be reused.

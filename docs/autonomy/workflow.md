# Project workflow

Use the smallest stage that answers the request. Compute identity from input hashes, revisions and runtime contracts. Reuse the last verified snapshot or export when those identities and the needed scene/surface are unchanged. A stage advances only when its own inputs are supported. When `dialux_validate_brief` is listed, validate the [project brief](../../internal/autonomy/schemas/project-brief.schema.json) for `inventory`, `design`, `calculate`, `optimize`, or `release` before dependent actions. Address its blockers in one batch. A structurally valid brief can still lack evidence to advance. Calculation and optimization checks both require a human approval record for the relevant action and current scope revision. Release also binds the review to the reviewed result digest.

| Stage | Work | Gate and evidence |
| --- | --- | --- |
| Inventory | Read authorized CAD, project, photometry and reports. Identify imported vs planned spaces and a matching revision. | Record full paths, hashes, revision, coverage and missing information. No geometry or compliance claims from labels alone. |
| Design | Validate scaled geometry, rooms, actual task surfaces and approved requirements. Estimate or propose layouts within project constraints. | Sourced units, known dimension, origin, topology, ceiling/mounting heights and reflectance. Exact design basis and user-approved assumptions where needed. |
| Calculate | Bind the correct products, scenes and settings. Compute in a copy with original DIALux. | Compatible runtime, appropriate scope, maintenance factor, photometry and actual native completion. Verify that each requested surface has results. |
| Optimize | Iterate variants under an explicit budget, movement/product constraints and objective. | Keep all approved inputs fixed except named changes. Compare identical scene/surface/quality settings. Keep an original and a recoverable best candidate. |
| Release | Review results, provenance, missing coverage and presentation. Export and check new deliverables. | Independent engineering review for claims. Explicit authority for external issuance. |

## Existing model or calculation

1. Search the named project locations for the latest matching EVO, DWG and report. Compare room labels, geometry, fixtures, scene and timestamps. A PDF can belong to an alternate proposal. It does not qualify the current model by filename alone.
2. Use the isolated archive reader when it opens the file cleanly. If an older or more complex archive fails, record the failure. When justified, try the original DIALux desktop on a copy and inspect that separate session. If offered, use the read-only project snapshot for the live inventory. Page remaining rooms or fixtures only when needed.
3. When falling back to supplied reports, cite the exact report revision and pages, plus room, scene, surface and whether glare is tabular. Keep a comparison conditional if the room's activity or calculation surface is uncertain. A new export from an opened file can lack the old results, so check the pages.
4. Compare known values against matched project requirements. If some areas appear only in the DWG, mark them outside calculation coverage and identify exact missing geometry, model or results. Do not imply a whole-floor audit from sampled spaces.

## New DWG, PDF or IFC inputs

1. Prefer native DXF over an avoidable reconversion and retain the original DWG revision. Inspect units and one independent known dimension before reconstructing rooms. Keep PDF extracted text/graphics as source evidence until geometry is calibrated against separate evidence.
2. Validate one coordinated reference system across BIM inputs. DIALux evo 14.1 supports combining multiple IFC models using a shared basis in the desktop product. The MCP does not expose a qualified automated IFC import tool on that claim alone. If needed, use a verified manual import, then inspect the saved EVO.
3. For STF, pass explicit geometry, dimension, workplane, maintenance and reflectance data. Verify imported room names, dimensions, elevations, openings and surfaces in DIALux. Check discrepancies before investing in a fixture layout.
4. Use the lumen method to size a first design and create a grid only where appropriate. Verify exact product files, luminous dimensions, flux/power variants and orientation before native placement. Use the isolated helper only for its documented two-type vertical-down assignment; larger design scope needs a separately qualified path or manual setup.

## Calculation, optimization and export

- Preflight for the intended stage and preserve source hashes and a verified working copy. Record build, tool contract hash, scene, surfaces, luminaire references and settings. Use `dialux_project_snapshot` when listed to reduce repeated calls.
- Run only the intended calculation. Inspect observed native task state and result coverage. Use room-by-room for iteration when its no-interroom-light assumption applies. Use a full-project run when cross-room light matters or the deliverable requires it.
- For optimization, state an objective and maximum candidate count and runtime before the first variant. Record baseline metrics, permitted moves, approved fixture variants and stop conditions. For example, minimize modeled connected power among candidates that meet the same approved criteria and mounting constraints. A failed or inconclusive candidate cannot displace a verified one. Calculate each distinct candidate once and reuse a prior result only when input hash, runtime and scope match. When the objective is installed watts, call `dialux_rank_candidates` after checking the candidate and baseline evidence. Bind the common criteria, permitted changes, calculation scope and runtime contract to one design-basis digest. Supply the actual scoped QA status and result record digest for each evaluated variant. Use the ranked IDs to prepare a review, with the exact model and evidence for any recommendation. Stop when the budget is reached, progress stalls under the agreed criterion, or engine state is uncertain.
- Use new output filenames and the original DIALux calculation renderer/report exporter where requested. Report an explicit scope, source links, room/scene coverage, differences from the evaluated design basis, and engineering items still unverified. Render/check the report and verify the native appendix contains the expected pages.

## Audit record

For each action save event ID/time, stage, relevant input revision hashes, tool and runtime version, execution context, PID if applicable, parameters or a local artifact reference, state before/after, evidence path/hash, result status and any exception. Attach issued artifact hashes and the decision evidence for review. Give individual events enough context to distinguish an accepted method from a completed result. Use relative project paths in sharable reports when practical; keep private raw files and caches in the authorized working area.

A user request may authorize creating a disposable project and an internal report. It does not establish consent to overwrite a source, issue a signed compliance claim, publish externally or act for a designer. When blocked, continue independent read-only tasks and give the exact evidence needed for the next dependent stage.

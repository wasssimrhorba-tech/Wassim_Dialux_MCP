# Runtime architecture and recovery

The MCP CLI serves MCP over stdio. Go tools register in `internal/server`; geometry, DXF conversion, PDFium inspection and criteria logic live in `internal/{cad,dxf,pdfdoc,design,lighting}`. The Go desktop adapter launches the isolated .NET helper from `native/`, or a dedicated DIALux process with a startup hook and current-user named pipe from `native-session/`. The bridge dispatches work on the original application's WPF dispatcher. It uses private interfaces and normal DIALux entitlements.

## Bootstrap and routing

Pin Windows x64, .NET 8 and the target DIALux assembly build. This checkout's verified local target is `5.14.1.2`. Upstream documentation can describe an older target. Use the deployed executable's `tools/list`, resolved project root, tool schema hash and installation version. Capture paginated tool schema once per binary/contract change, and compare the stable snapshot before promoting a build. An agent must never infer nested request shapes from a report or from host-facing tool metadata.

From the repository, verify the current deployment against [the checked-in baseline](mcp-contract.baseline.json):

```powershell
pwsh -NoProfile -File scripts/check-mcp-contract.ps1 -Mode Verify
```

For a staged build, capture to a separate candidate file and compare before updating the baseline. Use the explicit executable and project root whenever the MCP is launched from another installation. For a non-default DIALux installation, supply `-DIALuxPath` to match the runner configuration. The probe is read-only and does not intercept native mutation calls. [Capability registry](capabilities.json) and [compatibility policy](compatibility.json) describe their coverage.

| Operation | Preferred route | Boundary |
| --- | --- | --- |
| CAD/PDF and available measurements | `dialux_read_plan`, `dialux_read_export`, `dialux_inspect_pdf` | DWG needs ODA. PDF pixels or text do not provide independent scale. CAD export coverage depends on which fields DIALux exported. |
| IES/layout/estimates | Go photometry, layout and estimate tools | IES inspection accepts LM-63-2002. Do not infer LDT, a newer IES revision, or arbitrary aiming support from generic DIALux product capabilities. |
| Isolated native workflow | `dialux_prepare_native`, `dialux_read_native`, `dialux_render_native` | Scoped IES assignment and native archive/render behavior. No automatic access to open desktop projects; a successful fixture does not establish every archive's compatibility. |
| Live model and native export | `dialux_session_start`; `dialux_project_snapshot` when listed; `dialux_session_call` | Only a dedicated process launched by the MCP; retain the returned PID. Use inventory paging if needed and explicit method signatures for lower-level calls. Screenshot/report lifecycle and licensing remain separate. |
| Room utilisation profile | `dialux_set_room_profile` | Use the dedicated session PID and the room object ID from its snapshot. The project must be ready with the European EN 12464-1:2021 template already active. The tool selects the exact office reference from the installed catalog once any running calculation has finished. |
| Result reuse | [Calculation evidence workflow](result-evidence.md) | Compare exact scoped, already verified inputs and artifact digests before considering a repeat native run. Native status alone establishes availability. |
| Standards evidence | `dialux_check_results`, supported profiles, or supported PDF lookup | A known standard family is not a built-in set of every requirement. Match edition, scene and surface. |

For a dedicated session with a loaded project, start with `dialux_project_snapshot` using its returned `pid`. The live snapshot combines identity, calculation state and bounded ID-sorted lists of rooms and luminaires. If `next_offset` is present, use it only while the same project remains stable. Page offsets apply independently to both lists and parent IDs are hierarchy evidence, not a room assignment. `active_calculation_type_has_results` is a readiness signal; it supplies neither grid values nor full-project coverage. Verify requested results through native evidence or a matching export.

After assigning a profile, verify the room and returned criteria, then inspect result freshness for the intended scene and calculation surface. A result can still be present from the previous profile. Review any workplane or maintenance changes and complete the normal calculation and report checks before relying on the new targets. A timed-out assignment has an unknown outcome until the live model is inspected.

Do not assume native invocation is an unrestricted or universal API. `describe`, roots and exact signatures are useful for qualification. They do not prove method safety or correct ordering. `transaction: true` is for supported synchronous project mutations. Inspect asynchronous state separately.

## Failure classification

| Observed condition | Next action |
| --- | --- |
| Contract or version drift | Capture deltas. Stop dependent writes and do read-only checks. Requalify affected paths with one disposable targeted regression. |
| Stalled startup | Inspect actual PID, startup diagnostics and dependency paths first. `dialux_session_start` accepts `startup_timeout_seconds` (120 by default, up to 240). A timeout leaves that test process observable. Local evo needs `PROCESSOR_ARCHITECTURE` when the parent launch environment omits it. Keep the workaround process-local to the MCP/native child. Do not modify protected vendor assemblies. |
| Native helper cannot load a legacy EVO | Record its error. If authorized, try opening a copy with the full desktop DIALux in a new bridged session. Capture native model and reported result state separately. |
| Asynchronous native timeout | The action may still run. Check native state and destination. Never retry a mutation solely because a response timed out. If uncertain, stop and preserve evidence. |
| Recorded results no longer match | Inspect changed inputs, engine, contract, requested scope and artifact digests. Mark that result stale for the requested use and rerun the calculate gate when a fresh result is required. |
| Empty result export | Check active scene, native completion, calculation scope and selected report pages. Verify every required room/surface in the resulting report. Recalculate only on the intended copy and with adequate inputs. |
| Numeric drift between manual and MCP results | Compare input revisions, photometry, settings, room mode, task surfaces and native versions. Keep both artifacts and block final claims until resolved. |
| Failed save/readback or rollback | Preserve source, working copy and audit. Retry only in a clean copy using a qualified recovery path. Stop dependent native changes while consistency is unknown. |

Retain original files and replacement outputs separately. Use known backup hashes for rollback of local installation artifacts and rerun the smallest affected regression. Avoid ending other DIALux sessions. Never suppress missing results or roll a trial candidate into the source project automatically.

An EVO startup succeeds only after the bridge observes the requested path, the vendor project is out of initialization and loading locks, and the native project is present. For live inventory, `project_ready` can be inspected through `dialux_session_call` with `status`. A snapshot of an open project also requires that readiness state.

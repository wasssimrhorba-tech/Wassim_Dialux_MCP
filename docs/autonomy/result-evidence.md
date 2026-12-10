# Calculation result evidence and reuse

Use this workflow when a prior DIALux result might answer the request. The calculation basis identifies the exact input bytes, declared settings, expected coverage and compatible runtime. A result record ties that basis to actual native completion and to evidence the operator can inspect. The MCP does not maintain a persistent cache.

## Capture before calculating

1. Review the scope and qualify the installed DIALux build and MCP contract. Keep one reviewed reference for the session. Establish the requested calculation mode and explicitly name each room, light scene and result surface. Where offices, corridors or voids exchange light, separately determine whether a room-independent run is physically valid.
2. Record the exact saved input EVO before calculation and keep it available. Build digest-bearing records for external lighting inputs, calculation settings and criteria. Include geometry and surface revisions, task extents, boundaries and openings, materials, reflectances, fixture product and photometry hashes, layout and aiming, lighting control states, maintenance factors, scene and calculation settings. Include the applicable requirement editions and sources. Keep the referenced records with the run and generate fresh digests when their content changes.
3. If the live contract lists `dialux_check_reuse`, pass `basis` with the saved `input_project_path`, `vendor_build`, `tool_contract_sha256`, `mode`, explicit `interreflection_required`, the `room_ids`, `scene_ids`, and `surface_ids` arrays, and `lighting_inputs_sha256`, `calculation_settings_sha256`, and `criteria_sha256`. Use stable identifiers from the same project revision. Read the live contract for the exact request schema. With no `prior`, a `fingerprinted` result supplies the basis digest only.
4. Calculate with the qualified path on an authorized working copy. Confirm native completion and inspect required numerical result coverage for the exact scope. The active-scene flag in a snapshot helps route the next call. Use matching saved native results, an original export or another independently verified result source to establish the values.

## Check saved results before repeating native work

For an exact matching request, pass the current `basis` and the reviewed `prior` record, including its `basis_sha256`, `completed`, `coverage_verified` and `qa_status`, plus the saved `result_path` and `result_sha256` and the `qa_path` and `qa_sha256`. The comparison checks the saved input and evidence bytes. For reuse the QA JSON must include `calculation_basis_sha256` matching the current and prior basis and `overall: pass`. Its documented scope and runtime must agree with the request. At least one passing check must reference the digest of the saved result EVO. The general QA schema keeps the calculation basis digest optional for reports that do not participate in reuse. The caller is responsible for establishing what the declared scope, revision digests, completion and QA records mean. Keep requirements, measured or native calculated values, derived metrics, and assumptions distinct.

| Decision | Next action |
| --- | --- |
| `fingerprinted` | Keep the digest with a fresh verified run. |
| `reusable` | Reuse the identified completed result for the exact reviewed scope. Check report page selection, authorization and review separately. |
| `recalculate` | Read the reason codes in `reasons`. For example, `basis_changed` reports a different calculation basis and `qa_record_unavailable_or_inconsistent` reports that the QA artifact does not establish the required match. Correct incomplete evidence or proceed through the calculate gate and use a verified working copy for a new result. |
| Tool unavailable | Compare the same basis and artifact digests manually. If the match cannot be independently established, follow the normal calculate gate. |

Any change to input bytes, declared inputs, settings, criteria, runtime or requested scope creates a new comparison basis. For an engineering decision, a criteria-only change may allow independent re-evaluation of existing numerical values with documented coverage. This tool takes the conservative route and requires matching criteria for a reusable result. Likewise, two independent room runs do not prove a full-project result. Avoid inferring that neighboring results remain valid solely from proximity or a local object ID.

## Record state and timing

Distinguish no result, calculating, completed and independently checked, failed, stale for this basis, and outcome unknown. These are workflow states. Native status may expose different or less granular values. A native timeout can leave work in progress. Inspect state and the target before retrying the same operation.

Record the scope, calculation basis digest, native runtime and completion, result path and digest, QA record and digest, decision, and unresolved coverage. Use the [audit event schema](schemas/audit-event.schema.json) for decisions and the [QA run schema](schemas/qa-run.schema.json) for checks and evidence. The QA record should link actual model, scene, room and surface identifiers to the measured metric and source. Keep optimization iterations comparable, with baseline and candidate IDs, changed input digests, checked result, decision and checkpoint.

Compare equivalent cold and repeated runs. Record wall time, MCP calls, native process starts, solver calls, report exports, and independently established reuse hits. Report operator and engine time separately where possible. State which operations were actually skipped and preserve the test fixture scope.

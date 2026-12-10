# Verification and engineering regression

Use three independent kinds of evidence. Passing deterministic Go/schema checks establishes input handling, passing the stdio contract check establishes MCP compatibility, and a native fixture establishes only the DIALux behavior that was actually exercised.

1. **Code and contract:** `go test ./...`, the native session binding checks and the repository MCP handshake. Also run `scripts/test-mcp-contract.ps1` and `python scripts/test-autonomy-evidence.py` (requires `jsonschema`). Run `pwsh -NoProfile -File scripts/check-mcp-contract.ps1 -Mode Verify` to compare the running executable's complete, paginated tool schema and approved version tuple. Preserve a reviewed before/after schema for additions.
2. **Positive native fixture:** start a dedicated session with a disposable, known calculated project. Verify startup, inventory, stable room/fixture IDs, workplanes and actual result state, including intentional missing values. Exercise correct pagination if more than one page is present. Check partner artifacts (source hashes, saved EVO reopening, scene identity and report coverage). If testing calculate/render, record the evidence for each endpoint separately.
3. **Negative scenarios:** test a missing/zero or contradictory dimension, unsupported photometry, a localized profile without matching jurisdiction, wrong surface height/margin, declared partial coverage, insufficient approval record, and API/version drift. Test with a disposable asset. Timeouts with an unknown mutation state are a stop/reconcile path, not a retry case.
4. **Manual vs MCP baseline:** agree on a case with a known dimension, named product, documented photometry, simple room polygon and one surface. Preserve a single input manifest and build for both native runs. Match geometry, product orientation, reflectance, maintenance factor, scene, plane, margin, grid, full/partial scope and solver settings. Compare average/min/max, uniformity, grid point count, glare where applicable and rendered/report contents. Define the tolerances before comparing based on rounding and engineering purpose. Measure elapsed time, number of calls, and native actions separately from GUI/operator time; retain enough evidence to reproduce the case.
5. **Promotion:** a reviewable result includes the qualified build, exactly covered operations, expected tolerances, failure treatment and remaining limitations. Use read-only work after drift or unexplained errors until the affected workflow passes qualification again. Avoid extrapolating a synthetic or small sample to large production projects.

The previous local evo 14.1 work separately exercised sample STF import, calculation with saved results, readback, calculated rendering and native PDF export. A legacy archive regression exposed distinct behaviors: the isolated helper failed on the older geometry archive, while the desktop opened a copy and produced result pages after a new calculation. This is not a guarantee for other legacy files. Use synthetic fixtures for automated regression and private references only within authorized local work.

## Native autonomy smoke test

Use a known calculated non-production EVO from the pinned build. This command runs the installed MCP over stdio, opens a copy in a dedicated DIALux process and compares the live room and luminaire IDs to the isolated reader. The new output directory retains a JSON evidence record and, when requested, the original DIALux PDF.

```powershell
python scripts/check-native-autonomy.py --fixture <calculated.evo> --output-dir <new-output-dir> --check-isolated-read --export-pdf
```

Run `scripts/smoke.ps1` with the known STF, layout, photometry and site inputs to exercise a fresh native calculation and false-color render. Retain the original report and inspect the tested result page when qualifying PDF export. The synthetic single-room fixture exercised readiness, snapshot inventory/paging, saved result availability, matching native archive IDs and PDF export on build `5.14.1.2`. This scope leaves larger pagination, manual-versus-MCP numerical parity on an independently reviewed project, and more complex calculation types open for qualification.

## Operator rehearsal

A useful first rehearsal is an older existing EVO plus a same-name report from a different design option. Identify the model/revision first, keep the original archive intact, and check a single requested room's scene and surface. If it cannot be matched to a compatible result, record that room as inconclusive and use the report only as evidence for the identified option. Restore neither results nor geometry from an unmatched report.

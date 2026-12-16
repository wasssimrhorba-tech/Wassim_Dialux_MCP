# Changelog

## v0.1.0-preview.4

- Inspect EULUMDAT LDT files alongside IES LM-63-2002. Assign named sources to vertical-down luminaires, with optional SHA-256 checks.
- Preserve IES intensities while using a matching manufacturer LDT for missing CRI and color temperature. Reject conflicting data and expose the saved color values.
- Carry tagged STF room margins into EVO. Check the saved workplane margin, height and area through native readback.
- Calculate native directional UGR at named observer positions. Report each heading, coverage and maximum. Return stored observer settings on reopening the project.
- Keep the 25-tool interface and legacy IES input mode. Include the [input guide](INTEGRATION.md) and schema verification script in the portable Windows x64 ZIP.

## v0.1.0-preview.3

- Add `dialux_show_room_results` to switch to a room, expand its native workplane result, and return calculated illuminance and uniformity.
- Ship a prebuilt Windows x64 archive and a second-laptop setup guide. Native features use the local DIALux evo installation.
- Document how to iterate lamp layouts with the original solver, inspect the room result, and export a native report.

## v0.1.0-preview.2

- Add `dialux_set_room_profile` to select a room by live object ID, assign the matching office profile from the installed EN 12464-1:2021 catalog, and read back the new settings.
- Add `dialux_check_reuse` to check a saved result against the exact input, calculation basis, scope and hashed QA evidence before repeating a calculation.
- Extend the runtime contract, workflow routes and evidence documentation for the 24-tool preview.

## v0.1.0-preview.1

- First source preview as Wassim_Dialux_MCP on Windows x64 and DIALux evo 14.1 build `5.14.1.2`.
- Add live room and luminaire snapshots, validation gates for the project brief, and power ranking for already evaluated variants.
- Wait for the requested project to finish initialization before inventory. Add live MCP contract checks, a native smoke test, and machine-readable workflows and evidence schemas.
- Exercise the native solver, archive readback, renderer and PDF exporter on a disposable fixture. Hosted CI covers public build and contract regressions without a DIALux installation.
- French office activity IDs use caller-supplied cited values. The repository carries source links alongside the original MIT notices.

## Upstream changelog

- Organize the standalone Go MCP server, Windows native bridge, build scripts, client examples and CI as one project.
- Use the canonical `github.com/FaintGhost/go-dialux-mcp` module path with `cmd/` and `internal/` packages in an independent repository.
- Provide portable public documentation and client configuration; keep user designs, licensed material and development evidence outside the published repository.
- Remove the unused scenario-only analytic IES generator; the server reads supplied photometry and delegates lighting calculation to DIALux.
- Add Go-only builds and CI checks for stdio tool discovery and vendor-free native binding; accept BOM-marked JSON from Windows PowerShell in the native host.
- Target Windows x64 only; keep CI, build scripts and executable artifacts scoped to Windows.
- Replace the Python CAD and PDF bridge with Go DXF/geometry reconstruction, DIALux export readers, project comparisons, standard-table extraction and embedded PDFium rendering.
- Expose native evo sessions, original renderer and report operations alongside the Go drawing/PDF input tools and lighting-design prompt; remove the Python runtime and the substitute analytic lighting solver.
- Remove `--python`. `--project-root` now defaults to the working directory. Licensed standard discovery uses `material/standards/`; standard tools also accept an explicit `pdf_path`.
- Keep generated interfaces, errors, examples and documentation in English. Preserve original input text only as source evidence.
- Preserve native DIALux calculation, full desktop archive serialization and required site-property initialization for the verified assembly build.
- Add a process-local .NET startup hook and current-user pipe for original module discovery, typed internal calls, native transactions and truthful asynchronous state inside actual evo.
- Export original active-view PNG streams and original report-template PDFs, including the vendor output-mode initialization and original export entitlement checks. Remove unhooked file launching and custom light-image drawing.
- Run the complete original light-scene calculator with OpenGL initialized for native light textures; close original projects before releasing graphics resources.
- Preserve explicitly sourced color temperature through the original importer. Keep generated/default CRI separate from measured product evidence.
- Check concrete/explicit property precedence, write-only setters, null values and lazy native collections in a standalone native binding regression command.
- Keep missing values and incomplete evidence explicit. Product-name color codes are not measured Ra/CCT or compliance evidence; modified illuminance remains binding when selected.

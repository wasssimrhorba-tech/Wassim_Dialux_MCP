# Wassim_Dialux_MCP

**Windows x64 preview 4** supports manufacturer IES and LDT files, matched lamp color data and observer-specific UGR. See the [photometry and glare guide](INTEGRATION.md) for inputs and result fields.

**[Download the one-click Windows x64 installer](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe)** and open it. Setup verifies its embedded Sigstore signature automatically, installs missing dependencies and registers the MCP in Codex. No separate verifier, commands or signature download are needed. Windows can still show an unknown publisher. See the [Code signing policy](CODE_SIGNING.md) and [privacy policy](CODE_SIGNING.md#privacy-policy).

An independent Windows x64 [Model Context Protocol](https://modelcontextprotocol.io/) server for lighting design with DIALux evo 14.1. It reads CAD drawings and PDFs, checks design inputs, generates STF, and runs calculation, rendering and PDF export with the installed DIALux application.

**Created and maintained by Wassim** for this independent edition.

The integration exposes 25 MCP tools, including live snapshots, room utilisation profile assignment, workplane results display, brief validation, result reuse and ranking by installed power. The server uses the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk). PDF inspection uses embedded PDFium WebAssembly. The server does not require Python at runtime.

This edition builds on the MIT-licensed [FaintGhost/go-dialux-mcp](https://github.com/FaintGhost/go-dialux-mcp). See [LICENSE](LICENSE) for the upstream notices.

Native operations use the installed original DIALux code through an isolated .NET host or a bridge inside a dedicated evo process. They use no UI Automation, simulated mouse/keyboard input, desktop capture, substitute solver or replacement report renderer. The integration depends on private, build-specific interfaces and is not a vendor-supported automation API.

## Source preview

The scoped reference run covers a synthetic indoor room on build `5.14.1.2`: native calculation, saved archive readback, live snapshot, false-color rendering and native PDF export. Confirm behavior for the exact installation and project scope. The native adapter uses installed DIALux interfaces and normal account entitlements; see [DIALux terms of use](https://evo.support-en.dial.de/support/solutions/articles/9000066308-dialux-terms-of-use).

## Requirements

| Component | Requirement |
|---|---|
| Platform | Windows x64 only |
| Go server build | Go 1.25 or newer |
| Complete native build | .NET 8 SDK and DIALux evo 14.1, assembly version `5.14.1.2` |
| Native execution | .NET 8 runtime, the same DIALux installation, and built native helpers |
| DWG input | Separately installed ODA File Converter; DXF does not require it |
| Spanish standard PDF lookup | Your own applicable UNE-EN 12464-1:2022 PDF |

DIALux, its proprietary assemblies, licensed standards and user projects are not distributed. Vendor references use the local installation in place; the build does not copy or patch proprietary DLLs. Other DIALux versions require renewed compatibility work.

For project intake, live inventory, qualification and safe optimization, use the [autonomy guide](docs/autonomy/index.md). The runtime contract, schemas and evidence gates complement the native tools.

## Install on another laptop

Run the [verified Windows x64 installer](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe) as the current Windows user. Restart Codex when setup finishes. [Installation and removal](installer/README.md) covers requirements, verification, offline setup and upgrades.

For manual setup or another MCP client, use the [portable ZIP](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/tag/v0.1.0-preview.4) and the [second-computer setup guide](docs/SECOND-LAPTOP.md).

## Clone and build

Open this repository, copy its HTTPS URL under **Code**, then run in PowerShell on Windows x64:

```powershell
$repoUrl = Read-Host "Paste the HTTPS clone URL for Wassim_Dialux_MCP"
git clone $repoUrl Wassim_Dialux_MCP
Set-Location Wassim_Dialux_MCP
.\scripts\build.ps1
```

The complete build produces:

```text
bin/dialux-mcp.exe
bin/dialux-native/DialuxNativeHost.dll
bin/dialux-session/DialuxSessionBridge.dll
```

For an installation outside the default DIALux directory:

```powershell
.\scripts\build.ps1 -DialuxInstall 'D:\Applications\DIALux'
```

To build only the Go server, without .NET or DIALux build prerequisites:

```powershell
.\scripts\build.ps1 -GoOnly
```

The equivalent direct Go command is `go build -o bin/dialux-mcp.exe ./cmd/dialux-mcp`. A Go-only build supports drawing/PDF/STF/photometry tools, estimates and supplied-result checks. Native tools still require the complete build and matching installed assemblies.

## Connect an MCP client

Copy [examples/mcp.windows.json](examples/mcp.windows.json) into a client configuration supporting `mcpServers`. Replace both example paths with the absolute path to your checkout:

```json
{
  "mcpServers": {
    "dialux": {
      "command": "C:\\Projects\\Wassim_Dialux_MCP\\bin\\dialux-mcp.exe",
      "args": ["--project-root", "C:\\Projects\\Wassim_Dialux_MCP"]
    }
  }
}
```

For Codex, add an entry to its existing `config.toml` instead of replacing the file. Use absolute paths that point to this checkout.

```toml
[mcp_servers.dialux]
command = 'C:\Projects\Wassim_Dialux_MCP\bin\dialux-mcp.exe'
args = ['--project-root', 'C:\Projects\Wassim_Dialux_MCP']
```

The transport is stdio. Standard output carries MCP messages; diagnostics use standard error. Restart the MCP client after rebuilding or changing its configuration.

`--project-root` defaults to the current working directory and resolves relative input/output paths. Native helper discovery also uses this root, so retain the `bin/dialux-native` and `bin/dialux-session` directories beneath it. `--dialux-path` accepts the installed `DIALux.exe` path when automatic discovery is insufficient. `--version` and `--help` are available.

To inspect installation and process information outside an MCP connection:

```powershell
.\bin\dialux-mcp.exe --doctor --project-root .
```

To check the stdio handshake and tool discovery without licensed inputs:

```powershell
.\scripts\check-mcp.ps1
```

The check also accepts `-Server <executable-path>` and `-TimeoutSeconds 30`. On a machine with DIALux evo 14.1 and the complete build, run `pwsh -NoProfile -File scripts/check-mcp-contract.ps1 -Mode Verify` to compare the live MCP schemas and verified vendor version. For a disposable calculated EVO, see the [native smoke test](docs/autonomy/verification.md#native-autonomy-smoke-test).

## Tools

`tools/list` supplies the current input/output schemas. Tool descriptions, prompts and generated messages use English; original drawing labels, source quotations and product identifiers remain source evidence.

| Tool | Capability |
|---|---|
| `dialux_status` | Inspect the DIALux installation, version and process metadata |
| `dialux_read_plan` | Reconstruct rooms/floors from DXF or converted DWG and identify stated parameters and missing inputs |
| `dialux_read_export` | Read available geometry, luminaire placements and result tables from DIALux CAD exports |
| `dialux_compare_projects` | Compare STF and CAD exports, including fields that cannot be compared |
| `dialux_inspect_pdf` | Return a PDF page/crop as PNG with extracted text, word boxes, rotation warnings and SHA-256 provenance |
| `dialux_get_standard` | Read a cited, user-confirmed row from the supplied standard PDF |
| `dialux_search_standard` | Search source standard rows with pagination |
| `dialux_check_export` | Compare exported illuminance/uniformity with confirmed rows and flag incompatible marginal bands |
| `dialux_layout_luminaires` | Place a center-cell grid inside a room polygon and report its actual count |
| `dialux_create_stf` | Write STF from explicit geometry, physical inputs, luminaire markers and columns |
| `dialux_read_stf` | Read STF geometry, physical fields, markers and columns |
| `dialux_inspect_photometry` | Inspect supplied IES LM-63-2002 or EULUMDAT LDT data, lamp sets and file provenance |
| `dialux_estimate_luminaires` | Estimate an initial quantity from sourced lumen-method inputs |
| `dialux_check_results` | Compare supplied measurements with cited criteria and calculation-surface evidence, optionally recording a known French office task ID |
| `dialux_prepare_native` | Import STF with tagged margins, assign IES or LDT, apply matching lamp color data and calculate native workplanes and UGR observers in a new EVO |
| `dialux_read_native` | Reopen EVO with the native readers and return site, room, workplane, luminaire CRI/CCT and observer settings |
| `dialux_render_native` | Export original geometry or calculated false colors from saved EVO using `IView.MakeScreenshot` |
| `dialux_session_start` | Start a dedicated original evo process with an in-process API bridge |
| `dialux_session_call` | Discover and call original objects, use project transactions, export original views and PDF reports |
| `dialux_project_snapshot` | Inspect a dedicated live project and page room and luminaire inventory with active calculation status |
| `dialux_set_room_profile` | Assign an office utilisation profile from the installed EN 12464-1:2021 catalog to a room by ID and read back its settings |
| `dialux_show_room_results` | Show the chosen room and expand its calculated workplane in DIALux |
| `dialux_validate_brief` | Check declared project evidence and identify blockers for the next engineering stage |
| `dialux_rank_candidates` | Rank already calculated and QA-passing variants on the same design basis by installed power |
| `dialux_check_reuse` | Check a saved result against the exact saved input, calculation basis and scoped QA evidence before recalculating |

The `lighting_design` MCP prompt guides source inspection, missing-input confirmation, requirements, layout, import, calculation and result checks.

## Design workflow and input limits

1. Inspect the drawing/PDF and confirm dimensions, heights, task areas, reflectances, maintenance factors and workplanes. Missing values remain missing.
2. Confirm the applicable standard edition and row. Supply photometry and product evidence.
3. Estimate a quantity, prepare a layout and generate STF from explicit inputs.
4. Use `dialux_prepare_native` for its supported assignment contract, or discover original calculation APIs through a dedicated native session.
5. Inspect native completion and saved data, export original views/reports, and compare measurements on the required calculation surfaces with confirmed criteria.

For French office checks, use the [INRS public excerpt, Table 2](https://www.inrs.fr/dam/inrs/CataloguePapier/HST/TI-DO-50-2.pdf#page=3) to locate the relevant task. Supply the row citation in `criteria.source` and the applicable limits in `criteria.minimum_average_lx`, `criteria.minimum_uniformity_u0`, `criteria.maximum_ugr` and `criteria.minimum_ra`. The optional `criteria_profile` identifies the office activity; the preview does not distribute the source table values. Use the approved edition, activity and calculation surface for your project. Other national criteria can be supplied explicitly to `dialux_check_results`.

`dialux_inspect_pdf` accepts `path`, an optional one-based `page`, `dpi` from 1 to 300, and optional `crop_pt: [x0, top, x1, bottom]` in PDF points from the rotated visible page's top-left. It provides image/text evidence; it does not infer CAD geometry, metric dimensions or drawing scale. Check rotated dimension text against the image. Scanned pages require external OCR.

Pass `pdf_path` to the standard tools or place your licensed PDF under `material/standards/`. Parsed values and citations come from that source; unreadable rows cannot establish limits. Parsed tables and page images remain in ignored caches. Do not publish licensed documents or cached tables.

For DWG conversion, set `ODA_FILE_CONVERTER` to the ODA executable if automatic discovery fails.

[examples/building.json](examples/building.json) is a complete `dialux_create_stf` request with synthetic demonstration inputs. Its dimensions and physical values are not recommendations or recovered drawing measurements. The output parent directory must exist; replacing an existing STF requires `overwrite: true`.

STF creates luminaire markers without assigned photometry. This build transfers room margins from the MCP's tagged comments when preparing an EVO. Ordinary STF importers can ignore these comments. Multiple floors are separated horizontally. Columns import as furniture. Doors and windows require manual setup. The importer replaces a zero workplane with 0.85 m. See [the interoperability analysis](docs/rea-analysis.md) for further STF limits.

## Native integration

`dialux_prepare_native` requires `stf_path`, a new `output_path`, `longitude_degrees`, `latitude_degrees`, `location` and a Windows `time_zone_id`. Geographic coordinates use degrees at the MCP boundary and radians in the native site object. The time zone is a serialized `TimeZoneInfo`, including its adjustment rules; north orientation is preserved rather than inferred. See [the location contract](docs/dialux-location-contract.md).

For native calculations, supply `layout_path` and either the named `photometry` list or the original pair of IES inputs. Fixtures aim vertically down. Supply `observers` for directional UGR. See the [local input guide](INTEGRATION.md) for lamp data matching and verification. DIALux can display a default CRI when the file lacks color data. Check the declared value separately.

The isolated host reports `execution_context: isolated_vendor_host` and owns a separate project graph and temporary workspace. It does not acquire an existing desktop project's objects. Saved archives use original model and desktop serializers; native readback uses the paired readers. Model loading, desktop opening, calculation, rendering and report export have separate readiness requirements.

For live application APIs, start `dialux_session_start`, optionally with an existing EVO `path`, and retain its returned PID. It launches the original `DIALux_x64.exe` with a child-only startup hook and a current-user named pipe. Calls run on the application's WPF dispatcher and use its normal settings/licensing. Existing unhooked instances are not attached.

### Set a room's utilisation profile

To correct a report that shows the wrong design targets, first confirm the room's intended use and applicable standard. Open an authorised working copy in a dedicated session and get the room's numeric ID from `dialux_project_snapshot`. For a meeting room under EN 12464-1:2021, send a `dialux_set_room_profile` request with the actual session and room IDs. The example uses placeholders for those two IDs.

```json
{"pid":12345,"room_id":64,"profile_reference":"34.5.1"}
```

Use a ready project with DIALux's European EN 12464-1:2021 template already active and wait for any running calculation to finish. The tool looks up an office reference in the installed DIALux catalog and reads the applied profile back from the room.

Check the returned settings and confirm the workplane, maintenance assumptions and calculation scope. If `requires_recalculation_before_verification` is true, run the original calculation for the intended scope and verify completion before exporting a fresh report. Confirm the utilisation profile, target values and calculated values on the relevant report page. Save the working copy separately to keep the applied profile after closing DIALux. Use the [calculation and export workflow](docs/autonomy/workflow.md#calculation-optimization-and-export) for the evidence checks.

### Inspect and call original APIs

Begin with `operation: "status"` or `"describe"`, inspect actual roots/members, and use exact `parameter_types` for ambiguous overloads. A minimal read request is:

```json
{"pid":12345,"operation":"get","path":"project_manager.Project"}
```

Use the actual returned PID. Returned `{"$ref":"@1"}` values identify native objects within that session. Use `transaction: true` for synchronous project mutations. Inspect returned native Tasks until complete; a method return or API connection alone is not a calculation/render readiness signal. A request timeout does not undo an operation.

`operation: "screenshot"` exports the active original view to a new PNG. Select the room/context and frame its camera through original APIs first. `operation: "export_report"` prepares the original output-mode lifecycle and exports a new PDF using original templates, page selection, licensing checks and Stimulsoft. Native failures remain errors. See [the native API and lifecycle contract](docs/dialux-automation-contract.md) for details.

## Repository layout

```text
cmd/dialux-mcp/          CLI and stdio entry point
internal/server/        MCP tools and design prompt
internal/design/        STF, room geometry and layouts
internal/lighting/      IES, estimates and criteria checks
internal/dxf/           DXF input and ODA conversion
internal/cad/           Drawing/export reconstruction and comparisons
internal/pdfdoc/        Embedded PDF engine and standard tables
native/                 Isolated host using installed evo assemblies
native-session/         In-process original module/view/report bridge
native-session-checks/  Binding regression without vendor DLLs
scripts/                Build, MCP and native checks
examples/               Portable client configuration and synthetic request
docs/                   Interoperability contracts and evidence limits
```

Build outputs, caches, private analysis, source material and user calculation outputs are excluded from version control. Keep drawings, saved projects, standards, proprietary binaries and decompiled vendor source outside public commits.

## Development checks

```powershell
go mod download
go mod verify
go vet ./...
go test ./...
dotnet run --project native-session-checks/NativeApiCheck.csproj --configuration Release
.\scripts\build.ps1 -GoOnly
.\scripts\check-mcp.ps1
```

Go and binding checks do not establish installed DIALux behavior. A native archive check requires the matching installation, complete build and an independently supplied archive:

```powershell
.\scripts\check-desktop-archive.ps1 -Archive 'C:\Projects\design\verified.evo'
```

`scripts/smoke.ps1` requires `-Stf`, `-Layout`, `-DownlightIes`, `-SpotlightIes`, `-Longitude`, `-Latitude`, `-Location` and `-TimeZoneId`; `-Install` optionally changes the installation directory. It exercises import, assignment, native calculation/workplanes, independent save/readback and original OpenGL false-color rendering from saved EVO. It deletes its disposable output when finished. These inputs must satisfy the supported layout contract. Missing licensed standards or project inputs remain outside verification scope.

## License and attribution

[MIT](LICENSE). `Wassim_Dialux_MCP` is derived from [FaintGhost/go-dialux-mcp](https://github.com/FaintGhost/go-dialux-mcp) (source snapshot `9e99d78` plus subsequent evo 14.1 changes). The Go module path and the `dialux-mcp` executable and MCP server identifiers are retained for build and client compatibility. The original [MCP_Dialux](https://github.com/MarcosCastanedaVentura/MCP_Dialux) informed the migrated drawing/STF/standard algorithms; its required copyright notice is retained. This project has no Python server/runtime dependency. [REA](https://github.com/morluto/rea) was used for development analysis and is not a runtime dependency. Dependencies retain their own licenses. DIALux binaries, standards PDFs and the confidential STF specification are not distributed.

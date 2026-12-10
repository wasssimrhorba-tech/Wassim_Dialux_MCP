# Interoperability analysis and evidence limits

The project uses Go for CAD/PDF processing, STF generation, IES inspection, estimates and checks. Native project manipulation, calculation, rendering and reports invoke the installed original DIALux implementation. This upstream analysis recorded DIALux evo 14 assembly version `5.14.0.6` on Windows x64 and .NET 8. The [current runtime compatibility policy](autonomy/compatibility.json) records the verified release target.

[REA](https://github.com/morluto/rea) and selected ILSpy inspection informed the private integration. Neither tool is a runtime dependency. This guide preserves portable implementation constraints; it does not distribute local inspection dumps, decompiled vendor source or private project outputs. See [the native API contract](dialux-automation-contract.md) and [the site contract](dialux-location-contract.md) for current call/lifecycle behavior.

## Inspection method and identity

Static PE/CLI metadata and CIL inspection establishes type names, signatures, serialization fields and selected control flow without loading target assemblies. Confirm commands against your installed REA version's `--help`. For your own installed application directory:

```powershell
$DialuxInstall = 'C:\Program Files\DIAL GmbH\DIALux'
rea.cmd --version
rea.cmd inspect-managed-artifact (Join-Path $DialuxInstall 'Dialux.ImportStf.dll') --format json
rea.cmd inspect-managed-members (Join-Path $DialuxInstall 'Dialux.ImportStf.dll') --format json
rea.cmd inspect-managed-members (Join-Path $DialuxInstall 'DIALux_x64.dll') --type Dial.Dialux.Gui.App --format json
```

The compact [rea-summary.json](rea-summary.json) records inspected assembly identities and coverage limitations. Its hashes identify static inputs; they are not an end-to-end test result. The selected assemblies target .NET 8 and report assembly version `5.14.0.6`. Managed CIL/AnyCPU classification or an x86 PE header does not establish a 32-bit desktop runtime; the original application integration uses `DIALux_x64.exe` on Windows x64.

Inspection coverage can be partial because of obfuscation, malformed/unsupported metadata records or user-string decoding diagnostics. Tokens are local to their assembly identity. A readable string does not prove behavior; a missing name does not prove that a whole API category is absent. Static factory availability does not establish successful native initialization, archive compatibility or application readiness.

## STF implementation constraints

| Installed behavior | Public implementation contract |
|---|---|
| STF luminaires are created with dummy photometry | Markers alone cannot support a lighting calculation; assign supplied photometry through original APIs |
| Nonpositive imported workplanes become 0.85 m | A zero workplane in STF readback does not prove the native project used zero |
| The maintenance-factor parser accepts `(0.01, 1]` and otherwise defaults to 0.8 | Require explicit valid factors and write the actual `MF` field |
| Reflectances are fractions in `[0, 1]`, with indexed wall values | Write `R_Ceiling`, `R_Floor` and `R_Wall<n>` |
| Box furniture has an import path; window/door/skylight branches are skipped | Columns can be represented as furniture; openings require manual native setup |
| Multiple rooms import under native STF building/storey objects | Do not promise an STF-provided native building name or real storey elevations |
| Core model persistence and desktop module persistence are separate | Save/load original output/STF/tool/visibility modules and initialize required site presets |

The original [reference project](https://github.com/MarcosCastanedaVentura/MCP_Dialux) informed additional STF constraints: one STF per building, horizontal separation for multiple floors, no marginal-zone field, and vertices at adjoining-wall intersections. Importing another STF can replace the project; overlapping rooms can be lost. The writer follows the established Latin-1/CRLF representation and rejects unsupported names rather than claiming arbitrary text encodings import correctly.

The [example request](../examples/building.json) uses synthetic physical values. It is neither source drawing evidence nor a normative lighting specification.

## Native entry points and context

The examined command-line parser accepts recognized project/import filenames. Parsing a switch string does not establish a script evaluator, calculation command or arbitrary method dispatcher. The project does not invent `/script`, `/calculate` or `/macro` protocols.

The original module manager is an in-process registry. Catalog/product plugin contracts do not establish a remote project automation endpoint. Likewise, the presence of a Lua runtime does not prove an externally usable project binding. Bounded static searches cannot prove that all scripting or alternative entry points are absent.

The implementation therefore distinguishes a bridge inside a dedicated original application from an isolated host loading the installed factories. Their singletons and object graphs belong to different processes. Live sessions use normal application settings/licensing; isolated hosts redirect their own temporary/user paths before native project initialization. Vendor DLLs remain installed dependencies, not copied source or replacement engines.

## Calculation, images and reports

Native success must be established at the correct lifecycle boundary. A returned Task, initialized module registry or reopened model is not proof that calculation, light textures, a view or report frontend is ready.

Calculation uses the original light-scene calculator and native result handles. Workplane statistics come from original surfaces; calculated imagery uses original OpenGL light textures, shaders/palettes and `IView.MakeScreenshot`. PDF export prepares the original output mode and uses original templates, page selection, license checks and report exporter. The native contract describes the ordering and separate readiness requirements.

Whole-workplane extrema can include furniture intersections and cannot establish task-area compliance. Explicit source criteria, calculation-surface identity and marginal-band compatibility remain necessary. Hypothetical geometry/photometry stays hypothetical even when the installed DIALux engine calculates it. Generated spectra or displayed/default CRI do not establish measured manufacturer data.

## Reproduction and publication boundary

Use the checks documented in [the README](../README.md#development-checks) with your own explicit inputs. The Go suite, standalone binding check and MCP handshake check cover different behavior from the installed native archive/calculation checks. No check can establish results for an unavailable licensed standard, missing drawing or unsupported DIALux build.

The public repository retains implementation code, synthetic examples and portable contracts. User drawings, site coordinates, product/project-specific calculations, native screenshots/reports, proprietary DLLs, licensed PDFs, caches and raw reverse-engineering artifacts remain outside public commits. An archive or image generated during development is not a universal compatibility or compliance result.

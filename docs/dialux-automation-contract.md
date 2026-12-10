# Native DIALux API and lifecycle contract

This integration targets Windows x64, DIALux evo 14.1 assembly version `5.14.1.2`, and .NET 8. It invokes installed original project, geometry, photometry, calculation, view and report code. Private interfaces can change between releases; this document is not a vendor compatibility guarantee or a public DIALux API specification.

## Execution contexts

| Context | Entry points | Object ownership and settings |
|---|---|---|
| Dedicated original evo process | `dialux_session_start`, `dialux_session_call`, `dialux_project_snapshot` | Original modules and live project in that process; ordinary evo user settings and licensing |
| Isolated installed-code host | `dialux_prepare_native`, `dialux_read_native`, `dialux_render_native` | Separate native project graph, redirected temporary/user folders and installed vendor assemblies |

Loading an assembly in another process does not retrieve the desktop process's singleton or project. Isolated responses identify `execution_context: isolated_vendor_host`. A session PID identifies the dedicated process started with the bridge; existing unhooked desktop instances are not attached.

Neither route uses UI Automation, simulated input, desktop capture, a substitute lighting solver or a replacement image/report renderer. Original errors remain errors; failure does not trigger an alternate solver.

## Starting and discovering a native session

`dialux_session_start` optionally accepts an existing EVO `path`. It launches `DIALux_x64.exe` with a .NET startup hook added only to the child environment, retaining an existing `DOTNET_STARTUP_HOOKS` value. The hook reads the actual module registry and serves a current-user-only Windows named pipe. Requests execute on the original WPF dispatcher. Vendor binaries, global startup configuration and license state are not modified.

Startup waits for module initialization. When a project path is provided, it also checks that the same file is loaded, the project has finished initialization, its GUI is unlocked and the original `ProjectStatus.CanStartNewCommand` is true. The default startup deadline is 120 seconds. Use `startup_timeout_seconds` up to 240 for a slower installation and inspect the launched PID before retrying. View/mode initialization remains a separate lifecycle: a pipe connection or project object alone does not establish that a screenshot can be taken.

Pass the returned PID to `dialux_session_call`. Begin with `status` and `describe`, inspect the actual roots, and then follow returned native members. Common roots include `project_manager`, `object_manager`, `view_manager`, `geometry` and the registered original module interface names. Examples below show request shapes; replace the illustrative PID with the actual returned PID.

```json
{"pid":12345,"operation":"status"}
```

```json
{"pid":12345,"operation":"get","path":"project_manager.Project"}
```

| Operation/field | Contract |
|---|---|
| `ping`, `status`, `describe` | Inspect actual readiness, roots and member signatures |
| `get`, `set`, `invoke` | Read/write native members or invoke original methods addressed by `path` |
| `construct`, `type_name` | Construct an original loaded CLR type; `type_name` also selects a type for static invocation |
| `parameter_types` | Exact full CLR parameter type names for overload selection |
| `arguments` | Native arguments; `{"$ref":"@1"}` refers to an object returned by this session |
| `transaction: true` | Execute synchronous mutations in the original project transaction |
| `timeout_seconds` | IPC deadline of 1–240 seconds, default 60; timeout does not undo a native operation |

An explicit null set value differs from an omitted value; omission is rejected. A write-only setter can succeed without readback and reports that distinction. Collection snapshots contain at most 128 actual members and report truncation. Returned Tasks retain their actual state; inspect completion and native outcomes rather than treating a Task handle as success. Reference handles belong to their session and are not portable project identifiers.

## Original screenshots

`operation: "screenshot"` requires a new PNG `output_path`. Optional `width` and `height` default to 1600 and 1000; each must be 64–8192, with at most 32 million pixels.

Select the actual room/context and frame the camera with original view APIs before capture. A site view may show an exterior wall rather than the intended room. The bridge copies the active native `IView.MakeScreenshot` stream unchanged. It adds no legend or recolored overlay.

`dialux_render_native` instead loads a saved EVO in an isolated host. It accepts `path`, a new PNG `output_path`, the same size limits, and original `view_type`, `view_mode`, `context_id` and `light_scene_id` options. The defaults select the first room and populated light scene, with `Renderer`/`Solid` for the rendered view. Explicit `light_textures: false` requests geometry only.

Calculated false colors require saved native results, `Renderer`, `Solid` and original light textures. `false_color_type` selects `Illuminance` in lx or `Luminance` in cd/m²; `interpolation` selects the original `Smooth` or `Stepped` palette. `texture_timeout_seconds` is 1–180, default 120. These are original shader/palette operations, not reconstructions from sampled illuminance grids.

## Original PDF reports

`operation: "export_report"` requires a new PDF `output_path`; `report_mode` optionally names an original native `ReportMode` enum value.

Report readiness requires the original lazy output frontend. The bridge calls `ModeSelectionControl.FindAndPrepareModeControl(OutputMode)` to construct/prepare the cached original control and establish its Mode/DataContext/Tool. This preserves the application's OEM report/font initialization. Creating an output manager or control alone does not complete that lifecycle.

After preparation, export uses the original report licensing predicate, saved page selection, report templates, report creation, PDF availability checks and Stimulsoft export. It neither changes entitlement nor manufactures replacement pages. Successful project load or screenshot capture does not establish report export readiness, and report behavior remains dependent on the original application settings and selected content.

## Isolated project preparation

`dialux_prepare_native` requires an existing STF `stf_path`, a new EVO `output_path`, explicit `longitude_degrees`, `latitude_degrees`, `location` and Windows `time_zone_id`. See [the site contract](dialux-location-contract.md) for units, transactions, north and daylight-saving behavior.

The host constructs original modules, native results handling, geometry, norm data and services from the installed factories. Vendor references remain external to the installation (`Private=false`). Native libraries are resolved from the installed platform directory.

Isolation must precede project-manager construction: the original constructor clears its configured project-temp and user-temp locations. The host supplies in-memory settings, redirects special folders and process-local `TEMP`/`TMP` beneath a fresh workspace, and rejects an existing work directory. This context is separate from the desktop user's project graph.

Site creation uses the installed utilisation profile, common utilisation settings, maintenance preset, energy settings and obtrusive-light defaults. These initialize required site property sets; they do not replace explicit room maintenance factors supplied by STF. The original `StfToProject.BuildProject` requires an existing native site. Import runs in an original transaction, retains actual builder exceptions/messages, and assigns imported luminaires to the site's native default light scene.

STF creates dummy luminaire types. They must be replaced with actual photometry before calculation.

## Supported photometry assignment

Assignment requires `layout_path`, `downlight_ies_path` and `spotlight_ies_path` together. The current helper implements a constrained two-type, vertical-down assignment path. It matches each layout entry uniquely to an imported native fixture position and requires the target to lie vertically below it. It selects the first IES for `beam_angle_deg: 90` and the second for `beam_angle_deg: 36`; other beam values are rejected. It does not implement arbitrary aiming or infer optical properties from the beam label.

The layout JSON contains a `luminaires` array. Each entry provides `id`, `position_m`, `aim_m` and `beam_angle_deg`. Optional top-level `color_temperature_k` must have a nonblank `color_temperature_source` and satisfy the native valid range. Positions and targets are explicit inputs in metres, not values recovered automatically from photometry.

The helper invokes the original generic luminaire file reader through `LuminaireDataFactory`, constructs original prototypes and calls `ChangePrototype`. It retains supplied file identities and manufacturer text; absent vendor artwork remains absent. No catalog product identity is synthesized. The assignment path retains hypothetical-input provenance and does not establish measured product performance.

A supplied color temperature passes through original lamp-color/spectrum conversion. A generated spectrum can produce a native calculated/default CRI. That value is distinct from measured manufacturer CRI and cannot establish a compliance verdict. Calculating hypothetical geometry or angular photometry in DIALux does not validate the assumptions.

## Calculation and rendering lifecycle

`calculate: true` requires all photometry inputs. Calculation uses the original `LightSceneCalculator.StartCalculationAsync`, preserving the original result-handle/state lifecycle. A completed low-level kernel task alone does not establish the result state needed by the native renderer.

The host initializes original logging, native Windows named-pipe IPC and the OpenGL render window before full calculation/light-texture generation. The custom calculation process directory is the installed platform directory, from which the original manager resolves `Dialux.ExtProcCalc.exe`.

Inspect actual calculation state and reported result flags. Workplane statistics come from the original result surface; rendered images use the saved native results, original light-texture generation and original screenshot API. A whole-plane minimum where furniture intersects the plane is not a task-area compliance result. Comparisons require the applicable surface, marginal band and sourced criteria.

On shutdown, original project-close notifications run while geometry and the native render window still exist, before module/window disposal. This ordering is part of the renderer lifecycle.

## Serialization and reload

An EVO archive requires more than the core object graph. Saving uses original model/geometry persistence and original desktop module callbacks for output settings, STF, tool-manager and visibility state. Native serializers create the required `Project/Output/OutputSettings.xml` and `Project/InteractionManager` entries. They are not replaced with placeholder XML or transplanted state from another project.

Readback runs the original project loader and paired registered desktop archive readers, then checks required site maintenance/profile properties. The output-settings reader expects real XML; an empty/missing settings stream can produce `XmlException: Root element is missing`. Required site presets must also exist when later desktop controls initialize.

New isolated projects serialize their own default workspace/mode state. They do not inherit another desktop window's selection or camera. Existing output paths are rejected. Original saving/compression must finish before the new archive is moved into place.

Model readback, desktop opening, rendering and PDF report creation are distinct observations. Success in one does not prove success in the others for every project, report layout or DIALux version.

## Evidence scope and checks

The implementation combines selected static metadata/control-flow inspection with native execution. The scope and source identity are recorded in [the interoperability analysis](rea-analysis.md) and [its compact identity summary](rea-summary.json). Static strings, signatures or factory availability do not prove end-to-end runtime behavior. No general-purpose external command protocol is inferred from file-launch parsing, module registration, catalog plugins or the presence of a Lua runtime.

Public code provides these checks for maintainers to run with appropriate prerequisites:

- `native-session-checks/NativeApiCheck.csproj`: standalone binding regression without vendor DLLs.
- `scripts/check-mcp.ps1`: actual stdio initialization and tool discovery without licensed inputs.
- `scripts/check-desktop-archive.ps1 -Archive <path>`: original archive readers plus a disposable corrupted-output-settings case.
- `scripts/smoke.ps1`: supplied STF/layout/IES import, native calculation/workplanes, independent site/fixture save/readback and original saved-EVO false-color rendering in disposable output.

These entry points define reproducible checks; their presence is not a claim that a particular checkout, licensed input or future vendor release has passed. User drawings, projects, precise site data, private runtime artifacts, proprietary binaries and decompiled vendor source are not public fixtures.

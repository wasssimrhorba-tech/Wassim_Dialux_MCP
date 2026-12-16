# Manufacturer photometry, lamp color and observer UGR

The Windows x64 release targets DIALux evo 14.1 build `5.14.1.2`. See the [setup guide](docs/SECOND-LAPTOP.md) to install the server and its two helpers. This release extends three existing tools. Clients that were connected to an older release should reconnect to refresh the 25 tool schemas.

## Prepare a project

1. Read the DWG with `dialux_read_plan`. Check scale and room boundaries. For a new STF, use `dialux_create_stf` with each room's `marginal_zone_m` and the actual luminaire positions. The tagged margin travels through the MCP importer. Other STF readers can ignore the tag.
2. Call `dialux_inspect_photometry` for each IES LM-63-2002 or EULUMDAT LDT file. Compare the name, test ID, flux, power and SHA-256 to the selected product. The optional one-based `ldt_lamp_set` selects a set for inspection only.
3. Call `dialux_prepare_native` with the STF path, a **new** EVO output path, location, coordinates, Windows time zone, layout path and the fields below. Relative paths resolve against the MCP project root. The example shows the additional fields. Replace the paths with your own files. Use a fresh output path when repeating it.

```json
{
  "photometry": [
    {
      "id": "DN510B",
      "path": "C:/Study/Philips-DN510B-910505105014.ies",
      "lamp_data_ldt": "C:/Study/Philips-DN510B-910505105014.ldt"
    }
  ],
  "observers": [
    {"id": "UGR-1", "position_m": [1.5, 1, 1.2], "azimuth_step_deg": 90}
  ],
  "calculate": true
}
```

The layout JSON contains one entry per STF marker. Each position must match a single fixture. The aim must be vertically below that position. Supply `photometry_id` when using multiple sources. Use unique IDs and metres.

```json
{
  "luminaires": [
    {"id": "DN510B-01", "photometry_id": "DN510B", "position_m": [1.05, 0.2, 2.8], "aim_m": [1.05, 0.2, 0.85]}
  ]
}
```

### Select color data

- To use an LDT directly, give its path as `path` and omit `lamp_data_ldt`. To preserve an IES distribution and supply missing lamp data, pair the IES with a matching manufacturer LDT. Supplementation requires a single standard equipment record in each file, compatible manufacturer and product identifiers, consistent test data, flux, power, zero tilt and valid color data. Conflicts fail the request.
- Use `sha256` on the primary source and `lamp_data_sha256` on its optional supplement to pin the exact files. The legacy pair `downlight_ies_path` and `spotlight_ies_path` still works separately from the named list.
- Verify `photometry.photometries[].declared_cri` before relying on a displayed CRI. The tested Philips IES alone yielded an empty declaration and a native default of 100. Its matching LDT supplied 80 and 4000 K. An optional layout-level `manufacturer_cri` checks that every source declares the expected value. It cannot supply a missing value.

### Check the calculated results

Place `observers` in the request or in the layout, once. Use distinct names and XYZ positions inside one room per point on a single imported storey. The Z coordinate sets eye height for this ground-floor study. The horizontal sweep starts at 0°. The integer step must divide 360 and be between 1° and 180° inclusive. The default is 90°.

Inspect `calculation.workplanes[].native_statistics` and `calculation.observers[].result`. Each UGR result contains `views`, `complete`, `max_ugr` and native samples. Each view gives `azimuth_deg`, `ugr` and `status`. When DIALux returns both 0° and 360°, the larger valid value represents that direction. A missing sample, nonfinite value or sentinel of −100 or lower prevents a complete result. Require complete coverage and compare the unrounded values to the limit. Tabular UGR is a separate quantity.

Use `dialux_read_native` on the new EVO to check the stored observer definitions, per-fixture `cri` and `cct_k`, and each room's `workplane.margin_m`. Retain the prepare response for the individual directions. Open a working copy with `dialux_session_start` and export the native report using `dialux_session_call` with operation `export_report`. Inspect the native PDF for the product data, room results, glare maxima and margin. For a table of every direction, retain the individual samples from the prepare response alongside the native report.

## Verify an installation

From the extracted ZIP root, run the following in PowerShell 7 to compare the installed MCP schema and DIALux build with the tested baseline.

~~~powershell
.\scripts\check-mcp-contract.ps1 -Mode Verify
~~~

The reference office test used two equivalent input drawings in metres and millimetres, ten Philips DN510B 910505105014 downlights and five eye positions at 1.20 m with four directions per position. DIALux returned an average of 576.48 lx, uniformity of 0.788, peak observer UGR of 17.895 and a 0.50 m workplane margin. These values apply to the simulated room and the tested views only. Supply and verify your own manufacturer files and geometry.

# Engineering validation rules

## Geometry and surfaces

- Keep coordinates/heights in metres, areas in square metres, angles with an explicit unit, illuminance in lux, flux in lumens and power in watts. Reflectance, maintenance factor and uniformity are fractions. Record any conversion with its source value, unit and scale factor. At the site boundary coordinates are degrees; read the [native location contract](../dialux-location-contract.md) before writing native fields.
- Validate a known drawing dimension independently of the file's units. Inspect origin, axes, rotation, level offsets and north when relevant. Close polygons, check intersections or duplicates, and verify nominal ceiling heights, room contact, openings, furniture and sharing of voids before any calculation affected by them. Use topology warnings as prompts for review, not room facts. For CAD or BIM changes, record the geometry revision and check whether imported identities and room boundaries still map to the approved scope.
- Distinguish task area, immediate surroundings, background, walls, ceilings, cylindrical/vertical targets and floor areas. Record each target's plane, height, orientation and excluded edge/margin. Use its matching DIALux scene and result grid. A whole-room horizontal average cannot establish a desk, vertical plane, UGR at an observer, daylight indicator, or an emergency escape-route metric.
- STF markers carry no luminaire photometry. The MCP importer transfers marginal zones using tagged comments. Check the stored margin after importing because other readers may ignore these comments. STF lacks actual floor elevations. Multiple floors are separated horizontally, columns become furniture, and openings require separate work. A zero-height working plane is imported at 0.85 m by the upstream STF path. Confirm the imported geometry.

## Lighting evidence

| Item | Acceptable basis | Inference to avoid |
| --- | --- | --- |
| Activity and criteria | Project schedule and governing standard or explicitly cited benchmark, with edition, row/section, scope and authority | Substituting a convenient local profile for a similar-sounding space or claiming a standard applies because it is listed |
| Photometry | Exact manufacturer model, output/driver/optic variant, file source and hash, orientation and mounting data | Generic wattage, family name, tags guessed from drawings, an IFC/STF marker, or a file from a different output variant |
| CRI / Ra | Model-specific documented or measured value | Product names or a generated native spectrum's default CRI |
| Maintenance and optical materials | Project factors or an explicitly authorized, documented design assumption | A default disguised as an installed property or manufacturer evidence |
| Workplane metrics | Actual grid/scene; average, minimum and uniformity checked for internal coherence | Using the maximum in the uniformity denominator |
| Glare | Appropriate tabular conditions or a matching observer, view and geometry calculation, identified as such | Presenting tabular glare as a measured site result or applying it to the wrong scene/layout |
| Design alternatives | Calculated with a comparable scene, grid, scope and reliability | Calling an estimate or intermediate calculation the final selected design |

`dialux_check_results` distinguishes missing or inconsistent evidence from a failed metric. A comparison can remain inconclusive even when some criteria fail. Display per-metric status and applicable units. Escalate discrepancies where model evidence and manufacturer specifications conflict. Keep mock inputs and results explicitly synthetic in demos.

## Standards and review

- Use indoor-workplace, outdoor, emergency and daylight methods separately. Decide which category and edition applies before obtaining numeric requirements. A national adoption may differ in legal status, scope or edition.
- For Moroccan work, confirm IMANOR edition/adoption and local authority, client or tender requirements where relevant. Morocco's legal register determines which standards have been made mandatory; a catalog entry is a publication record. Keep adopted national edition separate from the parent EN/ISO designation. See [source catalog](sources.md).
- The eight INRS French office task IDs refer to the published excerpt. The release requires supplied cited criteria for four baseline metrics: task illuminance, uniformity, tabular glare limit and Ra. The dedicated UNE PDF parser serves its supported Spanish source. Other jurisdictions and activities can be checked against explicitly supplied cited criteria. Use authorized excerpts/data as permitted and store only what the workflow requires.
- Reuse only checked calculations bound to the requested input/setting revision and exact mode, scene, room and surface scope. Re-evaluate engineering requirements if their source or applicability changes, even when the underlying numerical calculation is still usable. Use [result evidence](result-evidence.md) for the verification boundary. Keep measured/calculated values distinguishable from derived metrics and reviewing decisions.
- Engineering review should resolve mixed-use rooms, unmodeled areas, uncertainty near thresholds, qualitative requirements and evidence for any special-use claim. Report design checks as conditional if inputs are hypothetical or requirements still need confirmation.

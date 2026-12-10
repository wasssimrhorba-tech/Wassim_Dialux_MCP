# Native site and location contract

This contract describes the installed DIALux evo 14.1 assembly build `5.14.1.2` on Windows x64 with .NET 8. Site updates use original project objects and transactions. The isolated host owns a separate project; it does not update an existing desktop instance. See [the native API contract](dialux-automation-contract.md) for execution contexts and lifecycle requirements.

## Inputs and native units

| MCP input | Required representation | Native representation |
|---|---|---|
| `longitude_degrees` | Explicit finite number in `[-180, 180]`, east positive | `ISite.Longitude`, double radians |
| `latitude_degrees` | Explicit finite number in `[-90, 90]`, north positive | `ISite.Latitude`, double radians |
| `time_zone_id` | Explicit Windows time-zone identifier | `System.TimeZoneInfo`, persisted using `ToSerializedString()` |
| `location` | Nonblank supplied label | `ISite.Location`, string |
| North orientation | Separate confirmed drawing/site input | `NorthDeviation`, radians, backed by the contained north-arrow transform |

The MCP boundary accepts degrees. Convert to radians exactly once before assigning native geographic coordinates: `radians = degrees × π / 180`. The installed location catalog performs the same degree-to-radian conversion. Never write a human-facing degree value directly into the native radian field.

The location label does not determine coordinates, time zone or north. Coordinates do not determine drawing azimuth. The preparation helper leaves north unchanged rather than inferring it from a place name, building orientation or window location.

## Time zone and daylight saving

`TimeZone` is a full project time-zone object, not an integer UTC offset. `TimeZoneInfo.FindSystemTimeZoneById` resolves the supplied Windows identifier. Serialization retains the identifier, base offset and adjustment rules, and readback returns the actual stored native values.

The geometry-facing `Timezone` getter uses `TimeZone.BaseUtcOffset.Hours`; this is distinct from the full serialized project object. Do not use that integer getter as a complete civil-time contract, especially for fractional-hour offsets or date-dependent daylight saving.

There is no separate DST boolean in the inspected `ISiteParams`, `SiteParams` or `SiteRepresentationData` contract. A zone's `SupportsDaylightSavingTime` indicates that it has adjustment rules; it does not establish whether DST applies on a particular date. Evaluate the selected zone's rules for that date when needed. The time zone must be supplied rather than inferred from coordinates or the machine's current zone.

## Native objects and transaction context

| Assembly | Original type | Role |
|---|---|---|
| `Dialux.ProjectData.Interfaces.dll` | `Dial.Dialux.ProjectData.Interfaces.RepresentationParams.ISiteParams` | Geographic, time-zone, label and north properties |
| `Dialux.ProjectData.RepresentationParams.dll` | `Dial.Dialux.ProjectData.RepresentationParams.SiteParams` | Initialization parameters; its constructor defaults to `TimeZoneInfo.Local` |
| `Dialux.ProjectData.dll` | `Dial.Dialux.ProjectData.InstanceObjects.Site` | Public native project object implementing the site contract |
| `Dialux.ProjectData.dll` | `Dial.Dialux.ProjectData.RepresentationData.SiteRepresentationData` | Undoable storage and serialization |
| `Dialux.InteractionViewModels.dll` | `Dial.Dialux.InteractionViewModels.SiteViewModels.LocationViewModel` | Original transactional application update path |
| `Dialux.ProjectData.Interfaces.dll` | `Dial.Dialux.ProjectData.Interfaces.TransformableExtension` | North-angle/arrow-transform mapping |
| `Dialux.ProjectDataService.dll` | `Dial.Dialux.ProjectDataService.Services.Commands.ProjectOperations` | Native site creation in an existing project |

The application location view model assigns latitude, longitude, time zone and location in one native project transaction. Representation setters record undo fields and publish `LightParamsChanged`. Assigning fields on a detached object does not reproduce this project lifecycle.

The helper obtains the actual site from its host's object manager, validates the explicit inputs, updates the four location fields in an original transaction and returns values read from that object. Native `CreateProject` alone does not create a site. The original STF builder requires a site, so preparation creates one first with installed norm/profile, maintenance, energy and obtrusive-light defaults. Required site property sets must survive desktop reload.

## North mapping

The installed transform helper maps `NorthDeviation` to the north arrow's Z rotation with `z = π/2 − NorthDeviation`, including the original wrap correction on readback.

| `NorthDeviation` | Arrow Z rotation | Arrow local +X direction in site axes |
|---|---|---|
| 0 | π/2 | +Y |
| π/2 | 0 | +X |
| π | −π/2 | −Y |
| 3π/2 | −π | −X |

This is a clockwise deviation from site +Y. The public site setter creates a contained north arrow when necessary; writing representation storage alone does not. Persistence records the contained object's transform, rather than an independent `NorthDeviation` scalar in the site's serialized representation. A confirmed drawing-to-site azimuth is needed before changing it.

## Persistence and readback

The native save sequence creates archive information and persistence streams, saves model/geometry/results state with `ProjectManager.Save`, invokes original desktop module callbacks, writes archive metadata, and packages the isolated project root under the original results-unlock lifecycle. The installed compressor uses ZIP/Deflate.

The principal model entries are `Project/ProjectData/ProjectData.dat` and companion `ProjectData.xml`; archive information is `ArchiveInfo/ArchiveInfo.xml`. `StorageSerializer` writes STEP records and companion member-name/index metadata. Site representation persists `Longitude`, `Latitude`, `TimeZoneSerializedString` and `Location` after its base representation. Positional STEP members require their matching schema; text substitution is not a safe project-editing contract.

Loading initializes a project-temp directory, unpacks the archive, runs the original model loader/conversion actions, reconnects native object accessors and geometry, validates results and invokes paired desktop module readers. It is more than reading four site fields. The helper checks required site presets and returns the persisted native location and fixture data.

The saver refuses existing output files and moves its temporary archive into place after native success. Isolated workspace redirection occurs before constructing the native manager because its constructor clears configured project/user temporary folders. These operations do not attach to another desktop project's memory or take over its camera/selection.

A successful readback demonstrates the returned model values for that archive/build. It does not alone establish graphical rendering, report export, a confirmed north angle or lighting compliance. Those need their own original application lifecycles and source evidence, as described in [the automation contract](dialux-automation-contract.md).

## Evidence boundary

The contract comes from selected static metadata/control-flow inspection and the implemented native call paths. [The analysis guide](rea-analysis.md) explains the distinction between static inspection and execution. No precise site coordinates, user screenshots, project archives or decompiled vendor source are distributed as public evidence. Reproduce behavior with your own explicit site inputs and matching installed build.

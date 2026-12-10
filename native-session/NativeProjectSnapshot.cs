using System.Collections;
using System.Text.Json;

// Read a small projection of the live vendor project. Avoid arbitrary getters and object snapshots.
internal static class NativeProjectSnapshot
{
    private const string VerifiedBuild = "5.14.1.2";
    private const string InstanceTypes = "Dial.Dialux.ProjectData.Interfaces.InstanceObjects.";

    internal static bool? IsProjectReady(IReadOnlyDictionary<string, object> roots)
    {
        if (!roots.TryGetValue("IInteractionProjectHandlingModule", out var module) ||
            NativeApi.TryReadMember(module, "ProjectStatus") is not object status)
            return null;
        var command = NativeApi.TryReadMember(status, "CanStartNewCommand");
        var guiLock = NativeApi.TryReadMember(status, "NeedGuiLock");
        var initializing = NativeApi.TryReadMember(status, "ProjectInitializing");
        return command is bool canStart && guiLock is bool locked && initializing is bool loading
            ? canStart && !locked && !loading : null;
    }

    internal static object Run(IReadOnlyDictionary<string, object> roots, JsonElement request)
    {
        var manager = roots["project_manager"];
        string build = RequireVerifiedBuild("Project snapshot");

        var offset = ReadNumber(request, "offset", 0, 0, int.MaxValue);
        var limit = ReadNumber(request, "limit", 50, 1, 200);
        var project = NativeApi.ReadMember(manager, "Project");
        if (project == null)
            return new { build, project_loaded = false, project = (object?)null, offset, limit, next_offset = (long?)null };

        if (IsProjectReady(roots) is not true)
            throw new InvalidOperationException("DIALux has not established stable project geometry. Inspect session status before retrying this read-only inventory.");

        var objectManager = roots["object_manager"];
        var calculationModule = roots["IInteractionResultsHandlingModule"];
        var calculationManager = NativeApi.ReadMember(calculationModule, "SceneCalculationMgr")
            ?? throw new InvalidOperationException("DIALux scene calculation manager is unavailable.");
        var activeScene = NativeApi.ReadMember(calculationManager, "ActiveLightScene");
        var objects = Collection(objectManager, "InstanceObjects").ToArray();
        var rooms = objects.Where(IsRoom).OrderBy(Id).ToArray();
        var fixtures = objects.Where(o => Implements(o, "ILuminaireElement")).OrderBy(Id).ToArray();
        long end = (long)offset + limit;
        return new
        {
            build,
            project_loaded = true,
            project = new { id = Id(project), name = NativeApi.ReadMember(project, "ObjectName"),
                tracking_id = NativeApi.ReadMember(project, "TrackingId"), path = NativeApi.ReadMember(manager, "ProjectFilePath") },
            calculation = new
            {
                is_calculating = NativeApi.ReadMember(calculationManager, "IsCalculating"),
                active_calculation_type_has_results = NativeApi.ReadMember(calculationManager, "ActiveCalculationTypeHasResults"),
                active_light_scene_id = activeScene == null ? (long?)null : Id(activeScene),
                active_light_scene_name = activeScene == null ? null : NativeApi.ReadMember(activeScene, "ObjectName"),
            },
            totals = new { buildings = objects.Count(o => Implements(o, "IBuilding")),
                storeys = objects.Count(o => Implements(o, "IStorey")), rooms = rooms.Length, luminaires = fixtures.Length },
            offset, limit,
            next_offset = end < Math.Max(rooms.Length, fixtures.Length) ? (long?)end : null,
            rooms = rooms.Skip(offset).Take(limit).Select(space => new
            {
                id = Id(space), name = NativeApi.ReadMember(space, "ObjectName"), parent_id = NativeApi.ReadMember(space, "ParentId"),
                has_workplane = NativeApi.ReadMember(space, "HasWorkplane"),
                origin_m = Position(space),
            }).ToArray(),
            luminaires = fixtures.Skip(offset).Take(limit).Select(fixture => new
            {
                id = Id(fixture), name = NativeApi.ReadMember(fixture, "ObjectName"), parent_id = NativeApi.ReadMember(fixture, "ParentId"),
                prototype_identifier = NativeApi.ReadMember(fixture, "Prototype") is object prototype
                    ? NativeApi.ReadMember(prototype, "UniqueIdentifier") : null,
                position_m = Position(fixture),
            }).ToArray(),
            limitations = new[]
            {
                "Read-only live project inventory. Parent IDs represent the native object hierarchy, not an inferred room assignment.",
                "Active-scene result availability is not result extraction, whole-project coverage or evidence of compliance.",
                "Coordinates are native project metres. Confirm CAD/BIM scale, origin and physical alignment separately. Page a stable project with no intervening edits."
            }
        };
    }

    private static int ReadNumber(JsonElement request, string name, int fallback, int min, int max)
    {
        if (!request.TryGetProperty(name, out var element)) return fallback;
        if (element.ValueKind != JsonValueKind.Number || !element.TryGetInt32(out int value) || value < min || value > max)
            throw new ArgumentOutOfRangeException(name, $"Expected an integer from {min} to {max}.");
        return value;
    }

    internal static string RequireVerifiedBuild(string operation)
    {
        var factory = AppDomain.CurrentDomain.GetAssemblies().SingleOrDefault(a => a.GetName().Name == "Dialux.ProjectData.Factory");
        string? build = factory?.GetName().Version?.ToString();
        return build == VerifiedBuild ? build
            : throw new NotSupportedException($"{operation} requires DIALux assembly build {VerifiedBuild}; found {build ?? "unknown"}.");
    }

    internal static IEnumerable<object> Collection(object owner, string name) =>
        (NativeApi.ReadMember(owner, name) as IEnumerable ?? throw new InvalidOperationException($"DIALux collection {name} is unavailable.")).Cast<object>();

    internal static bool IsRoom(object value) => Implements(value, "ISpace") && NativeApi.ReadMember(value, "IsRoom") is true;
    private static bool Implements(object value, string name) => value.GetType().GetInterface(InstanceTypes + name) != null;
    internal static long Id(object value) => NativeApi.ReadMember(value, "ObjectId") is long id
        ? id : throw new InvalidOperationException("DIALux object has no Int64 ObjectId.");

    private static double[]? Position(object value)
    {
        var coordinateSystem = NativeApi.ReadMember(value, "WorldCoordSys");
        if (coordinateSystem == null || NativeApi.ReadMember(coordinateSystem, "Origin") is not object origin) return null;
        double[] point = [Coordinate("X"), Coordinate("Y"), Coordinate("Z")];
        return point.All(double.IsFinite) ? point : null;

        double Coordinate(string axis) => NativeApi.ReadMember(origin, axis) switch
        {
            double number => number,
            float number => number,
            _ => double.NaN
        };
    }
}

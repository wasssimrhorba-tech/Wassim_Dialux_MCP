using System.Collections;
using System.Reflection;
using System.Text.Json;

internal static class NativeRoomProfile
{
    private const string OfficeDomain = "UtilisationProfileDomain.Offices2021";
    private const string SpaceInterface = "Dial.Dialux.ProjectData.Interfaces.InstanceObjects.ISpace";
    private static readonly Guid Europe2021 = new("14b8d56a-f639-4cf3-a284-800ce69413c0");

    internal static object Run(IReadOnlyDictionary<string, object> roots, NativeApi api, JsonElement request)
    {
        if (!request.TryGetProperty("room_id", out var id) || id.ValueKind != JsonValueKind.Number ||
            !id.TryGetInt64(out long roomId) || roomId < 1)
            throw new ArgumentException("room_id must be a positive DIALux room object ID.");
        string? reference = NativeApi.String(request, "profile_reference");
        if (string.IsNullOrWhiteSpace(reference) || !reference.StartsWith("34.", StringComparison.Ordinal))
            throw new ArgumentException("profile_reference must be an exact EN 12464-1:2021 office row, such as 34.5.1.");

        string build = NativeProjectSnapshot.RequireVerifiedBuild("Room profile assignment");
        if (!roots.ContainsKey("project") || NativeProjectSnapshot.IsProjectReady(roots) is not true)
            throw new InvalidOperationException("DIALux needs a loaded, ready project before changing a room profile.");

        object calculation = Require(roots["IInteractionResultsHandlingModule"], "SceneCalculationMgr");
        if (NativeApi.ReadMember(calculation, "IsCalculating") is not false)
            throw new InvalidOperationException("Wait for the original DIALux calculation to finish before changing a room profile.");
        object room = NativeProjectSnapshot.Collection(roots["object_manager"], "InstanceObjects")
            .SingleOrDefault(item => NativeProjectSnapshot.IsRoom(item) && NativeProjectSnapshot.Id(item) == roomId)
            ?? throw new ArgumentException($"DIALux room ID {roomId} was not found in the current project. Refresh the project snapshot.");

        object norm = Require(roots["INormDataModule"], "NormDataService");
        object setting = Require(norm, "CommonUtilisationSettings");
        if (NativeApi.ReadMember(setting, "TemplateGuid") is not Guid template || template != Europe2021)
            throw new NotSupportedException("Room profile assignment supports the active DIALux EN 12464-1:2021 European template.");
        object adapter = Require(roots["IInteractionUtilisationModule"], "UtilisationSettingsAdapter");
        object domain = Items(Invoke(adapter, "GetSpaceInteriorProfileDomains"))
            .SingleOrDefault(item => Equals(NativeApi.ReadMember(item, "DomainName"), OfficeDomain))
            ?? throw new InvalidOperationException("The DIALux EN 12464-1:2021 office profile catalog is unavailable.");
        object entry = Items(Invoke(adapter, "GetSpaceInteriorProfileApplications", domain))
            .SingleOrDefault(item => Equals(NativeApi.ReadMember(item, "ReferenceNumber"), reference))
            ?? throw new ArgumentException($"Office profile {reference} was not found in the active DIALux catalog.");
        Guid profileId = (Guid)Require(entry, "UniqueId");
        object catalogProfile = Invoke(norm, "GetUtilisationProfile", profileId)
            ?? throw new InvalidOperationException("DIALux could not resolve the selected catalog profile.");
        if (!Equals(NativeApi.ReadMember(catalogProfile, "ReferenceNumber"), reference) ||
            !Equals(NativeApi.ReadMember(catalogProfile, "Domain"), OfficeDomain) ||
            NativeApi.ReadMember(catalogProfile, "IsUserDefined") is not false)
            throw new InvalidOperationException("DIALux returned a profile that does not match the selected built-in office row.");

        object previousProfile = Require(room, "ProfilePropertySet");
        var previous = ReadProfile(previousProfile);
        var workplaneBefore = ReadWorkplane(room);
        bool changed = previous.unique_id != profileId || previous.reference != reference;
        object? transaction = null;
        if (changed)
        {
            object operations = Require(roots["services"], "SpatialStructureOperations");
            Type roomType = room.GetType().GetInterface(SpaceInterface)!;
            Array rooms = Array.CreateInstance(roomType, 1);
            rooms.SetValue(room, 0);
            transaction = api.Transact(() =>
            {
                Invoke(operations, "SetNewCommonUtilisationProfile", rooms, catalogProfile, setting);
                var applied = ReadProfile(Require(room, "ProfilePropertySet"));
                if (applied.unique_id != profileId || applied.reference != reference)
                    throw new InvalidOperationException("The DIALux room profile readback differs from the requested catalog row.");
                return null;
            });
        }

        var current = ReadProfile(Require(room, "ProfilePropertySet"));
        bool hasResults = NativeApi.ReadMember(calculation, "ActiveCalculationTypeHasResults") is true;
        bool continuationRequired = NativeApi.ReadMember(calculation, "CanStartContinueCalculation") is true;
        return new
        {
            build,
            status = changed ? "updated" : "unchanged",
            room = new { id = roomId, name = NativeApi.ReadMember(room, "ObjectName") },
            previous_profile = previous,
            applied_profile = current,
            workplane_before = workplaneBefore,
            workplane = ReadWorkplane(room),
            calculation = new
            {
                active_calculation_type_has_results = hasResults,
                can_start_continue_calculation = continuationRequired,
                requires_recalculation_before_verification = changed || continuationRequired || !hasResults
            },
            transaction,
            project_saved = false
        };
    }

    private sealed record Profile(Guid unique_id, string? reference, string? application, double? maintained_illuminance_lx,
        double? effective_maintained_illuminance_lx, double? minimum_uniformity_u0, double? maximum_ugr, double? minimum_ra, bool? is_modified);

    private static Profile ReadProfile(object profile) => new(
        (Guid)Require(profile, "UniqueId"), NativeApi.ReadMember(profile, "ReferenceNumber") as string,
        NativeApi.ReadMember(profile, "Application") as string, Number(profile, "MaintenanceIlluminance"),
        Number(profile, "ModifiedMaintenanceIlluminance"), Number(profile, "Uniformity"),
        Number(profile, "UnifiedGlareRating"), Number(profile, "ColourRenderingIndex"),
        NativeApi.ReadMember(profile, "IsModified") as bool?);

    private static object? ReadWorkplane(object room) => NativeApi.ReadMember(room, "Workplane") is object workplane
        ? new { id = NativeProjectSnapshot.Id(workplane), height_m = Number(workplane, "Height"), margin_m = Number(workplane, "Margin") }
        : null;

    private static double? Number(object target, string name) => NativeApi.ReadMember(target, name) switch
    {
        double value when double.IsFinite(value) && value >= 0 => value,
        float value when float.IsFinite(value) && value >= 0 => value,
        _ => null
    };

    private static object Require(object target, string name) => NativeApi.ReadMember(target, name)
        ?? throw new InvalidOperationException($"DIALux member {name} is unavailable.");

    private static IEnumerable<object> Items(object? values) => (values as IEnumerable
        ?? throw new InvalidOperationException("The DIALux profile catalog did not return a collection.")).Cast<object>();

    private static object? Invoke(object target, string name, params object[] arguments)
    {
        const BindingFlags flags = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
        MethodInfo? method = target.GetType().GetMethods(flags).SingleOrDefault(candidate => candidate.Name == name &&
            !candidate.ContainsGenericParameters && candidate.GetParameters() is var parameters && parameters.Length == arguments.Length &&
            parameters.Select((parameter, index) => parameter.ParameterType.IsInstanceOfType(arguments[index])).All(matches => matches));
        return (method ?? throw new MissingMethodException(target.GetType().FullName, name)).Invoke(target, arguments);
    }
}

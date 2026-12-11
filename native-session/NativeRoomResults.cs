using System.Collections;
using System.Text.Json;
using System.Windows;

internal static class NativeRoomResults
{
    internal static object Run(IReadOnlyDictionary<string, object> roots, JsonElement request)
    {
        string build = NativeProjectSnapshot.RequireVerifiedBuild("Room results display");
        if (!request.TryGetProperty("room_id", out var id) || !id.TryGetInt64(out long roomId) || roomId < 1)
            throw new ArgumentException("Provide a positive native room ID.");
        if (!roots.ContainsKey("project") || NativeProjectSnapshot.IsProjectReady(roots) is not true)
            throw new InvalidOperationException("Open a ready project before displaying room results.");

        const string interaction = "IInteractionResultsHandlingModule";
        object calculation = Read(roots[interaction], "SceneCalculationMgr");
        if (Read(calculation, "IsCalculating") is not false ||
            Read(calculation, "CanStartContinueCalculation") is not false ||
            Read(calculation, "ActiveCalculationTypeHasResults") is not true)
            throw new InvalidOperationException("The active scene needs a completed, current calculation.");
        long sceneId = NativeProjectSnapshot.Id(Read(calculation, "ActiveLightScene"));
        object room = NativeProjectSnapshot.Collection(roots["object_manager"], "InstanceObjects")
            .SingleOrDefault(item => NativeProjectSnapshot.IsRoom(item) && NativeProjectSnapshot.Id(item) == roomId)
            ?? throw new ArgumentException($"Room {roomId} is absent from the current project.");
        long planeId = NativeProjectSnapshot.Id(Read(room, "Workplane"));
        object contexts = Read(roots["IInteractionViewManagerModule"], "ViewContextMgr");
        object context = Items(Read(contexts, "Contexts")).SingleOrDefault(item =>
            ReferenceEquals(NativeApi.TryReadMember(item, "InstanceObject"), room))
            ?? throw new InvalidOperationException("The native view context for this room is unavailable.");
        Set(contexts, "ActiveContext", context);

        object modeControl = Read(Read(roots["application"], "MainWindow"), "ModusControl");
        object tool = Read(roots["IInteractionToolsModule"], "ResultsMonitorTool");
        if (Read(modeControl, "ShowResultsMonitor") is not true)
        {
            object toolManager = Read(roots["IInteractionToolManagementModule"], "ToolMgr");
            Set(toolManager, "UseSideTools", true);
            if (Read(modeControl, "ShowResultsMonitor") is not true)
                Set(toolManager, "ActiveSideTool", tool);
            var command = Items(Read(modeControl, "CommandBindings"))
                .Select(binding => Read(binding, "Command"))
                .OfType<System.Windows.Input.RoutedCommand>().Single(c => c.Name == "ShowSideTool");
            if (Read(modeControl, "ShowResultsMonitor") is not true)
                command.Execute(null, (IInputElement)modeControl);
        }
        if (Read(modeControl, "ShowResultsMonitor") is not true)
            throw new InvalidOperationException("DIALux did not open the native results monitor in the current mode.");

        object resultsManager = Read(roots[interaction], "ResultsMonitorMgr");
        if (!ReferenceEquals(NativeApi.TryReadMember(resultsManager, "ResultContext"), room))
            Set(resultsManager, "ResultContext", room);
        if (Read(resultsManager, "IsActivated") is not true)
            Set(resultsManager, "IsActivated", true);
        object monitor = Read(tool, "ViewModel");
        object row = Items(Read(monitor, "ResultMonitorItems")).SingleOrDefault(item =>
            NativeApi.TryReadMember(Read(item, "Result"), "CalculationElement") is object plane &&
            NativeProjectSnapshot.Id(plane) == planeId)
            ?? throw new InvalidOperationException("The room workplane is absent from the current results monitor.");
        object result = Read(row, "Result");
        if (Read(result, "ExistsResult") is not true || !Equals(Read(result, "LightSceneId"), sceneId))
            throw new InvalidOperationException("The workplane result does not match the active lighting scene.");
        Set(Read(monitor, "Selection"), "SelectedResultsMonitorItem", row);
        Set(row, "ShowContent", true);
        return new
        {
            build, room_id = roomId, room_name = Read(room, "ObjectName"),
            workplane_id = planeId, workplane_name = Read(row, "ObjectName"), light_scene_id = sceneId,
            average_lx = Number(result, "Average"), uniformity_u0 = Number(result, "AvgUniformity"),
            panel_visible = true, row_expanded = Read(row, "ShowContent") is true
        };
    }

    private static object Read(object target, string name) => NativeApi.ReadMember(target, name)
        ?? throw new InvalidOperationException($"DIALux member {name} is unavailable.");

    private static void Set(object target, string name, object value)
    {
        var property = target.GetType().GetProperty(name)
            ?? throw new InvalidOperationException($"DIALux property {name} is unavailable.");
        property.SetValue(target, value);
    }

    private static IEnumerable<object> Items(object collection) => ((IEnumerable)collection).Cast<object>();

    private static double Number(object result, string name) =>
        Read(Read(result, name), "Number") is double value && double.IsFinite(value)
            ? value : throw new InvalidOperationException($"No numerical result for {name}.");
}

using System.IO;
using System.Reflection;
using System.Runtime.ExceptionServices;
using System.Windows.Threading;
using Dial.Dialux.GeometryBase;
using Dial.Dialux.GeometryBase.GeometryManager;
using Dial.Dialux.GeometryBase.Task;
using Dial.Dialux.ProjectData.Interfaces.RepresentationParams;
using Dial.Dialux.ProjectData.Utilities;
using Dial.Dialux.ResultsInterpreter.Interface;

using ResultFactory = Dial.Dialux.ResultsInterpreter.Factory.Factory;

internal static class NativeCalculation
{
    public static object Run(NativeHost host, int timeoutSeconds = 180)
    {
        var geometry = (IGeometryResultsManager)host.Module.GeometryMgr;
        var site = host.Module.ProjectMgr.Project.Sites.Single();
        var scene = site.LightScenes.FirstOrDefault(ls => ls.ControlGroups.Any())
            ?? throw new InvalidOperationException("The native project has no populated light scene.");
        using var provider = new NativeRender.ActiveViewProvider(host.Module.GeometryMgr.CreateViewSettings(), host.Module.GeometryMgr);
        var view = provider.ActiveGeometryView;
        view.ViewContextId = site.ObjectId;
        host.Module.GeometryMgr.ViewProvider = provider;
        host.Module.GeometryMgr.ActiveLightScene = scene.ObjectId;
        var options = new Dial.Dialux.InteractionResultsHandling.SceneCalculation.CalculationSettings(
            host.Settings, host.Paths, geometry).CalculationOptions;
        options.UserDefinedCalcExtProcPath = Dial.Dialux.App.Core.Services.FilePathProvider.PlatformDirectory;
        options.PipeStreamTypeNamedPipes = true;
        options.CalcModeDefault = true;
        options.ContextDependentCalculation = false;

        // Use evo's complete calculator, including native message dispatch and result-handle
        // lifecycle. A successful low-level kernel task alone does not update that model state.
        var calculatorType = Assembly.Load("Dialux.InteractionResultsHandling").GetType(
            "Dial.Dialux.InteractionResultsHandling.LightSceneCalculation.LightSceneCalculator", throwOnError: true)!;
        var dispatcher = NativeDispatcher.Create();
        var calculator = Activator.CreateInstance(calculatorType, dispatcher, host.Module.ProjectMgr, geometry)
            ?? throw new InvalidOperationException("DIALux could not construct its original light-scene calculator.");
        var start = calculatorType.GetMethod("StartCalculationAsync", BindingFlags.Instance | BindingFlags.NonPublic)
            ?? throw new MissingMethodException(calculatorType.FullName, "StartCalculationAsync");
        Console.Error.WriteLine("Starting original DIALux LightSceneCalculator with native light-texture generation.");
        try
        {
            if (!(bool)start.Invoke(calculator, new object?[] { scene, null, false, true, false, options, false, false })!)
                throw new InvalidOperationException("DIALux declined to start light-scene calculation.");
        }
        catch (TargetInvocationException error) when (error.InnerException != null)
        {
            ExceptionDispatchInfo.Capture(error.InnerException).Throw();
            throw;
        }
        var task = (AsyncTask?)calculatorType.BaseType!.GetProperty("AsyncTaskState", BindingFlags.Instance | BindingFlags.NonPublic)!.GetValue(calculator)
            ?? throw new InvalidOperationException("The original DIALux calculator returned no asynchronous task.");
        var completion = new DispatcherFrame();
        task.Error += (_, message) => Console.Error.WriteLine(message.Value);
        task.Finished += (_, _) => completion.Continue = false;
        bool timedOut = false;
        var timer = new DispatcherTimer { Interval = TimeSpan.FromSeconds(timeoutSeconds) };
        timer.Tick += (_, _) => { timedOut = true; timer.Stop(); task.Cancel(); };
        timer.Start();
        try
        {
            if (!task.HasFinished)
                System.Windows.Threading.Dispatcher.PushFrame(completion);
        }
        finally { timer.Stop(); }
        if (timedOut)
            throw new TimeoutException("DIALux native calculation exceeded the requested deadline.");
        if (!task.HasSucceeded)
            throw new InvalidOperationException("DIALux calculation failed: " + task.CurrentState + " " + task.ErrorMessage);
        var nativeHandle = scene.ResultsHandleOfActiveCalcType
            ?? throw new InvalidDataException("DIALux completed without a native light-scene results handle.");

        var workplanes = new List<object>();
        foreach (var room in host.Module.ObjectMgr.GetAllSpaces().Where(space => space.IsRoom && space.HasWorkplane))
        {
            var surface = room.Workplane;
            var parameter = surface.SurfaceParameterContainer.Parameters.FirstOrDefault(p =>
                p.ResultType == CalcResultType.HorizontalIllum || p.ResultType == CalcResultType.PerpendicularIllum)
                ?? throw new InvalidOperationException("No native illuminance parameter exists for " + room.ObjectName);
            var element = ResultFactory.CreateCalculationSurfaceResultsElement(host.ResultsManagerHandle,
                surface, parameter.Id, scene.ObjectId, geometry.DefaultContextId,
                new PrecisionInfo(ResultDecimalPlaces.DC_4, 1));
            var result = element.GetResultChecked();
            workplanes.Add(new
            {
                room_id = room.ObjectId, room_name = room.ObjectName, surface_id = surface.ObjectId,
                height_m = surface.Height, margin_m = surface.Margin, area_m2 = surface.Area,
                user_defined_margin = surface.IsUserDefinedMargin,
                parameter = parameter.ResultType.ToString(),
                native_statistics = new { minimum_lx = result.MinValue, average_lx = result.AverageValue, maximum_lx = result.MaxValue, uniformity_u0 = result.MeanUniformity },
                result.PointCountX, result.PointCountY, result.NumValidPoints
            });
        }
        GC.KeepAlive(calculator);
        return new
        {
            engine = "DIALux native light-scene calculation",
            calculation_api = calculatorType.FullName + ".StartCalculationAsync",
            calculation_executed = true, state = task.CurrentState.ToString(),
            light_scene_id = scene.ObjectId, context_id = geometry.DefaultContextId,
            native_results_handle_id = nativeHandle.ObjectId,
            direct_only = options.CalcModeDirectOnly, default_mode = options.CalcModeDefault,
            native_light_textures = host.Module.GeometryMgr.HasLightTextures,
            observers = ObserverOperations.Read(host,scene.ObjectId,geometry.DefaultContextId),
            workplanes,
            image_generation = "Use dialux_render_native; images are exported only by the original DIALux renderer."
        };
    }
}

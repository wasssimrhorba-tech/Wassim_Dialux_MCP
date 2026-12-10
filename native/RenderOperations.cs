using System.IO;
using System.Text.Json;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Dial.Dialux.App.Core.Settings;
using Dial.Dialux.GeometryBase;
using Dial.Dialux.GeometryBase.GeometryManager;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.RepresentationItems;
using Dial.Dialux.ProjectData.Interfaces.RepresentationParams;
using Dial.Dialux.ProjectData.Utilities;
using Dial.MathTypes;
using Forms = System.Windows.Forms;


internal static class NativeRender
{
    internal sealed class ActiveViewProvider(IView view, IGeometryManager geometry) : IViewProvider, IDisposable
    {
        public IView ActiveGeometryView { get; private set; } = view;

        public void Dispose()
        {
            geometry.CancelRedraw();
            // Original ViewManager.OnProjectClosed deactivates the view before ViewHistory.Clear disposes it.
            IView? active = ActiveGeometryView;
            ActiveGeometryView = null!;
            active?.Dispose();
        }
    }

    internal static void InitializeRenderWindow(NativeHost host, int width, int height)
    {
        // Original RenderView.InitSceneGraph supplies a WinForms Panel HWND to this same API.
        var window = new Forms.Form
        {
            Text = "DIALux native render host",
            ShowInTaskbar = false,
            AutoScaleMode = Forms.AutoScaleMode.None,
            ClientSize = new System.Drawing.Size(width, height),
            StartPosition = Forms.FormStartPosition.Manual,
            Location = new System.Drawing.Point(0, 0)
        };
        var panel = new Forms.Panel { Dock = Forms.DockStyle.Fill };
        window.Controls.Add(panel);
        host.RenderContext = window;
        window.Show();
        window.Update();
        if (!host.Module.GeometryMgr.CreateRenderWindow(new WindowHandle(panel.Handle)))
            throw new InvalidOperationException("DIALux could not create its original OpenGL render window.");
        host.Module.GeometryMgr.OnResize(panel.ClientSize.Width, panel.ClientSize.Height);
    }

    public static object Run(NativeHost host, string inputPath, string outputPath, JsonElement request)
    {
        if (request.ValueKind != JsonValueKind.Object)
            throw new ArgumentException("Render options must be a JSON object.");
        string[] allowed = ["width", "height", "view_type", "view_mode", "context_id", "light_scene_id",
            "false_colors", "false_color_type", "interpolation", "light_textures", "texture_timeout_seconds"];
        foreach (var property in request.EnumerateObject())
            if (!allowed.Contains(property.Name, StringComparer.Ordinal))
                throw new ArgumentException("Unknown render option: " + property.Name);
        int width = request.TryGetProperty("width", out var w) ? w.GetInt32() : 1600;
        int height = request.TryGetProperty("height", out var h) ? h.GetInt32() : 1000;
        if (width < 64 || width > 8192 || height < 64 || height > 8192 || (long)width * height > 32_000_000)
            throw new ArgumentOutOfRangeException(nameof(request), "Image dimensions must be 64..8192 with at most 32 million pixels.");
        ViewType type = ReadEnum(request, "view_type", ViewType.Renderer);
        ViewMode mode = ReadEnum(request, "view_mode", type == ViewType.Renderer ? ViewMode.Solid : ViewMode.Wireframe);
        bool falseColors = request.TryGetProperty("false_colors", out var fc) && fc.GetBoolean();
        bool lightTextures = request.TryGetProperty("light_textures", out var lt) ? lt.GetBoolean() : type == ViewType.Renderer && mode == ViewMode.Solid;
        int textureTimeout = request.TryGetProperty("texture_timeout_seconds", out var timeout) ? timeout.GetInt32() : 120;
        if (textureTimeout < 1 || textureTimeout > 3600)
            throw new ArgumentOutOfRangeException(nameof(request), "texture_timeout_seconds must be 1..3600.");
        FalseColorsType colorType = ReadEnum(request, "false_color_type", FalseColorsType.Illuminance);
        string interpolation = request.TryGetProperty("interpolation", out var ip) ? ip.GetString() ?? "" : "Smooth";
        if (interpolation != "Smooth" && interpolation != "Stepped")
            throw new ArgumentException("interpolation must be Smooth or Stepped.");
        if (colorType != FalseColorsType.Illuminance && colorType != FalseColorsType.Luminance)
            throw new ArgumentException("false_color_type must be Illuminance or Luminance.");
        if ((falseColors || lightTextures) && (type != ViewType.Renderer || mode != ViewMode.Solid))
            throw new ArgumentException("Light textures and false colors require view_type Renderer and view_mode Solid.");
        if (falseColors && !lightTextures)
            throw new ArgumentException("Calculated false colors require light_textures=true.");
        string output = Path.GetFullPath(outputPath);
        if (!Path.GetExtension(output).Equals(".png", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("The native screenshot output must have a .png extension.");
        if (File.Exists(output) || Directory.Exists(output))
            throw new IOException("Screenshot output must be new; existing files are never overwritten: " + output);
        string directory = Path.GetDirectoryName(output)!;
        if (!Directory.Exists(directory))
            throw new DirectoryNotFoundException("Screenshot output directory must already exist: " + directory);

        var geometry = host.Module.GeometryMgr;
        InitializeRenderWindow(host, width, height);
        Console.Error.WriteLine("Loading saved EVO geometry and results for the original DIALux renderer.");
        object archive = NativeArchive.Read(host, inputPath);
        var project = host.Module.ProjectMgr.Project
            ?? throw new InvalidDataException("The EVO archive contains no native project.");
        var sites = project.Sites.ToArray();
        if (sites.Length != 1)
            throw new NotSupportedException("Rendering requires an EVO project with exactly one native site.");
        var context = request.TryGetProperty("context_id", out var contextId)
            ? host.Module.ObjectMgr.InstanceObjects.OfType<ISpatialStructureElement>().SingleOrDefault(item => item.ObjectId == contextId.GetInt64())
                ?? throw new ArgumentException("context_id does not identify a spatial structure element in this EVO.")
            : host.Module.ObjectMgr.GetAllSpaces().FirstOrDefault(space => space.IsRoom) as ISpatialStructureElement ?? sites[0];
        var scenes = sites[0].LightScenes.ToArray();
        var scene = request.TryGetProperty("light_scene_id", out var sceneId)
            ? scenes.SingleOrDefault(item => item.ObjectId == sceneId.GetInt64())
                ?? throw new ArgumentException("light_scene_id does not identify a light scene in this EVO.")
            : scenes.FirstOrDefault(item => item.ControlGroups.Any());
        if (lightTextures && scene == null)
            throw new InvalidDataException("The EVO contains no populated light scene for calculated rendering.");
        if (scene != null)
            geometry.ActiveLightScene = scene.ObjectId;

        using var activeView = new ActiveViewProvider(geometry.CreateViewSettings(), geometry);
        IView view = activeView.ActiveGeometryView;
        geometry.ViewProvider = activeView;
        view.ViewContextId = context.ObjectId;
        view.Type = type;
        view.Mode = mode;
        view.UserCoordinateSystem = context.WorldCoordSys;
        view.SpaceViewViaFragmentShader = host.Settings.CadSettings.EnableSpaceViewViaFragmentShader;
        view.FloorSlabIfCameraAbove = context is not IBuilding && context is not Dial.Dialux.ProjectData.Interfaces.InstanceObjects.ISite;
        view.RoofIfCameraBelow = view.FloorSlabIfCameraAbove;
        view.SuspendedCeilingIfCameraBelow = view.FloorSlabIfCameraAbove;
        view.Spaces = true;
        view.Darken = false;
        view.SkyBox = false;
        view.RealtimeLight = false;
        // ShowFalseColorPreview is the original realtime preview, not a calculated illuminance image.
        view.ShowFalseColorPreview = false;
        view.FalseColorPreviewConfig = project.FalseColorPreviewConfiguration.FalseColorPreviewConfig;
        view.BackgroundColor = type == ViewType.Renderer ? new RgbColor(0f, 0f, 0f) : new RgbColor(1f, 1f, 1f);
        view.WireframeColor = type == ViewType.Renderer ? new RgbColor(1f, 1f, 1f) : new RgbColor(0f, 0f, 0f);
        host.Settings.LanguageSettings.LightTechUnitSystem = Dial.Dialux.Classlib.Interfaces.LightTechUnitSystem.European;
        var palette = host.ServiceModule.ColorTable;
        palette.SelectedFalseColorType = colorType;
        palette.UseContinousShader = interpolation == "Smooth";
        geometry.ReloadShader();
        geometry.FalseColorsType = colorType;
        view.LightTextureMode = falseColors ? LightTextureMode.FalseColors : lightTextures ? LightTextureMode.Default : LightTextureMode.LightTexturesOff;
        // The native camera computes framing and projection; no replacement camera math is used.
        view.SetDefaultCameraPosition(geometry.ScreenSizeX, geometry.ScreenSizeY, resetFovY: true);
        object? textureGeneration = lightTextures ? GenerateLightTextures(host, scene!, textureTimeout) : null;
        PumpDispatcher();
        geometry.Redraw(view, force: true);
        var statistics = geometry.GetRenderStatistics();
        if (statistics.PrimitiveCount <= 0 && statistics.MeshCount <= 0)
            throw new InvalidDataException("DIALux rendered no scene primitives; screenshot export was rejected.");
        Console.Error.WriteLine("Capturing the original DIALux IView.MakeScreenshot PNG.");
        using var screenshot = view.MakeScreenshot(ScreenshotFormat.Png, width, height)
            ?? throw new InvalidDataException("DIALux IView.MakeScreenshot returned no image.");
        ValidateScreenshot(screenshot, width, height);
        screenshot.Position = 0;
        using (var file = new FileStream(output, FileMode.CreateNew, FileAccess.Write, FileShare.None))
            screenshot.CopyTo(file);
        var camera = view.Camera;
        return new
        {
            operation = "render",
            archive,
            output_path = output,
            renderer_method = "Dial.Dialux.ProjectData.Interfaces.RepresentationItems.IView.MakeScreenshot(ScreenshotFormat.Png, width, height)",
            renderer_assembly = view.GetType().Assembly.GetName().Name,
            renderer_version = view.GetType().Assembly.GetName().Version?.ToString(),
            renderer_name = geometry.RendererName,
            render_system = RenderSystemType.OpenGL.ToString(),
            native_view_id = view.Id,
            view_type = view.Type.ToString(),
            view_mode = view.Mode.ToString(),
            context_id = context.ObjectId,
            context_name = context.ObjectName,
            light_scene_id = scene?.ObjectId,
            light_texture_mode = view.LightTextureMode.ToString(),
            calculated_light_textures = lightTextures,
            texture_generation = textureGeneration,
            false_colors = falseColors,
            false_color_type = falseColors ? colorType.ToString() : null,
            quantity = falseColors ? colorType == FalseColorsType.Illuminance ? "illuminance" : "luminance" : null,
            unit = falseColors ? colorType == FalseColorsType.Illuminance ? "lx" : "cd/m2" : null,
            interpolation = falseColors ? interpolation : null,
            color_scale = falseColors ? palette.AllSteps.Select(step => new { value = step.Value, argb = step.Color.ARGB }).ToArray() : null,
            legend_in_image = false,
            camera = new
            {
                position_m = new[] { camera.Position.X, camera.Position.Y, camera.Position.Z },
                direction = new[] { camera.Direction.X, camera.Direction.Y, camera.Direction.Z },
                up = new[] { camera.Up.X, camera.Up.Y, camera.Up.Z },
                perspective = camera.Perspective,
                field_of_view = camera.FovY,
                target_distance_m = camera.TargetDistance,
                ortho_height_m = camera.OrthoHeight,
                framing_method = "IView.SetDefaultCameraPosition"
            },
            width,
            height,
            bytes = screenshot.Length,
            scene_statistics = new { statistics.VertexCount, statistics.PrimitiveCount, statistics.MeshCount, statistics.BatchCount },
            host_context = "isolated native OpenGL WinForms Panel; saved EVO model and results; no running desktop process modified",
            working_directory = host.WorkingDirectory,
            calculation_executed = false,
            source_project_modified = false,
            blank_image_check = "decoded PNG, requested dimensions, visible content and pixel variation"
        };
    }

    private static T ReadEnum<T>(JsonElement request, string name, T fallback) where T : struct, Enum
    {
        if (!request.TryGetProperty(name, out var value))
            return fallback;
        string? text = value.GetString();
        if (text == null || !Enum.GetNames<T>().Contains(text, StringComparer.Ordinal) || !Enum.TryParse<T>(text, out var result))
            throw new ArgumentException(name + " must be one of: " + string.Join(", ", Enum.GetNames<T>()));
        return result;
    }

    private static object GenerateLightTextures(NativeHost host, ILightScene scene, int timeoutSeconds)
    {
        var geometry = host.Module.GeometryMgr;
        var results = scene.ResultsHandleOfActiveCalcType
            ?? throw new InvalidDataException("The saved EVO has no native results handle for this light scene and active calculation type. Calculate and save the light scene in DIALux before requesting calculated rendering.");
        if (!geometry.CheckAnyResultsPresent())
            throw new InvalidDataException("The saved EVO has no native calculation results to generate light textures from.");
        // Original LightTextureManager.OnProjectLoaded reconstructs these runtime textures on every load.
        // LightTexturesCalculator uses the saved handle and an empty aggregation map for reaggregate=false.
        Console.Error.WriteLine("Generating original DIALux light textures from saved native calculation results.");
        var task = geometry.RunLightTextureTaskAsync(results.ObjectId,
            new Dictionary<long, IEnumerable<long>>(), results.ContextId,
            NativeDispatcher.Create());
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
            throw new TimeoutException("DIALux native light texture generation exceeded the requested deadline.");
        if (!task.HasSucceeded || !geometry.HasLightTextures)
            throw new InvalidDataException("DIALux could not generate native light textures: " + task.CurrentState + " " + task.ErrorMessage);
        return new
        {
            method = "IGeometryResultsManager.RunLightTextureTaskAsync",
            saved_results_handle_id = results.ObjectId,
            saved_results_context_id = results.ContextId,
            state = task.CurrentState.ToString(),
            numerical_recalculation = false
        };
    }

    private static void PumpDispatcher()
    {
        var frame = new DispatcherFrame();
        System.Windows.Threading.Dispatcher.CurrentDispatcher.BeginInvoke(DispatcherPriority.ApplicationIdle,
            new Action(() => frame.Continue = false));
        System.Windows.Threading.Dispatcher.PushFrame(frame);
    }

    private static void ValidateScreenshot(Stream screenshot, int width, int height)
    {
        if (screenshot.Length < 8)
            throw new InvalidDataException("DIALux returned an empty or truncated screenshot.");
        screenshot.Position = 0;
        Span<byte> signature = stackalloc byte[8];
        screenshot.ReadExactly(signature);
        if (!signature.SequenceEqual(new byte[] { 137, 80, 78, 71, 13, 10, 26, 10 }))
            throw new InvalidDataException("DIALux returned a screenshot that is not a PNG.");
        screenshot.Position = 0;
        var decoder = new PngBitmapDecoder(screenshot, BitmapCreateOptions.PreservePixelFormat, BitmapCacheOption.OnLoad);
        var image = decoder.Frames.Single();
        if (image.PixelWidth != width || image.PixelHeight != height)
            throw new InvalidDataException("DIALux returned screenshot dimensions different from the request.");
        var pixels = new FormatConvertedBitmap(image, PixelFormats.Bgra32, null, 0);
        int stride = checked(width * 4);
        byte[] row = new byte[stride];
        int firstB = -1, firstG = -1, firstR = -1;
        long visible = 0, varied = 0;
        for (int y = 0; y < height; y++)
        {
            pixels.CopyPixels(new System.Windows.Int32Rect(0, y, width, 1), row, stride, 0);
            for (int x = 0; x < stride; x += 4)
            {
                if (row[x + 3] < 16)
                    continue;
                visible++;
                if (firstB < 0)
                {
                    firstB = row[x]; firstG = row[x + 1]; firstR = row[x + 2];
                }
                if (Math.Abs(row[x] - firstB) + Math.Abs(row[x + 1] - firstG) + Math.Abs(row[x + 2] - firstR) > 12)
                    varied++;
            }
        }
        if (visible < (long)width * height / 100 || varied < Math.Max(32, (long)width * height / 10000))
            throw new InvalidDataException("DIALux returned a blank or effectively uniform image; no screenshot was written.");
    }
}

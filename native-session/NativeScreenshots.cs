using System.IO;
using System.Diagnostics;
using System.Reflection;
using System.Text.Json;

internal static class NativeScreenshotExport
{
    private const BindingFlags Members = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;

    public static object Run(IDictionary<string, object> modules, JsonElement request)
    {
        string path = request.TryGetProperty("output_path", out var output) && output.ValueKind == JsonValueKind.String
            ? Path.GetFullPath(output.GetString()!) : throw new ArgumentException("A new PNG output_path is required.");
        if (!string.Equals(Path.GetExtension(path), ".png", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("Original screenshots require a PNG destination.");
        if (File.Exists(path)) throw new IOException("The screenshot destination already exists.");
        int width = request.TryGetProperty("width", out var w) && w.GetInt32() != 0 ? w.GetInt32() : 1600;
        int height = request.TryGetProperty("height", out var h) && h.GetInt32() != 0 ? h.GetInt32() : 1000;
        if (width is < 64 or > 8192 || height is < 64 or > 8192 || (long)width * height > 32_000_000)
            throw new ArgumentException("Screenshot dimensions must be 64..8192, with at most 32 million pixels.");

        object? viewManager = null;
        object? view = null;
        foreach (object module in modules.Values)
        {
            foreach (PropertyInfo property in module.GetType().GetProperties(Members))
            {
                if (property.GetIndexParameters().Length != 0) continue;
                if (property.Name != "ViewMgr" && property.Name != "ViewManager" && property.PropertyType.FullName != "Dial.Dialux.InteractionViewManager.Interfaces.IViewManager") continue;
                var manager = property.GetValue(module);
                var candidate = manager?.GetType().GetProperty("ActiveGeometryView", Members)?.GetValue(manager);
                if (candidate == null) continue;
                viewManager = manager;
                view = candidate;
                break;
            }
            if (view != null) break;
        }
        if (view == null) throw new InvalidOperationException("The actual evo view manager has no active geometry view. Load a project and establish a view through the native view APIs first.");
        Type contract = view.GetType().GetInterfaces().Single(t => t.FullName == "Dial.Dialux.ProjectData.Interfaces.RepresentationItems.IView");
        MethodInfo screenshot = contract.GetMethods().Single(m => m.Name == "MakeScreenshot" && m.GetParameters().Length == 3);
        Type format = screenshot.GetParameters()[0].ParameterType;
        object png = Enum.Parse(format, "Png");
        using Stream original = (Stream)(screenshot.Invoke(view, [png, width, height])
            ?? throw new InvalidOperationException("Original DIALux MakeScreenshot returned no image stream."));
        if (original.CanSeek) original.Position = 0;
        Directory.CreateDirectory(Path.GetDirectoryName(path)!);
        using (var destination = new FileStream(path, FileMode.CreateNew, FileAccess.Write)) original.CopyTo(destination);
        return new
        {
            output_path = path,
            width,
            height,
            pid = Environment.ProcessId,
            execution_context = "running_evo_process",
            renderer_method = screenshot.ToString(),
            renderer_contract = contract.FullName,
            renderer_assembly = view.GetType().Assembly.GetName().Name,
            renderer_version = view.GetType().Assembly.GetName().Version?.ToString(),
            view_manager_type = viewManager!.GetType().FullName,
            view_id = contract.GetProperty("Id")!.GetValue(view),
            view_type = contract.GetProperty("Type")!.GetValue(view)?.ToString(),
            view_mode = contract.GetProperty("Mode")!.GetValue(view)?.ToString(),
            context_id = contract.GetProperty("ViewContextId")!.GetValue(view),
            light_texture_mode = contract.GetProperty("LightTextureMode")!.GetValue(view)?.ToString(),
            image_source = "Original active DIALux geometry view; PNG stream copied byte-for-byte, without custom drawing, desktop capture, or an added legend.",
            uses_ui_automation = false
        };
    }
}

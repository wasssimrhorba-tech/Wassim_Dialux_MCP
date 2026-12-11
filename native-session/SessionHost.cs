using System.IO;
using System.Collections;
using System.IO.Pipes;
using System.Reflection;
using System.Text;
using System.Text.Json;
using System.Windows;
using System.Windows.Threading;

internal static class SessionHost
{
    internal const int MaxMessageBytes = 8 * 1024 * 1024;
    private static readonly JsonSerializerOptions JsonOptions = new() { MaxDepth = 64 };
    private static readonly NativeApi Api = new();
    private static int started;

    internal static void Start()
    {
        if (Interlocked.Exchange(ref started, 1) != 0) return;
        WriteStatus("hook_loaded");
        // Acceptors start before WPF exists, so startup is observable even before module initialization.
        for (int i = 0; i < 4; i++) _ = Task.Run(Listen);
    }

    internal static void WriteStatus(string state, string? error = null)
    {
        string? path = Environment.GetEnvironmentVariable("DIALUX_MCP_SESSION_STATUS");
        if (string.IsNullOrWhiteSpace(path)) return;
        try
        {
            File.WriteAllText(path, JsonSerializer.Serialize(new { pid = Environment.ProcessId, state, error, utc = DateTime.UtcNow, json_assembly = typeof(JsonSerializer).Assembly.FullName, json_location = typeof(JsonSerializer).Assembly.Location, thread_apartment = Thread.CurrentThread.GetApartmentState().ToString() }));
        }
        catch (IOException) { }
        catch (UnauthorizedAccessException) { }
    }

    private static async Task Listen()
    {
        while (true)
        {
            try
            {
                using var pipe = new NamedPipeServerStream("dialux-mcp-session-" + Environment.ProcessId,
                    PipeDirection.InOut, 4, PipeTransmissionMode.Byte,
                    PipeOptions.Asynchronous | PipeOptions.CurrentUserOnly);
                WriteStatus("pipe_listening");
                await pipe.WaitForConnectionAsync().ConfigureAwait(false);
                using var timeout = new CancellationTokenSource(TimeSpan.FromMinutes(2));
                object response;
                try
                {
                    using var document = JsonDocument.Parse(await ReadMessage(pipe, timeout.Token).ConfigureAwait(false));
                    if (document.RootElement.ValueKind != JsonValueKind.Object)
                        throw new ArgumentException("The request must be a JSON object.");
                    object? result = await Dispatch(document.RootElement.Clone(), timeout.Token).ConfigureAwait(false);
                    response = new { ok = true, pid = Environment.ProcessId, result };
                }
                catch (Exception error)
                {
                    while (error is TargetInvocationException { InnerException: not null }) error = error.InnerException;
                    response = new { ok = false, pid = Environment.ProcessId, error = error.Message, error_type = error.GetType().FullName };
                }
                byte[] output;
                try { output = JsonSerializer.SerializeToUtf8Bytes(response, JsonOptions); }
                catch (Exception error)
                {
                    output = JsonSerializer.SerializeToUtf8Bytes(new { ok = false, pid = Environment.ProcessId, error = "The native result could not be encoded: " + error.Message, error_type = error.GetType().FullName });
                }
                if (output.Length > MaxMessageBytes)
                    output = JsonSerializer.SerializeToUtf8Bytes(new { ok = false, pid = Environment.ProcessId, error = "Native response exceeds the 8 MiB limit; use a more specific path.", error_type = "ResponseTooLarge" });
                using var writeTimeout = new CancellationTokenSource(TimeSpan.FromSeconds(10));
                await pipe.WriteAsync(output, writeTimeout.Token).ConfigureAwait(false);
                await pipe.WriteAsync(new byte[] { (byte)'\n' }, writeTimeout.Token).ConfigureAwait(false);
                await pipe.FlushAsync(writeTimeout.Token).ConfigureAwait(false);
            }
            catch (Exception error)
            {
                WriteStatus("pipe_error", error.Message);
                await Task.Delay(250).ConfigureAwait(false);
            }
        }
    }

    private static async Task<byte[]> ReadMessage(Stream pipe, CancellationToken cancellation)
    {
        using var data = new MemoryStream();
        byte[] buffer = new byte[8192];
        while (true)
        {
            int count = await pipe.ReadAsync(buffer, cancellation).ConfigureAwait(false);
            if (count == 0) throw new EndOfStreamException("The client disconnected before sending a newline-terminated request.");
            int newline = Array.IndexOf(buffer, (byte)'\n', 0, count);
            int length = newline < 0 ? count : newline;
            if (data.Length + length > MaxMessageBytes) throw new ArgumentException("Native requests are limited to 8 MiB.");
            data.Write(buffer, 0, length);
            if (newline >= 0) return data.ToArray();
        }
    }

    private static async Task<object?> Dispatch(JsonElement request, CancellationToken cancellation)
    {
        string operation = NativeApi.String(request, "operation") ?? throw new ArgumentException("operation is required.");
        var application = Application.Current;
        if (application == null || application.Dispatcher.HasShutdownStarted)
        {
            if (operation is "ping" or "status") return new { dispatcher_available = false, modules_initialized = false, module_count = 0, source = "Waiting for the original WPF application." };
            throw new InvalidOperationException("The original WPF application dispatcher is not available yet.");
        }
        // Cancellation aborts queued work; a native call already running cannot safely be interrupted.
        DispatcherOperation<object?> queued = application.Dispatcher.InvokeAsync(() => Execute(application, request), DispatcherPriority.Normal, cancellation);
        try { return await queued.Task.WaitAsync(cancellation).ConfigureAwait(false); }
        catch (OperationCanceledException) when (cancellation.IsCancellationRequested)
        {
            throw new TimeoutException("Native dispatcher request timed out. Dispatcher operation status: " + queued.Status + ". An operation that already started may still be running; inspect its actual native state before retrying.");
        }
    }

    private static object? Execute(Application application, JsonElement request)
    {
        string operation = NativeApi.String(request, "operation")!;
        Type? managerType = AppDomain.CurrentDomain.GetAssemblies().Select(a => a.GetType("Dial.Dialux.ModuleManager.ModuleManager", false)).FirstOrDefault(t => t != null);
        object? manager = managerType?.GetField("Instance", BindingFlags.Public | BindingFlags.Static)?.GetValue(null);
        bool initialized = manager != null && managerType!.GetProperty("IsInitialized")?.GetValue(manager) is true;
        var modules = new Dictionary<string, object>(StringComparer.Ordinal);
        var roots = new Dictionary<string, object>(StringComparer.Ordinal) { ["application"] = application };
        if (manager != null)
        {
            roots["module_manager"] = manager;
            // Original ModuleManager.decompiled.cs:16,85 stores (IModule module, ModuleOrder order, int index).
            if (managerType!.GetField("_modules", BindingFlags.Instance | BindingFlags.NonPublic)?.GetValue(manager) is IDictionary registry)
            {
                foreach (DictionaryEntry entry in registry)
                {
                    object? module = entry.Value?.GetType().GetField("Item1")?.GetValue(entry.Value);
                    if (module == null) continue;
                    string name = module.GetType().FullName!;
                    modules[name] = module;
                    roots[name] = module;
                    if (entry.Key is string key) roots[key] = module;
                }
            }
        }
        AddAlias("project_manager", "ProjectMgr");
        AddAlias("object_manager", "ObjectMgr");
        AddAlias("geometry", "GeometryMgr");
        AddAlias("services", "ProjectDataServices");
        AddAlias("view_manager", "ViewMgr");
        AddAlias("output_manager", "OutputMgr");
        if (roots.TryGetValue("project_manager", out object? projectManager))
        {
            object? project = NativeApi.ReadMember(projectManager, "Project");
            if (project != null) roots["project"] = project;
        }
        Api.SetRoots(roots);
        if (operation is "ping" or "status")
        {
            string? projectPath = null;
            bool? ready = null;
            if (initialized && roots.ContainsKey("project"))
            {
                projectPath = NativeApi.TryReadMember(roots["project_manager"], "ProjectFilePath") as string;
                ready = NativeProjectSnapshot.IsProjectReady(roots);
            }
            return new { dispatcher_available = true, modules_initialized = initialized, module_count = modules.Count,
                project_path = projectPath, project_ready = ready,
                source = "Dial.Dialux.ModuleManager.ModuleManager.Instance._modules", roots = roots.Keys.Order().ToArray() };
        }
        if (!initialized) throw new InvalidOperationException("The original ModuleManager has not finished initialization. Call status until modules_initialized is true.");
        if (operation == "project_snapshot") return NativeProjectSnapshot.Run(roots, request);
        if (operation == "set_room_profile") return NativeRoomProfile.Run(roots, Api, request);
        if (operation == "show_room_results") return NativeRoomResults.Run(roots, request);
        if (operation == "export_report") return NativeReportExport.Run(modules, request);
        if (operation == "screenshot") return NativeScreenshotExport.Run(modules, request);
        return Api.Execute(request);
        void AddAlias(string alias, string property)
        {
            object[] values = modules.Values.Select(m => NativeApi.TryReadMember(m, property)).Where(v => v != null).Cast<object>().Distinct(ReferenceEqualityComparer.Instance).ToArray();
            if (values.Length == 1) roots[alias] = values[0];
        }
    }
}

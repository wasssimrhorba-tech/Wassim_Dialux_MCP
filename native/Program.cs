using System.IO;
using Dial.Dialux.App.Core;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Runtime.Loader;
using System.Text.Json;
using Dial.Dialux.App.Core.Services;
using Dial.Dialux.App.Core.Settings;
using Dial.Dialux.App.Utilities.Settings;
using Dial.Dialux.InteractionResultsHandling.Interfaces.SceneCalculation;
using Dial.Dialux.ModuleManager.Interfaces;
using Dial.Dialux.ModuleManager.Interfaces.Mediator;
using Dial.Dialux.NormData.Factory;
using Dial.Dialux.Persistence.Factory;
using Dial.Dialux.ProjectData.Factory;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectDataService.Interfaces.Services;
using Dial.Dialux.PropertySets.Params;
using Dial.Dialux.Resources;
using Dial.Dialux.Resources.Interfaces;

internal static partial class Program
{
    [STAThread]
    private static int Main(string[] args)
    {
        bool bootstrap = args.Length == 3 && args[0] == "bootstrap";
        bool prepare = args.Length == 5 && args[0] == "prepare";
        bool inspect = args.Length == 4 && args[0] == "inspect";
        bool render = args.Length == 5 && args[0] == "render";
        if (!bootstrap && !prepare && !inspect && !render)
        {
            Console.Error.WriteLine("Usage: DialuxNativeHost bootstrap <install> <new-work-directory> OR prepare <install> <new-work-directory> <input.stf> <new-output.evo> OR inspect <install> <new-work-directory> <input.evo> OR render <install> <new-work-directory> <input.evo> <new-output.png>; prepare reads site JSON and render reads render JSON from stdin.");
            return 2;
        }
        // Some MCP launchers omit this Windows variable. DIALux evo 14.1
        // stalls in FilePathProvider when it is absent, even in an x64 process.
        if (System.Runtime.InteropServices.RuntimeInformation.ProcessArchitecture == System.Runtime.InteropServices.Architecture.X64 &&
            string.IsNullOrWhiteSpace(Environment.GetEnvironmentVariable("PROCESSOR_ARCHITECTURE")))
            Environment.SetEnvironmentVariable("PROCESSOR_ARCHITECTURE", "AMD64");

        string install = Path.GetFullPath(args[1]);
        AssemblyLoadContext.Default.Resolving += (_, name) =>
        {
            string filename = Path.Combine(install, name.Name + ".dll");
            return File.Exists(filename) ? AssemblyLoadContext.Default.LoadFromAssemblyPath(filename) : null;
        };
        try
        {
            var version = AssemblyName.GetAssemblyName(Path.Combine(install, "Dialux.ProjectData.Factory.dll")).Version;
            if (version != new Version(5, 14, 1, 2))
                throw new NotSupportedException("This build targets DIALux assembly version 5.14.1.2; installed: " + version);
            return Run(install, Path.GetFullPath(args[2]), args);
        }
        catch (Exception exception)
        {
            Console.Error.WriteLine(exception);
            return 1;
        }
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    private static int Run(string install, string work, string[] args)
    {
        JsonDocument? request = null;
        if (args[0] is "prepare" or "render")
        {
            using var input = new StreamReader(Console.OpenStandardInput());
            request = JsonDocument.Parse(input.ReadToEnd());
        }
        using var requestLifetime = request;
        bool nativeGraphics = args[0] == "render" || (args[0] == "prepare" && request!.RootElement.TryGetProperty("calculate", out var graphicsCalculationRequest) && graphicsCalculationRequest.GetBoolean());
        using NativeHost host = NativeHost.Create(install, work, createProject: args[0] is "bootstrap" or "prepare", render: nativeGraphics);
        if (args[0] == "render")
        {
            Console.WriteLine(JsonSerializer.Serialize(NativeRender.Run(host, args[3], args[4], request!.RootElement)));
            return 0;
        }
        if (args[0] == "prepare" && nativeGraphics)
            NativeRender.InitializeRenderWindow(host, 1280, 800);
        if (args[0] == "inspect")
        {
            Console.WriteLine(JsonSerializer.Serialize(NativeArchive.Read(host, args[3])));
            return 0;
        }
        var project = host.Module.ProjectMgr.Project
            ?? throw new InvalidOperationException("DIALux did not create a project.");
        if (request != null)
        {
            var site = request.RootElement;
            double longitude = site.GetProperty("longitude_degrees").GetDouble();
            double latitude = site.GetProperty("latitude_degrees").GetDouble();
            string label = site.GetProperty("location").GetString()
                ?? throw new ArgumentException("location must be a string.");
            string timeZone = site.GetProperty("time_zone_id").GetString()
                ?? throw new ArgumentException("time_zone_id must be a string.");
            bool calculate = site.TryGetProperty("calculate", out var calculateRequest) && calculateRequest.GetBoolean();
            bool hasLayout = site.TryGetProperty("layout_path", out var layoutRequest);
            bool hasDownlight = site.TryGetProperty("downlight_ies_path", out var downlightRequest);
            bool hasSpotlight = site.TryGetProperty("spotlight_ies_path", out var spotlightRequest);
            bool assignPhotometry = hasLayout || hasDownlight || hasSpotlight;
            if ((calculate || assignPhotometry) && !(hasLayout && hasDownlight && hasSpotlight))
                throw new ArgumentException("layout_path, downlight_ies_path and spotlight_ies_path are all required before native photometry assignment or calculation.");
            int timeout = site.TryGetProperty("calculation_timeout_seconds", out var timeoutRequest)
                ? timeoutRequest.GetInt32() : 180;
            if (calculate && timeout <= 0)
                throw new ArgumentOutOfRangeException("calculation_timeout_seconds", "Calculation timeout must be positive.");
            Console.Error.WriteLine("Importing STF through the actual native DIALux project builder.");
            object imported = NativeProject.ImportStf(host, args[3]);
            object configuredSite = NativeProject.SetSite(host, longitude, latitude, label, timeZone);
            object? photometry = assignPhotometry ? NativePhotometry.ApplyOriginalLayout(host,
                layoutRequest.GetString() ?? throw new ArgumentException("layout_path must be a string."),
                downlightRequest.GetString() ?? throw new ArgumentException("downlight_ies_path must be a string."),
                spotlightRequest.GetString() ?? throw new ArgumentException("spotlight_ies_path must be a string.")) : null;
            object? calculation = calculate ? NativeCalculation.Run(host, timeout) : null;
            Console.Error.WriteLine("Saving the actual DIALux project model and geometry.");
            object saved = NativeProject.Save(host, args[4]);
            Console.WriteLine(JsonSerializer.Serialize(new
            {
                operation = "prepare", imported, site = configuredSite, photometry, calculation, saved,
                vendorVersion = typeof(ProjectDataModuleFactory).Assembly.GetName().Version?.ToString(),
                workingDirectory = host.WorkingDirectory, calculationExecuted = calculate
            }));
            return 0;
        }
        Console.WriteLine(JsonSerializer.Serialize(new
        {
            operation = "bootstrap",
            vendorVersion = typeof(ProjectDataModuleFactory).Assembly.GetName().Version?.ToString(),
            projectCreated = true,
            projectId = project.ObjectId,
            projectType = project.GetType().FullName,
            geometryType = host.Module.GeometryMgr.GetType().FullName,
            workingDirectory = host.WorkingDirectory,
            calculationExecuted = false
        }));
        return 0;
    }
}

internal sealed class NativeHost : IDisposable
{
    public required ProjectDataModule Module { get; init; }
    public required ProjectDataServiceModule ServiceModule { get; init; }
    public IProjectDataServices Services => ServiceModule.ProjectDataServices;
    public required FilePathProvider Paths { get; init; }
    public required SettingsManager Settings { get; init; }
    public required IStringResourceLookup Strings { get; init; }
    public required NormDataModule Norm { get; init; }
    public required PersistenceModule Persistence { get; init; }
    public required InMemorySettingsStore Store { get; init; }
    public required nint ResultsManagerHandle { get; init; }
    public required string WorkingDirectory { get; init; }
    public object? LogInitializer { get; init; }
    public IDisposable? RenderContext { get; set; }

    public static NativeHost Create(string install, string work, bool createProject = true, bool render = false)
    {
        if (!Environment.Is64BitProcess)
            throw new PlatformNotSupportedException("The installed DIALux native geometry requires an x64 process.");
        if (!File.Exists(Path.Combine(install, "Dialux.ProjectData.Factory.dll")))
            throw new DirectoryNotFoundException("DIALux installation not found: " + install);
        if (Directory.Exists(work) || File.Exists(work))
            throw new IOException("Work directory must be new; native DIALux clears its project temporary directories.");
        Directory.CreateDirectory(work);
        string temp = Path.Combine(work, "temp");
        Directory.CreateDirectory(temp);
        Environment.SetEnvironmentVariable("TEMP", temp);
        Environment.SetEnvironmentVariable("TMP", temp);
        _ = new System.Windows.Application { ShutdownMode = System.Windows.ShutdownMode.OnExplicitShutdown };
        Console.Error.WriteLine("Creating real DIALux settings and isolated file paths.");
        var store = new InMemorySettingsStore();
        store.WriteString("Folders", "DIALuxProjectTemp", Path.Combine(work, "project-temp"));
        GetFolderPathDelegate folderPath = folder => Path.Combine(work, "profile", folder.ToString());
        var paths = (FilePathProvider)Activator.CreateInstance(typeof(FilePathProvider), BindingFlags.Instance | BindingFlags.NonPublic | BindingFlags.Public, null, new object[] { install, store, folderPath, false }, null)!;
        var settings = (SettingsManager)Activator.CreateInstance(typeof(SettingsManager), BindingFlags.Instance | BindingFlags.NonPublic | BindingFlags.Public, null, new object[] { paths, store }, null)!;
        if (render)
            settings.CadSettings.RenderSystem = (int)Dial.Dialux.GeometryBase.GeometryManager.RenderSystemType.OpenGL;
        Dial.Binder.Factory.ForceStaticConstructor();
        var guiAssembly = Assembly.LoadFrom(Path.Combine(install, "DIALux_x64.dll"));
        object? logInitializer = null; // evo 14.1 no longer exposes the original initializer.
        var strings = new StringResourceLookup(ResourceFactory.CreateApplicationResourceLookup());
        var outputStrings = new StringResourceLookup(ResourceFactory.CreateOutputResourceLookup());
        var languageType = guiAssembly.GetType("Dial.Dialux.Gui.Resources.LanguageManager", throwOnError: true)!;
        Activator.CreateInstance(languageType, new object?[] { settings, paths, strings, outputStrings, null });
        var norm = new NormDataModuleFactory().Create(store, paths, strings);
        Dial.Dialux.GeometryFactory.Factory.ForceStaticConstructor();
        var assemblies = Dial.Dialux.ModuleManager.Assemblies.Collect(install, Dial.Binder.Factory.CppDirectory);
        var persistence = new PersistenceModuleFactory().Create(
            Dial.Dialux.Persistence.Factory.Create.ConversionServiceFactory, paths, store, assemblies);
        var status = new Mediator<ProjectStatus>();
        var transaction = new Mediator<TransactionStatus>();
        var changes = new Mediator<IChange>();
        var userLog = new Mediator<IProjectDataUserLogMessage>();
        var calculation = new Mediator<Dial.Dialux.ProjectDataService.Interfaces.ResultTypes.InvalidateResultFactoryCacheNotification>();
        Console.Error.WriteLine("Creating real DIALux results handle and native project module.");
        nint results = Dial.Dialux.ResultsInterpreter.Factory.ResultsManagerFactory.Create();
        var productDataSource = new FileProductMetadata();
        var module = new ProjectDataModuleFactory().Create(strings, outputStrings, norm.NormDataService,
            settings, paths, store, new NativeProgressReporter(), results, productDataSource,
            persistence.PersistenceFactory, status, transaction, changes, userLog);
        var service = new ProjectDataServiceModuleFactory().Create(settings, paths, strings,
            module.ProjectMgr, module.GeometryMgr, persistence.PersistenceFactory, results, 0.5,
            module.ObjectMgr, norm.NormDataService, norm.ObtrusiveLightStandardData,
            changes, status, transaction, calculation);
        var manager = Dial.Dialux.ModuleManager.ModuleManager.Instance;
        manager.RegisterModule(norm, ModuleOrder.NormData);
        manager.RegisterModule(module, ModuleOrder.ProjectData);
        manager.RegisterModule(service, ModuleOrder.ProjectDataService);
        manager.DelayedModuleInit(null);
        if (createProject)
        {
            Console.Error.WriteLine("Creating actual empty DIALux project.");
            module.ProjectMgr.CreateProject(new ProjectInfoParams());
        }
        return new NativeHost
        {
            Module = module, ServiceModule = service, Paths = paths, Settings = settings,
            Strings = strings, Norm = norm, Persistence = persistence, Store = store,
            ResultsManagerHandle = results, WorkingDirectory = work, LogInitializer = logInitializer
        };
    }

    public void Dispose()
    {
        try
        {
            if (Module.ProjectMgr.Project != null)
            {
                Module.ProjectMgr.BeginCloseProject();
                try { Module.ProjectMgr.CloseProject(); }
                finally { Module.ProjectMgr.EndCloseProject(); }
            }
        }
        finally
        {
            try { Dial.Dialux.ModuleManager.ModuleManager.Instance.DeinitializeModules(); }
            finally
            {
                try { RenderContext?.Dispose(); }
                finally { LogInitializer?.GetType().GetMethod("End")?.Invoke(LogInitializer, null); }
            }
        }
    }
}

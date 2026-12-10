using System.IO;
using System.Reflection;
using System.Runtime.ExceptionServices;
using Dial.Dialux.Persistence.Interfaces;

internal static class DesktopArchiveCheck
{
    public static string[] Load(NativeHost host, IStorage storage)
    {
        object manager = DesktopPersistence.CreateLoadSaveManager(host);
        const BindingFlags flags = BindingFlags.Instance | BindingFlags.NonPublic;
        Type type = manager.GetType();
        var callbacks = (type.GetField("LoadModule", flags)?.GetValue(manager) as Delegate)?.GetInvocationList()
            ?? throw new InvalidOperationException("The original desktop module loader has no subscribers.");
        string[] callbackNames = callbacks.Select(callback =>
            callback.Method.DeclaringType!.FullName + "." + callback.Method.Name).ToArray();
        RequireCallback(callbackNames, "OutputSettingsProvider");
        RequireCallback(callbackNames, "StfManager");
        RequireCallback(callbackNames, "ToolManagerConnection");
        // The original desktop callbacks deliberately permit these two files to be absent.
        RequireOptionalCallback(storage, callbackNames, ArchiveDefaults.VisibilityManagerFilename, "InteractionViewManagerModuleFactory");
        RequireOptionalCallback(storage, callbackNames, ArchiveDefaults.ChartingManagerV1Filename, "ChartingManagerPersistanceHelper");
        RequireOptionalCallback(storage, callbackNames, ArchiveDefaults.ChartingManagerLegacyFilename, "ChartingManagerPersistanceHelper");
        var archiveInfo = new ArchiveInfo(ArchiveInfo.Empty);
        if (!Dial.Dialux.Classlib.ProjectTempFolderManager.ProjectTempFolderMgr.TryGetArchiveInfoFromTemp(ref archiveInfo))
            throw new InvalidDataException("DIALux could not read the archive information for its desktop modules.");
        MethodInfo loadModules = type.GetMethod("LoadModules", flags, null,
            new[] { typeof(IStorage), typeof(ArchiveInfo) }, null)
            ?? throw new MissingMethodException(type.FullName, "LoadModules");
        Console.Error.WriteLine("Loading archive modules with DIALux's original desktop LoadModules and subscriber readers.");
        LoadSaveResult loaded;
        try
        {
            loaded = (LoadSaveResult)loadModules.Invoke(manager, new object[] { storage, archiveInfo })!;
        }
        catch (TargetInvocationException error) when (error.InnerException != null)
        {
            ExceptionDispatchInfo.Capture(error.InnerException).Throw();
            throw;
        }
        if (loaded.IsAnyError || !loaded.IsLoaded)
            throw new InvalidDataException("DIALux could not restore its desktop modules: " + loaded);
        foreach (var site in host.Module.ProjectMgr.Project.Sites)
        {
            if (site.MaintenancePropertySet == null || site.ProfilePropertySet == null || site.SettingOriginationPropertySet == null)
                throw new InvalidDataException("Native site lacks the maintenance or utilisation property sets required by desktop post-load handlers.");
        }
        return callbackNames;
    }

    private static void RequireCallback(string[] callbacks, string owner)
    {
        if (!callbacks.Any(callback => callback.Contains(owner, StringComparison.Ordinal)))
            throw new InvalidOperationException("Desktop archive validation is missing the original " + owner + " load callback.");
    }

    private static void RequireOptionalCallback(IStorage storage, string[] callbacks, string filename, string owner)
    {
        if (storage.HasStream(Path.Combine(ArchiveDefaults.FileArchiveProjectRoot, filename)))
            RequireCallback(callbacks, owner);
    }
}

using System.Collections;
using System.IO;
using System.Linq.Expressions;
using System.Reflection;
using Dial.Dialux.Classlib;
using Dial.Dialux.Persistence.Interfaces;

// The desktop saves interaction state through SaveModule after ProjectManager.Save.
// Use the installed serializers and their paired readers, never substitute XML roots.
internal static class DesktopPersistence
{
    private const BindingFlags Instance = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;

    internal static object CreateLoadSaveManager(NativeHost host)
    {
        var module = host.Module;
        var persistence = host.Persistence.PersistenceFactory;
        var manager = Create("Dialux.InteractionFileHandling", "Dial.Dialux.InteractionFileHandling.LoadSave.LoadSaveManager",
            persistence, host.Settings, module.ProjectMgr, module.ObjectMgr, module.ChangeMgr,
            module.ProjectMgr.ProgressReporter, module.GeometryMgr, module.GeometryResultsMgr, host.ServiceModule.ProductTracking);
        var helperFactory = Create("Dialux.InteractionFileHandling",
            "Dial.Dialux.InteractionFileHandling.LoadSave.LoadExistingObjectHelperFactory");

        var output = Create("Dialux.Output.Implementation", "Dial.Dialux.Output.Implementation.Base.OutputSettingsProvider",
            module.ObjectMgr, module.ChangeMgr, manager, host.Settings);
        output.GetType().GetMethod("InitXml")!.Invoke(output, null);

        var stf = Create("Dialux.ImportStf", "Dial.Dialux.ImportStf.STF.StfManager",
            module.ProjectMgr, module.ObjectMgr, module.ChangeMgr, host.Services, persistence, host.Strings, host.Settings);
        stf.GetType().GetField("_loadExistingObjectHelperFactory", Instance)!.SetValue(stf, helperFactory);
        AddCallback(manager, "SaveModule", stf, "OnSaveModule");
        AddCallback(manager, "LoadModule", stf, "OnLoadModule");

        // These are genuine persistence constructors. Only workspace/mode identities and
        // tool memories are archived; activating a workspace belongs to the desktop.
        var workspace = Create("Dialux.InteractionWorkspaces", "Dial.Dialux.InteractionWorkspaces.ConstructionWorkspace");
        var mode = Create("Dialux.InteractionModes", "Dial.Dialux.InteractionModes.ProjectInfoMode");
        var toolType = Type("Dialux.InteractionToolManagement", "Dial.Dialux.InteractionToolManagement.ToolManager");
        var ctor = toolType.GetConstructors(Instance).Single(c => c.GetParameters().Length == 3);
        var ps = ctor.GetParameters();
        var workspaces = Array.CreateInstance(ps[0].ParameterType.GenericTypeArguments[0], 1);
        workspaces.SetValue(workspace, 0);
        var modes = Array.CreateInstance(ps[1].ParameterType.GenericTypeArguments[0], 1);
        modes.SetValue(mode, 0);
        var tools = ctor.Invoke(new object?[] { workspaces, modes, new Dial.Dialux.ModuleManager.Interfaces.Mediator.Mediator<bool>() });
        toolType.GetField("_activeWorkspace", Instance)!.SetValue(tools, workspace);
        toolType.GetProperty("ActiveMode")!.GetSetMethod(nonPublic: true)!.Invoke(tools, new[] { mode });

        // Reuse the original save/load callbacks without connecting unrelated window,
        // command, or activation events from ToolManagerConnection.Init.
        var connectionType = Type("Dialux.InteractionWorkspaces", "Dial.Dialux.InteractionWorkspaces.ToolManagerConnection");
        var closureType = connectionType.GetNestedTypes(BindingFlags.NonPublic).Single(type =>
            type.GetMethods(Instance).Any(method => method.Name.Contains("g__OnSaveModule|", StringComparison.Ordinal)));
        var connection = Activator.CreateInstance(closureType, nonPublic: true)!;
        closureType.GetField("toolManager", Instance)!.SetValue(connection, tools);
        closureType.GetField("loadExistingObjectHelperFactory", Instance)!.SetValue(connection, helperFactory);
        closureType.GetField("persistenceFactory", Instance)!.SetValue(connection, persistence);
        AddCallback(manager, "SaveModule", connection, closureType.GetMethods(Instance).Single(method =>
            method.Name.Contains("g__OnSaveModule|", StringComparison.Ordinal)).Name);
        AddCallback(manager, "LoadModule", connection, closureType.GetMethods(Instance).Single(method =>
            method.Name.Contains("g__OnLoadModule|", StringComparison.Ordinal)).Name);

        var visibility = Create("Dialux.InteractionViewManager", "Dial.Dialux.InteractionViewManager.VisibilityManager.VisibilityManager");
        Type("Dialux.Interaction.Factory", "Dial.Dialux.Interaction.Factory.Factories.InteractionViewManagerModuleFactory")
            .GetMethod("ConnectToLoadSaveManager", BindingFlags.Static | BindingFlags.NonPublic)!
            .Invoke(null, new[] { visibility, manager, helperFactory, persistence });
        return manager;
    }

    internal static string[] SaveModules(NativeHost host)
    {
        var manager = CreateLoadSaveManager(host);
        var handlers = (Delegate?)manager.GetType().GetField("SaveModule", Instance)!.GetValue(manager)
            ?? throw new InvalidOperationException("DIALux desktop serializers were not registered.");
        var storage = ProjectTempFolderManager.ProjectTempFolderMgr.GetArchiveStorage();
        var saved = new List<string>();
        foreach (var handler in handlers.GetInvocationList())
        {
            var args = new LoadSaveEventArgs(storage, ArchiveInfo.Empty);
            handler.DynamicInvoke(manager, args);
            if (args.Result.IsAnyError)
                throw new IOException("DIALux desktop module save failed: " + handler.Method.DeclaringType?.FullName);
            saved.Add(handler.Method.DeclaringType!.FullName!);
        }
        return saved.ToArray();
    }

    private static Type Type(string assembly, string name) => Assembly.Load(assembly).GetType(name, throwOnError: true)!;

    private static object Create(string assembly, string name, params object?[] arguments) =>
        Activator.CreateInstance(Type(assembly, name), Instance, binder: null, args: arguments, culture: null)!;

    private static Delegate ArrayFactory(Type factoryType, object value)
    {
        var arrayType = factoryType.GenericTypeArguments.Single();
        var array = Array.CreateInstance(arrayType.GetElementType()!, 1);
        array.SetValue(value, 0);
        return Expression.Lambda(factoryType, Expression.Constant(array, arrayType)).Compile();
    }

    private static void AddCallback(object manager, string eventName, object target, string methodName)
    {
        var eventInfo = manager.GetType().GetEvent(eventName)!;
        var method = target.GetType().GetMethod(methodName, Instance)!;
        eventInfo.AddEventHandler(manager, method.CreateDelegate(eventInfo.EventHandlerType!, target));
    }
}

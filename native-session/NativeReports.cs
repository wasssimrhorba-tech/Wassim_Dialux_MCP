using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Text.Json;
using System.Windows;

internal static class NativeReportExport
{
    private const BindingFlags Members = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
    private static bool exporting;

    public static object Run(IDictionary<string, object> modules, JsonElement request)
    {
        if (Application.Current == null || !Application.Current.Dispatcher.CheckAccess())
            throw new InvalidOperationException("Report export must run on the live DIALux application dispatcher.");
        if (exporting)
            throw new InvalidOperationException("A native report export is already running.");
        if (!request.TryGetProperty("output_path", out var pathValue) || pathValue.ValueKind != JsonValueKind.String ||
            string.IsNullOrWhiteSpace(pathValue.GetString()))
            throw new ArgumentException("output_path must name a new PDF file.");
        string path = Path.GetFullPath(pathValue.GetString()!);
        if (!string.Equals(Path.GetExtension(path), ".pdf", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("output_path must have a .pdf extension.");
        if (File.Exists(path) || Directory.Exists(path))
            throw new IOException("The PDF destination already exists; choose a new output_path.");
        string directory = Path.GetDirectoryName(path)!;
        if (!Directory.Exists(directory))
            throw new DirectoryNotFoundException("The PDF destination directory does not exist: " + directory);

        object module = modules.Values.SingleOrDefault(value => value.GetType().GetInterfaces().Any(type =>
            type.FullName == "Dial.Dialux.Output.Interfaces.IOutputModule"))
            ?? throw new InvalidOperationException("The live DIALux output module is not registered.");
        object output = Get(module, "OutputMgr");
        object structure = Get(module, "OutputStructure");
        object reports = Get(module, "ReportMgr");
        object projectManager = Field(output, "_projectManager");
        _ = Get(projectManager, "Project");
        if (Bool(Field(output, "_sceneCalculationManager"), "IsCalculating"))
            throw new InvalidOperationException("DIALux is calculating; report export requires completed calculation.");
        if (!Bool(Field(output, "_manufacturerObjectProvider"), "IsCollectionFinished"))
            throw new InvalidOperationException("DIALux is still collecting manufacturer data; report export is not ready.");
        if (Bool(output, "IsPageConfigurationActive"))
            throw new InvalidOperationException("Finish the original page configuration before exporting the report.");

        var modeProperty = Property(output, "ReportMode");
        object previousMode = modeProperty.GetValue(output)!;
        object mode = previousMode;
        if (request.TryGetProperty("report_mode", out var modeValue))
        {
            if (modeValue.ValueKind != JsonValueKind.String ||
                !Enum.GetNames(modeProperty.PropertyType).Any(name => string.Equals(name, modeValue.GetString(), StringComparison.OrdinalIgnoreCase)))
                throw new ArgumentException("report_mode must be one of: " + string.Join(", ", Enum.GetNames(modeProperty.PropertyType)));
            mode = Enum.Parse(modeProperty.PropertyType, modeValue.GetString()!, true);
        }

        exporting = true;
        string? temporary = null;
        try
        {
            MethodInfo initialize = InitializeReportRuntime(modules);
            MethodInfo licenseCheck = RequireOriginalReportLicense();
            using var refresh = (IDisposable)Call(output, "DisableRefreshPage")!;
            // Save native edits before the original structure rebuild reloads the saved page selection.
            Call(output, "SaveOptionsAndInvalidateReportCache");
            if (!mode.Equals(previousMode))
                modeProperty.SetValue(output, mode);
            object paperSize = Get(output, "PaperSize");
            // Evo 14.1 separates report generation from updating the preview's selected tree item.
            bool usesSeparateReportManager = output.GetType().GetMethods(Members).Any(method =>
                method.Name == "Create" && method.GetParameters().Length == 4 && method.ReturnType == typeof(void));
            if (usesSeparateReportManager)
                Call(structure, "UpdateStructure");
            else
                Call(output, "UpdateTree");
            Call(structure, "LoadPageSelections");
            Call(structure, "LoadPageOptions");
            object root = Get(structure, "OutProject");
            if (!ReferenceEquals(Get(root, "ProjectDataLink"), Get(projectManager, "Project")))
                throw new InvalidOperationException("The native report tree does not belong to the current DIALux project.");

            MethodInfo selection = reports.GetType().GetMethod("GetPagesToRender", BindingFlags.Static | BindingFlags.NonPublic)
                ?? throw new MissingMethodException(reports.GetType().FullName, "GetPagesToRender");
            object[] pages = ((IEnumerable)Invoke(selection, null, new[] { root })!).Cast<object>().ToArray();
            if (pages.Length == 0)
                throw new InvalidOperationException("DIALux has no selected, available report pages for this project and report mode.");
            object[] selectedPages = pages.Select(page => (object)new
            {
                type = page.GetType().FullName,
                name = Get(page, "TreeName").ToString(),
                key = Get(page, "UniquePageName").ToString(),
                object_id = Get(page, "ObjectId"),
                light_scene_id = Get(page, "LightSceneId"),
                calculation_element_id = Get(page, "CalculationElementId"),
                calculation_parameter_id = Get(page, "CalcParamId"),
                selected = Bool(page, "IsSelected"),
                available = Bool(page, "IsAvailable")
            }).ToArray();

            // Invalidate through the original API so an earlier preview cannot supply a stale master report.
            Call(output, "InvalidateReportCache", mode);
            object reportOwner = output;
            object[] createArguments = { root, mode, paperSize, true };
            if (usesSeparateReportManager)
            {
                reportOwner = reports;
                object outputSettings = Get(Field(output, "_settingsManager"), "OutputSettings");
                createArguments = new[] { root, mode, paperSize, Get(outputSettings, "OutputLanguageId"), Get(outputSettings, "UseAsianFontType") };
            }
            MethodInfo create = Method(reportOwner.GetType(), "Create", createArguments);
            object report = Invoke(create, reportOwner, createArguments)
                ?? throw new InvalidOperationException("The original DIALux report creation returned no report.");
            object? progress = Property(reports, "ReportProgress").GetValue(reports);
            if (progress != null && Bool(progress, "IsCancelled"))
                throw new OperationCanceledException("The original DIALux report generation was cancelled.");
            if (!Bool(report, "IsRendered"))
                throw new InvalidOperationException("The original DIALux report has not finished rendering.");
            int renderedPages = Convert.ToInt32(Get(Get(report, "RenderedPages"), "Count"));
            if (renderedPages == 0)
                throw new InvalidOperationException("The original DIALux report rendered no PDF pages.");

            MethodInfo availability = output.GetType().GetMethods(Members).Single(method =>
                method.Name == "CanExportDocument" && method.GetParameters().Length == 2);
            Type formatType = availability.GetParameters()[1].ParameterType;
            object pdf = Enum.Parse(formatType, "Pdf");
            if (Invoke(availability, output, new[] { report, pdf }) is not true)
                throw new InvalidOperationException("The original DIALux CanExportDocument check does not permit PDF export of this report.");

            Assembly stimulsoft = report.GetType().Assembly;
            Type serviceType = stimulsoft.GetType("Stimulsoft.Report.Export.StiPdfExportService", true)!;
            Type settingsType = stimulsoft.GetType("Stimulsoft.Report.Export.StiPdfExportSettings", true)!;
            object service = Activator.CreateInstance(serviceType)!;
            object settings = Activator.CreateInstance(settingsType)!;
            // These are the same font settings used by DIALux's own PDF export code.
            Property(settings, "EmbeddedFonts").SetValue(settings, true);
            Property(settings, "UseUnicode").SetValue(settings, true);
            temporary = Path.Combine(directory, "." + Path.GetFileName(path) + "." + Guid.NewGuid().ToString("N") + ".tmp");
            MethodInfo export;
            long bytes;
            using (var stream = new FileStream(temporary, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None))
            {
                export = Method(serviceType, "ExportTo", report, stream, settings);
                Invoke(export, service, new object[] { report, stream, settings });
                if (Bool(service, "IsStopped"))
                    throw new OperationCanceledException("The original Stimulsoft PDF export was stopped.");
                stream.Flush(true);
                bytes = stream.Length;
                stream.Position = 0;
                Span<byte> header = stackalloc byte[5];
                if (stream.Read(header) != header.Length || !header.SequenceEqual("%PDF-"u8))
                    throw new InvalidDataException("The original Stimulsoft exporter did not produce a PDF document.");
            }
            File.Move(temporary, path, false);
            temporary = null;
            return new
            {
                output_path = path,
                bytes,
                page_count = renderedPages,
                report_mode = mode.ToString(),
                selected_pages = selectedPages,
                source = "Live DIALux output module, original report templates and Stimulsoft PDF exporter",
                process_id = Environment.ProcessId,
                native_api = new[] { Signature(initialize), Signature(licenseCheck), Signature(selection), Signature(create), Signature(availability), Signature(export) },
                output_module = Provenance(module.GetType().Assembly),
                pdf_exporter = Provenance(stimulsoft)
            };
        }
        finally
        {
            try
            {
                if (temporary != null && File.Exists(temporary))
                    File.Delete(temporary);
            }
            finally
            {
                try
                {
                    if (!mode.Equals(previousMode))
                        modeProperty.SetValue(output, previousMode);
                }
                finally
                {
                    exporting = false;
                }
            }
        }
    }

    private static MethodInfo InitializeReportRuntime(IDictionary<string, object> modules)
    {
        // The native preparation path constructs the cached output control (OEM setup and fonts),
        // assigns its Mode/DataContext/Tool, then calls Prepare without selecting a tab or generating input.
        object modes = modules.Values.SingleOrDefault(value => value.GetType().GetInterfaces().Any(type =>
            type.FullName == "Dial.Dialux.Interaction.Module.Interfaces.IInteractionModesModule"))
            ?? modules.Values.SingleOrDefault(value => value.GetType().FullName == "Dial.Dialux.Interaction.Factory.Modules.InteractionModesModule")
            ?? throw new InvalidOperationException("The live DIALux modes module is not registered.");
        object mode = Get(modes, "OutputMode");
        object window = Application.Current.MainWindow
            ?? throw new InvalidOperationException("The original DIALux main window is not initialized.");
        object selection = Get(window, "ModusControl");
        MethodInfo initialize = Method(selection.GetType(), "FindAndPrepareModeControl", mode);
        object control = Invoke(initialize, selection, new[] { mode })
            ?? throw new InvalidOperationException("The original DIALux output control is not available.");
        if (control.GetType().FullName != "Dial.Dialux.Gui.Controls.Modes.Output.OutputModeControl")
            throw new InvalidOperationException("The native mode mapper did not return the original DIALux output control.");
        return initialize;
    }

    private static MethodInfo RequireOriginalReportLicense()
    {
        Type validator = AppDomain.CurrentDomain.GetAssemblies()
            .Select(assembly => assembly.GetType("Stimulsoft.Base.Licenses.StiLicenseKeyValidator", false))
            .SingleOrDefault(type => type != null)
            ?? throw new InvalidOperationException("The original Stimulsoft licensing runtime is not loaded.");
        const BindingFlags methods = BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic;
        MethodInfo getLicense = validator.GetMethod("GetLicenseKey", methods)
            ?? throw new MissingMethodException(validator.FullName, "GetLicenseKey");
        MethodInfo available = validator.GetMethod("IsValidOnNetFramework", methods)
            ?? throw new MissingMethodException(validator.FullName, "IsValidOnNetFramework");
        object? license = Invoke(getLicense, null, Array.Empty<object>());
        // Evaluate the original exporter's own predicate; never copy, expose or modify the OEM key.
        if (Invoke(available, null, new[] { license }) is not true)
            throw new InvalidOperationException("DIALux's original Stimulsoft report license is unavailable or does not cover the installed report runtime. Complete the original DIALux report activation before exporting; a trial report is not a completed deliverable.");
        return available;
    }

    private static object Provenance(Assembly assembly) => new
    {
        assembly = assembly.FullName,
        path = assembly.Location,
        module_version_id = assembly.ManifestModule.ModuleVersionId
    };

    private static string Signature(MethodInfo method) => method.DeclaringType!.FullName + "." + method;

    private static PropertyInfo Property(object target, string name) => target.GetType().GetProperty(name, Members)
        ?? throw new MissingMemberException(target.GetType().FullName, name);

    private static object Get(object target, string name) => Property(target, name).GetValue(target)
        ?? throw new InvalidOperationException("The live DIALux member is not available: " + target.GetType().FullName + "." + name);

    private static bool Bool(object target, string name) => Get(target, name) is true;

    private static object Field(object target, string name) => target.GetType().GetField(name, Members)?.GetValue(target)
        ?? throw new InvalidOperationException("The live DIALux dependency is not available: " + target.GetType().FullName + "." + name);

    private static MethodInfo Method(Type type, string name, params object[] arguments)
    {
        MethodInfo[] matches = type.GetMethods(Members).Where(method => method.Name == name && !method.ContainsGenericParameters &&
            method.GetParameters().Length == arguments.Length && method.GetParameters().Select((parameter, index) =>
                parameter.ParameterType.IsInstanceOfType(arguments[index])).All(match => match)).ToArray();
        return matches.Length == 1 ? matches[0] : throw new MissingMethodException(type.FullName,
            name + " (expected one compatible original API overload; found " + matches.Length + ")");
    }

    private static object? Call(object target, string name, params object[] arguments) =>
        Invoke(Method(target.GetType(), name, arguments), target, arguments);

    private static object? Invoke(MethodInfo method, object? target, object?[] arguments)
    {
        try
        {
            return method.Invoke(target, arguments);
        }
        catch (TargetInvocationException error) when (error.InnerException != null)
        {
            throw new InvalidOperationException("Original API " + Signature(method) + " failed (" +
                error.InnerException.GetType().FullName + "): " + error.InnerException.Message, error.InnerException);
        }
    }
}

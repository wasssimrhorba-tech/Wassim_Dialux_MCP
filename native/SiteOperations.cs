using System.IO;
using System.Reflection;
using Dial.Dialux.Classlib;
using Dial.Dialux.GeometryBase.GeometryManager;
using Dial.Dialux.Import.Interfaces;
using Dial.Dialux.Persistence.Interfaces;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectData.Utilities;
using Dial.Dialux.PropertySets.Params;

internal static class NativeProject
{
    public static object ImportStf(NativeHost host, string stfPath)
    {
        var source = new FileInfo(Path.GetFullPath(stfPath));
        if (!source.Exists || !source.Extension.Equals(".stf", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("An existing STF file is required.", nameof(stfPath));
        var margins = StfMargins.Read(source.FullName);
        if (host.Module.ObjectMgr.InstanceObjects.OfType<IBuilding>().Any())
            throw new InvalidOperationException("Import requires the host's empty project; existing buildings are preserved.");
        if (!host.Module.ProjectMgr.Project.Sites.Any())
        {
            var norm = host.Norm.NormDataService;
            var settings = host.Settings.CalculationSettings;
            var energy = new EnergyPerformanceTachometerParams
            {
                CurrencyUnit = settings.EnergyPerformanceCurrencyUnit,
                PricePerKwh = settings.EnergyPerformancePricePerKwh,
                Co2EmissionFactor = settings.Co2EmissionFactor
            };
            // Match ProjectWorkspace.NeedsSite: omitted presets leave required property sets absent.
            var createdSite = host.Services.ProjectOperations.CreateSite(norm.GetSiteUtilisationProfile(),
                norm.CommonUtilisationSettings, norm.GetMaintenancePreset(), energy,
                host.Norm.ObtrusiveLightStandardData.GetUserDefaultValues());
            if (createdSite == null)
                throw new InvalidOperationException("DIALux could not create the site required by its STF importer.");
        }

        var messages = new List<object>();
        Action<string, ImportMessageType> report = (text, kind) => messages.Add(new { text, kind = kind.ToString() });
        var fileData = FileDataFactory.CreateFileData(source.FullName, ArchiveDefaults.FileArchiveSTF);
        var builderType = Assembly.Load("Dialux.ImportStf").GetType("Dial.Dialux.ImportStf.STF.StfToProject", throwOnError: true)!;
        var builder = Activator.CreateInstance(builderType, BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic,
            binder: null, args: new object[] { fileData, report, host.Module.ProjectMgr, host.Services, host.Module.ObjectMgr, host.Strings, host.Settings }, culture: null)!;
        var build = builderType.GetMethod("BuildProject", BindingFlags.Instance | BindingFlags.Public)!;
        bool imported = false;
        Exception? importError = null;
        var result = host.Module.ProjectMgr.Transact("Import STF in isolated host", transaction =>
        {
            try
            {
                imported = (bool)build.Invoke(builder, null)!;
                if (!imported) transaction.Cancel();
            }
            catch (Exception error)
            {
                importError = error is TargetInvocationException { InnerException: not null } invocation ? invocation.InnerException : error;
                throw;
            }
        });
        if (importError != null) throw new InvalidOperationException("DIALux STF builder failed inside its transaction.", importError);
        if (!imported) throw new InvalidOperationException("DIALux's STF builder rejected the project: " + System.Text.Json.JsonSerializer.Serialize(messages));
        RequireSuccess(result, "STF import");
        var appliedMargins = ApplyMargins(host, margins);

        var site = host.Module.ObjectMgr.InstanceObjects.OfType<ISite>().Single();
        var luminaires = host.Module.ObjectMgr.InstanceObjects.OfType<ILuminaireElement>().ToArray();
        RequireSuccess(host.Module.ProjectMgr.Transact("Assign imported luminaires to native light scene", _ =>
        {
            foreach (var luminaire in luminaires) site.DefaultLightScene.AssignToLuminaireGroup(luminaire);
        }), "Light-scene assignment");
        return new
        {
            source = source.FullName,
            buildings = host.Module.ObjectMgr.InstanceObjects.OfType<IBuilding>().Count(),
            rooms = host.Module.ObjectMgr.InstanceObjects.OfType<ISpace>().Count(),
            luminaireGroups = luminaires.Length,
            workplane_margins = appliedMargins,
            photometry = "STF import creates native dummy luminaires; real photometry must be assigned before calculation.",
            messages
        };
    }

    private static object[] ApplyMargins(NativeHost host, Dictionary<string, double> margins)
    {
        if (margins.Count == 0) return [];
        var rooms = host.Module.ObjectMgr.GetAllSpaces().Where(s => s.IsRoom)
            .ToLookup(s => s.ObjectName, StringComparer.Ordinal);
        var changes = margins.Select(pair =>
        {
            var matches = rooms[pair.Key].ToArray();
            if (matches.Length != 1 || !matches[0].HasWorkplane)
                throw new InvalidDataException($"No unique DIALux workplane for STF room '{pair.Key}'.");
            var room = matches[0];
            var plane = room.Workplane;
            if (!plane.ValidateMargin(pair.Value))
                throw new InvalidDataException($"DIALux rejected the {pair.Value} m workplane margin for '{pair.Key}'.");
            return (room, requested: pair.Value, before: plane.Margin, height: plane.Height);
        }).ToArray();

        RequireSuccess(host.Module.ProjectMgr.Transact("Apply STF workplane margins", _ =>
        {
            foreach (var change in changes)
                change.room.Workplane.Margin = change.requested;
        }), "Workplane margin update");

        return changes.Select(change =>
        {
            var plane = change.room.Workplane;
            if (!double.IsFinite(plane.Margin) || Math.Abs(plane.Margin - change.requested) > 1e-6 ||
                Math.Abs(plane.Height - change.height) > 1e-6 || !double.IsFinite(plane.Area) || plane.Area <= 0)
                throw new InvalidDataException($"DIALux could not apply the requested workplane for '{change.room.ObjectName}'.");
            return new
            {
                room_id = change.room.ObjectId, room_name = change.room.ObjectName, surface_id = plane.ObjectId,
                previous_margin_m = change.before, requested_margin_m = change.requested,
                margin_m = plane.Margin, height_m = plane.Height, area_m2 = plane.Area
            };
        }).ToArray();
    }

    public static object SetSite(NativeHost host, double longitudeDegrees, double latitudeDegrees,
        string location, string timeZoneId = "China Standard Time")
    {
        if (!double.IsFinite(longitudeDegrees) || longitudeDegrees < -180 || longitudeDegrees > 180)
            throw new ArgumentOutOfRangeException(nameof(longitudeDegrees));
        if (!double.IsFinite(latitudeDegrees) || latitudeDegrees < -90 || latitudeDegrees > 90)
            throw new ArgumentOutOfRangeException(nameof(latitudeDegrees));
        if (string.IsNullOrWhiteSpace(location)) throw new ArgumentException("A location label is required.", nameof(location));
        var timeZone = TimeZoneInfo.FindSystemTimeZoneById(timeZoneId);
        var site = host.Module.ObjectMgr.InstanceObjects.OfType<ISite>().Single();
        RequireSuccess(host.Module.ProjectMgr.Transact("Set actual native site location", _ =>
        {
            site.Longitude = longitudeDegrees * Math.PI / 180.0;
            site.Latitude = latitudeDegrees * Math.PI / 180.0;
            site.TimeZone = timeZone;
            site.Location = location;
        }), "Site update");
        return ReadSite(host);
    }

    public static object ReadSite(NativeHost host)
    {
        var site = host.Module.ObjectMgr.InstanceObjects.OfType<ISite>().Single();
        return new
        {
            location = site.Location,
            longitudeRadians = site.Longitude,
            latitudeRadians = site.Latitude,
            longitudeDegrees = site.Longitude * 180.0 / Math.PI,
            latitudeDegrees = site.Latitude * 180.0 / Math.PI,
            timeZoneId = site.TimeZone.Id,
            baseUtcOffsetHours = site.TimeZone.BaseUtcOffset.TotalHours,
            supportsDaylightSavingTime = site.TimeZone.SupportsDaylightSavingTime,
            timeZoneSerialized = site.TimeZone.ToSerializedString(),
            northDeviationRadians = site.NorthDeviation,
            drawingNorthConfirmed = false
        };
    }

    public static object Save(NativeHost host, string outputPath)
    {
        var output = new FileInfo(Path.GetFullPath(outputPath));
        if (!output.Extension.Equals(".evo", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("The output must have the .evo extension.", nameof(outputPath));
        if (output.Exists) throw new IOException("Refusing to overwrite an existing project: " + output.FullName);
        output.Directory!.Create();
        string temporary = Path.Combine(output.DirectoryName!, Guid.NewGuid().ToString("N") + ".evo");
        var manager = host.Module.ProjectMgr;
        string previousPath = manager.ProjectFilePath;
        bool saved = false;
        try
        {
            manager.ProjectFilePath = output.FullName;
            var infoFactory = Assembly.Load("Dialux.InteractionFileHandling").GetType("Dial.Dialux.InteractionFileHandling.LoadSave.ArchiveInfoFactory", throwOnError: true)!;
            var createInfo = infoFactory.GetMethod("CreateArchiveInfo", BindingFlags.Static | BindingFlags.NonPublic)!;
            var info = (ArchiveInfo)createInfo.Invoke(null, new object?[] { null, manager })!;
            var persistenceInfo = host.Persistence.PersistenceFactory.CreatePersistenceInfos(info, output.Name, false);
            if (!manager.Save(persistenceInfo)) throw new InvalidOperationException("DIALux ProjectManager.Save failed.");
            var desktopModules = DesktopPersistence.SaveModules(host);
            var folders = ProjectTempFolderManager.ProjectTempFolderMgr;
            using (new ResultsArchiveUnlockHelper(host.Module.GeometryResultsMgr))
            {
                folders.WriteArchiveInfo(info, folders.ProjectTempFolder);
                var archiveResult = folders.ZipProject(new FileInfo(temporary), manager.ProgressReporter);
                if (archiveResult.State != ResultState.NoError)
                    throw new IOException("DIALux ZIP save failed: " + archiveResult.State + " " + archiveResult.Text);
            }
            File.Move(temporary, output.FullName, overwrite: false);
            saved = true;
            return new
            {
                path = output.FullName,
                bytes = new FileInfo(output.FullName).Length,
                projectData = folders.ProjectDataFile,
                site = ReadSite(host),
                desktopModules,
                archiveScope = "Native project model, geometry, results, and original desktop module serializers. Desktop GUI reopen is verified separately."
            };
        }
        finally
        {
            if (!saved) manager.ProjectFilePath = previousPath;
            if (File.Exists(temporary)) File.Delete(temporary);
        }
    }

    private static void RequireSuccess(TransactionResult result, string operation)
    {
        if (result != TransactionResult.Succeeded)
            throw new InvalidOperationException(operation + " transaction did not succeed: " + result);
    }
}

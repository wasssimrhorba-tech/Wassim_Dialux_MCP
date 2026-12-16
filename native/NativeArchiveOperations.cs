using System.IO;
using Dial.Dialux.Classlib;
using Dial.Dialux.GeometryBase.GeometryManager;
using Dial.Dialux.Persistence.Interfaces;
using Dial.Dialux.ProjectData.Interfaces;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectData.Utilities;

internal static class NativeArchive
{
    public static object Read(NativeHost host, string archivePath)
    {
        var archive = new FileInfo(Path.GetFullPath(archivePath));
        if (!archive.Exists || !archive.Extension.Equals(".evo", StringComparison.OrdinalIgnoreCase))
            throw new ArgumentException("An existing EVO archive is required.", nameof(archivePath));
        var manager = host.Module.ProjectMgr;
        if (manager.Project != null)
            throw new InvalidOperationException("Native archive inspection requires a fresh host without an existing project.");
        using (host.Module.ChangeMgr.SuppressExtraTransactionalNotifications())
        {
            host.Module.ChangeMgr.ReportProjectStatus(ProjectStatus.BeforeLoading);
            manager.ProgressReporter.Start();
            try
            {
                manager.InitProjectTempDirectories();
                manager.ProjectFilePath = archive.FullName;
                Console.Error.WriteLine("Opening the EVO archive with DIALux's actual archive reader.");
                IStorage projectStorage;
                using (new ResultsArchiveUnlockHelper(host.Module.GeometryResultsMgr))
                {
                    var (unpacked, storage) = ProjectTempFolderManager.ProjectTempFolderMgr.UnZipProject(archive, manager.ProgressReporter);
                    projectStorage = storage;
                    if (unpacked.State != ResultState.NoError)
                        throw new InvalidDataException("DIALux could not unpack the archive: " + unpacked.State + " " + unpacked.Text);
                }
                var loaded = manager.Load(LoadProjectType.LoadProjectWithSerialisedGeometry);
                if (loaded.IsAnyError || !loaded.IsLoaded)
                    throw new InvalidDataException("DIALux could not restore the project and geometry: " + loaded);
                string[] desktopReaders = DesktopArchiveCheck.Load(host, projectStorage);
                host.Module.ChangeMgr.ReportProjectStatus(ProjectStatus.Loaded);
                manager.ClearUndoQueue();
                var project = manager.Project
                    ?? throw new InvalidDataException("DIALux reported a load without a project.");
                var objects = host.Module.ObjectMgr.InstanceObjects.ToArray();
                return new
                {
                    operation = "inspect",
                    archive = archive.FullName,
                    nativeModelLoaded = loaded.IsLoaded,
                    converted = loaded.IsConverted,
                    projectId = project.ObjectId,
                    site = NativeProject.ReadSite(host),
                    buildings = objects.OfType<IBuilding>().Count(),
                    rooms = objects.OfType<ISpace>().Where(room => room.IsRoom).Select(room => new
                    {
                        id = room.ObjectId, name = room.ObjectName, room.HasWorkplane,
                        workplane = room.HasWorkplane ? new
                        {
                            id = room.Workplane.ObjectId, height_m = room.Workplane.Height,
                            margin_m = room.Workplane.Margin, area_m2 = room.Workplane.Area,
                            user_defined_margin = room.Workplane.IsUserDefinedMargin
                        } : null,
                        nativeRepresentationType = room.RepresentationParams.GetType().FullName,
                        origin_m = new[] { room.WorldCoordSys.Origin.X, room.WorldCoordSys.Origin.Y, room.WorldCoordSys.Origin.Z }
                    }).ToArray(),
                    observers = ObserverOperations.Read(host),
                    luminaires = objects.OfType<ILuminaireElement>().Select(luminaire => new
                    {
                        id = luminaire.ObjectId, name = luminaire.ObjectName,
                        prototypeId = luminaire.Prototype.ObjectId,
                        prototypeIdentifier = luminaire.Prototype.UniqueIdentifier,
                        lightEmittingParts = luminaire.LightEmittingPartInstances.Count(),
                        cri = luminaire.GetColorRenderingIndices().ToArray(), cct_k = luminaire.GetColorTemperatures().ToArray(),
                        nativeLuminaireFluxLm = luminaire.GetTotalLumFlux(),
                        position_m = new[] { luminaire.WorldCoordSys.Origin.X, luminaire.WorldCoordSys.Origin.Y, luminaire.WorldCoordSys.Origin.Z }
                    }).ToArray(),
                    desktopInteractionModulesLoaded = true,
                    desktopArchiveReaders = desktopReaders,
                    calculationExecuted = false,
                    workingDirectory = host.WorkingDirectory
                };
            }
            finally
            {
                manager.ProgressReporter.End();
            }
        }
    }
}

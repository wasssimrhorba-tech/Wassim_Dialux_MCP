using System.IO;
using System.Text.Json;
using Dial.Dialux.ProductData.LuminaireDataImport;
using Dial.Dialux.ProductData.ProductBaseInterfaces;
using Dial.Dialux.ProductData.UnifiedLuminaireData;
using Dial.Dialux.ProductData.UnifiedLuminaireData.PhotometricData;
using System.Globalization;
using Dial.Dialux.ProjectData.Interfaces;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.PrototypeObjects;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectData.Utilities;
using Dial.MathTypes;

internal static class NativePhotometry
{
    public static object ApplyOriginalLayout(NativeHost host, string layoutPath, string downlightIesPath, string spotlightIesPath)
    {
        using var document = JsonDocument.Parse(File.ReadAllBytes(layoutPath));
        var plans = document.RootElement.GetProperty("luminaires").EnumerateArray().ToArray();
        int? colorTemperature = null;
        string? colorTemperatureSource = null;
        if (document.RootElement.TryGetProperty("color_temperature_k", out var specifiedTemperature))
        {
            colorTemperature = specifiedTemperature.GetInt32();
            if (!PhotometryDataUtilities.IsCorrelatedColorTemperatureValid(colorTemperature.Value))
                throw new ArgumentException("color_temperature_k is outside the original DIALux valid range.");
            colorTemperatureSource = document.RootElement.TryGetProperty("color_temperature_source", out var source) ? source.GetString() : null;
            if (string.IsNullOrWhiteSpace(colorTemperatureSource))
                throw new ArgumentException("An explicit color_temperature_source is required when overriding imported lamp color.");
        }
        var luminaires = host.Module.ObjectMgr.InstanceObjects.OfType<ILuminaireElement>().ToArray();
        if (plans.Length != luminaires.Length)
            throw new InvalidOperationException($"The layout has {plans.Length} lights; the native project has {luminaires.Length}.");
        var assignments = new List<(ILuminaireElement luminaire, JsonElement plan, string ies)>();
        var remaining = new HashSet<ILuminaireElement>(luminaires);
        foreach (var plan in plans)
        {
            var position = Vector(plan.GetProperty("position_m"));
            var matches = remaining.Where(lum => Distance(lum.LocalCoordSys.Origin, position) < 0.00001).ToArray();
            if (matches.Length != 1)
                throw new InvalidOperationException("Cannot uniquely match native luminaire position for " + plan.GetProperty("id").GetString());
            var aim = Vector(plan.GetProperty("aim_m"));
            // This operation intentionally covers the original supplied layout only.
            // Targets must be vertically below their fixtures; no unverified aiming convention is applied.
            if (Math.Abs(aim.X - position.X) > 0.000001 || Math.Abs(aim.Y - position.Y) > 0.000001 || aim.Z >= position.Z)
                throw new ArgumentException("ApplyOriginalLayout requires the original vertical-down aiming for every fixture.");
            double beam = plan.GetProperty("beam_angle_deg").GetDouble();
            string ies = beam == 90 ? downlightIesPath : beam == 36 ? spotlightIesPath :
                throw new ArgumentException("No supplied hypothetical IES matches beam_angle_deg=" + beam);
            assignments.Add((matches[0], plan, Path.GetFullPath(ies)));
            remaining.Remove(matches[0]);
        }

        var parsed = assignments.Select(a => a.ies).Distinct().ToDictionary(path => path, path =>
        {
            if (!File.Exists(path) || !Path.GetExtension(path).Equals(".ies", StringComparison.OrdinalIgnoreCase))
                throw new ArgumentException("An existing supplied IES file is required: " + path);
            byte[] bytes = File.ReadAllBytes(path);
            if (!LuminaireDataFactory.CreateEulumdat(bytes, path, out var eulum))
                throw new InvalidDataException("DIALux's native LuminaireFileReader rejected the supplied IES: " + path);
            if (Math.Abs(eulum.MeasureTilt) > 0.000001)
                throw new InvalidDataException("The original vertical layout requires zero native photometry measurement tilt: " + path);
            if (colorTemperature.HasValue)
                foreach (var equipment in eulum.StdEquipments)
                    equipment.LampColor = colorTemperature.Value.ToString(CultureInfo.InvariantCulture);
            string checksum = Checksum.CreateMd5(bytes);
            var data = LuminaireDataFactory.CreateFromEulumdat(eulum, File.GetLastWriteTime(path), checksum, ProductCategory.RealProduct);
            if (data == null) throw new InvalidDataException("DIALux could not create a standard-file luminaire from " + path);
            return (data, checksum, eulum.Manufacturer, eulum.LumName, eulum.NrCPlanes, eulum.NrGAngles);
        });
        var prototypes = new Dictionary<string, IProductPrototype>();
        Exception? assignmentError = null;
        var result = host.Module.ProjectMgr.Transact("Assign supplied hypothetical native IES photometry", _ =>
        {
            try
            {
                foreach (var pair in parsed)
                {
                    var parameters = ProductParamsFactory.CreateLuminairePrototypeParams(pair.Value.data);
                    prototypes[pair.Key] = host.Module.ObjectMgr.GetPrototypeObject(parameters.UniqueIdentifier) ??
                        host.Module.ObjectMgr.CreatePrototypeObject(parameters);
                }
                foreach (var assignment in assignments)
                {
                    var luminaire = assignment.luminaire;
                    luminaire.ChangePrototype(prototypes[assignment.ies]);
                    if (!ReferenceEquals(luminaire.Prototype, prototypes[assignment.ies]))
                        throw new InvalidOperationException("Native luminaire prototype replacement did not take effect.");
                    luminaire.ObjectName = assignment.plan.GetProperty("id").GetString()!;
                    var position = Vector(assignment.plan.GetProperty("position_m"));
                    luminaire.LocalCoordSys = new CoordSys3D(position, Vector3D.XAxis, Vector3D.YAxis, Vector3D.ZAxis);
                }
            }
            catch (Exception error)
            {
                assignmentError = error;
                throw;
            }
        });
        if (assignmentError != null) throw new InvalidOperationException("Native photometry assignment failed inside its transaction.", assignmentError);
        if (result != TransactionResult.Succeeded)
            throw new InvalidOperationException("Native photometry assignment transaction failed: " + result);
        return new
        {
            layout = Path.GetFullPath(layoutPath),
            provenance = "USER-AUTHORIZED HYPOTHETICAL IES photometry; not manufacturer photometry or measured product performance.",
            color_temperature_k = colorTemperature,
            color_temperature_source = colorTemperatureSource,
            color_rendering_evidence = "No measured CRI was supplied. The original importer may calculate/display CRI from its generated spectrum; that value is not manufacturer evidence or a compliance verdict.",
            photometries = parsed.Select(pair => new
            {
                path = pair.Key, checksumMd5 = pair.Value.checksum,
                nativeManufacturer = pair.Value.Manufacturer, nativeLuminaireName = pair.Value.LumName,
                nativeCPlanes = pair.Value.NrCPlanes, nativeGammaAngles = pair.Value.NrGAngles,
                nativePrototypeId = prototypes[pair.Key].ObjectId
            }).ToArray(),
            luminaires = assignments.Select(a => new
            {
                id = a.luminaire.ObjectName, nativeObjectId = a.luminaire.ObjectId,
                prototypeId = a.luminaire.Prototype.ObjectId, ies = a.ies,
                position_m = new[] { a.luminaire.LocalCoordSys.Origin.X, a.luminaire.LocalCoordSys.Origin.Y, a.luminaire.LocalCoordSys.Origin.Z },
                aim_m = a.plan.GetProperty("aim_m").EnumerateArray().Select(v => v.GetDouble()).ToArray(),
                orientation = "Native identity axes; original supplied targets are vertical down."
            }).ToArray()
        };
    }

    private static Vector3D Vector(JsonElement array)
    {
        double[] values = array.EnumerateArray().Select(value => value.GetDouble()).ToArray();
        if (values.Length != 3 || values.Any(value => !double.IsFinite(value)))
            throw new ArgumentException("Position and aim must each have three finite coordinates.");
        return new Vector3D(values[0], values[1], values[2]);
    }

    private static double Distance(Vector3D first, Vector3D second) =>
        Math.Sqrt(Math.Pow(first.X - second.X, 2) + Math.Pow(first.Y - second.Y, 2) + Math.Pow(first.Z - second.Z, 2));
}

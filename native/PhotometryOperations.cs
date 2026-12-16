using System.IO;
using System.Text.Json;
using System.Security.Cryptography;
using Dial.Dialux.ProductData.LuminaireDataImport;
using Dial.Dialux.ProductData.ProductBaseInterfaces;
using Dial.Dialux.ProductData.UnifiedLuminaireData;
using Dial.Dialux.ProductData.UnifiedLuminaireData.PhotometricData;
using Dial.Dialux.LuminaireDataToolsFactory;
using System.Globalization;
using Dial.Dialux.ProjectData.Interfaces;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.PrototypeObjects;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectData.Utilities;
using Dial.MathTypes;

internal static class NativePhotometry
{
    private sealed record Source(string Id, string FilePath, string? Hash, string? LampPath, string? LampHash);

    private static string? Text(JsonElement obj, string key)
    {
        if (!obj.TryGetProperty(key, out var v) || v.ValueKind == JsonValueKind.Null) return null;
        var value = v.GetString()?.Trim();
        if (string.IsNullOrWhiteSpace(value)) throw new InvalidDataException("Empty " + key);
        return value;
    }

    private static byte[] Load(string path, string? expected, out string digest)
    {
        var bytes = File.ReadAllBytes(path);
        digest = Convert.ToHexString(SHA256.HashData(bytes)).ToLowerInvariant();
        if (expected != null && !expected.Equals(digest, StringComparison.OrdinalIgnoreCase))
            throw new InvalidDataException("SHA-256 mismatch for " + path);
        return bytes;
    }

    private static bool Same(string? x, string? y) =>
        !string.IsNullOrWhiteSpace(x) && string.Equals(x.Trim(), y?.Trim(), StringComparison.OrdinalIgnoreCase);

    private static void ApplyLamp(IEulumdat target, IEulumdat source)
    {
        // Only use explicit, unambiguous lamp data for the same product and measurement.
        // The original intensity distribution and geometry remain those of the primary IES.
        var a = target.StdEquipments.Single();
        var b = source.StdEquipments.Single();
        bool sameNumber = Same(target.LumNr, source.LumNr);
        bool sameName = Same(target.LumName, source.LumName);
        bool conflict = (!string.IsNullOrWhiteSpace(target.LumNr) && !string.IsNullOrWhiteSpace(source.LumNr) && !sameNumber)
            || (!string.IsNullOrWhiteSpace(target.MeasureProtocol) && !string.IsNullOrWhiteSpace(source.MeasureProtocol)
                && !Same(target.MeasureProtocol,source.MeasureProtocol));
        if (conflict || !(sameNumber || (sameName && Same(target.MeasureProtocol,source.MeasureProtocol))) ||
            !Same(target.Manufacturer,source.Manufacturer) ||
            !(Math.Abs(a.TotalFlux-b.TotalFlux)<=Math.Max(1.0,Math.Abs(a.TotalFlux)*0.001)) ||
            !(Math.Abs(a.TotalPower-b.TotalPower)<=0.1) || Math.Abs(source.MeasureTilt)>1e-6)
            throw new InvalidDataException("The IES and supplemental LDT do not identify the same product, test, flux and power.");
        if (!int.TryParse(b.LampColor, NumberStyles.Integer, CultureInfo.InvariantCulture, out int kelvin) ||
            !PhotometryDataUtilities.IsCorrelatedColorTemperatureValid(kelvin) ||
            b.ColorRenderingIndex<=0 || !PhotometryDataUtilities.IsColorRenderingIndexValid(b.ColorRenderingIndex))
            throw new InvalidDataException("Supplemental LDT requires numeric CCT and declared CRI.");
        if ((a.ColorRenderingIndex>0 && a.ColorRenderingIndex!=b.ColorRenderingIndex) ||
            (int.TryParse(a.LampColor, out int initialK) && initialK>0 && initialK!=kelvin))
            throw new InvalidDataException("Conflicting lamp color data.");
        a.LampColor = b.LampColor;
        a.ColorRenderingIndex = b.ColorRenderingIndex;
    }

    public static object ApplyLayout(NativeHost host, JsonElement request)
    {
        var layoutPath = Path.GetFullPath(request.GetProperty("layout_path").GetString()!);
        using var document = JsonDocument.Parse(File.ReadAllBytes(layoutPath));
        var layout = document.RootElement;
        var plans = layout.GetProperty("luminaires").EnumerateArray().ToArray();
        var sources = new Dictionary<string,Source>(StringComparer.Ordinal);
        bool listed = request.TryGetProperty("photometry",out var entries) && entries.ValueKind==JsonValueKind.Array && entries.GetArrayLength()>0;
        if (listed)
        {
            foreach(var e in entries.EnumerateArray())
            {
                var id = Text(e,"id") ?? throw new InvalidDataException("Missing photometry id.");
                var path = Text(e,"path") ?? throw new InvalidDataException("Missing photometry path.");
                sources.Add(id,new Source(id, Path.GetFullPath(path), Text(e,"sha256"), Text(e,"lamp_data_ldt"), Text(e,"lamp_data_sha256")));
            }
        }
        else
        {
            var down = Path.GetFullPath(request.GetProperty("downlight_ies_path").GetString()!);
            var spot = Path.GetFullPath(request.GetProperty("spotlight_ies_path").GetString()!);
            sources.Add("90",new Source("90",down,null,null,null));
            if (!down.Equals(spot,StringComparison.OrdinalIgnoreCase))
                sources.Add("36",new Source("36",spot,null,null,null));
        }
        // Also support layouts saved by the first manufacturer helper, which used two identical IES paths.
        if (sources.Count==1)
        {
            var s = sources.Values.Single();
            var lamp = Text(layout,"lamp_data_ldt");
            var expected = Text(layout,"manufacturer_ies_sha256");
            if (expected!=null && Path.GetExtension(s.FilePath).Equals(".ies",StringComparison.OrdinalIgnoreCase))
            {
                if (s.Hash!=null && !Same(s.Hash,expected))
                    throw new InvalidDataException("Conflicting IES digests.");
                s=s with { Hash=expected };
            }
            if(lamp!=null && Path.GetExtension(s.FilePath).Equals(".ies",StringComparison.OrdinalIgnoreCase))
            {
                if (Path.GetFileName(lamp)!=lamp || !Same(Path.GetExtension(lamp),".ldt"))
                    throw new InvalidDataException("Layout lamp_data_ldt must be a local filename next to layout.json.");
                string? pin = Text(layout,"lamp_data_sha256");
                if(pin!=null && s.LampHash!=null && !Same(s.LampHash,pin))
                    throw new InvalidDataException("Conflicting LDT digests.");
                s=s with {LampPath=s.LampPath??Path.Combine(Path.GetDirectoryName(layoutPath)!,lamp),LampHash=s.LampHash??pin};
            }
            sources[s.Id]=s;
        }
        else if(layout.TryGetProperty("lamp_data_ldt",out _) || layout.TryGetProperty("manufacturer_ies_sha256",out _))
            throw new InvalidDataException("Use per-product LDT and hash fields for multiple sources.");

        int? colorTemperature = null;
        string? colorTemperatureSource = null;
        if (layout.TryGetProperty("color_temperature_k",out var temperature))
        {
            colorTemperature=temperature.GetInt32();
            if (!PhotometryDataUtilities.IsCorrelatedColorTemperatureValid(colorTemperature.Value))
                throw new InvalidDataException("Invalid color_temperature_k.");
            colorTemperatureSource=Text(layout,"color_temperature_source") ?? throw new InvalidDataException("Explicit CCT needs color_temperature_source.");
        }
        var remaining=host.Module.ObjectMgr.InstanceObjects.OfType<ILuminaireElement>().ToHashSet();
        if (plans.Length==0 || plans.Length!=remaining.Count)
            throw new InvalidOperationException($"The layout has {plans.Length} lights and the native project has {remaining.Count}.");
        var assignments=new List<(ILuminaireElement luminaire, JsonElement plan, string key)>();
        var ids=new HashSet<string>(StringComparer.Ordinal);
        foreach(var plan in plans)
        {
            var id=Text(plan,"id") ?? throw new InvalidDataException("Missing luminaire ID.");
            if(!ids.Add(id)) throw new InvalidDataException("Duplicate luminaire ID: "+id);
            var position=Vector(plan.GetProperty("position_m"));
            var matches=remaining.Where(lum => Distance(lum.LocalCoordSys.Origin,position)<1e-5).ToArray();
            if(matches.Length!=1) throw new InvalidDataException("Cannot uniquely match luminaire position for "+id);
            var aim=Vector(plan.GetProperty("aim_m"));
            if(Math.Abs(aim.X-position.X)>1e-6 || Math.Abs(aim.Y-position.Y)>1e-6 || aim.Z>=position.Z)
                throw new InvalidDataException("Only vertical downward aim is supported: "+id);
            string key;
            if (listed)
                key=Text(plan,"photometry_id") ?? (sources.Count==1 ? sources.Keys.Single() : throw new InvalidDataException("Missing photometry_id for "+id));
            else if (sources.Count==1 && layout.TryGetProperty("manufacturer_ies_sha256",out _)) key="90";
            else
            {
                var beam=plan.GetProperty("beam_angle_deg").GetDouble();
                key = beam==90 || (beam==36 && sources.Count==1) ? "90" : beam==36 ? "36" : throw new InvalidDataException("Legacy beam must be 90 or 36 degrees.");
            }
            if(!sources.ContainsKey(key))throw new InvalidDataException("Unknown photometry_id: "+key);
            assignments.Add((matches[0],plan,key));
            remaining.Remove(matches[0]);
        }
        var parsed=assignments.Select(a=>a.key).Distinct().ToDictionary(k=>k,k=>
        {
            var spec=sources[k];
            var path=spec.FilePath;
            var ext=Path.GetExtension(path).ToLowerInvariant();
            if(ext!=".ies" && ext!=".ldt")throw new InvalidDataException("Expected IES or LDT.");
            var bytes=Load(path,spec.Hash,out string digest);
            if(!LuminaireDataFactory.CreateEulumdat(bytes,path,out var eulum))
                throw new InvalidDataException("DIALux rejected "+path);
            if(!double.IsFinite(eulum.MeasureTilt) || Math.Abs(eulum.MeasureTilt)>1e-6)
                throw new InvalidDataException("Only zero measurement tilt is supported.");
            string? lampDigest=null;
            if (spec.LampPath!=null)
            {
                if(ext!=".ies" || !Same(Path.GetExtension(spec.LampPath),".ldt"))throw new InvalidDataException("Expected IES with supplemental LDT.");
                var lampBytes=Load(spec.LampPath,spec.LampHash,out lampDigest);
                if(!LuminaireDataFactory.CreateEulumdat(lampBytes,spec.LampPath,out var ldt))
                    throw new InvalidDataException("DIALux rejected "+spec.LampPath);
                ApplyLamp(eulum,ldt);
            }
            else if (spec.LampHash!=null) throw new InvalidDataException("LDT digest supplied without lamp_data_ldt.");
            foreach(var eq in eulum.StdEquipments)
            {
                if(colorTemperature.HasValue)
                {
                    if(int.TryParse(eq.LampColor,out int t) && t>0 && t!=colorTemperature.Value)
                        throw new InvalidDataException("Layout CCT differs from the file.");
                    eq.LampColor=colorTemperature.Value.ToString(CultureInfo.InvariantCulture);
                }
                if(layout.TryGetProperty("manufacturer_cri",out var expectedCri) &&
                   (eq.ColorRenderingIndex<=0 || eq.ColorRenderingIndex!=expectedCri.GetInt32()))
                    throw new InvalidDataException("Declared CRI is missing or inconsistent. Supply matching manufacturer LDT data.");
            }
            var declared=eulum.StdEquipments.Select(e=>e.ColorRenderingIndex).Where(v=>v>0).Distinct().ToArray();
            var checksum=Checksum.CreateMd5(bytes);
            var data=LuminaireDataFactory.CreateFromEulumdat(eulum,File.GetLastWriteTime(path),checksum,ProductCategory.RealProduct)
                ?? throw new InvalidDataException("Cannot create native luminaire from "+path);
            var cri=data.GetDefaultColorRenderingIndices().ToArray();
            if(declared.Length>0 && (cri.Length==0 || cri.Any(v=>!declared.Contains(v))))
                throw new InvalidDataException("Native prototype CRI differs from the manufacturer file.");
            return (spec, data, checksum, digest, lampDigest, cri, declared, eulum.Manufacturer, eulum.LumName, eulum.LumNr, eulum.MeasureProtocol, eulum.NrCPlanes, eulum.NrGAngles);
        });
        if(parsed.Values.GroupBy(v=>v.checksum).Any(g=>g.Select(v=>v.lampDigest).Distinct().Count()>1))
            throw new InvalidDataException("The same primary photometry has conflicting supplemental files.");

        var prototypes = new Dictionary<string, IProductPrototype>();
        Exception? assignmentError = null;
        var result = host.Module.ProjectMgr.Transact("Assign exact photometry and color data", _ =>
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
                    luminaire.ChangePrototype(prototypes[assignment.key]);
                    if (!ReferenceEquals(luminaire.Prototype, prototypes[assignment.key]))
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
            provenance = "Supplied photometry. Check the source and SHA-256 of each product before relying on it.",
            color_temperature_k = colorTemperature,
            color_temperature_source = colorTemperatureSource,
            color_rendering_evidence = "Only declared_cri is product input. A native default without declared CRI is not manufacturer evidence.",
            photometries = parsed.Select(pair => new
            {
                id = pair.Key, path = pair.Value.spec.FilePath, sha256 = pair.Value.digest,
                lamp_data_ldt = pair.Value.spec.LampPath, lamp_data_sha256 = pair.Value.lampDigest,
                declared_cri = pair.Value.declared, cri = pair.Value.cri, cct_k = pair.Value.data.GetDefaultColorTemperatures().ToArray(),
                article = pair.Value.LumNr, test_id = pair.Value.MeasureProtocol,
                checksumMd5 = pair.Value.checksum,
                nativeManufacturer = pair.Value.Manufacturer, nativeLuminaireName = pair.Value.LumName,
                nativeCPlanes = pair.Value.NrCPlanes, nativeGammaAngles = pair.Value.NrGAngles,
                nativePrototypeId = prototypes[pair.Key].ObjectId
            }).ToArray(),
            luminaires = assignments.Select(a => new
            {
                id = a.luminaire.ObjectName, nativeObjectId = a.luminaire.ObjectId,
                prototypeId = a.luminaire.Prototype.ObjectId, photometry_id = a.key, photometry_path = sources[a.key].FilePath,
                ies = Same(Path.GetExtension(sources[a.key].FilePath),".ies") ? sources[a.key].FilePath : null,
                cri = a.luminaire.GetColorRenderingIndices().ToArray(), cct_k = a.luminaire.GetColorTemperatures().ToArray(),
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

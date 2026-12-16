using System.IO;
using System.Text.Json;
using Dial.Dialux.ProjectData.Interfaces;
using Dial.Dialux.ProjectData.Interfaces.InstanceObjects;
using Dial.Dialux.ProjectData.Interfaces.Management;
using Dial.Dialux.ProjectData.Interfaces.RepresentationParams;
using Dial.Dialux.ProjectData.RepresentationParams;
using Dial.Dialux.ProjectData.Utilities;
using Dial.Dialux.ResultsInterpreter.Interface;
using Dial.MathTypes;
using ResultFactory = Dial.Dialux.ResultsInterpreter.Factory.Factory;

internal static class ObserverOperations
{
    private const double Tolerance = 1e-6;
    private sealed record Spec(string Id, Vector3D Position, int StepDegrees);

    private static Spec[] Parse(JsonElement request)
    {
        bool supplied = request.TryGetProperty("observers", out var items);
        using var layout = request.TryGetProperty("layout_path", out var path) && path.ValueKind == JsonValueKind.String
            ? JsonDocument.Parse(File.ReadAllBytes(path.GetString()!)) : null;
        if (layout != null && layout.RootElement.TryGetProperty("observers", out var embedded))
        {
            if (supplied)
                throw new InvalidDataException("Specify observers in either the MCP request or the layout, never both.");
            items = embedded;
        }
        else if (!supplied) return [];

        if (items.ValueKind != JsonValueKind.Array)
            throw new InvalidDataException("observers must be an array.");
        var specs = new List<Spec>();
        var names = new HashSet<string>(StringComparer.OrdinalIgnoreCase);
        var positions = new HashSet<(double, double, double)>();
        foreach (var item in items.EnumerateArray())
        {
            if (item.ValueKind != JsonValueKind.Object || !item.TryGetProperty("id", out var field) ||
                field.ValueKind != JsonValueKind.String || field.GetString() is not string id ||
                string.IsNullOrWhiteSpace(id) || id != id.Trim() || id.Any(char.IsControl) || !names.Add(id))
                throw new InvalidDataException($"Invalid or duplicate observer ID at index {specs.Count}.");
            if (!item.TryGetProperty("position_m", out var xyz) || xyz.ValueKind != JsonValueKind.Array ||
                xyz.GetArrayLength() != 3 || xyz.EnumerateArray().Any(v =>
                    v.ValueKind != JsonValueKind.Number || !v.TryGetDouble(out double x) || !double.IsFinite(x)))
                throw new InvalidDataException($"Observer '{id}' requires three finite position_m values in metres.");
            var pos = new Vector3D(xyz[0].GetDouble(), xyz[1].GetDouble(), xyz[2].GetDouble());
            if (pos.Z <= 0 || !positions.Add((pos.X, pos.Y, pos.Z)))
                throw new InvalidDataException($"Observer '{id}' requires positive eye height and a unique position.");
            int step = 90;
            if (item.TryGetProperty("azimuth_step_deg", out var stepField) &&
                (stepField.ValueKind != JsonValueKind.Number || !stepField.TryGetInt32(out step) ||
                 step < 1 || step > 180 || 360 % step != 0))
                throw new InvalidDataException($"Observer '{id}' requires an integer azimuth_step_deg from 1 to 180 dividing 360.");
            specs.Add(new Spec(id, pos, step));
        }
        return specs.ToArray();
    }

    public static void Add(NativeHost host, JsonElement request)
    {
        var specs = Parse(request);
        if (specs.Length == 0) return;

        var storeys = host.Module.ObjectMgr.GetAllStoreys().ToArray();
        if (storeys.Length != 1)
            throw new InvalidDataException("Directional observers require a single unambiguous imported storey.");
        var rooms = host.Module.ObjectMgr.GetAllSpaces().Where(s => s.IsRoom).ToArray();
        foreach (var spec in specs)
        {
            // STF floor offsets can put rooms in different parts of the imported plan.
            // Resolve the world position against the actual imported volume.
            if (rooms.Count(room => room.ContainsPoint(spec.Position, false)) != 1)
                throw new InvalidDataException($"Observer '{spec.Id}' must lie inside exactly one imported room.");
        }

        var added = new List<(ICalculationPoint Point, Spec Requested)>();
        Exception? problem = null;
        var status = host.Module.ProjectMgr.Transact("Create directional UGR observers", _ =>
        {
            try
            {
                foreach (var spec in specs)
                {
                    var point = (ICalculationPoint)host.Services.SpatialStructureOperations
                        .AddCalculationPoint(storeys[0], spec.Position);
                    point.ObjectName = spec.Id;
                    var param = (UgrCalculationParameterParams)CalculationParameterParams
                        .Create(CalcResultType.Ugr, CalculationContext.Normal);
                    param.StepSize = spec.StepDegrees * Math.PI / 180;
                    if (!point.CalculationParameterContainer.Add(param))
                        throw new InvalidDataException($"DIALux rejected the UGR parameter for '{spec.Id}'.");
                    added.Add((point, spec));
                }
            }
            catch (Exception error)
            {
                problem = error;
                throw;
            }
        });
        if (problem != null) throw new InvalidOperationException("Observer setup failed.", problem);
        if (status != TransactionResult.Succeeded || added.Count != specs.Length)
            throw new InvalidDataException("Observer transaction failed: " + status);

        // The parameter container clones its input. Verify the committed instance.
        foreach (var (point, spec) in added)
        {
            var p = Parameters(point).Single();
            var world = point.WorldCoordSys.Origin;
            if (point.ObjectName != spec.Id || !Near(world.X, spec.Position.X) ||
                !Near(world.Y, spec.Position.Y) || !Near(world.Z, spec.Position.Z) ||
                p.Context != CalculationContext.Normal || !Near(p.HeightOffset, 0) ||
                XYZ(p.Rotation).Any(v => !Near(v, 0)) || !Near(p.AngleRangeBegin, 0) ||
                !Near(p.AngleRangeEnd, Math.Tau) || !Near(p.StepSize, spec.StepDegrees * Math.PI / 180))
                throw new InvalidDataException($"DIALux changed observer '{spec.Id}' position or viewing settings.");
        }
    }

    private static IEnumerable<IGlareRatingCalculationParameterParams> Parameters(ICalculationPoint point) =>
        point.CalculationParameterContainer.Parameters.OfType<IGlareRatingCalculationParameterParams>()
            .Where(p => p.ResultType == CalcResultType.Ugr);

    private static bool Near(double a, double b) => Math.Abs(a - b) <= Tolerance;
    private static double[] XYZ(Vector3D p) => [p.X, p.Y, p.Z];

    public static object[] Read(NativeHost host, long? scene = null, long? context = null)
    {
        var rows = new List<object>();
        foreach (var point in host.Module.ObjectMgr.InstanceObjects.OfType<ICalculationPoint>().OrderBy(p => p.ObjectId))
        foreach (var p in Parameters(point))
        {
            // Archive inspection only inventories settings. It does not require active results.
            var result = scene.HasValue && context.HasValue
                ? ReadResult(host, point, p, scene.Value, context.Value) : null;
            rows.Add(new
            {
                id = point.ObjectId, name = point.ObjectName, position_m = XYZ(point.WorldCoordSys.Origin),
                rotation = XYZ(p.Rotation), p.HeightOffset, p.AngleRangeBegin, p.AngleRangeEnd, p.StepSize,
                azimuth_step_deg = p.StepSize * 180 / Math.PI, parameter_id = p.Id, result
            });
        }
        return rows.ToArray();
    }

    private static object ReadResult(NativeHost host, ICalculationPoint point,
        IGlareRatingCalculationParameterParams p, long scene, long context)
    {
        var element = ResultFactory.CreatePointResultsElement(host.ResultsManagerHandle, point, p.Id,
            scene, context, new PrecisionInfo(ResultDecimalPlaces.DC_4, 1));
        if (!element.ExistsResult())
            throw new InvalidDataException("Missing UGR result for " + point.ObjectName);
        var r = element.GetResultChecked();
        if (r.ResultType != CalculationParameterType.CptUgr || r is not IGlareRatingCalcResult g)
            throw new InvalidDataException("Missing directional UGR values for " + point.ObjectName);

        var directions = g.Directions.ToArray();
        var values = g.GlareRatingValues.ToArray();
        int count = (int)Math.Round(Math.Tau / p.StepSize);
        if (count < 2 || count > 360 || directions.Length != values.Length ||
            (values.Length != count && values.Length != count + 1) || r.NumValues != values.Length ||
            directions.Where((angle, i) => !Near(angle, i * p.StepSize)).Any())
            throw new InvalidDataException("Unexpected UGR direction sequence for " + point.ObjectName);

        // DIALux may include the 360-degree endpoint. Use the larger valid sample
        // at the common heading. Missing samples must never count as a passing view.
        var views = Enumerable.Range(0, count).Select(i =>
        {
            double raw = values[i];
            if (i == 0 && values.Length == count + 1)
                raw = Valid(raw) && Valid(values[^1]) ? Math.Max(raw, values[^1]) : double.NaN;
            return new
            {
                azimuth_deg = (int)Math.Round(directions[i] * 180 / Math.PI),
                ugr = Valid(raw) ? (double?)raw : null,
                status = Valid(raw) ? "available" : "unavailable"
            };
        }).ToArray();
        bool complete = views.All(v => v.ugr.HasValue);
        return new
        {
            type = r.ResultType.ToString(), kind = r.GetType().Name,
            values = r.PointValues.Select(Finite).ToArray(), r.NumValues,
            MaxValue = Finite(r.MaxValue), MinValue = Finite(r.MinValue),
            glare_values = values.Select(Finite).ToArray(), directions, max_index = g.MaxValueIndex,
            views, complete, max_ugr = complete ? views.Max(v => v.ugr) : null
        };
    }

    private static bool Valid(double value) => double.IsFinite(value) && value > -100;
    private static double? Finite(double value) => double.IsFinite(value) ? value : null;
}

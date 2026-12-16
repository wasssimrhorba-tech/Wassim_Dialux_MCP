using System.Globalization;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;

// STF has no native margin field. Read only the extension written by dialux_create_stf.
internal static class StfMargins
{
    private const string Marker = ";dialux-mcp-marginal-zone";

    internal static Dictionary<string, double> Read(string path)
    {
        // The exporter uses Latin-1. Use the actual exported Name, including any floor
        // suffix, since that is the name seen by DIALux after it flattens the floors.
        var references = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var names = new Dictionary<string, string>(StringComparer.OrdinalIgnoreCase);
        var margins = new Dictionary<string, double>(StringComparer.OrdinalIgnoreCase);
        var section = "";
        bool duplicate = false;
        foreach (string raw in File.ReadLines(path, Encoding.Latin1))
        {
            string line = raw.Trim();
            if (line.StartsWith('[') && line.EndsWith(']'))
            {
                section = line[1..^1].Trim();
                continue;
            }
            int eq = line.IndexOf('=');
            string key = (eq < 0 ? line : line[..eq]).TrimEnd();
            if (key.Equals(Marker, StringComparison.OrdinalIgnoreCase))
            {
                if (!Regex.IsMatch(section, @"^ROOM\.R[0-9]+$", RegexOptions.IgnoreCase | RegexOptions.CultureInvariant))
                    throw new InvalidDataException($"STF margin outside a room in [{section}].");
                if (eq < 0 || !double.TryParse(line.AsSpan(eq + 1), NumberStyles.Float,
                        CultureInfo.InvariantCulture, out double metres) ||
                    !double.IsFinite(metres) || metres < 0 || !margins.TryAdd(section, metres))
                    throw new InvalidDataException($"Invalid or duplicate STF margin in [{section}].");
            }
            else if (eq > 0 && section.Equals("Project", StringComparison.OrdinalIgnoreCase)
                     && Regex.IsMatch(key, @"^Room[0-9]+$", RegexOptions.IgnoreCase | RegexOptions.CultureInvariant))
                duplicate |= !references.TryAdd(key, line[(eq + 1)..].Trim());
            else if (eq > 0 && key.Equals("Name", StringComparison.OrdinalIgnoreCase))
                duplicate |= !names.TryAdd(section, line[(eq + 1)..].Trim());
        }

        var result = new Dictionary<string, double>(StringComparer.Ordinal);
        if (margins.Count == 0) return result; // Leave untagged imports entirely to DIALux.
        if (duplicate) throw new InvalidDataException("Ambiguous STF names or room references.");
        var used = new HashSet<string>(StringComparer.Ordinal);
        foreach (string id in references.Values)
        {
            if (!names.TryGetValue(id, out var name) || name.Length == 0 || !used.Add(name))
                throw new InvalidDataException($"Missing or ambiguous STF room name in [{id}].");
            if (margins.Remove(id, out double metres)) result.Add(name, metres);
        }
        if (margins.Count != 0)
            throw new InvalidDataException("STF margin outside a referenced room: " + string.Join(", ", margins.Keys));
        return result;
    }
}

using System.Text.Json;

var owner = new NativePropertyOwner();
var api = new NativeApi();
api.SetRoots(new Dictionary<string, object> { ["owner"] = owner });

JsonElement Call(string json)
{
    using var request = JsonDocument.Parse(json);
    return JsonSerializer.SerializeToElement(api.Execute(request.RootElement));
}
void Check(bool condition, string message)
{
    if (!condition) throw new InvalidOperationException(message);
}

Check(Call("""{"operation":"get","path":"owner.Project"}""").GetString() == "concrete project",
    "A public native property must take precedence over its explicit interface alias.");
var written = Call("""{"operation":"set","path":"owner.WriteOnly","value":37}""");
Check(owner.Written == 37 && !written.GetProperty("readback_available").GetBoolean() && written.GetProperty("value").ValueKind == JsonValueKind.Null,
    "A successful original write-only setter must not become a failed readback or invent a value.");
Call("""{"operation":"set","path":"owner.Optional","value":null}""");
Check(owner.Optional == null, "Explicit null must reach a nullable native property.");
owner.Optional = "preserved";
try
{
    Call("""{"operation":"set","path":"owner.Optional"}""");
    throw new InvalidOperationException("A missing set value must fail before mutation.");
}
catch (ArgumentException)
{
    Check(owner.Optional == "preserved", "An omitted value must not clear a native property.");
}
var lazy = Call("""{"operation":"get","path":"owner.Values"}""");
Check(lazy.GetProperty("items").EnumerateArray().Select(value => value.GetInt32()).SequenceEqual(new[] { 1, 2, 3 }) && !lazy.GetProperty("items_truncated").GetBoolean(),
    "Native lazy object collections must expose their actual ordered members.");
Console.WriteLine("Native property precedence, write-only setter and explicit-null checks passed.");

interface IProjectAlias { string Project { get; } }
sealed class NativePropertyOwner : IProjectAlias
{
    public string Project => "concrete project";
    string IProjectAlias.Project => "interface project";
    public int Written { get; private set; }
    public int WriteOnly { set => Written = value; }
    public string? Optional { get; set; } = "initial";
    public IEnumerable<int> Values => Enumerable.Range(1, 3).Where(value => value > 0);
}

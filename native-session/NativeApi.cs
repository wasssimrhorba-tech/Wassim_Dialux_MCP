using System.IO;
using System.Collections;
using System.Globalization;
using System.Reflection;
using System.Runtime.ExceptionServices;
using System.Text.Json;

internal sealed class NativeApi
{
    private const BindingFlags InstanceMembers = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
    private const BindingFlags StaticMembers = BindingFlags.Static | BindingFlags.Public | BindingFlags.NonPublic;
    private readonly Dictionary<string, object> references = new(StringComparer.Ordinal);
    private readonly Dictionary<object, string> referenceNames = new(ReferenceEqualityComparer.Instance);
    private IDictionary<string, object> roots = new Dictionary<string, object>();

    internal void SetRoots(IDictionary<string, object> current) => roots = current;
    internal static string? String(JsonElement input, string name) => input.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String ? value.GetString() : null;

    internal object? Execute(JsonElement request)
    {
        if (request.TryGetProperty("transaction", out var transaction) && transaction.ValueKind != JsonValueKind.False && transaction.ValueKind != JsonValueKind.Null)
        {
            if (transaction.ValueKind != JsonValueKind.True) throw new ArgumentException("transaction must be a boolean.");
            string operation = String(request, "operation") ?? "";
            if (operation is not ("set" or "invoke" or "construct")) throw new ArgumentException("transaction applies only to set, invoke or construct.");
            return Transact(() => ExecuteOperation(request));
        }
        return ExecuteOperation(request);
    }

    private object? ExecuteOperation(JsonElement request)
    {
        string operation = String(request, "operation") ?? throw new ArgumentException("operation is required.");
        string path = String(request, "path") ?? "";
        switch (operation)
        {
            case "describe":
                if (path.Length == 0 && String(request, "type_name") == null)
                    return new { roots = roots.ToDictionary(p => p.Key, p => Reference(p.Value)) };
                if (String(request, "type_name") is string describedType)
                    return Describe(ResolveType(describedType), null, true);
                object? described = Resolve(path);
                return described == null ? null : Describe(described.GetType(), described, false);
            case "get":
                return Snapshot(Resolve(path));
            case "set":
                if (!request.TryGetProperty("value", out var value)) throw new ArgumentException("set requires value, including explicit null when intended.");
                var (owner, member) = Owner(path);
                bool readable = WriteMember(owner, member, value);
                return new { value = readable ? Snapshot(ReadMember(owner, member)) : null, readback_available = readable, native_member = owner.GetType().FullName + "." + member };
            case "invoke":
                object? target;
                Type type;
                string method;
                BindingFlags flags;
                if (String(request, "type_name") is string staticType)
                {
                    target = null;
                    type = ResolveType(staticType);
                    method = path;
                    flags = StaticMembers;
                }
                else
                {
                    (target, method) = Owner(path);
                    type = target.GetType();
                    flags = InstanceMembers;
                }
                CheckAccessibleType(type);
                if (method == "GetType" || method == "MemberwiseClone" || method == "Finalize") throw new ArgumentException("Runtime reflection and object cloning are not native API operations.");
                MethodInfo[] methods = Methods(type, flags).Where(m => m.Name == method && !m.ContainsGenericParameters && !m.IsSpecialName).ToArray();
                var call = Select(methods, request);
                if (request.TryGetProperty("transaction", out var useTransaction) && useTransaction.ValueKind == JsonValueKind.True && typeof(Task).IsAssignableFrom(((MethodInfo)call.method).ReturnType))
                    throw new ArgumentException("An asynchronous native method cannot be enclosed in the synchronous original ProjectMgr.Transact wrapper.");
                object? result = ((MethodInfo)call.method).Invoke(target, call.arguments);
                return new { native_member = Signature(call.method), value = Snapshot(result), by_ref_arguments = ByRef(call.method, call.arguments) };
            case "construct":
                string name = String(request, "type_name") ?? throw new ArgumentException("construct requires the full native type_name.");
                Type constructedType = ResolveType(name);
                if (!IsVendor(constructedType) || constructedType.IsAbstract || constructedType.IsInterface)
                    throw new ArgumentException("construct requires a concrete type from an already loaded original DIALux assembly.");
                var constructor = Select(constructedType.GetConstructors(InstanceMembers), request);
                return new { native_member = Signature(constructor.method), value = Snapshot(((ConstructorInfo)constructor.method).Invoke(constructor.arguments)), by_ref_arguments = ByRef(constructor.method, constructor.arguments) };
            default:
                throw new ArgumentException("Unknown operation. Use status, describe, get, set, invoke, construct or export_report.");
        }
    }

    internal object Transact(Func<object?> operation)
    {
        if (!roots.TryGetValue("project_manager", out object? projectManager)) throw new InvalidOperationException("The original ProjectMgr is not available.");
        Type extension = LoadedType("Dial.Dialux.ProjectData.Utilities.ProjectManagerExtensions");
        // Original extension: Transact(IProjectManager,string,Action<TransactionHelper>).
        MethodInfo native = extension.GetMethods(StaticMembers).Single(m => m.Name == "Transact" && m.GetParameters() is var p && p.Length == 3 && p[0].ParameterType.IsInstanceOfType(projectManager) && p[1].ParameterType == typeof(string) && p[2].ParameterType.IsGenericType && p[2].ParameterType.GetGenericTypeDefinition() == typeof(Action<>));
        var body = new TransactionBody(operation);
        Type callbackType = native.GetParameters()[2].ParameterType;
        MethodInfo run = typeof(TransactionBody).GetMethod(nameof(TransactionBody.Run))!.MakeGenericMethod(callbackType.GetGenericArguments()[0]);
        Delegate callback = Delegate.CreateDelegate(callbackType, body, run);
        object? status = native.Invoke(null, new object?[] { projectManager, "MCP native operation", callback });
        if (body.Error != null) ExceptionDispatchInfo.Capture(body.Error).Throw();
        if (!body.Ran) throw new InvalidOperationException("The original transaction did not execute the requested native operation.");
        string? state = status?.ToString();
        if (state != "Succeeded") throw new InvalidOperationException("The original DIALux transaction returned " + state + ".");
        return new { transaction_result = state, native_transaction = Signature(native), result = body.Result };
    }

    private sealed class TransactionBody(Func<object?> operation)
    {
        internal object? Result;
        internal Exception? Error;
        internal bool Ran;
        public void Run<T>(T helper)
        {
            Ran = true;
            try { Result = operation(); }
            catch (Exception error) { Error = error; throw; }
        }
    }

    private object? Resolve(string path)
    {
        if (string.IsNullOrWhiteSpace(path)) throw new ArgumentException("A native object path is required.");
        string? key = roots.Keys.Concat(references.Keys).Where(k => path == k || path.StartsWith(k + ".", StringComparison.Ordinal)).OrderByDescending(k => k.Length).FirstOrDefault();
        if (key == null) throw new KeyNotFoundException("Unknown native root or object reference: " + path + ". Call describe without path for actual roots.");
        object? current = roots.TryGetValue(key, out var root) ? root : references[key];
        string remainder = path[key.Length..];
        if (remainder.StartsWith('.')) remainder = remainder[1..];
        if (remainder.Length != 0)
            foreach (string component in remainder.Split('.'))
            {
                if (current == null) throw new InvalidOperationException("A native path component is null before " + component + ".");
                current = ReadMember(current, component);
            }
        return current;
    }

    private (object owner, string member) Owner(string path)
    {
        int separator = path.LastIndexOf('.');
        if (separator <= 0 || separator == path.Length - 1) throw new ArgumentException("A member path must be root.Member or @reference.Member.");
        object owner = Resolve(path[..separator]) ?? throw new InvalidOperationException("The native member owner is null.");
        CheckAccessibleType(owner.GetType());
        return (owner, path[(separator + 1)..]);
    }

    internal static object? TryReadMember(object owner, string name)
    {
        try { return ReadMember(owner, name); }
        catch (MissingMemberException) { return null; }
        catch (TargetInvocationException) { return null; }
    }

    internal static object? ReadMember(object owner, string name)
    {
        CheckAccessibleType(owner.GetType());
        if (owner is Task task && name == "Result" && !task.IsCompleted)
            throw new InvalidOperationException("The original native Task is still running; inspect its task_status instead of blocking the dispatcher on Result.");
        PropertyInfo? property = Property(owner.GetType(), name);
        if (property != null && property.GetIndexParameters().Length == 0 && property.GetMethod != null)
            return property.GetValue(owner);
        FieldInfo? field = Field(owner.GetType(), name);
        if (field != null) return field.GetValue(owner);
        throw new MissingMemberException(owner.GetType().FullName, name);
    }

    private bool WriteMember(object owner, string name, JsonElement value)
    {
        CheckAccessibleType(owner.GetType());
        PropertyInfo? property = Property(owner.GetType(), name);
        if (property != null && property.GetIndexParameters().Length == 0 && property.SetMethod != null)
        {
            property.SetValue(owner, Bind(value, property.PropertyType));
            return property.GetMethod != null;
        }
        FieldInfo? field = Field(owner.GetType(), name);
        if (field != null && !field.IsInitOnly && !field.IsLiteral)
        {
            field.SetValue(owner, Bind(value, field.FieldType));
            return true;
        }
        throw new MissingMemberException("The original native member is not writable: " + owner.GetType().FullName + "." + name);
    }

    private static PropertyInfo? Property(Type type, string name)
    {
        for (Type? t = type; t != null; t = t.BaseType)
        {
            PropertyInfo[] declared = t.GetProperties(InstanceMembers | BindingFlags.DeclaredOnly);
            PropertyInfo[] properties = declared.Where(p => p.Name == name).ToArray();
            if (properties.Length == 0)
                properties = declared.Where(p => p.Name.EndsWith("." + name, StringComparison.Ordinal)).ToArray();
            if (properties.Length > 1) throw new AmbiguousMatchException("Ambiguous native property " + name + ". Use its full explicit interface member name.");
            if (properties.Length == 1) return properties[0];
        }
        return null;
    }

    private static FieldInfo? Field(Type type, string name)
    {
        for (Type? t = type; t != null; t = t.BaseType)
            if (t.GetField(name, InstanceMembers | BindingFlags.DeclaredOnly) is FieldInfo field) return field;
        return null;
    }

    private static IEnumerable<MethodInfo> Methods(Type type, BindingFlags flags) => type.GetMethods(flags).GroupBy(Signature).Select(g => g.First());

    private (MethodBase method, object?[] arguments) Select(IEnumerable<MethodBase> candidates, JsonElement request, bool materialize = true)
    {
        JsonElement[] args = request.TryGetProperty("arguments", out var arguments) ? arguments.ValueKind == JsonValueKind.Array ? arguments.EnumerateArray().ToArray() : throw new ArgumentException("arguments must be a JSON array.") : [];
        string[]? parameterTypes = request.TryGetProperty("parameter_types", out var types) ? types.ValueKind == JsonValueKind.Array ? types.EnumerateArray().Select(t => t.GetString() ?? throw new ArgumentException("parameter_types entries must be CLR type names.")).ToArray() : throw new ArgumentException("parameter_types must be a JSON array.") : null;
        MethodBase[] available = candidates.ToArray();
        MethodBase[] all = available;
        if (parameterTypes != null)
            all = all.Where(m => m.GetParameters().Length == parameterTypes.Length && m.GetParameters().Select((p, i) => TypeName(p.ParameterType) == parameterTypes[i] || p.ParameterType.AssemblyQualifiedName == parameterTypes[i]).All(v => v)).ToArray();
        var matches = new List<(MethodBase method, object?[] arguments)>();
        foreach (MethodBase candidate in all)
        {
            ParameterInfo[] parameters = candidate.GetParameters();
            if (args.Length > parameters.Length || parameters.Skip(args.Length).Any(p => !p.IsOptional && !p.IsOut)) continue;
            object?[] bound = new object?[parameters.Length];
            try
            {
                for (int i = 0; i < parameters.Length; i++)
                {
                    Type parameterType = parameters[i].ParameterType;
                    if (parameterType.IsByRef) parameterType = parameterType.GetElementType()!;
                    bound[i] = parameters[i].IsOut ? null : i < args.Length ? Bind(args[i], parameterType, false) : parameters[i].DefaultValue;
                }
                matches.Add((candidate, bound));
            }
            catch (Exception error) when (error is ArgumentException or InvalidCastException or InvalidOperationException or FormatException or OverflowException or JsonException) { }
        }
        if (matches.Count == 1)
        {
            var selected = matches[0];
            if (materialize)
            {
                var parameters = selected.method.GetParameters();
                for (int i = 0; i < args.Length; i++)
                    if (!parameters[i].IsOut) selected.arguments[i] = Bind(args[i], parameters[i].ParameterType);
            }
            return selected;
        }
        string signatures = string.Join("\n", (matches.Count == 0 ? available : matches.Select(m => m.method)).Select(Signature));
        throw new ArgumentException((matches.Count == 0 ? "No native overload accepts these arguments." : "Ambiguous native overload; supply exact parameter_types from describe.") + "\n" + signatures);
    }

    private object? Bind(JsonElement input, Type target, bool materialize = true)
    {
        if (target.IsByRef) target = target.GetElementType()!;
        if (input.ValueKind == JsonValueKind.Null)
        {
            if (!target.IsValueType || Nullable.GetUnderlyingType(target) != null) return null;
            throw new ArgumentException("null cannot bind to " + TypeName(target));
        }
        target = Nullable.GetUnderlyingType(target) ?? target;
        if (input.ValueKind == JsonValueKind.Object && input.TryGetProperty("$ref", out var reference))
        {
            string id = reference.GetString() ?? throw new ArgumentException("$ref must be an object reference string.");
            object value = references.TryGetValue(id, out object? stored) ? stored : throw new ArgumentException("Unknown native object reference " + id + ".");
            if (!target.IsInstanceOfType(value)) throw new ArgumentException("The native reference is not assignable to " + TypeName(target));
            return value;
        }
        if (target == typeof(JsonElement)) return input.Clone();
        if (target == typeof(Type))
            return ResolveType(input.GetString() ?? throw new ArgumentException("A native type argument must be its full CLR name."));
        if (input.ValueKind == JsonValueKind.Object && String(input, "$type") is string requestedType)
        {
            Type concrete = ResolveType(requestedType);
            if (!target.IsAssignableFrom(concrete)) throw new ArgumentException("$type is not assignable to " + TypeName(target));
            if (input.TryGetProperty("value", out var scalar)) return Bind(scalar, concrete, materialize);
            if (!IsVendor(concrete)) throw new ArgumentException("Structured constructor arguments require an original DIALux type.");
            var constructor = Select(concrete.GetConstructors(InstanceMembers), input, materialize);
            object? instance = materialize ? ((ConstructorInfo)constructor.method).Invoke(constructor.arguments) : null;
            if (input.TryGetProperty("properties", out var properties))
            {
                if (properties.ValueKind != JsonValueKind.Object) throw new ArgumentException("properties must be a JSON object.");
                foreach (var property in properties.EnumerateObject())
                {
                    if (materialize) WriteMember(instance!, property.Name, property.Value);
                    else
                    {
                        PropertyInfo? p = Property(concrete, property.Name);
                        FieldInfo? f = Field(concrete, property.Name);
                        Type memberType = p?.SetMethod != null ? p.PropertyType : f != null && !f.IsInitOnly && !f.IsLiteral ? f.FieldType : throw new ArgumentException("Native constructor member is not writable: " + property.Name);
                        Bind(property.Value, memberType, false);
                    }
                }
            }
            return instance;
        }
        CheckAccessibleType(target);
        if (target.IsEnum)
            return input.ValueKind == JsonValueKind.String ? Enum.Parse(target, input.GetString()!, false) : Enum.ToObject(target, Bind(input, Enum.GetUnderlyingType(target))!);
        if (target == typeof(string)) return input.GetString();
        if (target == typeof(char)) return input.GetString() is string text && text.Length == 1 ? text[0] : throw new ArgumentException("A char requires one UTF-16 character.");
        if (target == typeof(bool)) return input.GetBoolean();
        if (target == typeof(byte)) return input.GetByte();
        if (target == typeof(sbyte)) return input.GetSByte();
        if (target == typeof(short)) return input.GetInt16();
        if (target == typeof(ushort)) return input.GetUInt16();
        if (target == typeof(int)) return input.GetInt32();
        if (target == typeof(uint)) return input.GetUInt32();
        if (target == typeof(long)) return input.GetInt64();
        if (target == typeof(ulong)) return input.GetUInt64();
        if (target == typeof(float)) return input.GetSingle();
        if (target == typeof(double)) return input.GetDouble();
        if (target == typeof(decimal)) return input.GetDecimal();
        if (target == typeof(Guid)) return input.GetGuid();
        if (target == typeof(DateTime)) return input.GetDateTime();
        if (target == typeof(DateTimeOffset)) return input.GetDateTimeOffset();
        if (target == typeof(TimeSpan)) return TimeSpan.Parse(input.GetString()!, CultureInfo.InvariantCulture);
        if (input.ValueKind == JsonValueKind.Array)
        {
            Type? itemType = target.IsArray ? target.GetElementType() : target.IsGenericType && (target.GetGenericTypeDefinition() == typeof(List<>) || target.GetGenericTypeDefinition() == typeof(IList<>) || target.GetGenericTypeDefinition() == typeof(ICollection<>) || target.GetGenericTypeDefinition() == typeof(IEnumerable<>) || target.GetGenericTypeDefinition() == typeof(IReadOnlyList<>) || target.GetGenericTypeDefinition() == typeof(IReadOnlyCollection<>)) ? target.GetGenericArguments()[0] : null;
            if (itemType != null)
            {
                var values = input.EnumerateArray().ToArray();
                Array array = Array.CreateInstance(itemType, values.Length);
                for (int i = 0; i < values.Length; i++)
                {
                    object? item = Bind(values[i], itemType, materialize);
                    if (materialize) array.SetValue(item, i);
                }
                if (target.IsArray) return array;
                IList list = (IList)Activator.CreateInstance(typeof(List<>).MakeGenericType(itemType))!;
                foreach (object? item in array) list.Add(item);
                return list;
            }
        }
        if (target == typeof(object))
            return input.ValueKind switch { JsonValueKind.String => input.GetString(), JsonValueKind.True => true, JsonValueKind.False => false, JsonValueKind.Number => input.TryGetInt64(out long number) ? (object)number : input.GetDouble(), _ => throw new ArgumentException("Structured object arguments require $ref or an explicit $type with original constructor arguments.") };
        throw new ArgumentException("Cannot bind JSON directly to " + TypeName(target) + ". Use {$ref:...} or {$type:...,arguments:[...],properties:{...}}.");
    }

    private object? ByRef(MethodBase method, object?[] arguments)
    {
        var parameters = method.GetParameters();
        return parameters.Select((p, i) => (p, i)).Where(x => x.p.ParameterType.IsByRef).ToDictionary(x => x.p.Name ?? x.i.ToString(CultureInfo.InvariantCulture), x => Snapshot(arguments[x.i]));
    }

    private object Describe(Type type, object? instance, bool isStatic)
    {
        CheckAccessibleType(type);
        BindingFlags flags = isStatic ? StaticMembers : InstanceMembers;
        var properties = type.GetProperties(flags).Select(p => new { name = p.Name, type = TypeName(p.PropertyType), readable = p.GetMethod != null, writable = p.SetMethod != null, index_parameters = p.GetIndexParameters().Select(x => TypeName(x.ParameterType)).ToArray() }).ToArray();
        var fields = type.GetFields(flags).Select(f => new { name = f.Name, type = TypeName(f.FieldType), writable = !f.IsInitOnly && !f.IsLiteral }).ToArray();
        return new { type = TypeName(type), assembly = type.Assembly.GetName().Name, reference = instance == null ? null : Reference(instance),
            properties, fields, methods = Methods(type, flags).Where(m => !m.IsSpecialName).Select(Signature).Order().ToArray(),
            constructors = type.GetConstructors(InstanceMembers).Select(Signature).ToArray(), snapshot = instance == null ? null : Snapshot(instance) };
    }

    private object Reference(object value)
    {
        if (!referenceNames.TryGetValue(value, out string? name))
        {
            if (references.Count >= 16384) throw new InvalidOperationException("The session object reference limit has been reached; start a new dedicated session.");
            name = "@" + (references.Count + 1).ToString(CultureInfo.InvariantCulture);
            references[name] = value;
            referenceNames[value] = name;
        }
        return new Dictionary<string, object?> { ["$ref"] = name, ["type"] = TypeName(value.GetType()) };
    }

    private object? Snapshot(object? value)
    {
        if (value == null) return null;
        Type type = value.GetType();
        if (Scalar(type)) return type.IsEnum ? new { type = TypeName(type), name = value.ToString(), numeric = Convert.ChangeType(value, Enum.GetUnderlyingType(type), CultureInfo.InvariantCulture) } : Shallow(value);
        CheckAccessibleType(type);
        var result = (Dictionary<string, object?>)Reference(value);
        if (value is Task task)
        {
            result["task_status"] = task.Status.ToString();
            result["is_completed"] = task.IsCompleted;
            result["is_canceled"] = task.IsCanceled;
            result["is_faulted"] = task.IsFaulted;
            if (task.IsFaulted) result["error"] = task.Exception?.GetBaseException().Message;
            if (task.IsCompletedSuccessfully && type.GetProperty("Result") is PropertyInfo completed) result["result"] = Shallow(completed.GetValue(task));
            return result;
        }
        var snapshot = new Dictionary<string, object?>();
        foreach (PropertyInfo property in type.GetProperties(BindingFlags.Public | BindingFlags.Instance).Where(p => p.GetMethod != null && p.GetIndexParameters().Length == 0 && Scalar(p.PropertyType)).Take(80))
        {
            try { snapshot[property.Name] = Shallow(property.GetValue(value)); }
            catch (Exception error) { snapshot[property.Name] = new { error = error.GetBaseException().Message }; }
        }
        result["snapshot"] = snapshot;
        if (value is IEnumerable sequence)
        {
            if (value is ICollection collection) result["count"] = collection.Count;
            var items = new List<object?>();
            IEnumerator iterator = sequence.GetEnumerator();
            bool truncated;
            try
            {
                while (items.Count < 128 && iterator.MoveNext()) items.Add(Shallow(iterator.Current));
                truncated = items.Count == 128 && iterator.MoveNext();
            }
            finally { (iterator as IDisposable)?.Dispose(); }
            result["items"] = items;
            result["items_truncated"] = truncated;
        }
        return result;
    }

    private object? Shallow(object? value)
    {
        if (value == null) return null;
        if (value is IntPtr pointer) return pointer.ToInt64();
        if (value is UIntPtr unsignedPointer) return unsignedPointer.ToUInt64();
        if (value is double d && !double.IsFinite(d)) return new { type = "System.Double", value = d.ToString(CultureInfo.InvariantCulture) };
        if (value is float f && !float.IsFinite(f)) return new { type = "System.Single", value = f.ToString(CultureInfo.InvariantCulture) };
        return Scalar(value.GetType()) ? value.GetType().IsEnum ? value.ToString() : value : Reference(value);
    }
    private static bool Scalar(Type type) => type.IsPrimitive || type.IsEnum || type == typeof(string) || type == typeof(decimal) || type == typeof(Guid) || type == typeof(DateTime) || type == typeof(DateTimeOffset) || type == typeof(TimeSpan) || Nullable.GetUnderlyingType(type) is Type underlying && Scalar(underlying);
    private static bool IsVendor(Type type) => type.Assembly != typeof(NativeApi).Assembly && type.Assembly.GetName().Name?.StartsWith("Dial", StringComparison.OrdinalIgnoreCase) is true;

    private static void CheckAccessibleType(Type type)
    {
        if (typeof(MemberInfo).IsAssignableFrom(type) || typeof(Assembly).IsAssignableFrom(type) || typeof(Delegate).IsAssignableFrom(type) || typeof(Stream).IsAssignableFrom(type)
            || type.Namespace?.StartsWith("System.Reflection", StringComparison.Ordinal) is true
            || type.Namespace?.StartsWith("System.Diagnostics", StringComparison.Ordinal) is true
            || type.Namespace?.StartsWith("System.Runtime.InteropServices", StringComparison.Ordinal) is true
            || type == typeof(AppDomain) || type == typeof(Environment) || type == typeof(System.Threading.Thread))
            throw new ArgumentException("Runtime execution, reflection metadata, process control and arbitrary file streams are not native DIALux API objects.");
    }

    private static Type ResolveType(string name)
    {
        Type type = LoadedType(name);
        CheckAccessibleType(type);
        if (!IsVendor(type) && !Scalar(type) && type != typeof(object) && !type.IsArray && !(type.IsGenericType && type.Namespace == "System.Collections.Generic"))
            throw new ArgumentException("type_name must identify an already loaded original DIALux type or a primitive/collection argument type.");
        return type;
    }

    private static Type LoadedType(string name)
    {
        Type[] matches = AppDomain.CurrentDomain.GetAssemblies().Select(a => a.GetType(name, false)).Where(t => t != null).Cast<Type>().Distinct().ToArray();
        if (matches.Length != 1) throw new ArgumentException("Native type name must resolve to exactly one already loaded CLR type: " + name);
        return matches[0];
    }

    private static string TypeName(Type type) => type.FullName ?? type.Name;
    private static string Signature(MethodBase method) => (method is MethodInfo m ? TypeName(m.ReturnType) + " " : "") + method.DeclaringType?.FullName + "." + method.Name + "(" + string.Join(", ", method.GetParameters().Select(p => (p.IsOut ? "out " : "") + TypeName(p.ParameterType) + " " + p.Name + (p.IsOptional ? " = " + p.DefaultValue : ""))) + ")";
}

using System.Reflection;
using Dial.Dialux.Classlib.Interfaces;
internal static class NativeDispatcher
{
    internal static IDispatcher Create()
    {
        var type = Assembly.Load("Dialux.App.Core").GetType("Dial.Dialux.App.Core.Dispatcher", true)!;
        var kind = type.GetNestedType("Type", BindingFlags.Public | BindingFlags.NonPublic)!;
        var method = type.GetMethod("Create", BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.Static)!;
        return (IDispatcher)method.Invoke(null, new[] { Enum.Parse(kind, "Current") })!;
    }
}

using System.IO;
using System.Diagnostics;

// The runtime requires this exact, unqualified type and method name.
internal static class StartupHook
{
    public static void Initialize()
    {
        if (!string.Equals(Path.GetFileName(Environment.ProcessPath), "DIALux_x64.exe", StringComparison.OrdinalIgnoreCase))
            return;
        try
        {
            // Codex can omit this Windows variable. Sentinel uses it to select the native runtime.
            if (System.Runtime.InteropServices.RuntimeInformation.ProcessArchitecture == System.Runtime.InteropServices.Architecture.X64 &&
                string.IsNullOrWhiteSpace(Environment.GetEnvironmentVariable("PROCESSOR_ARCHITECTURE")))
                Environment.SetEnvironmentVariable("PROCESSOR_ARCHITECTURE", "AMD64");

            SessionHost.Start();
            AppDomain.CurrentDomain.UnhandledException += (_, args) => SessionHost.WriteStatus("unhandled_exception", args.ExceptionObject.ToString());
            AppDomain.CurrentDomain.ProcessExit += (_, _) => SessionHost.WriteStatus("process_exit", "Original application exit code: " + Environment.ExitCode);
        }
        catch (Exception error)
        {
            SessionHost.WriteStatus("fault", error.ToString());
            Trace.TraceError("DIALux session hook: " + error);
        }
    }
}

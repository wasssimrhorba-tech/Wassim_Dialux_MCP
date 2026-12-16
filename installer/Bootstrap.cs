using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using Microsoft.Win32;

namespace Wassim.Setup
{
    internal sealed class Bootstrap
    {
        readonly Installer setup;
        readonly Action<int,string> report;
        internal string Warning;
        internal bool InstalledCli;

        internal Bootstrap(Installer setup, Action<int,string> progress)
        {
            this.setup = setup;
            report = progress;
        }

        internal static List<Download> Plan(Dependencies d, bool skipOda)
        {
            var pending = new List<Download>();
            if (d.DotnetVersion == null) pending.Add(Download.Runtime);
            if (d.CodexExe == null) pending.Add(Download.Cli);
            if (d.OdaExe == null && !skipOda &&
                String.IsNullOrEmpty(Environment.GetEnvironmentVariable("ODA_FILE_CONVERTER")))
                pending.Add(Download.Oda);
            if (d.DialuxExe == null) pending.Add(Download.Evo);
            return pending;
        }

        // The native helper uses dotnet on PATH. A child installer cannot change
        // its parent's environment. Import new search locations for this process.
        static void RefreshPath()
        {
            var paths = new List<string>();
            foreach (var target in new[] { EnvironmentVariableTarget.Process, EnvironmentVariableTarget.Machine,
                EnvironmentVariableTarget.User })
            {
                var path = Environment.GetEnvironmentVariable("PATH", target) ?? "";
                paths.AddRange(path.Split(';').Where(p => !String.IsNullOrWhiteSpace(p)));
            }
            Environment.SetEnvironmentVariable("PATH", String.Join(";", paths.Distinct(StringComparer.OrdinalIgnoreCase)));
        }

        [DllImport("user32.dll", CharSet = CharSet.Unicode)]
        static extern IntPtr SendMessageTimeout(IntPtr window, uint message, IntPtr wParam,
            string value, uint flags, uint milliseconds, out UIntPtr result);

        static void RegisterCli(string exe)
        {
            // Preserve unexpanded references and the original registry value type.
            string folder = Path.GetDirectoryName(exe);
            using (var key = Registry.CurrentUser.CreateSubKey("Environment"))
            {
                var value = key.GetValue("Path", null, RegistryValueOptions.DoNotExpandEnvironmentNames);
                var kind = value == null ? RegistryValueKind.ExpandString : key.GetValueKind("Path");
                if (kind != RegistryValueKind.String && kind != RegistryValueKind.ExpandString)
                    throw new InvalidOperationException("Your user PATH has an unsupported type.");
                var path = value as string ?? "";
                if (path.Split(';').Any(p => String.Equals(Environment.ExpandEnvironmentVariables(p).TrimEnd('\\'),
                    folder, StringComparison.OrdinalIgnoreCase))) return;
                key.SetValue("Path", path + (path.Length > 0 && !path.EndsWith(";") ? ";" : "") + folder, kind);
            }
            // Notify Explorer so terminals launched afterwards inherit the CLI directory.
            UIntPtr ignored;
            SendMessageTimeout(new IntPtr(0xffff), 0x001a, IntPtr.Zero, "Environment", 2, 1000, out ignored);
        }

        internal int Run()
        {
            var d = setup.Deps;
            if ((d.DialuxExe != null && d.DialuxVersion != Installer.Build) ||
                (d.DialuxExe == null && NativePrerequisites.ExistingDialux()))
            {
                setup.Message = "An existing DIALux evo installation was found. Setup will not replace it. " +
                    "Check the installation and use DIALux evo 14.1 build " + Installer.Build + ".";
                return 2;
            }
            var pending = Plan(d, setup.SkipOda);
            if (pending.Count == 0) return 0;
            string work = Path.Combine(Path.GetTempPath(), "Wassim-setup-" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(work);
            try
            {
                for (int i = 0; i < pending.Count; ++i)
                {
                    Download item = pending[i];
                    int start = 8 + 64 * i / pending.Count;
                    int end = 8 + 64 * (i+1) / pending.Count;
                    try
                    {
                        string package = item.Fetch(work, pct => report(start + (end-start)*pct/135,
                            "Downloading " + item.Name + "  " + pct + "%"));
                        report(end - 3, "Installing " + item.Name);
                        int result = 0;
                        // Keep a read-only handle until the child process finishes so the
                        // file checked here cannot be replaced between verification and use.
                        using (var source = File.OpenRead(package))
                        {
                            item.Verify(source);
                            if (item == Download.Cli)
                            {
                                string cli = CodexPackage.Install(package, setup.Root);
                                InstalledCli = true;
                                if (setup.DefaultRoot) RegisterCli(cli);
                            }
                            else result = NativePrerequisites.Install(item.Id, package, setup.Headless);
                        }
                        if (result == 3010 || result == 1641)
                        {
                            setup.Message = item.Name + " requested a restart. Restart Windows and run setup again.";
                            return 3010;
                        }
                        report(end - 1, "Checking " + item.Name);
                        RefreshPath();
                        setup.Deps = Dependencies.Detect(setup.Root);
                        var current = setup.Deps;
                        bool found = item == Download.Evo ? current.DialuxVersion == Installer.Build :
                            item == Download.Runtime ? current.DotnetVersion != null :
                            item == Download.Oda ? current.OdaExe != null : current.CodexExe != null;
                        if (!found || result != 0)
                            throw new InvalidOperationException(item.Name + " " + (result == 0
                                ? "was not detected after setup. Restart setup and check its installation path."
                                : "installer returned code " + result + "."));
                    }
                    catch (Exception error)
                    {
                        var windows = error as Win32Exception;
                        bool cancelled = windows != null && windows.NativeErrorCode == 1223;
                        string cause = cancelled ? "Windows approval was cancelled." : error.Message;
                        if (item == Download.Oda)
                        {
                            Warning = "DWG support unavailable. " + cause;
                            report(end, Warning);
                            continue;
                        }
                        setup.Message = "Could not install " + item.Name + ". " + cause;
                        return cancelled ? 4 : 2;
                    }
                }
                return 0;
            }
            finally
            {
                try
                {
                    foreach (var item in pending) File.Delete(Path.Combine(work, item.FileName));
                    Directory.Delete(work);
                }
                catch (IOException) { } // A vendor process may still have a handle.
                catch (UnauthorizedAccessException) { }
            }
        }
    }
}

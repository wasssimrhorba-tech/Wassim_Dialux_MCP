using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Security.Principal;
using System.Text;
using Microsoft.Win32;

namespace Wassim.Setup
{
    internal static class NativePrerequisites
    {
        // DIAL's silent installer removes earlier evo releases. Even an
        // incomplete registration is a reason to leave an existing copy alone.
        internal static bool ExistingDialux()
        {
            foreach (var hive in new[] { RegistryHive.LocalMachine, RegistryHive.CurrentUser })
            foreach (var view in new[] { RegistryView.Registry64, RegistryView.Registry32 })
                if (Registered(hive, view)) return true;

            foreach (var root in new[] {
                Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),
                Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86),
                Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Programs")
            })
            {
                if (String.IsNullOrEmpty(root)) continue;
                foreach (string parent in new[] { root, Path.Combine(root, "DIAL GmbH") })
                {
                    if (!Directory.Exists(parent)) continue;
                    foreach (string folder in Directory.GetDirectories(parent, "DIALux*"))
                        if (LooksLikeEvo(folder)) return true;
                }
            }
            return false;
        }

        static bool Registered(RegistryHive hive, RegistryView view)
        {
            const string current = @"SOFTWARE\Microsoft\Windows\CurrentVersion\";
            using (var root = RegistryKey.OpenBaseKey(hive, view))
            {
                using (var key = root.OpenSubKey(current + @"App Paths\DIALux.exe"))
                {
                    string path = key == null ? null : key.GetValue(null) as string;
                    if (!String.IsNullOrWhiteSpace(path) && Path.IsPathRooted(path.Trim('"')) &&
                        LooksLikeEvo(Path.GetDirectoryName(path.Trim('"')))) return true;
                }
                using (var entries = root.OpenSubKey(current + "Uninstall"))
                {
                    if (entries == null) return false;
                    foreach (string id in entries.GetSubKeyNames())
                    {
                        if (String.Equals(id, "{5FF70775-5D3A-4A26-B9ED-1BF642E9987C}",
                            StringComparison.OrdinalIgnoreCase)) return true;
                        using (var product = entries.OpenSubKey(id))
                        {
                            if (product == null) continue;
                            string name = product.GetValue("DisplayName") as string;
                            if (name != null && name.StartsWith("DIALux evo", StringComparison.OrdinalIgnoreCase))
                                return true;
                        }
                    }
                }
            }
            return false;
        }

        static bool LooksLikeEvo(string folder)
        {
            if (String.IsNullOrEmpty(folder)) return false;
            if (File.Exists(Path.Combine(folder, "DIALux_x64.exe")) ||
                File.Exists(Path.Combine(folder, "Dialux.ProjectData.Factory.dll"))) return true;
            string exe = Path.Combine(folder, "DIALux.exe");
            // DIALux 4 can coexist with evo and uses the same launcher name.
            return File.Exists(exe) && FileVersionInfo.GetVersionInfo(exe).FileMajorPart != 4;
        }

        // The caller has already verified the downloaded package size and SHA-256.
        internal static int Install(string id, string path, bool headless = false)
        {
            string package = Path.GetFullPath(path);
            string ext = id == "oda" ? ".msi" : ".exe";
            if (!File.Exists(package) || !String.Equals(Path.GetExtension(package), ext,
                StringComparison.OrdinalIgnoreCase) || (File.GetAttributes(package) & FileAttributes.ReparsePoint) != 0)
                throw new InvalidDataException("The prerequisite package is missing or invalid.");

            switch (id)
            {
                case "dotnet":
                    return Run(package, "/install /quiet /norestart");
                case "oda":
                    return Run(Path.Combine(Environment.SystemDirectory, "msiexec.exe"),
                        "/i \"" + package + "\" /qn /norestart");
                case "dialux":
                    if (ExistingDialux())
                        throw new InvalidOperationException("An existing DIALux evo installation was found. Setup will not replace it.");
                    return InstallDialux(package, headless);
                default:
                    throw new ArgumentException("Unknown prerequisite.", "id");
            }
        }

        static int InstallDialux(string package, bool headless)
        {
            // DIAL's silent setup INI, with the folder used by the MCP.
            // https://evo.support-en.dial.de/support/solutions/articles/9000063000
            string folder = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),
                @"DIAL GmbH\DIALux");
            string text = "[SetupValues]\r\n%AppFolder%=" + folder +
                "\r\n%AppShortcutFolderName%=DIALux evo\r\n%NoRestart%=1\r\n";
            // DIAL documents this option for deployments without an OpenGL driver.
            // Keep normal hardware checks enabled on interactive PCs.
            if (headless) text += "%DontEnforceRequirements%=1\r\n";
            text += "%LogFolder%=\"" + Path.GetDirectoryName(package) + "\"\r\n";
            string ini = Path.Combine(Path.GetDirectoryName(package), "silent-" + Guid.NewGuid().ToString("N") + ".ini");
            bool created = false;
            try
            {
                byte[] bytes = Encoding.Default.GetBytes(text);
                using (var output = new FileStream(ini, FileMode.CreateNew, FileAccess.Write, FileShare.None))
                {
                    created = true;
                    output.Write(bytes, 0, bytes.Length);
                }
                // Keep the verified response file read-only until elevated setup exits.
                using (var input = new BinaryReader(File.OpenRead(ini)))
                {
                    if (!input.ReadBytes(bytes.Length + 1).SequenceEqual(bytes))
                        throw new InvalidDataException("The DIALux setup settings changed.");
                    return Run(package, "\"/S:" + ini + "\"");
                }
            }
            finally
            {
                if (created) File.Delete(ini);
            }
        }

        static int Run(string executable, string args)
        {
            var start = new ProcessStartInfo(executable, args) {
                UseShellExecute = true, WorkingDirectory = Environment.SystemDirectory
            };
            using (var user = WindowsIdentity.GetCurrent())
                if (!new WindowsPrincipal(user).IsInRole(WindowsBuiltInRole.Administrator))
                    start.Verb = "runas";
            using (var child = Process.Start(start))
            {
                if (child == null) throw new InvalidOperationException("Windows could not start the prerequisite installer.");
                child.WaitForExit();
                return child.ExitCode;
            }
        }
    }
}

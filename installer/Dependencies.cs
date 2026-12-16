using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using Microsoft.Win32;

namespace Wassim.Setup
{
    // Discovery is read-only. In particular, never run a PATH shim or a .cmd file.
    internal sealed class Dependencies
    {
        internal string DialuxExe, DialuxVersion, DotnetVersion, CodexExe, OdaExe;

        internal static Dependencies Detect(string root)
        {
            var result = new Dependencies();
            result.FindDialux();
            result.DotnetVersion = FindDesktopRuntime();
            result.CodexExe = FindCodex() ?? CodexPackage.Find(root);
            result.OdaExe = FindOda();
            return result;
        }

        static readonly string[] ProgramFolders = {
            Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),
            Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86)
        };

        // Ignore empty, drive-relative and network search paths. In particular,
        // do not let a downloaded executable next to Setup shadow an installed CLI.
        static string DirectoryPath(string path)
        {
            if (String.IsNullOrWhiteSpace(path)) return null;
            try
            {
                path = Environment.ExpandEnvironmentVariables(path.Trim().Trim('"'));
                if (path.Length < 3 || path[1] != ':' || (path[2] != '\\' && path[2] != '/')) return null;
                string full = Path.GetFullPath(path);
                return Directory.Exists(full) ? full : null;
            }
            catch (Exception) { return null; }
        }

        static IEnumerable<string> SearchPath()
        {
            string current = Environment.CurrentDirectory.TrimEnd('\\');
            string setup = AppDomain.CurrentDomain.BaseDirectory.TrimEnd('\\');
            foreach (var raw in (Environment.GetEnvironmentVariable("PATH") ?? "").Split(';'))
            {
                string path = DirectoryPath(raw);
                if (path == null) continue;
                string folder = path.TrimEnd('\\');
                if (!folder.Equals(current, StringComparison.OrdinalIgnoreCase) &&
                    !folder.Equals(setup, StringComparison.OrdinalIgnoreCase)) yield return path;
            }
        }

        static string[] Subfolders(string parent, string pattern)
        {
            try { return Directory.GetDirectories(parent, pattern); }
            catch (Exception) { return new string[0]; }
        }

        static string ReadKey(string key, string name)
        {
            try { return Registry.GetValue(key, name, null) as string; }
            catch (Exception) { return null; }
        }

        static string[] Subkeys(string key)
        {
            try
            {
                using (var k = key.StartsWith("HKCU\\", StringComparison.Ordinal)
                    ? Registry.CurrentUser.OpenSubKey(key.Substring(5))
                    : Registry.LocalMachine.OpenSubKey(key.Substring(5)))
                    return k == null ? new string[0] : k.GetSubKeyNames();
            }
            catch (Exception) { return new string[0]; }
        }

        // Check the same three versions as scripts/check-mcp-contract.ps1.
        bool TryDialux(string directory)
        {
            directory = DirectoryPath(directory);
            if (directory == null) return false;
            string launcher = Path.Combine(directory, "DIALux.exe");
            if (!File.Exists(launcher)) return false;
            string version = null;
            try
            {
                string launch = FileVersionInfo.GetVersionInfo(launcher).FileVersion;
                string engine = FileVersionInfo.GetVersionInfo(Path.Combine(directory, "DIALux_x64.exe")).FileVersion;
                string factory = AssemblyName.GetAssemblyName(Path.Combine(directory, "Dialux.ProjectData.Factory.dll")).Version.ToString();
                version = launch == engine && engine == factory
                    ? launch : String.Format("launcher {0}, engine {1}, factory {2}", launch, engine, factory);
            }
            catch (Exception) { version = "incomplete installation"; }
            if (DialuxExe == null || version == "5.14.1.2")
            {
                DialuxExe = launcher;
                DialuxVersion = version;
            }
            return version == "5.14.1.2";
        }

        void FindDialux()
        {
            foreach (var root in ProgramFolders)
                if (TryDialux(Path.Combine(root, @"DIAL GmbH\DIALux"))) return;

            // DIALux evo x64 may register its uninstall entry in the 32-bit view.
            foreach (var view in new[] { @"SOFTWARE\", @"SOFTWARE\WOW6432Node\" })
            {
                string key = view + @"Microsoft\Windows\CurrentVersion\Uninstall\";
                foreach (var id in Subkeys(@"HKLM\" + key))
                {
                    string product = @"HKEY_LOCAL_MACHINE\" + key + id;
                    string name = ReadKey(product, "DisplayName");
                    if (name != null && name.StartsWith("DIALux evo", StringComparison.OrdinalIgnoreCase)
                        && TryDialux(ReadKey(product, "InstallLocation"))) return;
                }
            }
        }

        static bool IsX64(string path)
        {
            try
            {
                using (var reader = new BinaryReader(File.OpenRead(path)))
                {
                    if (reader.ReadUInt16() != 0x5a4d) return false;
                    reader.BaseStream.Position = 0x3c;
                    reader.BaseStream.Position = reader.ReadUInt32();
                    return reader.ReadUInt32() == 0x4550 && reader.ReadUInt16() == 0x8664;
                }
            }
            catch (Exception) { return false; }
        }

        static Version HighestRuntime(string root, string framework, string nativeFile, string managedFile)
        {
            Version highest = null;
            foreach (var folder in Subfolders(Path.Combine(root, "shared", framework), "8.0.*"))
            {
                Version v;
                if (Version.TryParse(Path.GetFileName(folder), out v) && v.Major == 8 && v.Minor == 0 &&
                    (highest == null || v > highest) && IsX64(Path.Combine(folder, nativeFile)) &&
                    File.Exists(Path.Combine(folder, managedFile)) &&
                    File.Exists(Path.Combine(folder, framework + ".deps.json"))) highest = v;
            }
            return highest;
        }

        static string FindDesktopRuntime()
        {
            // The MCP runs "dotnet DialuxNativeHost.dll". Check the first host
            // it can resolve, including an x86 host that shadows a later x64 one.
            string root = null;
            foreach (var path in SearchPath())
                if (File.Exists(Path.Combine(path, "dotnet.exe"))) { root = path; break; }
            if (root == null || !IsX64(Path.Combine(root, "dotnet.exe"))) return null;
            Version desktop = HighestRuntime(root, "Microsoft.WindowsDesktop.App", "PresentationNative_cor3.dll", "PresentationFramework.dll");
            Version core = HighestRuntime(root, "Microsoft.NETCore.App", "coreclr.dll", "System.Private.CoreLib.dll");
            if (desktop == null || core == null || core < desktop) return null;
            foreach (string folder in Subfolders(Path.Combine(root, @"host\fxr"), "*"))
                if (IsX64(Path.Combine(folder, "hostfxr.dll"))) return desktop.ToString();
            return null;
        }

        static string FindCodex()
        {
            const string vendor = @"vendor\x86_64-pc-windows-msvc\codex\codex.exe";
            foreach (string path in SearchPath())
            {
                string cli = Path.Combine(path, "codex.exe");
                if (IsX64(cli)) return cli;
                if (!File.Exists(Path.Combine(path, "codex.cmd"))) continue;
                // npm can hoist the platform package or put it inside @openai/codex.
                string modules = Path.Combine(path, @"node_modules\@openai");
                foreach (var package in new[] { @"codex-win32-x64", @"codex\node_modules\@openai\codex-win32-x64", "codex" })
                {
                    cli = Path.Combine(modules, package, vendor);
                    if (IsX64(cli)) return cli;
                }
            }

            // The desktop app bundles its CLI even when Explorer's PATH lacks it.
            string standalone = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                @"Programs\OpenAI\Codex\bin\codex.exe");
            if (IsX64(standalone)) return standalone;
            const string repository = @"SOFTWARE\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages\";
            foreach (var package in Subkeys(@"HKCU\" + repository))
            {
                if (!package.StartsWith("OpenAI.Codex_", StringComparison.OrdinalIgnoreCase)) continue;
                string root = DirectoryPath(ReadKey(@"HKEY_CURRENT_USER\" + repository + package, "PackageRootFolder"));
                if (root == null) continue;
                string cli = Path.Combine(root, @"app\resources\codex.exe");
                if (IsX64(cli)) return cli;
            }
            return null;
        }

        static string FindOda()
        {
            // Match internal/dxf.DiscoverODA, including invalid explicit overrides.
            string file = Environment.GetEnvironmentVariable("ODA_FILE_CONVERTER");
            if (!String.IsNullOrEmpty(file))
            {
                try
                {
                    if (DirectoryPath(Path.GetDirectoryName(file)) != null && File.Exists(file))
                        return Path.GetFullPath(file);
                }
                catch (Exception) { }
                return null;
            }
            foreach (var path in SearchPath())
            {
                file = Path.Combine(path, "ODAFileConverter.exe");
                if (File.Exists(file)) return file;
            }
            foreach (var root in ProgramFolders)
            {
                var folders = Subfolders(Path.Combine(root, "ODA"), "ODAFileConverter*");
                Array.Sort(folders, StringComparer.Ordinal);
                for (int i = folders.Length - 1; i >= 0; i--)
                {
                    file = Path.Combine(folders[i], "ODAFileConverter.exe");
                    if (File.Exists(file)) return file;
                }
            }
            return null;
        }
    }
}

using System;
using System.Collections.Generic;
using System.IO;
using System.Reflection;
using System.Threading;
using System.Windows.Forms;

[assembly: AssemblyTitle("Wassim DIALux MCP Setup")]
[assembly: AssemblyProduct("Wassim DIALux MCP")]
[assembly: AssemblyDescription("Windows x64 setup for DIALux MCP and Codex")]
[assembly: AssemblyVersion("0.1.0.4")]
[assembly: AssemblyFileVersion("0.1.4.2")]
[assembly: AssemblyInformationalVersion("0.1.0-preview.4+setup.2")]

namespace Wassim.Setup
{
    internal sealed class Installer
    {
        internal const string Build = "5.14.1.2";
        internal const string Version = "0.1.0-preview.4";
        internal static readonly string StandardRoot = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Programs", "Wassim_Dialux_MCP");
        internal readonly string Root, Folder;
        internal readonly bool Remove, Check, Offline, SkipOda, DefaultRoot, Headless;
        internal Dependencies Deps;
        internal string Message;

        internal Installer(string root, bool remove, bool check, bool offline = false, bool skipOda = false, bool headless = false)
        {
            Root = Path.GetFullPath(root);
            DefaultRoot = String.Equals(Root, StandardRoot, StringComparison.OrdinalIgnoreCase);
            Folder = Path.Combine(Root, "versions", Version);
            Remove = remove;
            Check = check;
            Offline = offline;
            SkipOda = skipOda;
            Headless = headless;
        }

        internal int Run(Action<int, string> progress)
        {
            try
            {
                progress(5, "Checking requirements");
                Deps = Dependencies.Detect(Root);
                progress(7, "Verifying the Windows package");
                using (var payload = new Payload())
                {
                    var bootstrap = new Bootstrap(this, progress);
                    if (!Remove && !Check && !Offline)
                    {
                        int result = bootstrap.Run();
                        if (result != 0) return result;
                    }
                    var missing = new List<string>();
                    if (!Remove && Deps.DialuxVersion != Build)
                        missing.Add("DIALux evo 14.1 build " + Build +
                            (Deps.DialuxVersion == null ? "" : " (found " + Deps.DialuxVersion + ")"));
                    if (!Remove && Deps.DotnetVersion == null) missing.Add(".NET 8 Desktop Runtime with x64 dotnet on PATH");
                    if (Deps.CodexExe == null) missing.Add("Codex for Windows or its x64 CLI");
                    if (missing.Count != 0)
                    {
                        Message = "Required before setup can continue\r\n" + String.Join("\r\n", missing) +
                            "\r\nInstall the missing software and check again.";
                        return 2;
                    }

                    if (Check)
                    {
                        Message = "Required dependencies and embedded package verified. " +
                            (Deps.OdaExe == null ? "ODA is missing. DWG is unavailable." : "ODA File Converter found.");
                        return 0;
                    }
                    var config = new CodexConfig(Deps.CodexExe, Folder, Deps.DialuxExe);
                    if (Remove)
                    {
                        progress(50, "Checking the Codex entry");
                        config.Apply(true);
                        progress(85, "Removing this version");
                        Message = payload.RemoveKnownFiles(Folder) ? "Setup files removed." :
                            "Setup files removed. Modified files and other data were kept.";
                        if (config.Changed) Message += " Restart Codex to refresh the server list.";
                        return 0;
                    }
                    progress(74, "Installing preview 4");
                    bool fresh = payload.Install(Folder);
                    try
                    {
                        progress(84, "Testing the DIALux MCP server");
                        Probe.Server(Folder, Deps.DialuxExe);
                        progress(92, "Configuring Codex");
                        config.Apply(false);
                    }
                    catch
                    {
                        if (fresh && !config.Changed) payload.RollBack(Folder);
                        throw;
                    }
                    progress(100, "Ready");
                    Message = "Verified all 25 tools. " + (bootstrap.InstalledCli
                        ? "Open the installed Codex CLI and sign in if prompted.\r\n" + Deps.CodexExe
                        : "Restart Codex to load the dialux server.") +
                        (bootstrap.Warning != null ? "\r\n" + bootstrap.Warning :
                            Deps.OdaExe == null ? "\r\nDWG unavailable. Check ODA File Converter and ODA_FILE_CONVERTER." : "") +
                        (config.Backup == null ? "" : "\r\nPrevious settings backed up beside config.toml.");
                    return 0;
                }
            }
            catch (Exception ex)
            {
                Message = ex is InvalidOperationException || ex is IOException || ex is UnauthorizedAccessException
                    ? ex.Message : "Setup failed while validating the package or Codex settings. Check the writable folders and codex mcp list.";
                return 1;
            }
        }

        [STAThread]
        static int Main(string[] args)
        {
            string root = StandardRoot;
            bool quiet = false, check = false, remove = false, offline = false, skipOda = false, headless = false;
            for (int i = 0; i < args.Length; i++)
            {
                switch (args[i])
                {
                    case "--quiet": quiet = true; break;
                    case "--offline": offline = true; break;
                    case "--skip-oda": skipOda = true; break;
                    case "--headless": headless = true; break;
                    case "--check": check = true; break;
                    case "--remove": remove = true; break;
                    case "--install-root":
                        if (++i == args.Length || !Path.IsPathRooted(args[i])) return 64;
                        root = args[i];
                        break;
                    default: return 64;
                }
            }
            if (check && remove) return 64;
            using (var mutex = new Mutex(false, @"Local\Wassim.DialuxMcp.Setup"))
            {
                try
                {
                    if (!mutex.WaitOne(0))
                    {
                        if (!quiet) MessageBox.Show("Another setup is running.", "DIALux MCP Setup");
                        return 3;
                    }
                }
                catch (AbandonedMutexException) { }
                try
                {
                    var setup = new Installer(root, remove, check, offline, skipOda, headless);
                    if (quiet || check)
                    {
                        int result = setup.Run((n, s) => Console.WriteLine(s));
                        Console.WriteLine(setup.Message);
                        if (!quiet) MessageBox.Show(setup.Message, "DIALux MCP requirements");
                        return result;
                    }
                    Application.EnableVisualStyles();
                    Application.SetCompatibleTextRenderingDefault(false);
                    if (remove && MessageBox.Show("Remove preview 4 and its matching Codex entry? Saved projects are kept.",
                        "Remove DIALux MCP", MessageBoxButtons.YesNo, MessageBoxIcon.Question) != DialogResult.Yes) return 4;
                    using (var form = new SetupForm(setup))
                    {
                        Application.Run(form);
                        return form.ExitCode;
                    }
                }
                finally { mutex.ReleaseMutex(); }
            }
        }
    }
}

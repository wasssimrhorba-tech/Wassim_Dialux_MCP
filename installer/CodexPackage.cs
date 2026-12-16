using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Security.Cryptography;
using System.Text;

namespace Wassim.Setup
{
    // OpenAI rust-v0.178.0 ships a CLI, helper binaries and their resources
    // together. Keep the entire package in a versioned per-user directory.
    internal static class CodexPackage
    {
        const string Version = "0.178.0";
        const string OriginalName = "codex-x86_64-pc-windows-msvc.exe";
        const string ArchiveHash = "643ded08193b3212796d5674532ddc4d0b0ea070c7a1148f694ab60acb3ff675";
        const string BinaryHash = "6eec5fe53d543a96e588e4c21810824b31154770dea9dac1ad2c1d9c8a177c42";

        static string Folder(string root)
        {
            return Path.GetFullPath(Path.Combine(root, "dependencies", "codex-" + Version));
        }

        static void Verify(Stream stream, string expected)
        {
            using (var hash = new SHA256Cng())
            {
                string digest = BitConverter.ToString(hash.ComputeHash(stream)).Replace("-", "");
                if (!String.Equals(digest, expected, StringComparison.OrdinalIgnoreCase))
                    throw new InvalidDataException("The Codex package failed SHA-256 verification.");
            }
        }

        static void RejectLinks(string path)
        {
            for (string current = path; current != null; current = Path.GetDirectoryName(current))
            {
                FileAttributes attr;
                try { attr = File.GetAttributes(current); }
                catch (FileNotFoundException) { continue; }
                catch (DirectoryNotFoundException) { continue; }
                if ((attr & FileAttributes.ReparsePoint) != 0)
                    throw new IOException("Choose a Codex installation folder without links or junctions.");
            }
        }

        static string Validate(string folder)
        {
            string exe = Path.Combine(folder, "codex.exe");
            foreach (var name in new[] { "codex.exe", "codex-package.json", @"bin\codex-exec-server.exe",
                "codex-code-mode-host.exe", @"codex-path\rg.exe", @"codex-resources\codex-command-runner.exe",
                @"codex-resources\codex-windows-sandbox-setup.exe" })
            {
                string path = Path.Combine(folder, name);
                RejectLinks(path);
                if (!File.Exists(path)) throw new IOException("Incomplete Codex installation. Missing " + name + ".");
            }
            // A version query must not access or initialize the user's Codex settings.
            string home = Path.Combine(Path.GetTempPath(), "codex-version-" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(home);
            try
            {
                using (var file = File.OpenRead(exe))
                {
                    Verify(file, BinaryHash);
                    if (Probe.Run(exe, new[] { "--version" }, home).Trim() != "codex-cli " + Version)
                        throw new InvalidDataException("The Codex CLI reported an unexpected version.");
                }
            }
            finally { try { Directory.Delete(home); } catch (IOException) { } }
            return exe;
        }

        internal static string Find(string root)
        {
            string folder = Folder(root);
            if (!Directory.Exists(folder)) return null;
            try { return Validate(folder); }
            catch (IOException) { return null; }
            catch (InvalidDataException) { return null; }
            catch (InvalidOperationException) { return null; }
            catch (UnauthorizedAccessException) { return null; }
        }

        internal static string Install(string zipPath, string root)
        {
            string folder = Folder(root);
            RejectLinks(folder);
            if (Directory.Exists(folder)) return Validate(folder);
            if (File.Exists(folder)) throw new IOException("The Codex destination is already in use.");
            string stage = folder + ".install-" + Guid.NewGuid().ToString("N");
            var files = new List<string>();
            var dirs = new HashSet<string>(StringComparer.OrdinalIgnoreCase) { stage };
            using (var input = File.OpenRead(zipPath))
            {
                // Pin the exact file handle we unpack, including every helper and license.
                Verify(input, ArchiveHash);
                input.Position = 0;
                Directory.CreateDirectory(stage);
                try
                {
                    using (var archive = new ZipArchive(input, ZipArchiveMode.Read))
                    foreach (var entry in archive.Entries)
                    {
                        if (entry.Name.Length == 0) continue;
                        string name = entry.FullName == OriginalName ? "codex.exe" : entry.FullName;
                        string path = Path.GetFullPath(Path.Combine(stage, name));
                        if (!path.StartsWith(stage + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase))
                            throw new InvalidDataException("Invalid Codex package path.");
                        RejectLinks(path);
                        var parent = Path.GetDirectoryName(path);
                        for (string dir = parent; dir != stage; dir = Path.GetDirectoryName(dir)) dirs.Add(dir);
                        Directory.CreateDirectory(parent);
                        using (var source = entry.Open())
                        using (var output = new FileStream(path, FileMode.CreateNew, FileAccess.Write))
                        {
                            files.Add(path);
                            if (name == "codex-package.json")
                            {
                                // Keep the package entrypoint aligned with the renamed CLI.
                                using (var reader = new StreamReader(source, Encoding.UTF8))
                                using (var writer = new StreamWriter(output, new UTF8Encoding(false)))
                                    writer.Write(reader.ReadToEnd().Replace(OriginalName, "codex.exe"));
                            }
                            else source.CopyTo(output);
                        }
                    }
                    Validate(stage);
                    Directory.Move(stage, folder);
                    return Path.Combine(folder, "codex.exe");
                }
                finally
                {
                    if (Directory.Exists(stage))
                    {
                        // Roll back only files created in this attempt.
                        foreach (string path in files) { RejectLinks(path); File.Delete(path); }
                        foreach (string dir in dirs.OrderByDescending(d => d.Length))
                            if (Directory.Exists(dir) && !Directory.EnumerateFileSystemEntries(dir).Any())
                                Directory.Delete(dir);
                    }
                }
            }
        }
    }
}

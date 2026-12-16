using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Reflection;
using System.Security.Cryptography;

namespace Wassim.Setup
{
    // Only the published, immutable-by-hash preview 4 payload is accepted.
    internal sealed class Payload : IDisposable
    {
        internal const string Sha256 = "8c473735b6962eb2216e35a7b6022dcb7069079dfffae2eeb0c9dd0ba3a60583";
        readonly ZipArchive zip;
        readonly HashSet<string> added = new HashSet<string>(StringComparer.OrdinalIgnoreCase);

        static string Digest(Stream s)
        {
            using (var hash = SHA256.Create())
                return BitConverter.ToString(hash.ComputeHash(s)).Replace("-", "").ToLowerInvariant();
        }

        internal Payload()
        {
            var stream = Assembly.GetExecutingAssembly().GetManifestResourceStream("portable.zip");
            if (stream == null || Digest(stream) != Sha256)
                throw new InvalidDataException("The embedded ZIP failed verification. Download the installer again.");
            stream.Position = 0;
            zip = new ZipArchive(stream, ZipArchiveMode.Read);
        }

        static void CheckPath(string path)
        {
            for (var d = new DirectoryInfo(path); d != null; d = d.Parent)
                if (d.Exists && (d.Attributes & FileAttributes.ReparsePoint) != 0)
                    throw new IOException("Choose an installation directory without junctions or symbolic links.");
        }

        static string Target(string folder, ZipArchiveEntry item)
        {
            string file = Path.GetFullPath(Path.Combine(folder, item.FullName));
            if (!file.StartsWith(folder + Path.DirectorySeparatorChar, StringComparison.OrdinalIgnoreCase))
                throw new InvalidDataException("Invalid package path.");
            CheckPath(Path.GetDirectoryName(file));
            if (File.Exists(file) && (File.GetAttributes(file) & FileAttributes.ReparsePoint) != 0)
                throw new IOException("A setup file is a link. Choose a new installation directory.");
            return file;
        }

        static bool Matches(string file, ZipArchiveEntry entry)
        {
            if (!File.Exists(file) || new FileInfo(file).Length != entry.Length) return false;
            using (var packed = entry.Open())
            using (var installed = File.OpenRead(file)) return Digest(packed) == Digest(installed);
        }

        internal bool Install(string folder)
        {
            CheckPath(folder);
            bool existing = Directory.Exists(folder);
            var missing = new List<ZipArchiveEntry>();
            foreach (var item in zip.Entries)
            {
                string target = Target(folder, item);
                if (!File.Exists(target)) missing.Add(item);
                else if (!Matches(target, item))
                    throw new IOException("The installed files differ from this release. Keep any work files and move the version folder before retrying.");
            }
            if (missing.Count == 0) return false;
            string staging = folder + ".install-" + Guid.NewGuid().ToString("N");
            Directory.CreateDirectory(staging);
            try
            {
                foreach (var item in missing)
                {
                    string file = Target(staging, item);
                    Directory.CreateDirectory(Path.GetDirectoryName(file));
                    using (var packed = item.Open())
                    using (var output = new FileStream(file, FileMode.CreateNew, FileAccess.Write)) packed.CopyTo(output);
                    if (!Matches(file, item)) throw new IOException("A file failed verification during extraction.");
                }
                if (!existing)
                {
                    Directory.Move(staging, folder);
                    foreach (var item in missing) added.Add(item.FullName);
                }
                else
                {
                    // An uninstall can leave user files and drawing caches here.
                    foreach (var item in missing)
                    {
                        string target = Target(folder, item);
                        Directory.CreateDirectory(Path.GetDirectoryName(target));
                        File.Move(Target(staging, item), target);
                        added.Add(item.FullName);
                    }
                }
                return true;
            }
            catch
            {
                if (added.Count != 0) RollBack(folder);
                throw;
            }
            finally
            {
                if (Directory.Exists(staging)) RemoveKnownFiles(staging);
            }
        }

        internal void RollBack(string folder) { RemoveKnownFiles(folder, true); }

        internal bool RemoveKnownFiles(string folder, bool onlyAdded = false)
        {
            if (!Directory.Exists(folder)) return true;
            CheckPath(folder);
            var dirs = new HashSet<string>(StringComparer.OrdinalIgnoreCase) { folder };
            foreach (var item in zip.Entries)
            {
                if (onlyAdded && !added.Contains(item.FullName)) continue;
                string file = Target(folder, item);
                for (string d = Path.GetDirectoryName(file); d != folder; d = Path.GetDirectoryName(d)) dirs.Add(d);
                if (Matches(file, item)) File.Delete(file);
            }
            // No recursive deletion. Projects, modified files and caches are retained.
            foreach (var d in dirs.OrderByDescending(s => s.Length))
                if (Directory.Exists(d) && !Directory.EnumerateFileSystemEntries(d).Any()) Directory.Delete(d);
            return !Directory.Exists(folder);
        }

        public void Dispose() { zip.Dispose(); }
    }
}

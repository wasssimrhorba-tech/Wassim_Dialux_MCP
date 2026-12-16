using System;
using System.IO;
using System.Net;
using System.Security.Cryptography;
using System.Threading;

namespace Wassim.Setup
{
    // The digest pins the bytes, even if a vendor updates a file at the same URL.
    internal sealed class Download
    {
        internal static readonly Download Runtime = new Download("dotnet", ".NET Desktop 8.0.34",
            "https://builds.dotnet.microsoft.com/dotnet/WindowsDesktop/8.0.34/windowsdesktop-runtime-8.0.34-win-x64.exe",
            58431296, "37aa8a02acc1973ddd7e3de993a02007ccef26b48fa35b09d087fa8ab4602795");
        internal static readonly Download Evo = new Download("dialux", "DIALux evo 14.1",
            "https://cdn.dialux.com/evo/DIALux_evo_14_1.exe",
            461666192, "5f9534af524106df993933fa0756e50385fef488228e9ea4134c659b3720df93");
        internal static readonly Download Cli = new Download("codex", "Codex CLI 0.178.0",
            "https://github.com/openai/codex/releases/download/rust-v0.178.0/codex-x86_64-pc-windows-msvc.exe.zip",
            204292953, "643ded08193b3212796d5674532ddc4d0b0ea070c7a1148f694ab60acb3ff675");
        internal static readonly Download Oda = new Download("oda", "ODA File Converter 27.11",
            "https://www.opendesign.com/guestfiles/get?filename=ODAFileConverter_QT6_vc16_amd64dll_27.11.msi",
            33794048, "1ce13e0e51f76b8d27e6fd0773a24a1e0dd5913d09f2010c0df902f2493a8c70");

        internal readonly string Id, Name, FileName;
        readonly string url, digest;
        readonly long size;

        private Download(string id, string name, string uri, long bytes, string hash)
        {
            Id = id;
            Name = name;
            url = uri;
            size = bytes;
            digest = hash;
            FileName = id == "oda" ? "ODAFileConverter_27.11.msi" : Path.GetFileName(new Uri(uri).AbsolutePath);
        }

        internal void Verify(Stream input)
        {
            using (var hash = SHA256.Create())
            {
                input.Position = 0;
                if (input.Length != size || BitConverter.ToString(hash.ComputeHash(input)).Replace("-", "").ToLowerInvariant() != digest)
                    throw new InvalidDataException(Name + " failed its size or SHA-256 check. Obtain an updated setup from the release page.");
                input.Position = 0;
            }
        }

        private HttpWebResponse Open()
        {
            var next = new Uri(url);
            for (int n = 0; n < 6; ++n)
            {
                if (next.Scheme != Uri.UriSchemeHttps || !String.IsNullOrEmpty(next.UserInfo))
                    throw new InvalidDataException("Unsafe download redirect for " + Name + ".");
                var req = (HttpWebRequest)WebRequest.Create(next);
                req.AllowAutoRedirect = false;
                req.UserAgent = "Wassim-DIALux-MCP-Setup/0.1.0-preview.4";
                req.Timeout = 45000;
                req.ReadWriteTimeout = 90000;
                req.CachePolicy = new System.Net.Cache.RequestCachePolicy(System.Net.Cache.RequestCacheLevel.NoCacheNoStore);
                var response = (HttpWebResponse)req.GetResponse();
                if (response.StatusCode == HttpStatusCode.OK) return response;
                using (response)
                {
                    string location = response.Headers["Location"];
                    if ((int)response.StatusCode < 300 || (int)response.StatusCode >= 400 ||
                        String.IsNullOrEmpty(location) || !Uri.TryCreate(next, location, out next))
                        throw new InvalidDataException("Unexpected download response for " + Name + ".");
                }
            }
            throw new InvalidDataException("Too many download redirects for " + Name + ".");
        }

        internal string Fetch(string work, Action<int> report)
        {
            string target = Path.Combine(work, FileName);
            if (File.Exists(target))
            {
                using (var file = File.OpenRead(target)) Verify(file);
                return target;
            }
            ServicePointManager.SecurityProtocol |= SecurityProtocolType.Tls12;
            for (int attempt = 0; ; attempt++)
            {
                string partial = target + "." + Guid.NewGuid().ToString("N") + ".part";
                try
                {
                    report(0);
                    using (var response = Open())
                    using (var source = response.GetResponseStream())
                    using (var dest = new FileStream(partial, FileMode.CreateNew, FileAccess.ReadWrite, FileShare.None))
                    {
                        if (response.ContentLength >= 0 && response.ContentLength != size)
                            throw new InvalidDataException(Name + " has an unexpected download size. Setup will not run it.");
                        var buffer = new byte[131072];
                        int last = 0, count;
                        while ((count = source.Read(buffer, 0, buffer.Length)) != 0)
                        {
                            if (dest.Length + count > size) throw new InvalidDataException(Name + " exceeds its expected size.");
                            dest.Write(buffer, 0, count);
                            int percent = (int)(dest.Length * 100 / size);
                            if (percent != last) { report(percent); last = percent; }
                        }
                        Verify(dest);
                    }
                    File.Move(partial, target);
                    return target;
                }
                catch (WebException e)
                {
                    if (e.Response != null) e.Response.Dispose();
                    if (attempt >= 1) throw new IOException("Cannot download " + Name +
                        ". Check the network connection and try again (" + e.Status + ").");
                    Thread.Sleep(1200);
                }
                finally { if (File.Exists(partial)) File.Delete(partial); }
            }
        }
    }
}

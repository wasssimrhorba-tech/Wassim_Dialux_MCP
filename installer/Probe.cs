using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Text;
using System.Web.Script.Serialization;
using Map = System.Collections.Generic.Dictionary<string, object>;

namespace Wassim.Setup
{
    internal static class Probe
    {
        internal static readonly JavaScriptSerializer Json = new JavaScriptSerializer();

        // Launch a known executable directly. Never put file paths through cmd.exe.
        private static string Quote(string value)
        {
            if (value.IndexOf('"') >= 0) throw new InvalidDataException("Invalid file path.");
            return "\"" + value + new string('\\', value.Length - value.TrimEnd('\\').Length) + "\"";
        }

        internal static string Run(string exe, string[] args, string home)
        {
            var start = new ProcessStartInfo(exe, String.Join(" ", args.Select(Quote))) {
                UseShellExecute = false, CreateNoWindow = true, WorkingDirectory = Path.GetDirectoryName(exe),
                RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true,
                StandardOutputEncoding = Encoding.UTF8, StandardErrorEncoding = Encoding.UTF8
            };
            if (home != null) start.EnvironmentVariables["CODEX_HOME"] = home;
            using (var p = Process.Start(start))
            {
                var output = p.StandardOutput.ReadToEndAsync();
                var errors = p.StandardError.ReadToEndAsync();
                p.StandardInput.Close();
                if (!p.WaitForExit(30000) || !output.Wait(5000) || !errors.Wait(5000))
                {
                    if (!p.HasExited) p.Kill();
                    throw new InvalidOperationException("A dependency timed out. Close any pending prompts and try again.");
                }
                // Codex errors can contain config.toml lines and credentials.
                if (p.ExitCode != 0) throw new InvalidOperationException(home == null
                    ? "The DIALux MCP self-test failed. Check the DIALux installation."
                    : "Codex could not read or update the configuration. Check codex mcp list and config.toml.");
                return output.Result;
            }
        }

        internal static void Server(string folder, string dialux)
        {
            string exe = Path.Combine(folder, @"bin\dialux-mcp.exe");
            string[] args = { "--project-root", folder, "--dialux-path", dialux };
            var status = Json.Deserialize<Map>(Run(exe, args.Concat(new[] { "--doctor" }).ToArray(), null));
            var app = (Map)status["dialux"];
            if (!(bool)app["installed"] || (string)app["file_version"] != Installer.Build)
                throw new InvalidOperationException("The server could not confirm DIALux " + Installer.Build + ".");

            // The pinned server supports a single tools/list page. Keep stdin open
            // until it has answered, then request a graceful EOF shutdown.
            var start = new ProcessStartInfo(exe, String.Join(" ", args.Select(Quote))) {
                WorkingDirectory = folder, CreateNoWindow = true, UseShellExecute = false,
                RedirectStandardInput = true, RedirectStandardOutput = true, RedirectStandardError = true,
                StandardOutputEncoding = Encoding.UTF8
            };
            using (var server = Process.Start(start))
            {
                try
                {
                    var error = server.StandardError.ReadToEndAsync();
                    var hello = Request(server, 1, "initialize", new {
                        protocolVersion = "2025-03-26", capabilities = new {},
                        clientInfo = new { name = "dialux-setup", version = "1" }
                    });
                    if ((string)((Map)hello["serverInfo"])["name"] != "dialux-mcp")
                        throw new InvalidDataException("The server identity did not match.");
                    server.StandardInput.WriteLine(@"{""jsonrpc"":""2.0"",""method"":""notifications/initialized""}");
                    var tools = ((IEnumerable)Request(server, 2, "tools/list", new {})["tools"]).Cast<Map>()
                        .ToDictionary(t => (string)t["name"]);
                    var props = (Map)((Map)tools["dialux_prepare_native"]["inputSchema"])["properties"];
                    if (tools.Count != 25 || !props.ContainsKey("observers") || !props.ContainsKey("photometry")
                        || !tools.ContainsKey("dialux_inspect_photometry") || !tools.ContainsKey("dialux_read_native"))
                        throw new InvalidDataException("The MCP tool list did not match preview 4.");
                    server.StandardInput.Close();
                    if (!server.WaitForExit(5000) || server.ExitCode != 0 || !error.Wait(2000))
                        throw new InvalidOperationException("The MCP service did not complete its self-test.");
                }
                finally { if (!server.HasExited) server.Kill(); }
            }
        }

        private static Map Request(Process p, int id, string method, object parameters)
        {
            p.StandardInput.WriteLine(Json.Serialize(new { jsonrpc = "2.0", id = id, method = method, @params = parameters }));
            var line = p.StandardOutput.ReadLineAsync();
            if (!line.Wait(15000) || line.Result == null)
                throw new InvalidDataException("The MCP server did not answer " + method + ".");
            var response = Json.Deserialize<Map>(line.Result);
            if (!response.ContainsKey("result") || (int)response["id"] != id)
                throw new InvalidDataException("The MCP handshake failed.");
            return (Map)response["result"];
        }
    }
}

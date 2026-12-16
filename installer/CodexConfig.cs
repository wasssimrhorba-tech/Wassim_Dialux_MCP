using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Text.RegularExpressions;
using Map = System.Collections.Generic.Dictionary<string, object>;

namespace Wassim.Setup
{
    // Codex owns TOML parsing. Validate a staged copy before switching the active
    // file. Calling "mcp add" over an existing entry would reset its other fields.
    internal sealed class CodexConfig
    {
        readonly string cli, home, config, exe;
        readonly string[] args;
        internal bool Changed;
        internal string Backup;

        internal CodexConfig(string codex, string folder, string dialux)
        {
            cli = codex;
            home = Environment.GetEnvironmentVariable("CODEX_HOME");
            if (String.IsNullOrWhiteSpace(home))
                home = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.UserProfile), ".codex");
            if (!Path.IsPathRooted(home)) throw new InvalidOperationException("Use an absolute path for CODEX_HOME.");
            home = Path.GetFullPath(home);
            config = Path.Combine(home, "config.toml");
            exe = Path.Combine(folder, @"bin\dialux-mcp.exe");
            args = new[] { "--project-root", folder, "--dialux-path", dialux };
        }

        Map[] List(string dir)
        {
            return Probe.Json.Deserialize<Map[]>(Probe.Run(cli, new[] {"mcp", "list", "--json"}, dir));
        }

        static Map Dialux(Map[] list)
        {
            return list.SingleOrDefault(entry => (string)entry["name"] == "dialux");
        }

        static bool Same(string a, string b)
        {
            return String.Equals(a, b, StringComparison.OrdinalIgnoreCase);
        }

        static string Command(Map entry)
        {
            var transport = entry["transport"] as Map;
            return transport != null && transport.ContainsKey("command") ? transport["command"] as string : null;
        }

        bool Correct(Map entry)
        {
            if (entry == null || !Same(Command(entry), exe)) return false;
            var argv = ((Map)entry["transport"])["args"] as System.Collections.IEnumerable;
            return argv != null && argv.Cast<string>().SequenceEqual(args, StringComparer.OrdinalIgnoreCase);
        }

        static string QuoteToml(string text)
        {
            return "\"" + text.Replace("\\", "\\\\").Replace("\"", "\\\"") + "\"";
        }

        void UpdateExisting(string file, Map entry)
        {
            if (!Same(Path.GetFileName(Command(entry)), "dialux-mcp.exe"))
                throw new InvalidOperationException("The Codex name 'dialux' belongs to another server. Rename that entry and retry.");
            var old = ((System.Collections.IEnumerable)((Map)entry["transport"])["args"]).Cast<string>().ToArray();
            if (old.Length % 2 != 0 ||
                old.Where((s, i) => i % 2 == 0).Any(s => s != "--project-root" && s != "--dialux-path"))
                throw new InvalidOperationException("Custom dialux arguments found. Review the existing Codex entry before upgrading.");

            string text = File.ReadAllText(file);
            var header = Regex.Matches(text, @"(?m)^[ \t]*\[mcp_servers\.dialux\][ \t]*(?:#[^\r\n]*)?\r?$");
            if (header.Count != 1) throw Unsupported();
            int start = header[0].Index + header[0].Length;
            string rest = text.Substring(start);
            var next = Regex.Match(rest, @"(?m)^[ \t]*\[");
            string section = next.Success ? rest.Substring(0, next.Index) : rest;
            // Only replace the two conventional fields. Refuse
            // ambiguous edits instead of losing environment variables or options.
            const string literal = @"(?:'[^'\r\n]*'|""(?:\\.|[^""\\\r\n])*"")";
            string array = @"\[\s*(?:" + literal + @"\s*(?:,\s*" + literal + @"\s*)*,?\s*)?\]";
            section = ReplaceValue(section, "command", literal, QuoteToml(exe));
            if (old.Length == 0 && !Regex.IsMatch(section, @"(?m)^[ \t]*args[ \t]*="))
                section = "\nargs = [" + String.Join(", ", args.Select(QuoteToml)) + "]" + section;
            else section = ReplaceValue(section, "args", array, "[" + String.Join(", ", args.Select(QuoteToml)) + "]");
            File.WriteAllText(file, text.Substring(0, start) + section +
                (next.Success ? rest.Substring(next.Index) : ""), new UTF8Encoding(false));
        }

        static Exception Unsupported()
        {
            return new InvalidOperationException("The dialux entry has custom TOML formatting. Check its command and args. Setup left the original unchanged.");
        }

        static string ReplaceValue(string text, string key, string pattern, string replacement)
        {
            var matches = Regex.Matches(text, @"(?m)^[ \t]*" + key + @"[ \t]*=[ \t]*(?<value>" +
                pattern + @")[ \t]*(?:#[^\r\n]*)?\r?$");
            if (matches.Count != 1) throw Unsupported();
            var value = matches[0].Groups["value"];
            return text.Substring(0, value.Index) + replacement + text.Substring(value.Index + value.Length);
        }

        static bool SameFile(string path, byte[] bytes)
        {
            return bytes == null ? !File.Exists(path) : File.Exists(path) && bytes.SequenceEqual(File.ReadAllBytes(path));
        }

        internal void Apply(bool remove)
        {
            byte[] original = File.Exists(config) ? File.ReadAllBytes(config) : null;
            if (remove && original == null) return;
            if (original != null && (File.GetAttributes(config) & FileAttributes.ReparsePoint) != 0)
                throw new InvalidOperationException("Setup will not replace a linked config.toml. Configure the MCP at the link target.");
            string id = Guid.NewGuid().ToString("N");
            string stage = Path.Combine(Path.GetTempPath(), "dialux-codex-" + id);
            string file = Path.Combine(stage, "config.toml");
            string pending = Path.Combine(home, "config.dialux-" + id + ".tmp");
            Directory.CreateDirectory(stage);
            try
            {
                if (original != null) File.WriteAllBytes(file, original);
                var before = List(stage);
                Map current = Dialux(before);
                if (remove)
                {
                    if (current == null || !Same(Command(current), exe)) return;
                    Probe.Run(cli, new[] {"mcp", "remove", "dialux"}, stage);
                }
                else if (current != null)
                {
                    if (!(bool)current["enabled"]) throw new InvalidOperationException(
                        "The existing dialux server is disabled in Codex. Enable it first if you want to update it.");
                    if (Correct(current)) return;
                    UpdateExisting(file, current);
                }
                else
                {
                    Probe.Run(cli, new[] {"mcp", "add", "dialux", "--", exe}.Concat(args).ToArray(), stage);
                }
                var after = List(stage);
                if (remove ? Dialux(after) != null : !Correct(Dialux(after)))
                    throw new InvalidOperationException("Codex did not accept the new server settings.");
                Func<Map[], string> other = list => Probe.Json.Serialize(list.Where(x => (string)x["name"] != "dialux").ToArray());
                if (other(before) != other(after))
                    throw new InvalidOperationException("Another Codex entry would change. The original settings were retained.");

                Directory.CreateDirectory(home);
                File.Copy(file, pending, false);
                byte[] updated = File.ReadAllBytes(pending);
                if (!SameFile(config, original))
                    throw new InvalidOperationException("Codex settings changed during setup. Retry to apply the latest settings.");
                if (original == null) File.Move(pending, config);
                else
                {
                    Backup = config + ".dialux-" + id + ".bak";
                    File.Replace(pending, config, Backup);
                }
                Changed = true;
                try
                {
                    Map actual = Dialux(List(home));
                    if (remove ? actual != null : !Correct(actual))
                        throw new InvalidOperationException("Codex could not verify its active configuration.");
                }
                catch
                {
                    if (!SameFile(config, updated))
                        throw new InvalidOperationException("Codex settings changed during verification. Review config.toml and its backup.");
                    if (original == null) File.Delete(config);
                    else File.Replace(Backup, config, null);
                    Changed = false;
                    throw;
                }
            }
            finally
            {
                // Only discard installer-created copies. Never log config contents.
                if (File.Exists(file)) File.Delete(file);
                if (File.Exists(pending)) File.Delete(pending);
                try { Directory.Delete(stage); } catch (IOException) { }
            }
        }
    }
}

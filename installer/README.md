# Windows x64 setup for Codex

Download [Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe) from [preview 4](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/tag/v0.1.0-preview.4). This preview is unsigned. The release includes a SHA-256 checksum. Compare it with the output of `Get-FileHash .\Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe` in PowerShell.

Run the EXE as your usual Windows user. Installation starts automatically. Setup checks the required components and links to the supplier's download page when one is missing. It does not install third-party software. After installing missing prerequisites, check again or reopen setup to refresh PATH. **Restart Codex after installation.** There is no need to extract the ZIP or run a registration command.

| Component | Detection and purpose |
|---|---|
| Windows x64 | Setup uses the Windows .NET Framework 4.8 runtime and does not require administrator rights. |
| [DIALux evo 14.1](https://www.dialux.com/en-GB/download) | The launcher, engine and project factory must all match build `5.14.1.2`. Check this build explicitly when downloading. |
| [.NET 8 Desktop Runtime x64](https://dotnet.microsoft.com/en-us/download/dotnet/8.0) | The first `dotnet.exe` found on PATH must be x64 and include .NET 8 desktop and core runtimes. Microsoft has ended support for .NET 8. This MCP preview still targets that version. |
| [Codex](https://developers.openai.com/codex/cli/) | Setup looks for the native x64 CLI on PATH, in a supported npm layout, or inside the current user's installed Codex desktop app. |
| [ODA File Converter](https://www.opendesign.com/guestfiles/oda_file_converter) | Optional for DWG input. DXF remains available without ODA. |

## What setup changes

- Verifies the embedded portable ZIP against its published SHA-256. Installs under `%LOCALAPPDATA%\Programs\Wassim_Dialux_MCP\versions\0.1.0-preview.4`. Earlier versions remain available.
- Checks the MCP handshake, the count of 25 tools and the manufacturer photometry and observer inputs. This is a startup check. See the [integration guide](../INTEGRATION.md) for project-level verification.
- Registers `dialux` using the local Codex CLI. Respects `CODEX_HOME` or uses `%USERPROFILE%\.codex`. Verifies a staged copy, keeps a backup of any replaced configuration beside `config.toml` and checks the active entry. Backups may contain private settings. Keep them private.
- Preserves other servers, custom timeouts and environment settings when updating a conventional `[mcp_servers.dialux]` entry. A disabled entry, another server using the same name, incompatible TOML or custom launch arguments can require manual review. Setup will stop if it cannot update them safely.
- Rerunning setup checks the installed files and restores missing files. It refuses to overwrite modified package files. Move the modified version folder to a safe location before retrying.

## Removal and automation

Close active clients using this version before removal. In PowerShell, run the same downloaded EXE with `--remove` and confirm. Removal only unregisters a matching executable and removes unchanged package files. It preserves user files, caches and backups. A previous MCP entry can be recovered from the backup. Review later config edits before restoring any settings.

| Option | Effect |
|---|---|
| `--check` | Check prerequisites and the embedded ZIP without installation. |
| `--quiet` | Skip the GUI. Combine with `--check` or `--remove` for unattended operation. |
| `--install-root <absolute folder>` | Set the parent of the version directory. Supply the same root for removal. |

Exit codes are 0 for success, 1 for an error, 2 for missing dependencies, 3 for setup already running, 4 for cancelled removal and 64 for a command-line error.

## Build and test

The installer wraps the exact portable ZIP from preview 4. Use the Windows .NET Framework x64 compiler and PowerShell. Run these commands from the source repository, with the portable ZIP in the current directory. The optional integration tests require Python 3.11+, Codex CLI on PATH and an installed DIALux build. They isolate the test configuration and installation under a temporary directory.

```powershell
New-Item -ItemType Directory -Force .\bin | Out-Null
$zip = '.\Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-portable.zip'
.\scripts\build-installer.ps1 -PortableZip $zip -OutputPath .\bin\setup.exe
python .\installer\test_setup.py .\bin\setup.exe $zip
```

# Automatic Windows setup for Codex

Setup registers the MCP in Codex, may add the CLI to your user PATH and installs missing dependencies by default. Use `--offline` to prevent setup downloads. See the [Code signing policy](../CODE_SIGNING.md), [privacy policy](../CODE_SIGNING.md#privacy-policy) and [removal instructions](#removal-and-automation).

**[Download the one-click Windows x64 installer](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe)**. This single file ends in `-verified-setup.exe`. It includes the signed setup and checks it automatically, even offline. Users need no separate signature file, Cosign installation or PowerShell commands. Internet access is required to fetch missing dependencies. Windows may still display an unknown publisher because the launcher has no Authenticode signature.

If verification fails, setup stops before installing anything. Obtain a fresh copy from the [official release](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/tag/v0.1.0-preview.4). The [signature guide](../CODE_SIGNING.md#verify-the-installer) describes the checks and optional independent verification of the launcher itself.

Run the EXE as your usual Windows user. Setup starts immediately. Allow the publisher installers to run when Windows requests administrator access. The MCP itself installs for the current user. Restart Codex after setup finishes. If setup supplied the CLI, start it from the displayed path or open a new terminal and run `codex`. Sign in when prompted.

## What setup installs

Setup includes the original preview 4 MCP. It downloads missing prerequisites over HTTPS directly from the publishers and checks their size and SHA-256 before execution. The four downloads total about 758 MB if everything is missing. Vendor license terms apply. Existing compatible software is reused.

| Component | Behavior |
|---|---|
| Windows x64 | Requires the Windows .NET Framework 4.8 runtime for the installer itself. |
| [DIALux evo 14.1](https://www.dialux.com/en-GB/download/dialux-evo) | Installs build `5.14.1.2` if absent. An existing incompatible or incomplete installation stops the update because [DIAL's silent installer](https://evo.support-en.dial.de/support/solutions/articles/9000063000-is-a-silent-installation-of-our-dialux-evo-software-possible-) can remove a prior release. Resolve the version conflict before retrying. |
| [.NET 8 Desktop Runtime x64](https://dotnet.microsoft.com/en-us/download/dotnet/8.0) | Downloads 8.0.34 if the required runtime is missing. The first `dotnet.exe` on PATH must be x64. Microsoft has ended support for .NET 8. This MCP preview still targets it. |
| [Codex CLI](https://github.com/openai/codex/releases/tag/rust-v0.178.0) | Uses an existing x64 CLI or one bundled with the desktop app. Otherwise installs the 0.178.0 CLI and its helpers under `dependencies\codex-0.178.0` in the installation root. With the default root, setup appends the CLI folder to the user's PATH. The standalone CLI can register and run the MCP without the graphical desktop app. |
| [ODA File Converter](https://www.opendesign.com/guestfiles/oda_file_converter) | Installs 27.11 for DWG by default. A missing or declined converter leaves DXF and other workflows available with a warning. An explicit `ODA_FILE_CONVERTER` setting takes priority. Correct an invalid override or remove it before retrying. |

If a vendor changes a pinned download, setup refuses the new bytes. Obtain an updated setup or use the vendor's official installer and run setup again. The installer never requests a forced restart. If a prerequisite requires a reboot, restart Windows and rerun setup. Dependencies remain installed after removal or a later failure.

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
| `--verify-only` | Check the embedded setup and its Sigstore signature, then exit. Available on the verified launcher alone. May be combined with `--quiet`. |
| `--check` | Check prerequisites and the embedded ZIP without downloading or installing anything. |
| `--offline` | Install only the MCP using dependencies already on this computer. |
| `--skip-oda` | Leave out the optional ODA download. |
| `--headless` | Use DIAL's silent installation option for virtual machines without an OpenGL driver. Desktop installs keep the vendor's hardware checks enabled by default. This option does not supply graphics drivers. |
| `--quiet` | Suppress the setup window. Windows may still request elevation for vendor installers. |
| `--install-root <absolute folder>` | Set the parent of the version directory. Supply the same root for removal. |

Exit codes are 0 for success, 1 for an error, 2 for a missing or failed prerequisite, 3 for setup already running, 4 for cancellation, 5 for failed embedded signature or digest verification, 64 for a command-line error and 3010 for restart required.

## Build and test

### Verified launcher

Maintainers can reproduce the release with Go 1.27.5 and PowerShell 7.2 or later on Windows x64. Place the [original setup 2 EXE](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe) in the repository root. Its exact bytes are required because the signature is tied to that file. The signed bundle and the pinned Sigstore trust root are in `installer/verified`. The build script stages the inputs separately, checks the signature policy, adds the Windows resources and runs the offline verification check.

```powershell
$inner = '.\Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe'
.\scripts\build-verified-setup.ps1 -SetupExe $inner -OutputDirectory .\bin\verified
$launcher = '.\bin\verified\Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe'
python .\installer\test_verified_setup.py $launcher $inner .\installer\verified\setup.sigstore.json .\installer\verified\trusted_root.json
```

For a new setup version, validate its new bundle and trust material, update the pinned signing identity, revision and digests, and dispatch the verified setup workflow with the independent build hash. Keep the launcher and signature files from the same run together on the release.

### Original installer

The Windows installer workflow runs on a disposable hosted VM without accelerated graphics. It exercises the real publisher installers, Codex registration, all 25 tool definitions, package integrity and removal. It runs DIALux setup with `--headless` and temporarily omits the preloaded .NET host from the process PATH to exercise the runtime installer. Native 3D project creation requires a graphics-capable Windows desktop. The local test below runs that check against the installed native host. Headless setup alone does not enable native 3D operations.

The installer wraps the exact portable ZIP from preview 4. Use the Windows .NET Framework x64 compiler and PowerShell. Run these commands from the source repository, with the portable ZIP in the current directory. The optional integration tests require Python 3.11+, Codex CLI on PATH and an installed DIALux build. They isolate the test configuration and installation under a temporary directory.

```powershell
New-Item -ItemType Directory -Force .\bin | Out-Null
$zip = '.\Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-portable.zip'
.\scripts\build-installer.ps1 -PortableZip $zip -OutputPath .\bin\setup.exe
python .\installer\test_setup.py .\bin\setup.exe $zip
```

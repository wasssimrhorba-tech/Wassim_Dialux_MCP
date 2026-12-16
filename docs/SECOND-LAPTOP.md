# Install Wassim_Dialux_MCP on another laptop

Use Windows x64 with .NET 8 Desktop Runtime x64 and DIALux evo 14.1 assembly build `5.14.1.2`. The automatic installer can obtain these dependencies and ODA File Converter for DWG. No compiler is required for the portable ZIP.

## Automatic setup for Codex

Download the **windows-x64-setup.exe** asset from [preview 4](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/tag/v0.1.0-preview.4). Run it as your usual Windows user. Setup downloads missing dependencies from their publishers and may need administrator approval. Restart Codex or launch the installed Codex CLI after setup completes. See the [installer guide](../installer/README.md) for verification, prerequisites and troubleshooting.

## Manual setup

Download the **windows-x64-portable.zip** asset and its matching **.zip.sha256** from [Releases](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases). GitHub's automatic source archives contain source code only. From your download folder, verify the files in PowerShell before extracting them.

```powershell
$zip = 'Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-portable.zip'
$expected = ((Get-Content -LiteralPath "$zip.sha256" -Raw).Trim() -split '\s+')[0]
if ((Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash -ne $expected) { throw 'Checksum mismatch' }
```

1. Extract the ZIP to a folder you can keep, such as `C:\Tools\Wassim_Dialux_MCP`. Keep the `bin` folder and its two .NET helper directories together.
2. In PowerShell, set the folder path and check the installation.

   ```powershell
   $dialuxMcp = 'C:\Tools\Wassim_Dialux_MCP'
   & "$dialuxMcp\bin\dialux-mcp.exe" --doctor --project-root $dialuxMcp
   codex mcp add dialux -- "$dialuxMcp\bin\dialux-mcp.exe" --project-root $dialuxMcp
   ```

   If a `dialux` server is already configured, update its executable and project-root paths in the MCP client. For a nonstandard DIALux installation, add `--dialux-path` followed by the path to its installed `DIALux.exe`.

3. Restart Codex and verify the DIALux server lists 25 tools. Alternatively, configure another stdio MCP client using [the Windows example](../examples/mcp.windows.json). The [manufacturer photometry and observer guide](../INTEGRATION.md) explains the new inputs. From the extracted directory, PowerShell 7 users can run `.\scripts\check-mcp-contract.ps1 -Mode Verify` to check the schema and DIALux build.
4. For DWG support, install ODA File Converter separately, then set `ODA_FILE_CONVERTER` in the MCP server environment if autodetection does not find it. DXF works without ODA. The Spanish standard lookup requires your own supported licensed PDF. For French office checks use the installed DIALux catalogue and supplied cited criteria.

To display results, start a session with `dialux_session_start` on an EVO with current native results, find your room ID via `dialux_project_snapshot`, then call `dialux_show_room_results` with that PID and room ID. The existing instance must have been launched by this MCP release. Native calculation and PDF export use your installation and its entitlements.

For layout optimization, keep an EVO copy per candidate, verify each luminaire's actual prototype, location, room and scene after placement, then run DIALux and wait for completed native results. Compare the same scene and workplane across candidates with `dialux_check_results`. Use `dialux_rank_candidates` on verified candidates with comparable engineering evidence and known installed power. Show the chosen workplane and export through `dialux_session_call` with operation `export_report`. The native monitor works independently of the OS foreground window.

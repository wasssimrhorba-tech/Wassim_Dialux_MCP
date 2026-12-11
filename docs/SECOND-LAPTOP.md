# Install Wassim_Dialux_MCP on another laptop

Use Windows x64 with .NET 8 Desktop Runtime x64 and DIALux evo 14.1 assembly build `5.14.1.2`. Access to this private GitHub repository is needed to download the Windows ZIP from Releases.

1. Extract the ZIP to a folder you can keep, such as `C:\Tools\Wassim_Dialux_MCP`. Keep the `bin` folder and its two .NET helper directories together.
2. In PowerShell, set the folder path and check the installation.

   ```powershell
   $dialuxMcp = 'C:\Tools\Wassim_Dialux_MCP'
   & "$dialuxMcp\bin\dialux-mcp.exe" --doctor --project-root $dialuxMcp
   codex mcp add dialux -- "$dialuxMcp\bin\dialux-mcp.exe" --project-root $dialuxMcp
   ```

   If a `dialux` server is already configured, update its executable and project-root paths in the MCP client. For a nonstandard DIALux installation, add `--dialux-path` followed by the path to its installed `DIALux.exe`.

3. Restart Codex and verify the DIALux server lists 25 tools. Alternatively, configure another stdio MCP client using [the Windows example](../examples/mcp.windows.json).
4. For DWG support, install ODA File Converter separately, then set `ODA_FILE_CONVERTER` in the MCP server environment if autodetection does not find it. DXF works without ODA. The Spanish standard lookup requires your own supported licensed PDF. For French office checks use the installed DIALux catalogue and supplied cited criteria.

To display results, start a session with `dialux_session_start` on an EVO with current native results, find your room ID via `dialux_project_snapshot`, then call `dialux_show_room_results` with that PID and room ID. The existing instance must have been launched by this MCP release. Native calculation and PDF export use your installation and its entitlements.

For layout optimization, keep an EVO copy per candidate, verify each luminaire's actual prototype, location, room and scene after placement, then run DIALux and wait for completed native results. Compare the same scene and workplane across candidates with `dialux_check_results`. Use `dialux_rank_candidates` on verified candidates with comparable engineering evidence and known installed power. Show the chosen workplane and export through `dialux_session_call` with operation `export_report`. The native monitor works independently of the OS foreground window.

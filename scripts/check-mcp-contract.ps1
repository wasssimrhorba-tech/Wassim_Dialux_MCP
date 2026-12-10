#requires -Version 7.0
[CmdletBinding()]
param(
    [ValidateSet('Verify','Capture')][string]$Mode = 'Verify',
    [string]$Server,
    [string]$ProjectRoot,
    [string]$BaselinePath,
    [string]$DIALuxPath,
    [ValidateRange(1, 300)][int]$TimeoutSeconds = 30
)

function ConvertTo-McpCanonicalValue {
    param([AllowNull()]$Value)

    if ($Value -is [System.Collections.IDictionary]) {
        $keys = [string[]]@($Value.Keys)
        [Array]::Sort($keys, [StringComparer]::Ordinal)
        $result = [System.Collections.Specialized.OrderedDictionary]::new([StringComparer]::Ordinal)
        foreach ($key in $keys) { $result[$key] = ConvertTo-McpCanonicalValue $Value[$key] }
        return $result
    }
    if ($Value -is [System.Collections.IList]) {
        $items = foreach ($item in $Value) { ,(ConvertTo-McpCanonicalValue $item) }
        return ,@($items)
    }
    return $Value
}

function Get-McpCanonicalHash($Value) {
    $normalized = ConvertTo-McpCanonicalValue $Value
    $json = ConvertTo-Json -InputObject $normalized -Depth 100 -Compress -WarningAction Stop
    return [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($json))).ToLowerInvariant()
}

function New-McpContract($Initialization, $Tools, $Version) {
    $byName = [System.Collections.Generic.Dictionary[string,object]]::new([StringComparer]::Ordinal)
    foreach ($tool in $Tools) {
        if ($tool.name -isnot [string] -or [string]::IsNullOrWhiteSpace($tool.name) -or
                $tool.inputSchema -isnot [System.Collections.IDictionary]) {
            throw 'tools/list returned a tool with an invalid name or input schema.'
        }
        if ($byName.ContainsKey($tool.name)) { throw "tools/list returned duplicate tool '$($tool.name)'." }
        $byName.Add($tool.name, [ordered]@{
            name = $tool.name
            description = $tool.description
            inputSchema = $tool.inputSchema
            outputSchema = $tool.outputSchema
            annotations = $tool.annotations
            execution = $tool.execution
        })
    }
    $names = [string[]]@($byName.Keys)
    [Array]::Sort($names, [StringComparer]::Ordinal)
    $descriptors = @($names | ForEach-Object { $byName[$_] })
    $perTool = [System.Collections.Specialized.OrderedDictionary]::new([StringComparer]::Ordinal)
    foreach ($tool in $descriptors) { $perTool[$tool.name] = Get-McpCanonicalHash $tool }
    return [ordered]@{
        schema_version = 1
        server = [ordered]@{
            name = $Initialization.serverInfo.name
            version = $Initialization.serverInfo.version
            protocol_version = $Initialization.protocolVersion
        }
        dialux = [ordered]@{
            platform = $Version.platform
            architecture = $Version.architecture
            launcher_version = $Version.launcher_version
            engine_version = $Version.engine_version
            project_factory_version = $Version.project_factory_version
        }
        tool_schema_sha256 = Get-McpCanonicalHash $descriptors
        tool_sha256 = $perTool
        tools = $descriptors
    }
}

function Compare-McpContract($Baseline, $Current) {
    foreach ($field in @('schema_version','server','dialux','tool_schema_sha256','tool_sha256','tools')) {
        if (-not $Baseline.Contains($field)) { throw "Contract baseline is missing '$field'." }
    }
    if ($Baseline.schema_version -ne 1 -or $Baseline.tool_sha256 -isnot [System.Collections.IDictionary] -or
            $Baseline.tools -isnot [System.Collections.IList] -or $Baseline.tools.Count -eq 0) {
        throw 'Invalid contract baseline format.'
    }
    if ($Baseline.tool_schema_sha256 -cne (Get-McpCanonicalHash $Baseline.tools)) {
        throw 'Baseline tool descriptors do not match their aggregate SHA-256.'
    }
    if ($Baseline.tool_sha256.Count -ne $Baseline.tools.Count) {
        throw 'Baseline per-tool hash count does not match its descriptors.'
    }
    foreach ($tool in $Baseline.tools) {
        if (-not $Baseline.tool_sha256.Contains($tool.name) -or
                $Baseline.tool_sha256[$tool.name] -cne (Get-McpCanonicalHash $tool)) {
            throw "Baseline descriptor for '$($tool.name)' does not match its per-tool SHA-256."
        }
    }
    $old = $Baseline.tool_sha256
    $new = $Current.tool_sha256
    $added = @($new.Keys | Where-Object { -not $old.Contains($_) })
    $removed = @($old.Keys | Where-Object { -not $new.Contains($_) })
    $changed = @($new.Keys | Where-Object { $old.Contains($_) -and $old[$_] -cne $new[$_] })
    $serverChanged = (Get-McpCanonicalHash $Baseline.server) -cne (Get-McpCanonicalHash $Current.server)
    $engineChanged = (Get-McpCanonicalHash $Baseline.dialux) -cne (Get-McpCanonicalHash $Current.dialux)
    $schemaChanged = $Baseline.tool_schema_sha256 -cne $Current.tool_schema_sha256
    return [ordered]@{
        added_tools = $added
        removed_tools = $removed
        changed_tools = $changed
        server_changed = $serverChanged
        engine_changed = $engineChanged
        schema_changed = $schemaChanged
        matches = -not ($serverChanged -or $engineChanged -or $schemaChanged -or $added.Count -or $removed.Count -or $changed.Count)
    }
}

function Invoke-McpContractProbe($Server, $ProjectRoot, $DIALuxPath, $TimeoutSeconds) {
    $process = [Diagnostics.Process]::new()
    $started = $false
    $start = $process.StartInfo
    $start.FileName = $Server
    $start.WorkingDirectory = $ProjectRoot
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardInput = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $utf8 = [Text.UTF8Encoding]::new($false)
    $start.StandardInputEncoding = $utf8
    $start.StandardOutputEncoding = $utf8
    $start.StandardErrorEncoding = $utf8
    $start.ArgumentList.Add('--project-root')
    $start.ArgumentList.Add($ProjectRoot)
    if ($DIALuxPath) {
        $start.ArgumentList.Add('--dialux-path')
        $start.ArgumentList.Add($DIALuxPath)
    }
    $timer = [Diagnostics.Stopwatch]::StartNew()

    function Write-Request($Id, $Method, $Params) {
        $request = @{jsonrpc='2.0'; method=$Method; params=$Params}
        if ($null -ne $Id) { $request.id = $Id }
        $process.StandardInput.WriteLine((ConvertTo-Json -InputObject $request -Depth 10 -Compress))
        $process.StandardInput.Flush()
    }
    function Get-RemainingMillis {
        $remaining = [int]($TimeoutSeconds * 1000 - $timer.ElapsedMilliseconds)
        if ($remaining -le 0) { throw 'MCP contract probe timed out.' }
        return $remaining
    }
    function Read-Response($Id) {
        while ($true) {
            $read = $process.StandardOutput.ReadLineAsync()
            if (-not $read.Wait((Get-RemainingMillis))) { throw 'Timed out waiting for the MCP server.' }
            $line = $read.GetAwaiter().GetResult()
            if ($null -eq $line) { throw 'MCP server closed stdout before its response.' }
            $msg = ConvertFrom-Json -InputObject $line -Depth 100 -AsHashtable
            if ($msg.jsonrpc -cne '2.0') { throw 'Invalid JSON-RPC envelope from MCP server.' }
            if (-not $msg.Contains('id') -and $msg.method -and -not $msg.Contains('result')) { continue }
            if ($msg.id -cne $Id) { throw "Unexpected MCP response ID. Expected $Id." }
            if ($msg.error) { throw ('MCP RPC failed: ' + $msg.error.message) }
            if ($msg.result -isnot [System.Collections.IDictionary]) { throw 'MCP response missing its result object.' }
            return $msg.result
        }
    }

    try {
        $started = $process.Start()
        if (-not $started) { throw 'Could not start the MCP server.' }
        # Drain stderr concurrently. It is intentionally not part of the recorded contract.
        $null = $process.StandardError.ReadToEndAsync()
        Write-Request 1 'initialize' @{
            protocolVersion='2025-03-26'; capabilities=@{}; clientInfo=@{name='dialux-contract-probe'; version='1'}
        }
        $initialized = Read-Response 1
        if ($initialized.serverInfo.name -cne 'dialux-mcp' -or -not $initialized.serverInfo.version -or
                -not $initialized.protocolVersion -or $null -eq $initialized.capabilities.tools) {
            throw 'Live MCP server did not report the expected server identity and tool capability.'
        }
        Write-Request $null 'notifications/initialized' @{}
        $tools = [Collections.Generic.List[object]]::new()
        $seen = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
        $cursor = $null
        $id = 2
        do {
            $params = @{}
            if ($cursor) { $params.cursor = $cursor }
            Write-Request $id 'tools/list' $params
            $page = Read-Response $id
            if ($page.tools -isnot [System.Collections.IList]) { throw 'tools/list returned an invalid tools page.' }
            foreach ($tool in $page.tools) { $tools.Add($tool) }
            $id++
            $cursor = $page.nextCursor
            if ($cursor -and ($cursor -isnot [string] -or -not $seen.Add($cursor))) { throw 'tools/list returned an invalid or repeated page cursor.' }
            if ($cursor -and $id -ge 102) { throw 'tools/list exceeded its 100-page limit.' }
        } while ($cursor)
        if (-not ($tools | Where-Object name -CEQ 'dialux_status')) { throw 'tools/list did not advertise dialux_status.' }
        Write-Request $id 'tools/call' @{name='dialux_status'; arguments=@{}}
        $statusResult = Read-Response $id
        if ($statusResult.isError) { throw 'Live dialux_status returned a tool error.' }
        $live = $statusResult.structuredContent
        if ($live.platform -cne 'windows' -or $live.installed -ne $true -or
                -not $live.file_version -or -not $live.executable -or -not [IO.File]::Exists($live.executable)) {
            throw 'Live dialux_status did not identify an installed DIALux launcher and version.'
        }
        $directory = Split-Path -Parent $live.executable
        $evo = Join-Path $directory 'DIALux_x64.exe'
        $assembly = Join-Path $directory 'Dialux.ProjectData.Factory.dll'
        if (-not ([IO.File]::Exists($evo) -and [IO.File]::Exists($assembly))) {
            throw 'DIALux x64 executable or project factory assembly is unavailable.'
        }
        $version = @{
            platform = $live.platform
            architecture = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
            launcher_version = $live.file_version
            engine_version = [Diagnostics.FileVersionInfo]::GetVersionInfo($evo).FileVersion
            project_factory_version = [Reflection.AssemblyName]::GetAssemblyName($assembly).Version.ToString()
        }
        $process.StandardInput.Close()
        if (-not $process.WaitForExit((Get-RemainingMillis)) -or $process.ExitCode -ne 0) {
            throw 'The MCP probe process did not exit cleanly after stdin closed.'
        }
        return New-McpContract $initialized $tools $version
    } finally {
        if ($started -and -not $process.HasExited) {
            try { $process.Kill(); $null = $process.WaitForExit(5000) } catch { }
        }
        $process.Dispose()
    }
}

# Dot-source to unit test canonicalization, hash validation and drift reporting without DIALux.
if ($MyInvocation.InvocationName -eq '.') { return }

$ErrorActionPreference = 'Stop'
$report = [ordered]@{
    mode = $Mode
    status = 'blocked'
    gate = 'read_only_only'
    schema_version = 1
}
try {
    $repo = Split-Path -Parent $PSScriptRoot
    if (-not $Server) { $Server = Join-Path $repo 'bin\dialux-mcp.exe' }
    if (-not $ProjectRoot) { $ProjectRoot = $repo }
    if (-not $BaselinePath) { $BaselinePath = Join-Path $repo 'docs\autonomy\mcp-contract.baseline.json' }
    $Server = (Resolve-Path -LiteralPath $Server).Path
    $ProjectRoot = (Resolve-Path -LiteralPath $ProjectRoot).Path
    $BaselinePath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($BaselinePath)
    if ($DIALuxPath) { $DIALuxPath = (Resolve-Path -LiteralPath $DIALuxPath).Path }
    if ($Mode -eq 'Capture' -and (Test-Path -LiteralPath $BaselinePath)) { throw 'Capture requires a new baseline path. Compare and review a separate candidate before promoting it.' }
    if ($Mode -eq 'Verify' -and -not (Test-Path -LiteralPath $BaselinePath -PathType Leaf)) { throw 'No approved baseline file is available for Verify.' }
    $approved = Get-Content -LiteralPath (Join-Path $repo 'docs\autonomy\compatibility.json') -Raw | ConvertFrom-Json -AsHashtable
    $current = Invoke-McpContractProbe $Server $ProjectRoot $DIALuxPath $TimeoutSeconds
    $report.live_server = $current.server
    $report.live_dialux = $current.dialux
    $report.tool_count = $current.tools.Count
    $report.tool_schema_sha256 = $current.tool_schema_sha256
    $report.artifact_sha256 = [ordered]@{
        server = (Get-FileHash -Algorithm SHA256 -LiteralPath $Server).Hash.ToLowerInvariant()
    }
    foreach ($artifact in @(@('native_host', 'bin\dialux-native\DialuxNativeHost.dll'), @('session_bridge','bin\dialux-session\DialuxSessionBridge.dll'))) {
        $helper = Join-Path $ProjectRoot $artifact[1]
        if (-not (Test-Path -LiteralPath $helper -PathType Leaf)) { throw "Required native component '$($artifact[0])' is missing." }
        $report.artifact_sha256[$artifact[0]] = (Get-FileHash -Algorithm SHA256 -LiteralPath $helper).Hash.ToLowerInvariant()
    }
    $report.reviewed_build_matches = (Get-McpCanonicalHash $approved.verified_local_build) -ceq (Get-McpCanonicalHash $current.dialux)
    if ($Mode -eq 'Capture') {
        if (-not $report.reviewed_build_matches) { throw 'Installed Windows/DIALux build does not match the reviewed build in compatibility.json.' }
        $saved = ConvertTo-McpCanonicalValue $current
        $json = ConvertTo-Json -InputObject $saved -Depth 100 -WarningAction Stop
        $stream = [IO.File]::Open($BaselinePath, [IO.FileMode]::CreateNew, [IO.FileAccess]::Write)
        try {
            $bytes = [Text.UTF8Encoding]::new($false).GetBytes($json + "`n")
            $stream.Write($bytes, 0, $bytes.Length)
        } finally { $stream.Dispose() }
        $report.status = 'captured'
        $report.note = 'Candidate baseline written. Review it and run Verify before using the mutation workflow.'
    } else {
        $baseline = Get-Content -LiteralPath $BaselinePath -Raw | ConvertFrom-Json -AsHashtable -Depth 100
        $report.drift = Compare-McpContract $baseline $current
        if (-not $report.reviewed_build_matches) { throw 'Installed Windows/DIALux build does not match the reviewed build in compatibility.json.' }
        if (-not $report.drift.matches) { throw 'Live MCP contract does not match the reviewed baseline.' }
        $report.status = 'compatible'
        $report.gate = 'engineering_validation_and_approval_still_required'
    }
    ConvertTo-Json -InputObject $report -Depth 20
    exit 0
} catch {
    $report.error = $_.Exception.Message
    ConvertTo-Json -InputObject $report -Depth 20
    exit 1
}

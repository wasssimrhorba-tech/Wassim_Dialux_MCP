[CmdletBinding()]
param(
    [string]$Server = '',
    [ValidateRange(1, 300)][int]$TimeoutSeconds = 30
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$baselinePath = Join-Path $root 'docs/autonomy/mcp-contract.baseline.json'
$baseline = Get-Content -LiteralPath $baselinePath -Raw | ConvertFrom-Json
$expectedNames = @($baseline.tools.name)
if ($expectedNames.Count -eq 0 -or @($expectedNames | Select-Object -Unique).Count -ne $expectedNames.Count) {
    throw 'The reviewed MCP baseline must contain a nonempty list of unique tool names.'
}
if (-not $Server) {
    $Server = Join-Path $root 'bin\dialux-mcp.exe'
}
$Server = (Resolve-Path -LiteralPath $Server -ErrorAction Stop).Path
$work = Join-Path ([IO.Path]::GetTempPath()) ('dialux-mcp-check-' + [guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($work)
$process = New-Object System.Diagnostics.Process
$process.StartInfo.FileName = $Server
$process.StartInfo.WorkingDirectory = $work
$process.StartInfo.UseShellExecute = $false
$process.StartInfo.CreateNoWindow = $true
$process.StartInfo.RedirectStandardInput = $true
$process.StartInfo.RedirectStandardOutput = $true
$process.StartInfo.RedirectStandardError = $true
$process.StartInfo.StandardOutputEncoding = [System.Text.UTF8Encoding]::new($false)
$process.StartInfo.StandardErrorEncoding = [System.Text.UTF8Encoding]::new($false)
$started = $false
$stderr = $null
$timer = [Diagnostics.Stopwatch]::StartNew()

function Send-McpMessage($Message) {
    $process.StandardInput.WriteLine(($Message | ConvertTo-Json -Depth 20 -Compress))
    $process.StandardInput.Flush()
}

function Receive-McpResponse([int]$Id) {
    while ($true) {
        $remaining = [int]($TimeoutSeconds * 1000 - $timer.ElapsedMilliseconds)
        if ($remaining -le 0) { throw 'MCP stdio smoke exceeded its deadline.' }
        $read = $process.StandardOutput.ReadLineAsync()
        if (-not $read.Wait($remaining)) { throw 'Timed out waiting for an MCP stdio response.' }
        $line = $read.GetAwaiter().GetResult()
        if ($null -eq $line) { throw 'MCP server closed stdout before responding.' }
        $message = $line | ConvertFrom-Json
        if ($message.jsonrpc -ne '2.0') { throw 'Server stdout did not contain a JSON-RPC 2.0 message.' }
        if ($null -eq $message.id -and $message.method) { continue }
        if ($message.id -ne $Id) { throw "Unexpected MCP response ID; expected $Id." }
        if ($null -ne $message.error) { throw ('MCP returned an error: ' + ($message.error | ConvertTo-Json -Compress)) }
        if ($null -eq $message.result) { throw 'MCP response is missing its result.' }
        return $message.result
    }
}

try {
    $started = $process.Start()
    if (-not $started) { throw 'Could not start the MCP server.' }
    $stderr = $process.StandardError.ReadToEndAsync()
    Send-McpMessage @{
        jsonrpc='2.0'; id=1; method='initialize'; params=@{
            protocolVersion='2025-03-26'; capabilities=@{};
            clientInfo=@{name='dialux-mcp-smoke'; version='1.0.0'}
        }
    }
    $initialized = Receive-McpResponse 1
    if (-not $initialized.protocolVersion -or $initialized.serverInfo.name -ne 'dialux-mcp' -or
        $null -eq $initialized.capabilities.tools) { throw 'MCP initialize did not advertise the expected server and tools capability.' }
    Send-McpMessage @{jsonrpc='2.0'; method='notifications/initialized'}
    $tools = @()
    $cursor = $null
    $id = 2
    do {
        $parameters = @{}
        if ($cursor) { $parameters.cursor = $cursor }
        Send-McpMessage @{jsonrpc='2.0'; id=$id; method='tools/list'; params=$parameters}
        $listed = Receive-McpResponse $id
        $tools += @($listed.tools)
        $cursor = $listed.nextCursor
        $id++
    } while ($cursor)
    foreach ($name in $expectedNames) {
        $tool = @($tools | Where-Object { $_.name -ceq $name })
        if ($tool.Count -ne 1 -or $tool[0].inputSchema.type -ne 'object') {
            throw "MCP tools/list must advertise '$name' once with an object input schema."
        }
    }
    $unexpectedNames = @($tools.name | Where-Object { $_ -cnotin $expectedNames })
    if ($unexpectedNames.Count -gt 0 -or $tools.Count -ne $expectedNames.Count) {
        throw "MCP tools/list did not match the reviewed tool names. Unexpected names: $($unexpectedNames -join ', ')"
    }
    $process.StandardInput.Close()
    $remaining = [int][Math]::Max(1, $TimeoutSeconds * 1000 - $timer.ElapsedMilliseconds)
    if (-not $process.WaitForExit($remaining)) { throw 'MCP server did not exit after stdin closed.' }
    if ($process.ExitCode -ne 0) { throw "MCP server exited with code $($process.ExitCode)." }
    Write-Output "PASS: stdio initialize, initialized notification and tools/list ($($tools.Count) tools); no DIALux operation invoked."
} catch {
    if ($started -and -not $process.HasExited) { $process.Kill(); $process.WaitForExit() }
    if ($null -ne $stderr) {
        $diagnostics = $stderr.GetAwaiter().GetResult()
        if ($diagnostics) { Write-Warning $diagnostics }
    }
    throw
} finally {
    if ($started -and -not $process.HasExited) { $process.Kill(); $process.WaitForExit() }
    $process.Dispose()
    Remove-Item -LiteralPath $work -Recurse -Force
}

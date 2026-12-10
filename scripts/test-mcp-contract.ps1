#requires -Version 7.0
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'check-mcp-contract.ps1')

function Assert-True($Value, [string]$Reason) {
    if (-not $Value) { throw $Reason }
}
function Assert-Throws([scriptblock]$Command, [string]$Expected) {
    try { & $Command | Out-Null } catch {
        if ($_.Exception.Message -match $Expected) { return }
        throw
    }
    throw "Expected error matching '$Expected'."
}
function Parse($Json) { ConvertFrom-Json -AsHashtable -InputObject $Json -Depth 100 }

# Object ordering is irrelevant. Case, number/bool types and array positions remain significant.
$a = Parse '{"b":[[],[true,2]],"a":{"b":false,"a":null},"name":"éclairage"}'
$b = Parse '{"name":"éclairage","a":{"a":null,"b":false},"b":[[],[true,2]]}'
Assert-True ((Get-McpCanonicalHash $a) -eq (Get-McpCanonicalHash $b)) 'Object property ordering changed the hash.'
Assert-True ((Get-McpCanonicalHash $a) -ne (Get-McpCanonicalHash (Parse '{"b":[[true,2],[]],"a":{"b":false,"a":null},"name":"éclairage"}'))) 'Array permutation did not change the hash.'
Assert-True ((Get-McpCanonicalHash (Parse '{"A":1,"a":2}')) -ne (Get-McpCanonicalHash (Parse '{"a":2}'))) 'Case-sensitive keys were collapsed.'
Assert-True ((Get-McpCanonicalHash (Parse '{"a":true}')) -ne (Get-McpCanonicalHash (Parse '{"a":"true"}'))) 'Boolean and string literals were collapsed.'

$init = Parse '{"serverInfo":{"name":"dialux-mcp","version":"1"},"protocolVersion":"2025-03-26"}'
$version = Parse '{"platform":"windows","architecture":"x64","launcher_version":"5.14.1.2","engine_version":"5.14.1.2","project_factory_version":"5.14.1.2"}'
$first = Parse '{"name":"alpha","description":"test","inputSchema":{"type":"object","properties":{"b":{"type":"integer"},"a":{"type":"boolean"}}},"_meta":{"random":1}}'
$reordered = Parse '{"_meta":{"random":999},"inputSchema":{"properties":{"a":{"type":"boolean"},"b":{"type":"integer"}},"type":"object"},"description":"test","name":"alpha"}'
$second = Parse '{"name":"beta","inputSchema":{"type":"object"}}'
$base = New-McpContract $init @($first,$second) $version
$same = New-McpContract $init @($second,$reordered) $version
Assert-True ((Compare-McpContract $base $same).matches) 'Tool order, object order or volatile metadata triggered drift.'

$modified = Parse '{"name":"alpha","description":"test","inputSchema":{"type":"object","properties":{"b":{"type":"number"},"a":{"type":"boolean"}}}}'
$added = Parse '{"name":"gamma","inputSchema":{"type":"object"}}'
$changedContract = New-McpContract $init @($modified,$added) $version
$drift = Compare-McpContract $base $changedContract
Assert-True (-not $drift.matches) 'A drifted live contract was accepted.'
Assert-True ($drift.added_tools.Count -eq 1 -and $drift.added_tools[0] -eq 'gamma') 'Added tool not identified.'
Assert-True ($drift.removed_tools.Count -eq 1 -and $drift.removed_tools[0] -eq 'beta') 'Removed tool not identified.'
Assert-True ($drift.changed_tools.Count -eq 1 -and $drift.changed_tools[0] -eq 'alpha') 'Changed tool not identified.'
$version.engine_version = '5.15.0.0'
$init.protocolVersion = '2026-01-01'
$versionDrift = Compare-McpContract $base (New-McpContract $init @($first,$second) $version)
Assert-True ($versionDrift.engine_changed -and $versionDrift.server_changed -and -not $versionDrift.schema_changed -and -not $versionDrift.matches) 'Build or protocol drift did not block.'
Assert-Throws { New-McpContract $init @($first,$first) $version } 'duplicate tool'
Assert-Throws { New-McpContract $init @((Parse '{"name":"broken"}')) $version } 'invalid name or input schema'
$base.tool_sha256.alpha = 'invalid'
Assert-Throws { Compare-McpContract $base $same } 'per-tool SHA-256'
$base.tool_schema_sha256 = 'invalid'
Assert-Throws { Compare-McpContract $base $same } 'aggregate SHA-256'
Write-Output 'PASS: canonicalization, order and metadata stability, tool/protocol/version drift, duplicates, invalid descriptors and baseline integrity.'

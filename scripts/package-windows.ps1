[CmdletBinding()]
param([Parameter(Mandatory)][string]$OutputPath)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$zip = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputPath)
if ([IO.Path]::GetExtension($zip) -ne '.zip' -or (Test-Path -LiteralPath $zip)) {
    throw 'Choose a new ZIP output path.'
}

# Explicit allowlist of outputs produced by scripts/build.ps1.
$files = @(
    'bin/dialux-mcp.exe',
    'bin/dialux-native/DialuxNativeHost.exe',
    'bin/dialux-native/DialuxNativeHost.dll',
    'bin/dialux-native/DialuxNativeHost.deps.json',
    'bin/dialux-native/DialuxNativeHost.runtimeconfig.json',
    'bin/dialux-session/DialuxSessionBridge.dll',
    'bin/dialux-session/DialuxSessionBridge.deps.json',
    'docs/SECOND-LAPTOP.md',
    'docs/autonomy/compatibility.json',
    'docs/autonomy/mcp-contract.baseline.json',
    'scripts/check-mcp-contract.ps1',
    'examples/mcp.windows.json',
    'INTEGRATION.md',
    'LICENSE',
    'README.md',
    'CHANGELOG.md'
)
foreach ($file in $files) {
    if (-not (Test-Path -LiteralPath (Join-Path $root $file) -PathType Leaf)) {
        throw "Missing $file. Run scripts/build.ps1 before packaging."
    }
}
$stream = [IO.File]::Open($zip, [IO.FileMode]::CreateNew)
try {
    $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Create, $true)
    try {
        foreach ($file in $files) {
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile(
                $archive, (Join-Path $root $file), $file, [IO.Compression.CompressionLevel]::Optimal
            )
        }
    } finally {
        $archive.Dispose()
    }
} finally {
    $stream.Dispose()
}
Get-FileHash -LiteralPath $zip -Algorithm SHA256

#requires -Version 7.2
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$SourceDirectory,
    [Parameter(Mandatory)][string]$PortableZip
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath $SourceDirectory).Path
$zip = (Resolve-Path -LiteralPath $PortableZip).Path
$revision = '2652c662356d5ac044e5ca9caf77c8a985fcabf5'
$expected = '8c473735b6962eb2216e35a7b6022dcb7069079dfffae2eeb0c9dd0ba3a60583'
$head = git -C $root rev-parse HEAD
if ($LASTEXITCODE -ne 0 -or $head -ne $revision) { throw "Build the payload at $revision." }
$changes = git -C $root status --porcelain --untracked-files=all
if ($LASTEXITCODE -ne 0 -or $changes) { throw 'The payload source checkout must be clean.' }

# Keep this list independent of the downloaded archive. The checkout must have
# been built from scratch with scripts/build.ps1 before running this check.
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

function Get-PreviewFileHash([string]$Name) {
    $path = Join-Path $root $Name
    if ($Name -notin 'docs/autonomy/mcp-contract.baseline.json', 'INTEGRATION.md') {
        return (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash
    }
    # Git stores LF. Recreate the two mixed line endings in the original ZIP
    # in memory, leaving the source checkout and the archived bytes untouched.
    $text = [IO.File]::ReadAllText($path)
    if (!$text.EndsWith("`n") -or $text.Contains("`r")) { throw "Expected LF source for $Name." }
    $body = $text.Substring(0, $text.Length - 1)
    if ($Name -eq 'INTEGRATION.md') {
        $text = $body + "`r`n"
    } else {
        $text = $body.Replace("`n", "`r`n") + "`n"
    }
    return [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($text)))
}

$stream = [IO.File]::OpenRead($zip)
try {
    if ((Get-FileHash -InputStream $stream -Algorithm SHA256).Hash -ne $expected) {
        throw 'Unexpected preview 4 portable ZIP digest.'
    }
    $stream.Position = 0
    $archive = [IO.Compression.ZipArchive]::new($stream, [IO.Compression.ZipArchiveMode]::Read, $true)
    try {
        if ($archive.Entries.Count -ne $files.Count) { throw 'Unexpected preview 4 archive size.' }
        foreach ($file in $files) {
            $entry = $archive.GetEntry($file)
            if (!$entry) { throw "Missing archive entry $file." }
            $content = $entry.Open()
            try { $packed = (Get-FileHash -InputStream $content -Algorithm SHA256).Hash }
            finally { $content.Dispose() }
            if ($packed -ne (Get-PreviewFileHash $file)) { throw "Rebuilt file differs from archive entry $file." }
        }
    } finally { $archive.Dispose() }
} finally { $stream.Dispose() }
Write-Host "Verified all $($files.Count) preview 4 files against the build at $revision."

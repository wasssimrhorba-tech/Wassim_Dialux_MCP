[CmdletBinding()]
param(
    [string]$DialuxInstall = '',
    [ValidateSet('Debug', 'Release')][string]$Configuration = 'Release',
    [switch]$GoOnly
)

$ErrorActionPreference = 'Stop'
if ($env:OS -ne 'Windows_NT') {
    throw 'Building dialux-mcp requires Windows x64.'
}
if (-not [Environment]::Is64BitProcess) {
    throw 'Building dialux-mcp requires a Windows x64 PowerShell process.'
}
$root = Split-Path $PSScriptRoot -Parent
$project = Join-Path $root 'native\DialuxNativeHost.csproj'
$output = Join-Path $root 'bin'
$nativeOutput = Join-Path $output 'dialux-native'

# Resolve tool prerequisites before writing build output.
$go = (Get-Command go -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
if (-not $GoOnly) {
    $dotnet = (Get-Command dotnet -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
    if (-not $DialuxInstall) {
        $programFiles = $env:ProgramW6432
        if (-not $programFiles) { $programFiles = $env:ProgramFiles }
        $DialuxInstall = Join-Path $programFiles 'DIAL GmbH\DIALux'
    }
    $DialuxInstall = (Resolve-Path -LiteralPath $DialuxInstall -ErrorAction Stop).Path
    $vendorAssembly = Join-Path $DialuxInstall 'Dialux.ProjectData.Factory.dll'
    if (-not (Test-Path -LiteralPath $vendorAssembly -PathType Leaf)) {
        throw "DIALux assemblies were not found in '$DialuxInstall'. Pass -DialuxInstall with the installed DIALux directory."
    }
    $vendorVersion = [Reflection.AssemblyName]::GetAssemblyName($vendorAssembly).Version
    if ($vendorVersion -ne [Version]'5.14.1.2') {
        throw "Native interoperability requires DIALux assembly version 5.14.1.2; installed: $vendorVersion."
    }
}

[void][IO.Directory]::CreateDirectory($output)
Push-Location -LiteralPath $root
try {
    & $go build -trimpath -o (Join-Path $output 'dialux-mcp.exe') './cmd/dialux-mcp'
    if ($LASTEXITCODE -ne 0) { throw "Go build failed with exit code $LASTEXITCODE." }
    if ($GoOnly) {
        Write-Output ('Built ' + (Join-Path $output 'dialux-mcp.exe'))
        return
    }

    # The project marks every vendor reference Private=false: use the installation in place.
    # Keep local debug paths out of portable release binaries.
    $releaseFlags = @()
    if ($Configuration -eq 'Release') { $releaseFlags = @('-p:DebugType=None', '-p:DebugSymbols=false') }
    & $dotnet build $project --configuration $Configuration --output $nativeOutput "-p:DialuxInstall=$DialuxInstall" @releaseFlags
    if ($LASTEXITCODE -ne 0) { throw "Native helper build failed with exit code $LASTEXITCODE." }

    $sessionProject = Join-Path $root 'native-session\DialuxSessionBridge.csproj'
    $sessionOutput = Join-Path $output 'dialux-session'
    & $dotnet build $sessionProject --configuration $Configuration --output $sessionOutput @releaseFlags
    if ($LASTEXITCODE -ne 0) { throw "In-process bridge build failed with exit code $LASTEXITCODE." }
} finally {
    Pop-Location
}

Write-Output ('Built ' + (Join-Path $output 'dialux-mcp.exe'))
Write-Output ('Built ' + (Join-Path $nativeOutput 'DialuxNativeHost.dll'))
Write-Output ('Built ' + (Join-Path $output 'dialux-session\DialuxSessionBridge.dll'))

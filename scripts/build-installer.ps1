#requires -Version 5.1
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$PortableZip,
    [Parameter(Mandatory)][string]$OutputPath
)
$ErrorActionPreference = 'Stop'
$source = Join-Path (Split-Path $PSScriptRoot -Parent) 'installer'
$compiler = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$zip = (Resolve-Path -LiteralPath $PortableZip).Path
$exe = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputPath)
if ([IO.Path]::GetExtension($exe) -ne '.exe' -or (Test-Path -LiteralPath $exe) -or (Test-Path -LiteralPath "$exe.sha256")) {
    throw 'Choose a new .exe output path.'
}
$code = Get-Content -LiteralPath (Join-Path $source 'Payload.cs') -Raw
if ($code -notmatch 'const string Sha256 = "([a-f0-9]{64})";' -or (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $Matches[1]) {
    throw 'Use the exact published preview 4 portable ZIP.'
}
if (-not (Test-Path -LiteralPath $compiler)) { throw 'The x64 .NET Framework compiler was not found.' }
$files = @('Setup.cs', 'SetupForm.cs', 'Dependencies.cs', 'CodexConfig.cs', 'Payload.cs', 'Probe.cs',
    'Download.cs', 'CodexPackage.cs', 'NativePrerequisites.cs', 'Bootstrap.cs')
$inputs = @($files | ForEach-Object { Join-Path $source $_ })
& $compiler /nologo /noconfig /target:winexe /platform:x64 /optimize+ /debug- /langversion:5 /codepage:65001 /warnaserror+ `
    /reference:System.dll,System.Core.dll,System.Drawing.dll,System.Windows.Forms.dll,System.IO.Compression.dll,System.Web.Extensions.dll `
    "/win32manifest:$source\Setup.manifest" "/win32icon:$source\Setup.ico" "/resource:$zip,portable.zip" "/out:$exe" @inputs
if ($LASTEXITCODE -ne 0) { throw 'Setup build failed.' }
$sha = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant()
"$sha  $([IO.Path]::GetFileName($exe))" | Set-Content -LiteralPath "$exe.sha256" -Encoding ascii
Get-Item -LiteralPath $exe, "$exe.sha256"

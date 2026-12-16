#requires -Version 7.2
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$SetupExe,
    [Parameter(Mandatory)][string]$OutputDirectory
)

$ErrorActionPreference = 'Stop'
$src = Join-Path (Split-Path $PSScriptRoot -Parent) 'installer'
$module = Join-Path $src 'verified'
$name = 'Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe'
$dest = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputDirectory)
$exe = Join-Path $dest $name
$inputExe = (Resolve-Path -LiteralPath $SetupExe).Path
if ((Get-FileHash -LiteralPath $inputExe).Hash -ne '7f4fe0181fc6cafe9f758b28be6fd843250f0cf74cefc35e147afc6284a32cf2') {
    throw 'Use the exact preview 4 setup 2 EXE from the GitHub release.'
}
if ((Test-Path -LiteralPath $exe) -or (Test-Path -LiteralPath "$exe.sha256") -or (Test-Path -LiteralPath "$exe.notices.txt")) {
    throw 'Choose an output directory without a previous build.'
}
if (!$IsWindows -or ![Environment]::Is64BitProcess) { throw 'Build on Windows x64.' }
$buildVars = @{
    CGO_ENABLED='0'; GOOS='windows'; GOARCH='amd64'; GOAMD64='v1'; GOWORK='off'
    GOTOOLCHAIN='local'; GOFLAGS=''; GOEXPERIMENT=''; GOENV='off'
}
$previous = @{}
$tmp = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$work = Join-Path $tmp ('dialux-verified-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    foreach ($key in $buildVars.Keys) {
        $previous[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $buildVars[$key])
    }
    if ((go env GOVERSION) -ne 'go1.27.5') { throw 'Use Go 1.27.5 for the reproducible launcher build.' }
    # Stage only the specified inputs. No executable belongs in the source tree.
    Copy-Item -LiteralPath $inputExe -Destination (Join-Path $work 'setup.exe')
    foreach ($file in @('Setup.ico','Setup.manifest')) {
        Copy-Item -LiteralPath (Join-Path $src $file) -Destination $work
    }
    foreach ($file in @('go.mod','go.sum','trusted_root.json','setup.sigstore.json')) {
        Copy-Item -LiteralPath (Join-Path $module $file) -Destination $work
    }
    Get-ChildItem -LiteralPath $module -Filter '*.go' -File | Copy-Item -Destination $work
    Copy-Item -LiteralPath (Join-Path $module 'internal') -Destination $work -Recurse
    Push-Location -LiteralPath $work
    try {
        go mod download
        if ($LASTEXITCODE) { throw 'Dependency download failed.' }
        go mod verify
        if ($LASTEXITCODE) { throw 'Go dependency verification failed.' }
        go vet -mod=readonly ./...
        if ($LASTEXITCODE) { throw 'Go vet failed.' }
        go test -count=1 -v -mod=readonly .
        if ($LASTEXITCODE) { throw 'Sigstore policy tests failed.' }
        go run -mod=readonly ./internal/notices
        if ($LASTEXITCODE) { throw 'Third-party notice generation failed.' }
        go run -mod=readonly ./internal/resources
        if ($LASTEXITCODE) { throw 'Windows resource generation failed.' }
        go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w -H=windowsgui -buildid=' -o $name .
        if ($LASTEXITCODE) { throw 'Launcher build failed.' }
        $built = Join-Path $work $name
        & $built --quiet --verify-only | Out-Host
        if ($LASTEXITCODE) { throw 'Embedded Sigstore verification failed.' }
        $hash = (Get-FileHash -LiteralPath $built).Hash.ToLowerInvariant()
        [IO.Directory]::CreateDirectory($dest) | Out-Null
        [IO.File]::Copy($built, $exe)
        [IO.File]::Copy((Join-Path $work 'notices.txt'), "$exe.notices.txt")
        "$hash  $name" | Set-Content -LiteralPath "$exe.sha256" -Encoding ascii
        Write-Host "Verified launcher SHA-256 $hash"
    } finally { Pop-Location }
} finally {
    foreach ($key in $previous.Keys) { [Environment]::SetEnvironmentVariable($key, $previous[$key]) }
    $resolved = (Resolve-Path -LiteralPath $work).Path
    if ($resolved -eq $work -and [IO.Path]::GetDirectoryName($resolved) -eq $tmp.TrimEnd('\') -and
        [IO.Path]::GetFileName($resolved) -match '^dialux-verified-[a-f0-9]{32}$') {
        Remove-Item -LiteralPath $resolved -Force -Recurse
    }
}

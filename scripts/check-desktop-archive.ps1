param(
    [Parameter(Mandatory=$true)][string]$Archive,
    [string]$Install = 'C:\Program Files\DIAL GmbH\DIALux',
    [string]$Helper = ''
)
$ErrorActionPreference = 'Stop'
if (-not $Helper) {
    $Helper = Join-Path (Split-Path $PSScriptRoot -Parent) 'bin\dialux-native\DialuxNativeHost.dll'
}
Add-Type -AssemblyName System.IO.Compression.FileSystem
Add-Type -AssemblyName System.IO.Compression
$source = (Resolve-Path -LiteralPath $Archive).Path
$work = Join-Path ([IO.Path]::GetTempPath()) ('dialux-desktop-reader-check-' + [guid]::NewGuid().ToString('N'))
[void][IO.Directory]::CreateDirectory($work)

function Invoke-ArchiveReader([string]$InputArchive, [string]$Name) {
    $errorFile = Join-Path $work ($Name + '.stderr.txt')
    $savedPreference = $ErrorActionPreference
    try {
        $ErrorActionPreference = 'Continue'
        $text = & dotnet $Helper inspect $Install (Join-Path $work $Name) $InputArchive 2> $errorFile
        $exitCode = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $savedPreference
    }
    return @{ Text=($text -join [Environment]::NewLine); Error=[IO.File]::ReadAllText($errorFile); ExitCode=$exitCode }
}

try {
    $valid = Invoke-ArchiveReader $source 'repaired'
    if ($valid.ExitCode -ne 0) { throw ('Desktop archive reader rejected the repaired project: ' + $valid.Error) }
    $loaded = $valid.Text | ConvertFrom-Json
    if (-not $loaded.nativeModelLoaded -or -not $loaded.desktopInteractionModulesLoaded) {
        throw 'Readback did not execute both the native model loader and desktop archive readers.'
    }
    foreach ($reader in @('OutputSettingsProvider', 'ToolManagerConnection', 'StfManager')) {
        if (-not ($loaded.desktopArchiveReaders -match $reader)) { throw ('Original desktop callback was not checked: ' + $reader) }
    }

    # Corrupt only a disposable copy: the provider must reject a missing XML root.
    $broken = Join-Path $work 'missing-output-root.evo'
    [IO.File]::Copy($source, $broken)
    $zip = [IO.Compression.ZipFile]::Open($broken, [IO.Compression.ZipArchiveMode]::Update)
    try {
        $settings = @($zip.Entries | Where-Object { ($_.FullName -replace '\\','/').EndsWith('/OutputSettings.xml') })
        if ($settings.Count -ne 1) { throw 'Expected exactly one original OutputSettings.xml in the repaired archive.' }
        $entryName = $settings[0].FullName
        $settings[0].Delete()
        [void]$zip.CreateEntry($entryName)
    } finally {
        $zip.Dispose()
    }
    $invalid = Invoke-ArchiveReader $broken 'missing-root'
    if ($invalid.ExitCode -eq 0 -or $invalid.Error -notmatch 'System.Xml.XmlException' -or
        $invalid.Error -notmatch 'OutputSettingsProvider.LoadSettings' -or
        $invalid.Error -notmatch 'Root element is missing|\u7f3a\u5c11\u6839\u5143\u7d20|\u6839\u5143\u7d20\u7f3a\u5931') {
        throw ('Regression did not reach the original desktop missing-root failure: ' + $invalid.Error)
    }
    Write-Output 'PASS: repaired archive loads through original required desktop readers; an empty output-settings root fails in the original OutputSettingsProvider with XmlException.'
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}

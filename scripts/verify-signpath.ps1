#requires -Version 7.2
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$SignedFile,
    [string]$UnsignedFile
)
$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $SignedFile).Path
$expected = 'Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe'
$info = [Diagnostics.FileVersionInfo]::GetVersionInfo($source)
if ($info.OriginalFilename -cne $expected -or $info.ProductName -cne 'Wassim DIALux MCP' -or
    $info.ProductVersion -cne '0.1.0-preview.4+setup.2') { throw 'Unexpected installer metadata.' }

if ($UnsignedFile) {
    # The .NET Framework compiler produces a PE32+ image with zeroed checksum and
    # security directory. Authenticode can change these and append a certificate.
    $original = [IO.File]::ReadAllBytes((Resolve-Path -LiteralPath $UnsignedFile).Path)
    $signed = [IO.File]::ReadAllBytes($source)
    $pe = [BitConverter]::ToInt32($original,60)
    $checksum = $pe + 24 + 64
    $entry = $pe + 24 + 112 + 4 * 8
    if ([BitConverter]::ToUInt16($original,$pe+24) -ne 0x020b -or
        [BitConverter]::ToUInt64($original,$entry) -ne 0 -or
        [BitConverter]::ToUInt32($signed,$entry) -ne $original.Length -or
        [BitConverter]::ToUInt32($signed,$entry + 4) -ne ($signed.Length - $original.Length) -or
        $signed.Length -le $original.Length) { throw 'Unexpected PE certificate table.' }
    [Array]::Copy($original,$checksum,$signed,$checksum,4)
    [Array]::Clear($signed,$entry,8)
    $hash = [Security.Cryptography.SHA256]::Create()
    try {
        if ([Convert]::ToHexString($hash.ComputeHash($signed,0,$original.Length)) -ne
            [Convert]::ToHexString($hash.ComputeHash($original))) { throw 'Installer contents changed during signing.' }
    } finally { $hash.Dispose() }
}

$sig = Get-AuthenticodeSignature -LiteralPath $source
if ($sig.Status -ne 'Valid' -or $sig.SignatureType -ne 'Authenticode' -or !$sig.TimeStamperCertificate -or
    $sig.SignerCertificate.GetNameInfo('SimpleName',$false) -cne 'SignPath Foundation') {
    throw 'A trusted, timestamped SignPath Foundation signature is required.'
}
$kits = Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Windows Kits\10\bin'
$tool = Get-ChildItem -Path "$kits\*\x64\signtool.exe" -File | Sort-Object FullName -Descending | Select-Object -First 1
if (!$tool) { throw 'Windows SDK x64 SignTool was not found.' }
& $tool.FullName verify /pa /all /tw /v $source
if ($LASTEXITCODE -ne 0) { throw 'Windows signature or timestamp verification failed.' }
Write-Host "Verified SignPath Foundation signature and timestamp. Signer thumbprint $($sig.SignerCertificate.Thumbprint)."

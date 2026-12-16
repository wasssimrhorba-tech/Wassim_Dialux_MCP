# Code signing policy

Preview 4 uses a **detached Sigstore signature** for the Windows setup EXE. Cosign checks that the exact file was signed by this repository's release workflow. The EXE has no embedded Windows Authenticode signature. Windows can still report an unknown publisher or display a SmartScreen warning.

## Verify the installer

1. Download the [Windows x64 installer](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe) and its [Sigstore bundle](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe.sigstore.json) to the same folder. Keep both filenames unchanged.
2. Download [Cosign 3.1.6 for Windows x64](https://github.com/sigstore/cosign/releases/download/v3.1.6/cosign-windows-amd64.exe) from the [official Sigstore release](https://github.com/sigstore/cosign/releases/tag/v3.1.6) into that folder. No installation or administrator rights are needed for verification.
3. Open PowerShell in the download folder. The following commands check the verifier's SHA-256 before using it to verify the installer.

```powershell
$exe = 'Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe'
$verifier = '.\cosign-windows-amd64.exe'
$expected = '0a5abb35f16b18266d6f3991cb69f8933c4449c1eafb475ae57bde554b273ddf'
if ((Get-FileHash -LiteralPath $verifier -Algorithm SHA256 -ErrorAction Stop).Hash -ne $expected) {
    throw 'Unexpected Cosign download. Stop here.'
}
& $verifier verify-blob --bundle "$exe.sigstore.json" `
  --certificate-identity 'https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/.github/workflows/sigstore.yml@refs/heads/main' `
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' `
  --certificate-github-workflow-sha '14a5b3b4c331cd5419faa62bb7c3e40cf86e7f6f' $exe
if ($LASTEXITCODE -ne 0) { throw 'Verification failed. Do not run setup.' }
```

Look for `Verified OK`. If verification fails, stop and check the download source, filenames and Cosign version. Keep Windows security protections enabled.

The [SHA-256 file](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-setup.exe.sha256) is also available for checking download integrity. Cosign verifies both the file contents and the signing identity.

## Scope

The [signing workflow](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/blob/14a5b3b4c331cd5419faa62bb7c3e40cf86e7f6f/.github/workflows/sigstore.yml) downloads the existing setup from a fixed GitHub release asset and checks its pinned SHA-256 before signing. The separate bundle contains the signature, a short-lived certificate, a timestamp and a transparency log inclusion proof. The workflow signs the released bytes. For source and build details, see the [installer source](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/tree/0389af9427fc7ec6e696f0e952368063a760513c/installer) and the [independent payload comparison](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/runs/49804088215).

The signature covers the complete installer, including the embedded MCP package derived from [FaintGhost/go-dialux-mcp](https://github.com/FaintGhost/go-dialux-mcp). The standalone portable ZIP, individual programs and separately downloaded prerequisites are outside the scope of this signature. Setup checks the size and SHA-256 of each prerequisite before running it.

## Responsibilities

The designated committer, reviewer and release approver is [@wasssimrhorba-tech](https://github.com/wasssimrhorba-tech). Changes from other contributors require maintainer review. The maintainer starts signing manually on `main`. The signing job uses a short-lived GitHub Actions identity and has no release write permission. The [Windows integration test](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/runs/49840021314) runs separately against the same pinned EXE. Publication requires a successful signature check and tests on both a clean Windows runner and a graphics-capable desktop with DIALux.

The optional [SignPath workflow](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/workflows/signpath.yml) is reserved for future Authenticode signing. SignPath Foundation has not signed this release. That workflow requires project approval, multi-factor authentication for GitHub and SignPath, and manual approval of each signing request. A different EXE requires a new signature bundle and checksum.

## Privacy policy

The MCP reads the local project files specified for the requested operation. It communicates with the configured client over standard input and output. That client may send prompts, file contents or tool results to its service provider. Review client settings before working with confidential projects.

Running online setup checks for installed software. It requests missing packages from Microsoft, GitHub, DIAL and the Open Design Alliance over HTTPS. The download services and their delivery networks receive ordinary request data such as the IP address and requested filename. The setup download code does not upload drawings or project files. Pass `--offline` to disable prerequisite downloads or `--skip-oda` to omit ODA. Windows and vendor programs may contact their own services independently.

Setup installs the MCP for the current user, registers it in Codex and may add the CLI directory to the user PATH. It creates a local backup before changing an existing configuration. Keep configuration backups private. [Removal instructions](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/tree/main/installer#removal-and-automation) explain which files remain.

Vendor privacy notices are available from [Microsoft](https://privacy.microsoft.com/privacystatement), [GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement), [OpenAI](https://openai.com/policies/privacy-policy/), [DIALux](https://www.dialux.com/en-GB/dialux-data-privacy-statement) and the [Open Design Alliance](https://www.opendesign.com/privacy).

# Code signing policy

## Verify the installer

**Download [the one-click Windows installer](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe) and open it.** The launcher verifies the embedded setup automatically before starting installation. No Cosign installation, PowerShell commands or additional files are required. A failed check stops setup before it downloads dependencies, installs the MCP or changes Codex.

Windows may still show an unknown publisher or a SmartScreen warning. Sigstore verification does not provide Windows Authenticode trust. Keep Windows protections enabled and obtain the launcher from the [official GitHub release](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/tag/v0.1.0-preview.4).

### What the launcher checks

The [launcher source](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/tree/039d24aa95cf76a660313fd45f63332f37223c3e/installer/verified) uses [sigstore-go](https://github.com/sigstore/sigstore-go/releases/tag/v1.4.2) to check the exact preview 4 setup EXE against its signature. The verification runs locally with a pinned snapshot of the [Sigstore trust root](https://tuf-repo-cdn.sigstore.dev/targets/6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66.trusted_root.json). It uses no live network lookup and installs no certificates.

The checks cover the signed bytes, the GitHub Actions issuer, the exact [signing workflow and revision](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/blob/14a5b3b4c331cd5419faa62bb7c3e40cf86e7f6f/.github/workflows/sigstore.yml), the signing timestamp, certificate transparency and Rekor log evidence. The launcher checks the extracted file again and prevents it from being modified during execution. The setup program checks the size and SHA-256 of any prerequisite downloads.

### Optional independent check of the launcher

The built-in check protects the setup inside the launcher. A replacement launcher could skip its own checks. To authenticate the downloaded launcher itself before running any of its code, verify its separate signature with a trusted external tool. This step is optional for installation.

1. Download the [launcher](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe) and the [matching signature](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe.sigstore.json) into one directory.
2. If needed, put the official [Cosign 3.1.6 Windows x64 executable](https://github.com/sigstore/cosign/releases/download/v3.1.6/cosign-windows-amd64.exe) in that directory. The example checks its hash before use.
3. From that directory, the following PowerShell commands verify the launcher against its exact build and signing workflow.

```powershell
$exe = 'Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe'
$verifier = '.\cosign-windows-amd64.exe'
$expected = '0a5abb35f16b18266d6f3991cb69f8933c4449c1eafb475ae57bde554b273ddf'
if ((Get-FileHash -LiteralPath $verifier -Algorithm SHA256 -ErrorAction Stop).Hash -ne $expected) {
    throw 'Unexpected Cosign download. Stop here.'
}
& $verifier verify-blob --bundle "$exe.sigstore.json" `
  --certificate-identity 'https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/.github/workflows/verified-setup.yml@refs/heads/main' `
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' `
  --certificate-github-workflow-sha '039d24aa95cf76a660313fd45f63332f37223c3e' $exe
if ($LASTEXITCODE -ne 0) { throw 'Verification failed. Do not run setup.' }
```

Expect `Verified OK`. If verification fails, stop and confirm the download source and filenames. The [launcher checksum](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe.sha256) and [third-party notices](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/releases/download/v0.1.0-preview.4/Wassim_Dialux_MCP-v0.1.0-preview.4-windows-x64-verified-setup.exe.notices.txt) are also available.

## Scope

The [release workflow](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/runs/49843467454) builds the launcher, compares the build with the independently supplied SHA-256 and signs it in a separate job. A clean Windows runner tests the same EXE on its own. The [original standalone setup](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/blob/6a8a89531a08dbdb36276c4a7c20ae5a9f1b55fc/CODE_SIGNING.md#verify-the-installer) remains available for existing links. That older EXE requires separate verification.

The signed installer includes the MCP package derived from [FaintGhost/go-dialux-mcp](https://github.com/FaintGhost/go-dialux-mcp). The standalone portable ZIP, individual programs and separately downloaded prerequisites are outside the scope of the launcher signature. The [payload comparison](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/runs/49804088215) checks the embedded package against its source.

## Responsibilities

The designated committer, reviewer and release approver is [@wasssimrhorba-tech](https://github.com/wasssimrhorba-tech). Changes from other contributors require maintainer review. The maintainer starts signing manually on `main`. The signing job uses a short-lived GitHub Actions identity and has no release write permission. Publication requires signature checks and successful tests on both a clean Windows runner and a graphics-capable desktop with DIALux.

The optional [SignPath workflow](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/workflows/signpath.yml) is reserved for future Authenticode signing. SignPath Foundation has not signed this release. That workflow requires project approval, multi-factor authentication for GitHub and SignPath, and manual approval of each signing request. A different EXE requires a new signature bundle and checksum.

## Privacy policy

The MCP reads the local project files specified for the requested operation. It communicates with the configured client over standard input and output. That client may send prompts, file contents or tool results to its service provider. Review client settings before working with confidential projects.

Running online setup checks for installed software. It requests missing packages from Microsoft, GitHub, DIAL and the Open Design Alliance over HTTPS. The download services and their delivery networks receive ordinary request data such as the IP address and requested filename. The setup download code does not upload drawings or project files. Pass `--offline` to disable prerequisite downloads or `--skip-oda` to omit ODA. Windows and vendor programs may contact their own services independently.

Setup installs the MCP for the current user, registers it in Codex and may add the CLI directory to the user PATH. It creates a local backup before changing an existing configuration. Keep configuration backups private. [Removal instructions](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/tree/main/installer#removal-and-automation) explain which files remain.

Vendor privacy notices are available from [Microsoft](https://privacy.microsoft.com/privacystatement), [GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement), [OpenAI](https://openai.com/policies/privacy-policy/), [DIALux](https://www.dialux.com/en-GB/dialux-data-privacy-statement) and the [Open Design Alliance](https://www.opendesign.com/privacy).

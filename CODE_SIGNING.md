# Code signing policy

**The current Windows preview 4 installer is unsigned.** We are applying for SignPath Foundation approval. The Foundation has not yet approved the project or signed a release.

## Scope

The proposed signature covers only the Windows setup executable built in this repository. If approved, signed releases will carry the attribution “Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).”

The installer contains the open-source MCP package, which builds on [FaintGhost/go-dialux-mcp](https://github.com/FaintGhost/go-dialux-mcp). A signature on the installer covers the package as a whole. The bundled programs remain individually unsigned. Third-party installers are downloaded from the respective publishers and keep their own signatures.

## Responsibilities

The designated committer, reviewer and release approver is [@wasssimrhorba-tech](https://github.com/wasssimrhorba-tech). Changes from other contributors require maintainer review. Each signing request must receive manual approval. Maintainers must use multi-factor authentication for GitHub and SignPath.

The [GitHub workflow](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/actions/workflows/signpath.yml) builds the installer on a GitHub-hosted Windows runner and checks the embedded package against the tagged source. Before publishing a signed installer, the maintainer must verify the publisher, timestamp and unchanged contents, then test the signed file on a fresh Windows installation and on a desktop with DIALux.

## Privacy policy

The MCP reads the local project files specified for the requested operation. It communicates with the configured client over standard input and output. That client may send prompts, file contents or tool results to its service provider. Review client settings before working with confidential projects.

Running online setup checks for installed software. It requests missing packages from Microsoft, GitHub, DIAL and the Open Design Alliance over HTTPS. The download services and their delivery networks receive ordinary request data such as the IP address and requested filename. The setup download code does not upload drawings or project files. Pass `--offline` to disable prerequisite downloads or `--skip-oda` to omit ODA. Windows and vendor programs may contact their own services independently.

Setup installs the MCP for the current user, registers it in Codex and may add the CLI directory to the user PATH. It creates a local backup before changing an existing configuration. Keep configuration backups private. [Removal instructions](https://github.com/wasssimrhorba-tech/Wassim_Dialux_MCP/tree/main/installer#removal-and-automation) explain which files remain.

Vendor privacy notices are available from [Microsoft](https://privacy.microsoft.com/privacystatement), [GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement), [OpenAI](https://openai.com/policies/privacy-policy/), [DIALux](https://www.dialux.com/en-GB/dialux-data-privacy-statement) and the [Open Design Alliance](https://www.opendesign.com/privacy).

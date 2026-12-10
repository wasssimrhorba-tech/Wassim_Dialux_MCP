# DIALux evo autonomy reference

| Task | Entry point |
| --- | --- |
| Run an inventory, new design, calculation, optimization, or release | [Stage workflow and audit](workflow.md) |
| Establish geometry, photometry and approval evidence | [Engineering validation rules](engineering.md) |
| Choose a tool, qualify a build, or recover from failure | [Runtime architecture and recovery](runtime.md) |
| Confirm a standards family or find vendor training | [Source catalog and research provenance](sources.md) |
| Compare the native automation with a manual reference case | [Regression and benchmark procedure](verification.md) |

The operational references combine upstream documentation, published technical sources and tests against the installed evo 14.1 application. The [pinned runtime evidence](compatibility.json) identifies the qualified build and the limits of current support.

For machine consumption use the live MCP schema and the [versioned project brief schema](../../internal/autonomy/schemas/project-brief.schema.json). See the [synthetic calculation-ready example](../../internal/autonomy/testdata/ready-for-calculation.json) for request structure. The example is only for testing and must not be reused as design evidence.

The [machine-readable workflow map](workflows.json) records stage dependencies, tool roles, exit evidence, reuse conditions and recovery. The [capability registry](capabilities.json), [compatibility policy](compatibility.json), [source catalog](sources.json), and [runtime contract baseline](mcp-contract.baseline.json) record tool coverage and version/provenance boundaries. The runtime probe and native tests have separate verification scopes.

Use the [audit event](schemas/audit-event.schema.json) and [QA run](schemas/qa-run.schema.json) schemas for evidence from verified runs. These schemas specify the recorded data. The MCP does not silently collect or publish audit logs.

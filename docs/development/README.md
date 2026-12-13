# Develop Loomspan

The intended workflow is to [deploy Full Cloud locally](../deployment/local.md), then build changes, update that installation, test the behavior, and inspect failures.

Start with the [companion prompt](../deployment/local.md#ask-your-companion-to-prepare-the-cluster) or follow the [shared Ubuntu setup](../deployment/local.md#1-prepare-your-host). Run the K3s and Full Cloud steps in Bash. On WSL2, use PowerShell for Windows host integration, including current-user HTTPS trust.

On Ubuntu under WSL2 we verified the Linux source build, image import, installation and startup through the Console sign-in page. Sign-in and MCP consent, publication and invocation, the edit/build/redeploy loop and native Ubuntu validation are pending.

For a source installation, [build and test in Linux](linux-build.md), import both images into K3s and run installer preflight. After preparation, use the [installation prompt](../deployment/local.md#ask-your-companion-to-install-full-cloud) or [initialize from Bash](../deployment/local.md#initialize-from-a-linux-source-build). The [Platform README](../../platform/README.md) covers build prerequisites, automated tests and standalone Console hot reload.

## Planned guides

For current guidance, read [product intent](../product-intent.md) and [verification follow-up](verification-follow-up.md). The latter includes installed-environment, companion, variable-conformance, and public-release checks carried forward from the implementation plans.

| Guide | Scope |
| --- | --- |
| Development loop | Deploy changes into the local cluster and repeat the edit/build/redeploy cycle. |
| Testing | Unit and integration tests, browser checks, REST and local MCP clients, and the boundary between daily smoke tests and deployment acceptance. |
| Debugging | Backend and engine logs, diagnostics, debugger workflows, and common development failures. |
| Standalone Console | The separate Console-only build, pairing, target connection, and frontend hot-reload workflow. |

These guides will be written from validated procedures. See the [documentation roadmap](../../ai/thoughts/future/documentation-roadmap.md) for the work sequence and completion criteria.

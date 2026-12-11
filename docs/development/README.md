# Develop Loomspan

The intended workflow is to [deploy Full Cloud locally](../deployment/local.md), then build changes, update that installation, test the behavior, and inspect failures.

Status: the local Full Cloud workflow is being planned. The existing [Platform README](../../platform/README.md) contains current build prerequisites, canonical build commands, automated testing, and standalone Console hot reload. Console-only development is distinct from running Full Cloud.

## Planned guides

For current guidance, read [product intent](../product-intent.md) and [verification follow-up](verification-follow-up.md). The latter includes installed-environment, companion, variable-conformance, and public-release checks carried forward from the implementation plans.

| Guide | Scope |
| --- | --- |
| Build and run | Prepare source inputs and toolchains, build workload images, deploy changes into the local cluster, and repeat the edit/build/redeploy cycle. |
| Testing | Unit and integration tests, browser checks, REST and local MCP clients, and the boundary between daily smoke tests and deployment acceptance. |
| Debugging | Backend and engine logs, diagnostics, debugger workflows, and common development failures. |
| Standalone Console | The separate Console-only build, pairing, target connection, and frontend hot-reload workflow. |

These guides will be written from validated procedures. See the [documentation roadmap](../../ai/thoughts/future/documentation-roadmap.md) for the work sequence and completion criteria.

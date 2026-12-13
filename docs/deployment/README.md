# Deploy Full Cloud

Deployment documentation covers getting a working installation and verifying it, whether the operator is a developer or a deployer.

| Environment | Documentation status |
| --- | --- |
| Development machine | [Prepare Ubuntu](local.md#ask-your-companion-to-prepare-the-cluster) and [install Full Cloud](local.md#ask-your-companion-to-install-full-cloud) with a companion or Bash. Verified through the sign-in page on single-node WSL2. Native Ubuntu validation is pending. |
| Internal network | Planned. Environment provisioning and internally operated dependencies are not yet documented end to end. |
| Cloud provider | Planned. Provider-specific provisioning guides will be added after the shared installation path is established. |

For an already prepared cluster, use the [K3s runbook](../runbook-k3s.md) and [Supabase runbook](../runbook-supabase.md).

## Planned shared procedures

After local validation, extract shared prerequisites, installation, authentication, and verification into this directory. Environment guides will explain how to provide the infrastructure and then reuse those procedures. Keep the existing runbooks and their installer-bundle references working throughout the transition.

See the [documentation roadmap](../../ai/thoughts/future/documentation-roadmap.md) for the sequence and validation gates. Once your installation is running, continue with [development](../development/README.md) if you are changing Loomspan itself.

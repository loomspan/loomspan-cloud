# Loomspan documentation

Start with the task you want to accomplish:

- [Deploy Full Cloud](deployment/README.md): install and verify an environment.
- [Develop Loomspan](development/README.md): build, change, test, and debug the code.
- [Prepare a publication pack](publication-packs.md): package an application's skills and portable configuration.
- [Product intent](product-intent.md): lasting decisions and deliberate tradeoffs.

A developer running Full Cloud locally follows both paths: first establish a working installation, then use the development workflow.

## Available today

- [K3s runbook](runbook-k3s.md): install Full Cloud into an existing cluster with the required infrastructure.
- [Supabase runbook](runbook-supabase.md): configure hosted authentication and PostgreSQL.
- [Platform README](../platform/README.md): build prerequisites, automated tests, and standalone Console development.

The existing runbooks remain the installation references and are included in installer bundles. They do not provide a complete development-machine setup.

Detailed API and internal implementation specifications are not maintained here. Use code, schemas, and tests for those details. [Verification follow-up](development/verification-follow-up.md) retains useful installed-environment and release checks without the old phase and ticket structure.

## Planned documentation

The first milestone is a validated local Full Cloud deployment and development workflow. WSL2 is a candidate, not yet a verified deployment environment. Internal-network and cloud-provider setup guides will follow later.

See the [documentation roadmap and local validation plan](../ai/thoughts/future/documentation-roadmap.md) for scope, evidence requirements, and the implementation sequence.

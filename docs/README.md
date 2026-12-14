# Loomspan documentation

Start with the task you want to accomplish:

- [Deploy Full Cloud](deployment/README.md): install and verify an environment.
- [Develop Loomspan](development/README.md): build, change, test, and debug the code.
- [Prepare a publication pack](publication-packs.md): package an application's skills and portable configuration.
- [Product intent](product-intent.md): lasting decisions and deliberate tradeoffs.

A developer running Full Cloud locally follows both paths: first establish a working installation, then use the development workflow.

## Prepare a skill request

Select the application and open **Documentation**. Caller access is enough to read it. In **Skills**, check the published name, skill roles and required input fields. Copy a signed-in example when available and replace the example values with your arguments. Copying a request does not run it.

Use **API Reference** for authentication, uploads and responses. Use **Raw OpenAPI** to inspect constraints or download the original document. After a publication, choose **Refresh documentation** and check the version before reusing a request.

## Available today

- [K3s runbook](runbook-k3s.md): install Full Cloud into an existing cluster with the required infrastructure.
- [Supabase runbook](runbook-supabase.md): configure hosted authentication and PostgreSQL.
- [Platform README](../platform/README.md): build prerequisites, automated tests, and standalone Console development.

The existing runbooks remain the installation references and are included in installer bundles. They do not provide a complete development-machine setup.

Detailed API and internal implementation specifications are not maintained here. Use code, schemas, and tests for those details. [Verification follow-up](development/verification-follow-up.md) retains useful installed-environment and release checks without the old phase and ticket structure.

## Planned documentation

The first milestone is a validated local Full Cloud deployment and development workflow. WSL2 is a candidate, not yet a verified deployment environment. Internal-network and cloud-provider setup guides will follow later.

See the [documentation roadmap and local validation plan](../ai/thoughts/future/documentation-roadmap.md) for scope, evidence requirements, and the implementation sequence.

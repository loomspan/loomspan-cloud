# Run Full Cloud on a development machine

Status: outline only. Windows/WSL2 has not yet been validated for the required Full Cloud infrastructure. This page is not an executable setup guide.

Follow the [local validation plan](../../ai/thoughts/future/documentation-roadmap.md#local-environment-validation-plan) before expanding this outline. If WSL2 cannot reliably support the required infrastructure, evaluate a Linux VM on the development machine and record the decision.

## 1. Prepare your host

Provide separate Windows/WSL2 and native Linux entry paths, with tested versions, resource requirements, filesystem placement, and host networking configuration. Publish support claims only for environments actually verified. If Windows requires a Linux VM, document that entry path instead.

## 2. Prepare the Linux environment

Document the shared prerequisites: K3s, storage, ingress, certificate issuance, hostname and trust configuration, and authentication/database dependencies. Explicitly identify services hosted outside the development machine and required network access.

## 3. Install and verify Full Cloud

Document one shared installation procedure, followed by sign-in, application publication, invocation, and diagnostics through the applicable browser, REST, and MCP interfaces. Link to the development workflow for builds, updates, and tests.

## 4. Host-specific troubleshooting

Document verified differences where they occur, including Windows-to-WSL connectivity, hostname resolution, certificate trust, resource allocation, and storage prerequisites. Include symptoms, diagnostic commands, and tested remedies.

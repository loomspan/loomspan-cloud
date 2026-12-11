# Deployment and development documentation roadmap

Status: planned; local environment validation has not started. No WSL2 compatibility or resource sizing has been established by this document.

## Goal and audience

A developer should be able to start with a fresh supported machine, run Full Cloud, change the code, and verify the change using only the documented instructions.

Treat developers as deployers when establishing their local environment. Separate deployment tasks (install and verify) from development tasks (build, change, test, and debug). Later, internal-network and cloud-provider operators will reuse the same shared installation procedures.

## Governing contracts

- [Deployment intent](../../../docs/product-intent.md#deployment-and-durable-state) retains K3s across environments, one HTTPS hostname, authenticated internal engine access, encrypted Longhorn storage, and hosted or operator-managed authentication/database options. Local deployment need not use the literal `localhost` hostname or be entirely self-hosted. Do not silently substitute a different storage architecture to make local setup pass.
- [Interface intent](../../../docs/product-intent.md#product-and-interface-boundaries) governs browser, REST, and MCP verification, including the V1 REST/MCP invocation and later browser playground distinction.
- [Verification ownership](../../../docs/development/verification-follow-up.md#application-and-companion-workflow) assigns local signed-token fixtures and MCP clients to this repository; live AI companion testing belongs to `loomspan-cloud-test-suite`.
- [Publication intent](../../../docs/product-intent.md#publication-and-execution) preserves Restart using the current ZIP and version. Publish an application before testing application Restart.

Use the current [cluster prerequisites](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) as the implementation baseline. This plan does not change those requirements.

## Documentation structure

```text
docs/
  README.md
  deployment/
    README.md
    local.md
    prerequisites.md       # Future shared requirements
    installation.md        # Future shared installation procedure
    authentication.md      # Future authentication setup
    verification.md        # Future installation verification
  development/
    README.md
    build-and-run.md        # Future contributor workflow
    testing.md             # Future test selection and execution
    debugging.md           # Future diagnostics and debugging
    standalone-console.md  # Future Console-only workflow
```

Create shared procedure pages when there is validated content to put in them. The deployment index reserves internal-network and cloud-provider paths without creating empty provider directories or implying support has been tested.

Keep `docs/runbook-k3s.md` and `docs/runbook-supabase.md` in place during this first milestone. Installer packaging explicitly includes those paths. Any later move must update links, bundle contents, and relevant packaging checks together.

## Local environment validation plan

Start with Windows/WSL2. Record commands and observations as working evidence; do not present experimental commands as supported setup instructions. Validate infrastructure before spending time on application setup.

### 1. Record the candidate and dependencies

- Record Windows, WSL, Linux distribution/kernel, architecture, and tool versions; available CPU, memory, and disk; filesystem placement; and the chosen cluster topology.
- Identify the exact K3s, ingress, storage, and cert-manager versions and settings being tested. Determine required Linux services, packages, kernel capabilities, and resource allocation.
- Record the authentication/database arrangement and all hosted dependencies. A dedicated hosted Supabase project is the proposed first rehearsal path because a runbook already exists; confirm availability before dependent work. Record email delivery, endpoint access, and any costs or account provisioning needed.
- Define the local HTTPS hostname, Windows/Linux resolution, certificate issuance and trust, ingress reachability, and registry access from the actual cluster nodes.

Exit evidence: a reproducible candidate configuration with explicit dependencies and unresolved choices. Surface any consequential choice that the contracts do not determine before treating it as settled.

### 2. Prove infrastructure viability

- Install and start K3s with the required ingress and NetworkPolicy behavior. Verify Windows browser access as well as Linux command-line access.
- Verify cert-manager issuance and trust for the required DNS/URI SANs and client/server usages.
- Prove Longhorn CSI provisioning, encrypted RWO and RWX mounts, NFS connectivity, required kernel facilities, and successful volume reattachment after workload restarts.
- Exercise the existing shared storage visibility, atomic rename, and locking probes. Cross-node locking requires two distinct eligible nodes; a single-node result cannot establish it. Record the topology needed for that check and any pending acceptance separately.
- Record measured resource consumption and failures. Do not infer native Linux support solely from a WSL2 pass.

Exit evidence: results for each prerequisite, with blockers and reproducible fixes. If WSL2 cannot meet the required infrastructure reliably, evaluate a Linux VM on the development machine. A relaxed product requirement needs an explicit contract decision, not an undocumented workaround.

### 3. Install and exercise Full Cloud

- Build or select a pinned candidate and deploy it using the existing installer and runbooks. Record source revision, images, configuration shape, and commands without credentials.
- Verify readiness, backend-to-engine discovery and authenticated connectivity, persistent mounts, and ingress behavior.
- Sign in, create an application, stage and validate a pack, publish it, invoke it, and inspect diagnostics. Check the browser, REST, and MCP paths under the interface contract; cite explicit release deferrals where applicable.
- Use local MCP clients and fixtures for repository-owned checks. Track live AI companion acceptance separately with its owning test-suite repository.

Exit evidence: a small repeatable smoke procedure with expected results and an interface coverage record. Every unchecked item remains explicitly pending.

### 4. Prove persistence and the development loop

- Make a source change, build updated images, deploy them, and verify the changed behavior. Record iteration time and any manual steps.
- Exercise application Restart after first publication, workload replacement, and WSL/host restart. Confirm stored configuration, publications, traces, and histories remain usable as required.
- Verify logs and practical debugging access. Distinguish tested workflows from proposed hot reload or debugger features.
- Document a scoped reset of disposable development data and a clean reinstall. Specify what is preserved and what is deleted.
- Repeat setup from a fresh disposable environment using the recorded steps.

Exit evidence: reproducible first setup, edit/build/redeploy, restart, and reset procedures, with measured resource guidance.

### Evidence and decision record

For each check, record the date, exact candidate versions/topology, commands, expected and observed result, pass/fail/pending status, and evidence location. Exclude secrets and credential-bearing dumps; follow the existing storage evidence guidance.

Conclude with a WSL2 recommendation, blockers or limitations, and the next environment to evaluate if needed. Keep daily single-machine smoke verification distinct from full multi-node deployment acceptance. A deferred check is not a pass; qualify the recommendation accordingly.

## Implementation sequence after validation

1. **Define and validate the local environment.** Start with Windows/WSL2. Establish resource requirements, cluster setup, storage, local hostname/TLS, and the authentication/database arrangement. Explicitly identify hosted dependencies. Complete the validation plan above before writing executable setup instructions.
2. **Write the complete first-run path.** Cover a fresh machine through installation, sign-in, application publication, invocation, and diagnostics, including browser, REST, and MCP verification under the governing contracts.
3. **Document the development loop.** Build from source, make a change, redeploy it, run relevant tests, inspect failures, and reset disposable development data.
4. **Extract shared deployment procedures.** Adapt the existing K3s and Supabase runbooks into shared pages while preserving working links and installer-bundle references. Keep one authoritative procedure for each shared task.
5. **Add other deployment environments later.** Internal-network and cloud-provider guides supply infrastructure-specific preparation and reuse shared installation and verification. Add Amazon, Google, Azure, Oracle, or other provider instructions only when their procedures can be validated.

## Local guide shape

Expand [deployment/local.md](../../../docs/deployment/local.md) using this agreed structure:

1. **Prepare your host:** Windows/WSL2 or native Linux, with support claims tied to actual validation; substitute the validated VM path if necessary.
2. **Prepare the Linux environment:** shared prerequisites.
3. **Install and verify Full Cloud:** shared procedure.
4. **Host-specific troubleshooting:** only where needed.

Use one guide with host-specific entry paths rather than duplicate complete installation guides. Validate native Linux independently before describing its entry path as tested.

## Completion criteria for the first documentation milestone

- A fresh supported development machine can reach a working Full Cloud installation using the guide.
- A developer can change, rebuild, redeploy, test, and diagnose that installation using documented steps.
- Dependencies, tested versions, resource requirements, persistence, and reset behavior are explicit.
- Verification covers browser, REST, and MCP with contract-governed deferrals and outstanding deployment acceptance clearly identified.
- Existing runbook links and installer packaging remain valid; planned internal-network and provider coverage is clearly distinguished from available guidance.

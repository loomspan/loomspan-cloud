# Outbound network protections implementation plan

## Overview

- Ticket: `ai/thoughts/tickets/2026-12-16-outbound-network-protections.md`
- Research: `ai/thoughts/research/2026-12-16-outbound-network-protections.md` including the December 18 follow-up
- Outcome: every Full Cloud engine starts with independent isolation and can use public IPv4 services. Every deployment operation that could start work verifies this first.

## Current State

Under `platform/deploy/k3s/` (relative paths below), `manifests/identity.yaml` permits all TCP/UDP destinations except 2049. `initialize.go` installs this policy before share exposure. Its `initializePreflight` is shared with Reconcile and Recover, but `checkEnginePolicies` inspects only engine objects. `deploy.go` checks the installed spec again in `planRuntime`. Prepare provisions namespaces alone. Check explicitly leaves enforcement unverified. `manifests/engine.yaml` uses restricted execution, implicit networking and local snapshot readiness. `execution-engine/Dockerfile` directly starts Java. The pinned starter runs inside the process holding Console and TLS credentials. `platform/internal/cloudbackend/retention_client.go` opens a fresh connection per exchange without a dial retry.

## Desired End State

Gates 1–2 apply to actual sockets, including private answers, local addresses and IPv6. Gate 3 preserves authorized platform traffic, public calls under external authorization, authenticated local readiness, mounted traces and retention. Gates 4–5 require vetted code with network-free initialization and mandatory sandbox setup independent of policy convergence. Gate 6 requires verified placement, reversible maintenance and fail-closed installer operations, including local installations with a loopback client hostname. See the matrix below.

## Scope

### In scope

- The K3s deployment, both Linux node architectures, engine image, enabled extension review, retention connection establishment, installer, bundles, tests and operating instructions.
- Keep all six release gates open pending designated evidence. No configured environment is authorized for this run.

### Out of scope

- Legacy state migration, arbitrary extension code, Framework topology changes, new providers, provider-specific release tests, dedicated networking infrastructure, drift repair, existing session revocation and alternate readiness. Preserve pre-existing file modes and unrelated edits.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply `docs/product-intent.md` and the ticket's development baseline.

## Impact and Risk Analysis

- A Ready pod, successful authentication failure or policy object cannot prove isolation. The lab observed a successful first invocation during controller loss. A pod-local hook covers self and local listeners before host translation. An unrestricted public address translated internally could evade it.
- Trust the administrator and networking stack. Require an inventory of node aliases, private routes including globally numbered ones, Service ranges, external IPs and DNAT. Exclude internal mappings at their original addresses. Reserve the exact public HTTPS tuple only where it leads exclusively to public Traefik ingress. Require administrator control of Service mappings, routing, labels, workload mutations and runtime configuration. Reject conflicting or unverified topology. Recheck before changes become routable. A confirmed bypass requires stopping the affected gate and discussing the smallest fix.
- Firewall revision changes affect future sandboxes immediately. Serialize maintenance, exclude changing nodes before modification and stop affected work before reducing protection. Never couple rule digests to bootstrap, keys or volume identities.

## Implementation Approach

Use the ticket's chained Flannel helper and unprivileged launch check. Policy alone missed self, local nodes and cold starts. Node-wide filtering disrupted legitimate shared-node traffic. Generate one deterministic installation-wide rule input from the union of eligible node inventories, verified locally on every node. Keep a versioned administrator-owned network profile separate from application configuration. Use the same normalized data for policy, node preparation and installer comparison. Separate the probe target settings from bytes determining the firewall revision. Paths beginning with platform/, execution-engine/ or docs/ are repository-relative.

## Phase 1: Build and package trusted node setup

### Changes

- [x] `platform/internal/engineguard/profile.go` and `rules.go` (new) — strictly parse IPv4 prefixes, DNS Service, optional public ingress tuple, private translations and cluster/node inventory. Reject ambiguous exceptions, unsupported families and absent required inputs. Canonicalize and hash versioned rules. In inet OUTPUT default drop, constrain replies to legitimate tracked IPv4 reply traffic, reject IPv6, permit TCP 127.0.0.1:8443 only on lo and approved DNS TCP/UDP 53. Deny self/local, 2049, special-use, metadata, infrastructure and operator exclusions before general public TCP/UDP. Order the verified public ingress exception before matching node exclusions, never over loopback or private addresses.
- [x] `platform/cmd/loomspan-guard/main.go` and `platform/internal/engineguard/cni_linux.go` (new) — separate root administration from CNI dispatch. Bind ADD to trusted runtime config, exact parsed Kubernetes namespace, sandbox identity and expected interface/address from chained result. Pin a root-controlled network namespace handle, reject host, unsafe paths, mismatches and untrusted command inputs. Use absolute trusted tools and fixed arguments, apply atomically, verify chain and set lo alias digest last. Fail closed. Preserve CNI result, support version negotiation, CHECK and idempotent DEL without entering missing namespaces.
- [x] `platform/internal/engineguard/prepare_linux.go` (new) — validate root, architecture, trusted artifact checksums, dependencies and local addresses/routes against profile. Stage root-owned files with safe parents, serialize writes, preserve backups, refuse unknown ownership or template/handler conflicts. Append helper to current Flannel chain in isolated handler directory. Extend K3s template without altering unrelated settings. Report restart, drift and retry instructions.
- [x] `platform/internal/buildtool/installer_bundles.go` — include independently versioned helper, integrity data, profile example and operating instructions in each matching architecture archive. Update `installerPayload`, archive checks and `platform/internal/buildtool/installer_bundles_test.go`. Add `platform/internal/engineguard/guard_test.go` for generation, unsafe inputs, failures and staged reruns.

### Automated verification

- [x] `cd platform && go test ./internal/engineguard ./cmd/loomspan-guard ./internal/buildtool` — safe fixtures prove deterministic rules, failure handling and both payloads.

### Optional developer checks

- None. Actual privileged setup is a separate release qualification requirement.

## Phase 2: Enforce launch, policies and authorized traffic

### Changes

- [x] `execution-engine/src/main/docker/guard-launch.sh` (new), `execution-engine/Dockerfile` — require exact nonempty SHA-256 format and matching kernel alias, then exec the fixed Java command preserving arguments. Keep UID and snapshot script. Check production entrypoint in image verification. Distinguish explicit fixture Java invocations in `execution-engine/verify-image.sh` and `phase1-acceptance/verify.py` from protected startup. Provide no bypass flag.
- [x] `manifests/engine.yaml` — require RuntimeClass, verified-node selector bound to the profile revision, expected fingerprint and approved resolver. Preserve restricted settings. `deploy.go` and `rollout.go` — validate deployment, dry-run admission and actual running pod placement, image, launcher, security, DNS and revision. Reject command overrides and injected containers. Keep management workloads on default runtime.
- [x] `manifests/identity.yaml`, `manifests/engine-network-policy.yaml`, `initialize.go`, `deploy.go` — replace broad egress with public exclusions, existing port split, scoped DNS and verified public ingress handling. Account for post-DNAT CoreDNS and Traefik identities on K3s, while sandbox rules prohibit direct private connections. Retain backend 8443 ingress. Add management ingress default deny and exact namespace plus pod selectors for Traefik 8080 and retention 8081. Validate both namespaces against additive rules and drift. Apply before dependent workloads and preserve pre-share egress ordering. For planned policy changes require explicit administrator replacement with the freshly rendered target under stopped service, preserving NFS denial. Never auto-adopt unexpected drift.
- [x] `platform/internal/cloudbackend/retention_client.go` — bound TCP establishment retries in DialContext with cancellation and backoff inside existing request deadline. Keep TLS, redirect policy and single HTTP attempt. Cover in `platform/internal/cloudbackend/retention_client_test.go` (new).
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java` and sibling `TenantVertexPolicy.java` — audit pinned enabled clients, startup, SDK defaults and effective settings. Close any credential selection or initialization I/O path at its Cloud integration point. Keep customer credentials supported. Add lifecycle and credential fixtures in `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java` and `TenantVertexPolicyTest.java`. Extend `deployment_test.go` for runtime and policy admission.

### Automated verification

- [x] `cd platform && go test ./deploy/k3s ./internal/cloudbackend -run 'DeploymentGraph|Policy|Guard|Retention'` — exact allowed paths, launch restrictions and no replay.
- [x] `python3 execution-engine/build-pinned.py --framework-source ../loomspan-framework` — 80 tests passed and the embedded starter checksum matched. The offline Maven invocation lacked the Spring Boot parent in the default cache.

### Optional developer checks

- None.

## Phase 3: Gate installation and recovery

### Changes

- [x] `check.go`, `prepare.go`, `cli.go` — read-only prerequisite observations including RuntimeClass, node inventory and IP families, live checks explicitly unverified. Prepare restricted namespaces and validated cluster RuntimeClass as administrator. Use separate candidate inventory and protected eligibility label. Probe candidates by explicit placement before administrator promotion, then recheck every eligible node on each operation. Bind eligibility to node identity, prevent label reuse on replacements and exclude unverified workers. Restrict trusted label writes to administrators.
- [x] `initialize.go`, `reconcile.go`, `recover.go`, `network_preflight.go` (new) — carry validated network inputs into shared preflight. Check cluster Pod and Service families and actual address inventory, DNS, runtime and candidate consistency. Use short-lived restricted pods with immutable image, no credentials or volumes and exact admission checks following `inspectInvokeBudgets`. In `platform/cmd/loomspan-cloud/main.go` provide a dedicated probe mode before normal configuration or credential loading. Compare same-node default-runtime controls outside engine restrictions with guarded probes for reachable private TCP and 2049 fixtures, real approved DNS and independent public exchange. Validate fresh per-node results, revision, node UID and placement. Bound waits, clean by UID on all paths, reject stale or inconclusive data and identify node/path. Recheck inventory before mutation. No prompts, durable writes, drain or routing changes on failure.
- [x] `bootstrap_fixture_test.go`, `deployment_fixture_test.go`, `initialize_test.go`, `reconcile_test.go`, `recover_test.go` — simulate both probe roles, policy conflicts and multi-node results. Assert preservation on failure, no rollout for identical input and matching rollback.
- [x] `docs/runbook-k3s.md`, `platform/deploy/k3s/README.md`, `docs/development/verification-follow-up.md` — document verified distribution and host preparation, trusted permissions, topology inputs and controlled fixtures, public versus local ingress, failure diagnosis, node quarantine and requalification, maintenance, matching rollback and replacement-cluster recovery. Add executable qualification steps and record evidence gaps by gate. Update installer archive inputs for any new manifests.

### Automated verification

- [x] `cd platform && go test ./...` — broad regression including all three operation paths and bundle tests.
- [x] `git diff --check` — clean edits.

### Optional developer checks

- None for implementation. Designated installation tests below remain mandatory before release.

## Test Strategy

Follow the companion testing plan. Separate deterministic artifacts and simulated cluster checks from per-operation live preflight and broader designated release evidence.

## Acceptance-Criteria Traceability

| Gate | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| 1 | Rules and egress renderer | Denial matrix, controls and IPv6 |
| 2 | DNS and general public rules | Real DNS, public non-web TCP and non-DNS UDP |
| 3 | Ingress, unchanged readiness, bounded dial | Identity tests, callback parity, real mounts and CronJob |
| 4 | Central guard and extension review | Input, credential, redirect and translated receiver checks |
| 5 | Chained ADD and required launcher | Failure injection, lifecycle and controller outage |
| 6 | Bundles, placement, shared preflight | Installer preservation, live maintenance and recovery |

## Risks and Rollback/Recovery

Keep working pods intact on failed checks. For incompatible changes stop affected work, restore matching trusted files, Flannel configuration, policies and engine revision together, restart K3s where configuration changed, reprobe and recreate pods. A running pod retains its original rules. On replacement derive local rules anew before existing matched PostgreSQL, Longhorn and key restoration. Never remove protection as a recovery step.

## Implementation notes

The installer uses the administrator's versioned network profile independently of durable bootstrap inputs. The protected label carries 60 hex characters to fit Kubernetes label values. CNI and the launcher use the complete SHA-256. Candidate verification uses explicit placement and administrator promotion with a UID check. The probe's single-use termination message binds evidence to the created pod. An independent public HTTPS HEAD exchange checks connectivity. The administrator must verify host and upstream translation inventory before promotion. ServiceCIDR API access is required.

Reviewed the pinned beta.10 AiDriver and SpringAiProviderIntegration with PublicationService and TenantVertexPolicy. Existing Cloud checks already require effective Vertex service-account JSON before preparation. Explicit credential and network lifecycle regressions were added without changing those policies. The socket fixture covers the OpenAI path. Real receiver, other provider canaries, root setup and cluster evidence remain subject to designated release qualification.

Use render-egress only under stopped service to update the existing managed egress object in place. New node tools, probe inputs, operational assumptions and rollback procedures are documented in the runbook. The initial unrelated data-extension and ticket mode changes remain intact.

## References

Ticket and research above, `docs/product-intent.md`, `platform/deploy/k3s/README.md`, `execution-engine/src/main/docker/snapshot-readiness.sh` and the companion testing plan.

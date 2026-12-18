# Outbound network protections testing plan

## Change Summary

Use [the implementation plan](2026-12-16-outbound-network-protections.md), [ticket](../tickets/2026-12-16-outbound-network-protections.md) and [research follow-up](../research/2026-12-16-outbound-network-protections.md). No active design-lens guardrails. Test three distinct claims separately. Offline regression covers code and orchestration. Installer probes check minimum connectivity on each eligible node. Release qualification requires actual deployment evidence across all six gates.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Rules and translation | A public address forwards privately, or denial masks a dead target | Rule cases plus control and receiver observations |
| Root setup and launch | Wrong namespace, unsafe template, stale alias or skipped runtime | Isolated failure tests and live startup faults |
| Platform | Policy cuts off ingress, storage or retention, retries duplicate mutations | Exact selectors, counted exchanges and real workloads |
| Extensions | Early I/O or implicit platform credentials | Lifecycle counters, pinned client review and canaries |
| Operations | Unverified worker or failed preflight changes a deployment | UID-aware fixture snapshots and maintenance rehearsal |

## Existing Coverage and Environment Constraints

Use Ubuntu from the checkout root. Paths below starting with a bare Go filename are under `platform/deploy/k3s/`. Existing Go tests use fake kubectl via setupInitialize, object maps and admission edits. DeploymentGraph checks snapshot command and workloads. PolicyInspection tests mounted mission budgets. Neither proves packet filtering. InvocationCutoverTest uses JUnit, InvocationTestEngine, disposable TLS and a local HTTP planner. EngineClientIdentityTest covers scope, TenantVertexPolicyTest covers credential choices. Require Go module cache, Java 21 and matching Maven starter beta.10 and dependencies. Report missing dependencies and skipped integration tests separately. Use temp paths and synthetic keys only. Do not use ambient kubeconfig, root, Docker clusters, real providers or release endpoints in routine tests.

## Failing Test First

- Name: TestEngineEgressHasNoUnrestrictedDestination
- Type: Go manifest regression
- Location: `platform/deploy/k3s/initialize_test.go`
- Arrange/Act/Assert: call engineEgressManifest, require nonempty egress and a nonempty destination constraint on every allow. Reject an empty peer or unrestricted CIDR without exclusions. Extend with the fixture profile as rendering changes.
- Expected pre-fix failure: the sole allow has ports and no to field. Run before edits and retain the observed failure. Pair with semantic positive cases to prevent empty-policy false success.

## Tests to Add or Update

### 1. TestGuardRules and TestGuardSetup

- Type and location: Go table tests in `platform/internal/engineguard/guard_test.go`. Use temporary trees, fake host inventory, recorded tool calls and namespace handles. Never invoke real setns or nft here.
- Prove deterministic profile order, revision sensitivity, family validation, exact DNS and loopback, reply direction, self, metadata, special ranges, aliases, public ingress tuple, port 2049, translation conflicts and public high ports. Check emitted rule order and default drop.
- Reject malformed, duplicate or deceptive CNI namespace/arguments, host or mismatched namespaces, unexpected interfaces, unsafe ownership, links, changed checksums, missing tools and failed loads. Verify marker only after validation, CNI result propagation, CHECK and repeated DEL. Simulate interrupted writes, rerun, template preservation, handler collision and Flannel refresh.
- In `platform/internal/buildtool/installer_bundles_test.go` verify both Linux ELF targets, checksums, version independence, manifests and rejection of missing or substituted payloads.

### 2. TestGuardedRuntimeAdmission and launch fixture

- Type and location: Go installer cases in `platform/deploy/k3s/deployment_test.go` and `platform/deploy/k3s/installer_test.go`. Render with fixture images. Use isolated command doubles for launcher failures. Check packaged entrypoint and exact marker comparison without a production override.
- Assert engine-only selection, verified placement, digest, approved DNS, local readiness and restricted settings. Mutate dry-run and actual resources to remove runtime, change image/command, inject containers, change credentials or add privilege. Reject each. Verify missing, malformed, stale and empty fingerprints never execute Java. Prove matching startup in designated sandbox.
- Check exact management default deny, combined namespace and label selectors, direction, ports, DNS and public exclusions, both namespaces' additive rules and rejection of predecessor policy. Assert egress precedes share exposure.

### 3. TestRetentionDialRetry

- Type and location: Go transport tests in `platform/internal/cloudbackend/retention_client_test.go`. Simulate failed connects then success with a counted dialer and local TLS peer.
- Assert bounded attempts, cancellation and deadline. Count exactly one request after recovery. Verify no replay on TLS error, redirect, HTTP failure or disconnect after request receipt. Retain existing peer identity checks.

### 4. publicationAndRestoreDeferCustomerIO

- Type and location: JUnit in `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java` and sibling `TenantVertexPolicyTest.java`. Reuse authorizedFixture and local planner. Count socket accepts as well as requests during construction, validation, publication and fresh-engine re-publication. Expect zero until invocation, then a witnessed request. Exercise invalid and variable-resolved settings.
- Review every enabled extension and SDK's credential resolution. Use disposable canaries for ambient environment, mounted key paths and Console identity. Reject attempts to reference platform material or fall back to defaults. Verify only application-provided credentials reach controlled endpoints. Include lifecycle hooks and connection pools. Reuse EngineClientIdentityTest for local snapshot scope.

### 5. TestGuardPreflight

- Type and location: Go fake kubectl cases in `platform/deploy/k3s/initialize_test.go`, `platform/deploy/k3s/reconcile_test.go`, `platform/deploy/k3s/recover_test.go` and `platform/deploy/k3s/cli_test.go`. Test probe logic against local doubles in `platform/cmd/loomspan-cloud/main_test.go`.
- Check read-only reporting, restricted Prepare and RuntimeClass conflicts. Exercise single and multiple nodes, no eligible node, Ready but unprepared worker, replaced UID, label change, mixed revisions, dual-stack, IPv6-only and incomplete inventory. Require successful guarded and control results for every eligible node even when the client hostname is local-only.
- Inject absent runtime, wrong fingerprint, stale result, timeout, unreachable private or NFS control, guarded success to either, DNS failure and public failure separately. Require node and check diagnostics, bounded cleanup by UID, no removal of foreign objects and no credential-bearing probes. Compare prompt count, mutation log and stored resources before/after failure including routes, workload replicas, secrets, storage and bootstrap. Verify identical reconcile, guarded revision replacement and matching rollback without durable identity changes.

## Safe Verification Commands

- First red: `cd platform && go test ./deploy/k3s -run '^TestEngineEgressHasNoUnrestrictedDestination$' -count=1`
- Focused: `cd platform && go test ./internal/engineguard ./deploy/k3s ./internal/cloudbackend ./cmd/loomspan-cloud ./internal/buildtool -run 'Guard|EngineEgress|RetentionDial|InstallerBundle' -count=1`
- Related suite: `cd platform && go test ./deploy/k3s ./internal/cloudbackend ./internal/buildtool -count=1`
- Full safe suites: `cd platform && go test ./...` and `cd execution-engine && mvn -o test`. Run from root separately. Also run `git diff --check`. If dependency caches are incomplete, record exact unrun coverage and use the repository's pinned build workflow where available. Report actual outcomes separately from this plan.

## Installer Preflight and Release Qualification

**Preflight** operates only during authorized installation workflows. Compare guarded and control access to known reachable private and direct NFS fixtures, verify runtime and fingerprint, real approved DNS and independent public connectivity on each eligible node. An unavailable control invalidates a negative observation. Require no public callback to the installation itself. Keep check read-only.

**Release evidence** is mandatory before release. All six gates are open and unverified for the implementation. No live environment is authorized here. For each gate record build, architecture, K3s/runtime versions, topology, enabled families, controller state, path, expected and actual control and receiver observations, sanitized logs and gaps. Include single-node and multi-node installations, Linux amd64 and arm64, IPv4 clusters with IPv6-enabled hosts and both normal and unavailable policy controller. Use representative combinations, designated synthetic receivers and explicit permission for fault injection. Stop on a customer-reachable private path and document the smallest remedy before expanding scope.

| Gate | Required designated evidence |
| --- | --- |
| 1 | With matched positive controls, observe no private TCP/UDP delivery to self, same/remote peers, backend, Services and endpoints, local/remote nodes and aliases, API, private routes, synthetic metadata, storage or direct 2049. Check IPv6, mapped literals and local listeners. Distinguish blocked connect from login failure using receiver and packet evidence. |
| 2 | Resolve real names through approved DNS. Exchange nonce data with public IPv4 TCP outside 80/443 and UDP outside 53. No provider exception. |
| 3 | Verify backend readiness, mTLS replies, real Traefik and wrong-label, namespace and port denials. Publish and invoke. Confirm loopback snapshot with backend down, failed unauthenticated calls and denied readiness management. Compare extension and external HTTPS invocation for valid, missing and insufficient credentials including shared public node address. Confirm local loopback HTTPS blocked. Exercise Longhorn trace writes, remount and node change with direct NFS still blocked. Run actual mTLS retention CronJob and count mutations. |
| 4 | Exercise configuration, variables, skill input and model choices with literal, redirect and changing DNS destinations. Correlate original tuple, translation and final receiver. Prove a newly vetted test extension inherits denial without policy edits. Attach per-enabled-client credential and initialization review. |
| 5 | Inject omitted runtime, missing helper, missing/invalid rules and stale fingerprint. Observe no JVM start. Trace first admitted invocation and restored publication through pod replacement, rescheduling, node restart and cluster recovery with policy controller absent and present. Check no customer-directed startup I/O independently of firewall denial. |
| 6 | Exercise packaged node installation on both architectures, conflicts, interrupted retry, K3s upgrade, new worker quarantine, local install, unchanged reconcile without rollout, replacement, mixed revision failure, update and rollback. Verify restricted privileges, failure preservation and replacement cluster using existing recovery rehearsal, locally derived rules and restored invocation. |

## Optional Developer Checks

- None. Live qualification remains a release requirement independent of offline implementation checks.

## Offline implementation evidence

The first Go regression failed with `unrestricted destination` before rendering changed and passed afterward. The focused guard tests, uncached related suites and full Go suite passed. The default offline Maven cache lacked the Spring Boot parent. The repository's pinned build with local Framework Git inputs passed 80 tests. No configured installation, Docker or privileged namespace operation was used.

Guard rules and setup tests exercise generated rules, route inventory, command failures and retry primitives with doubles. Launcher tests use a disposable marker path and Java double. Installer fixtures cover candidate and eligible nodes, admission, control failures, cleanup and preservation across the three operations. Real host filesystem, kernel and provider observations, coordinated update and rollback, and both release topologies remain unverified. The release evidence table above still applies in full.

## Exit Criteria

- [x] Observe intended red failure before changes and green after.
- [x] New tests and broad safe suites pass, with environment omissions explicit.
- [x] Map each gate to executable evidence and retain remaining gaps.
- [x] Routine suites use isolated fixtures with no unintended live effects.
- [x] Cover failure preservation, controls, sensitive defaults and recovery.
- [x] Keep release blocked pending all six designated results. Do not record planned or optional observations as performed.

# PR 2.5.2 storage and credential bootstrap implementation plan

## Overview

- [Ticket](../tickets/PR-2.5.2-initialize-storage-and-credentials.md)
- [Research](../research/PR-2.5.2-initialize-storage-and-credentials.md)
- Add the storage and credential portion of `loomspan-installer initialize`. A completed bootstrap gives the deployment stage the original storage and credential identities and leaves the operator with an explicit bootstrap-only result.

## Current State

`platform/deploy/k3s/cli.go` exposes Check and Prepare. `inspectCluster` already covers the cluster prerequisite API reads. `kubectl.run` has a 30-second process cap and handles short requests with an explicit context. The PowerShell installer has the effective manifests, probes, storage shape checks and completed installation record. It refuses partial Initialize and can validate a complete storage record through Reconcile. Its final record alone cannot distinguish a compatible interrupted create from resources that belong to another installation.

`platform/internal/cloudbackend/application_history.go` already implements explicit exclusive SQLite initialization and validation of both tables. The bootstrap Job runs that code through the backend executable. The shared bootstrap Job seeds the YAML and protected variable-key file on the RWX volume. These are the existing mutation boundaries for durable filesystem contents.

## Desired End State

- Initialize runs fresh prerequisite and input checks against an explicit context before provisioning. Both namespaces must have been prepared.
- It first establishes the passphrase Secret, then provisions and validates the encrypted RWO history and RWX data filesystems. It validates the NFS share and binds only the trace subdirectory into the engine namespace. The shared Job seeds the supplied YAML and creates a protected copy of the original variable key. The history Job creates both SQLite histories once.
- Initialize provisions the two equal installation Console keys and requests the installation Certificates from the designated issuer. The three key purposes remain independent.
- A restart after a lost request, local cancellation or interrupted wait verifies and reuses compatible progress. Recorded identity or shape loss stops before the next dependent write. Completed bootstrap reuses durable storage and avoids the terminal prompt. It neither deploys the backend or engine nor prints a Console URL.

## Scope

### In scope

- Go Initialize entry point, input checks, storage and credential provisioning, retry verification, and local fixtures.
- The bootstrap Jobs and storage keepalive, including the live resource identities consumed by PR 2.5.3. The Certificates can be requested in this ticket and are verified through workload readiness later.
- A checkout runbook example that identifies the stage available in this ticket and how to retry.

### Out of scope

- Backend and engine deployments, retention workload, ingress, release defaults and readiness messaging. See [Initialize deployment](../tickets/PR-2.5.3-initialize-ready-deployments.md) and [installer bundles](../tickets/PR-2.5.8-bundle-linux-installers.md).
- Existing installation rollout and recovery implementations. See [Reconcile](../tickets/PR-2.5.4-reconcile-requested-revisions.md) and [Recover](../tickets/PR-2.5.5-recover-cluster.md).
- PowerShell entry point retirement, physical encrypted-attachment evidence and Linux/WSL2 rehearsal. See [installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md).
- This command manages a cluster installation. The public browser, REST and MCP application interfaces follow the Full Cloud contract and use the deployment stage from PR 2.5.3. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Active Project Guardrails

None recorded in the design lens. Honor the platform guidance on content fidelity, explicit access boundaries and direct source changes. Credential evidence uses relationships and metadata, with secret bytes confined to the operations that need them. [Design lens](../design-lens.md) · [Platform instructions](../../../platform/AGENTS.md)

## Impact and Risk Analysis

- A late-only record permits a lost-object ambiguity after a successful creation. Initialize needs a durable progress record, recovery checks for orphaned bindings, and optimistic concurrency on progress updates. An invocation can retry a compatible write prefix without adopting foreign resources or making a new volume for an existing installation.
- An initializer Job can have reached the filesystem even if the CLI never saw success. Its UID and volume binding must be recorded before relying on its completion. Missing, replaced or terminally failed initialization evidence requires inspection and recovery. Automatically rerunning exclusive SQLite creation would confuse an interrupted local process with an unusable database.
- The Longhorn RWX share and the trace PV are separate API resources. Replacing a share, PV, credentials or claim need not change its name. The final record validates immutable relationships and distinct UIDs and handles.
- Kubernetes allows multiple engine NetworkPolicies to add allowed paths. Check the existing engine boundary before exposing the trace projection. Credential and input validation errors need resource names and actionable requirements while keeping input bytes out of command-line arguments and diagnostic records.

## Implementation Approach

Keep the feature in `platform/deploy/k3s`, using kubectl and embedded maintained manifests. Use a versioned progress record in the existing management ConfigMap name `loomspan-storage-state`. Create it before creating installation-owned objects, update it by resourceVersion while bootstrapping, and freeze the final state with `immutable: true` in the same replace that records completion. Do not add legacy readers. The old PowerShell entry point remains available for its existing workflow until the authorized cutover.

Record a deterministic, ordered prefix of installed resource IDs and checkpoint facts under the record, including UID and non-secret fields that identify stored data. Each installer-created resource gets an annotation with the record's UID when it is created. Read and validate the entire recorded prefix and inspect named/orphan residue before resuming. The single next eligible installer-created resource may exist after a lost create response or failed checkpoint write. Accept it only with the matching record UID and the expected resource semantics, then checkpoint it before relying on it. Create resources individually with create-only semantics. A create or journal conflict stops the invocation and lets the next invocation re-read persisted winners. For controller-created resources, verify ownership and semantic binding to the recorded inputs before recording their identity, then reject subsequent identity drift. If the record is absent, any installation-owned residue or retained PV matching the installation's classes, names or claims is a recovery condition. If an unrecorded future-stage resource already exists outside an expected controller-created binding, stop for inspection. An active record's namespace identities and bootstrap inputs must match. Use the immutable input seed and its exact-byte comparison to prevent changing YAML mid-bootstrap. Bind the first chosen YAML with a content digest in the active record so the choice survives a stop before the seed ConfigMap exists. Store no credential bytes or reversible credential material in the record.

Validate the completed record through a helper that can be reused by Reconcile and Recover. The completed record must retain the storage proof yet allow future verification to operate without the seed file or Job inputs. Current config after bootstrap resides on the RWX filesystem. Bootstrap Jobs and seed cleanup are separate from reusing the durable bindings. Installation Console key continuity follows the existing immutable marker and surviving-copy rules. Use a one-way comparison value derived from the random 256-bit Console key in the Go marker to prove a surviving copy matches the originally recorded key. Preserve the same key when repairing one missing copy. Both missing when recorded, a malformed or disagreeing pair, or a marker mismatch must withhold success.

## Phase 1 — Validate Initialize inputs and establish progress

### Changes

- [x] `platform/deploy/k3s/cli.go` and `platform/cmd/loomspan-installer/main.go` — Add `initialize --context CONTEXT --cluster-issuer ISSUER --hostname HOST --backend-image REF --initial-config FILE --ingress-tls-secret NAME --postgres-secret NAME`. Retain `--postgres-password-key` with default `password`, optional `--postgres-ca-key`, and default `10Gi` options `--capacity` and `--history-capacity`. Validate names, capacities, safe template tokens and required local inputs. Apply the existing flag and exit-code conventions. `--backend-image` is the existing image input needed by both Jobs and the storage keepalive, and remains the later override when release defaults arrive. Continue printing the selected context on valid commands.
- [x] `platform/internal/credentialprompt/prompt.go` and `platform/cmd/loomspan-console/main.go` — Use the existing terminal-only hidden prompt implementation for application keys and volume passphrases. Give each caller its own prompt and error label while preserving Console behavior. Supply the installer bootstrap a prompt dependency so fixture tests use only synthetic input. Generated credentials use `crypto/rand`. Create the immutable passphrase Secret via stdin and report only named validation requirements. On a fresh installation, obtain prompt input after read-only checks and admission dry-run and before creating the progress record. On retry, skip the prompt when a verified Secret already exists.
- [x] `platform/deploy/k3s/initialize.go` — Rerun `inspectCluster` and block on required missing or unverified reads. Require both namespaces with valid names, UIDs and lifecycle state, and engine `restricted` enforcement. Port the existing NetworkPolicy boundary check, accepting the maintained rules and truly non-additive policies. Verify the ingress TLS Secret with a current leaf for the hostname and matching key. Confirm the selected Postgres keys contain data and leave database connectivity and full settings validation to the backend. Dry-run the maintained Certificate manifests with the chosen ClusterIssuer before storage writes. Preserve those exact Certificate relationships.
- [x] `platform/deploy/k3s/kubectl.go` — Keep short defaults for Check and Prepare. Add only the supported operations needed for bootstrap, including named JSON reads, typed lists for PVs and policies, JSON creation and versioned replacement, and bounded wait requests that can outlive 30 seconds. Carry the chosen context and caller cancellation through each invocation. Treat timeout, Forbidden, parse errors and absent objects distinctly. Use stdin for manifests and avoid including their values in errors.
- [x] `platform/deploy/k3s/bootstrap_state.go` — Define progress record encoding, active/finalized validation, resourceVersion updates and residue classification. Record both namespace UIDs and relevant provisioning inputs when starting an installation. Ensure early state faults prevent dependent writes. Reject a PS-format or invalid record with a named recovery diagnostic under the pre-v1 installation policy.

### Automated verification

- [x] From `platform`, run `go test ./deploy/k3s -run '^TestGoInstallerInitializePreflight$' -count=1` and `go test ./internal/credentialprompt ./cmd/loomspan-console -count=1`. Fixture misses and invalid input must withhold storage writes and prompts.

### Optional developer checks

- The PR 2.5.11 rehearsal can confirm the Linux/WSL2 terminal prompt and cluster RBAC on the disposable fixture.

## Phase 2 — Provision and verify separate durable storage

### Changes

- [x] `platform/deploy/k3s/bootstrap_storage.go` — Render and split the maintained `storage.yaml`, `history-storage.yaml`, `history-bootstrap.yaml`, `storage-bootstrap.yaml`, `storage-keepalive.yaml` and `trace-projection.yaml` manifests. Reuse the module's YAML decoder and inject annotation metadata structurally. Check each post-admission result or reread before accepting it. Use existing resource names and independent capacity options. Preserve create-only identity semantics for storage objects.
- [x] Validate the passphrase Secret's type, immutable flag, nonempty key, provider and UID, both retained encrypted StorageClasses and their node-stage/publish/expand references, each claimed PV's claimRef UID, CSI driver and references, class, capacity, path-independent filesystem mode, and Longhorn volume mode and encryption. Require the matching Bound state and distinct claims, PVs and handles. Pin each binding before the corresponding Job can use it.
- [x] Reuse the `--initialize-history` Job with the exclusive history mount. Resume an existing compatible Job wait, using the existing 180-second binding and 320-second job budgets with a small bounded subprocess margin. Validate completed/failed status independently of command exit and tie completion to the recorded Job UID and the recorded binding. Never delete a failed initializer or replace a recorded binding on retry.
- [x] Use the immutable `loomspan-initial-config` ConfigMap and original variable key Secret, then run the existing shared Job. On fresh-Initialize mode, verify the on-volume YAML equals the elected seed bytes when a previous attempt has already installed the file. Reuse existing atomic linking and protected-copy checks. Do this in `platform/deploy/k3s/manifests/storage-bootstrap.yaml` without affecting the recovery branch's requirement for restored YAML. The variable key value remains 32 random bytes in canonical base64, written to the existing Secret and verified against the root-owned recovery copy through the Job.
- [x] Start and verify the managed keepalive, then require a regular IPv4 NFS endpoint and matching ClusterIP service on TCP/2049. Render a trace-only retained static PV and its engine PVC using the actual shared capacity, live endpoint and existing mount options. Verify the Bound pair, claim UID, exact path and NFS options. Record the share Service UID and the trace PV/PVC UIDs alongside both Longhorn identities.

### Automated verification

- [x] Run `go test ./deploy/k3s -run '^TestGoInstallerInitialize(Storage|StorageRetry)' -count=1` and `go test ./internal/cloudbackend -run '^TestApplicationHistoryStoreAvailabilityAndRecovery$' -count=1`. Verify mounted paths and controller relationships in the kubectl fixture and both tables with the real SQLite implementation.

### Optional developer checks

- PR 2.5.11 owns physical volumes and filesystem evidence, including distinct mounts and live cross-node locking and visibility, using the existing shared-trace runbook procedure.

## Phase 3 — Complete credentials, finalize and document the handoff

### Changes

- [x] `platform/deploy/k3s/bootstrap_credentials.go` — Port the existing Console key shape and equality checks, generate one lowercase hexadecimal random 32-byte key for initial provisioning, and create namespace-local immutable Opaque copies with the same key. Read both before changing either and again before completing. A partial create resumes with its valid copy, unless recorded identity evidence establishes drift. Use the marker described above, reject both copies missing after provisioning even without workloads, and refuse a replacement if a workload consumes an unrecorded missing key. Apply the five maintained Certificate requests in `engine-certificates.yaml` and `retention-certificates.yaml` using the selected issuer. Preserve readiness, retention and management certificate distinctions. Certificate issuance and workload readiness belong to PR 2.5.3.
- [x] `platform/deploy/k3s/initialize.go` and `bootstrap_state.go` — Finalize only after the complete state has been verified. The final record pins the passphrase and variable key Secret UIDs, both distinct encrypted volumes and their bindings, share service and trace projection, and ties Console validation to its completed marker. Remove the temporary seed ConfigMap only after finalization with the known seed UID, and resume interrupted cleanup without reseeding or deleting a replacement. Yield a validated bootstrap result for PR 2.5.3. Print a short statement that the storage and credential bootstrap finished; withhold installation success or an endpoint.
- [x] `platform/deploy/k3s/README.md` — Document an example using checkout CLI and candidate backend reference, ownership of prepared namespaces and operator inputs, first passphrase prompt, waiting and retry behavior, and evidence that requires recovery. Distinguish fixture coverage from later live verification. Keep the current PowerShell instructions for the existing path until PR 2.5.11.

### Automated verification

- [x] Run `go test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt -count=1`; existing PowerShell fixtures remain applicable. Smoke Initialize help and both Linux target builds. Run the exact broader safe checks in the testing plan and record their actual outcomes.

### Optional developer checks

- Check running workload mounts, Certificate readiness and the Console URL in the follow-up deployment and local-cluster tickets. PR 2.5.19 owns public release verification.

## Test Strategy

Exercise the normal CLI parsing and fake kubectl process path with a local test prompt. Validate operations, fixture object identity and equivalent resource fields, use boolean comparisons for credential data, and inject create, checkpoint and wait interruptions with retained fixture state. Use existing SQLite integration coverage alongside the installer storage checks. The fake does not claim that a pod mounted a physical volume.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Verify both volume identities and distinct mounts, seeded YAML, both histories and required credential relationships | `bootstrap_storage.go` provisions and compares distinct bindings and NFS projection. The existing bootstrap Jobs seed and initialize the correct mounted filesystems. `bootstrap_credentials.go` validates the passphrase linkage, protected variable key and Console equality and requests the issuer's Certificates. | `TestGoInstallerInitializeStorage` checks fixture identities, manifests, mount access, seed and credential relationships without printing credential bytes. `TestApplicationHistoryStoreAvailabilityAndRecovery` proves actual SQLite invocation and operations persistence. |
| Interrupt storage or credential setup and show reuse and recovery faults without rekeying or replacing data | `bootstrap_state.go` resumes approved prefixes, rejects recorded drift before dependent writes and freezes final identities. `bootstrap_credentials.go` repairs a compatible single missing Console copy and withholds success on missing recorded credentials. | `TestGoInstallerInitializeStorageRetry` and `TestGoInstallerInitializeCredentialRetry` inject partial writes, verify original identities and prove only necessary pending operations run. `TestGoInstallerInitializeStateFault` covers recovery cases and verifies no dependent mutations. |

## Risks and Rollback/Recovery

An interrupted compatible bootstrap stays available for the same selected context and inputs. A failed initializer, missing finalized record, replaced claim or backing storage, or incompatible credential state requires explicit inspection and recovery. The installer leaves the existing mounts, jobs, keys, claims and PVs in place on such failures. Pending volumes and newly initialized data are retained on an operator retry. Pre-v1 fresh-install policy applies between releases. Compatible interrupted installations retain their existing storage and credentials. [Phase release policy](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here) · [Recovery procedure](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

## Implementation notes

- Bootstrap installs the maintained engine workload egress NetworkPolicy before provisioning the shared filesystem. That policy denies direct workload access to the RWX export on TCP and UDP port 2049 while leaving the kubelet mount path available. The deployment stage can use the same policy and owns workload admission and engine API ingress. [Storage prerequisite](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites)
- The immutable state record carries the ordered checkpoints under `data.bootstrap.json`. The final storage result supplies the verified history and shared bindings and NFS endpoint to the next Initialize stage. The state record keeps the seed's content digest and UID. The completed bootstrap deletes the seed through the API with a UID precondition.
- The installer checks every managed object returned from admission before recording its UID. It checks the original Console key by the digest in the immutable marker and uses the valid survivor for a completed installation's single-copy repair.
- Bootstrap Job checks preserve the container command and volume mount semantics, including absence of a subpath where the workload mounts the volume root. Linux terminal input honors SIGINT and SIGTERM, restores terminal settings, and clears pending input on interruption.

## References

- [Existing installer](../../../platform/deploy/k3s/install.ps1) · [Operator runbook](../../../platform/deploy/k3s/README.md#first-installation-and-ordinary-updates)
- [Durable execution traces](../future/roadmap.md#durable-execution-traces) · [Variable encryption](../future/go-backend-roadmap.md#encryption-at-rest)
- [Phase 5 installer scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud) · [PR 2.5.3 handoff](../tickets/PR-2.5.3-initialize-ready-deployments.md)

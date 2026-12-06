# Recover a cluster implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.5.5-recover-cluster.md`
- Research `ai/thoughts/research/PR-2.5.5-recover-cluster.md`
- Outcome. On a prepared replacement cluster, bind the operator-selected encrypted filesystems, validate restored data and credentials, and report cluster recovery when both requested deployments are Ready. Console continues to report per-application serving status independently.

## Current State

- `platform/deploy/k3s/cli.go` dispatches Check, Prepare, Initialize and Reconcile. `initialize`, `bootstrapRun.finish`, and `verifyInstallation` manage a checkpoint sequence for fresh storage and credentials. Current residue detection rejects both reserved recovery PV names. PowerShell uses static Longhorn PVs, a protected key recovery Pod, an explicit empty-history path, and an apply-only completion message. [Installer research](../research/PR-2.5.5-recover-cluster.md)
- The Go installer already verifies the storage-to-PVC/PV/Longhorn relationships, mounted timeout policy and both requested Deployment revisions. The backend verifies the mounted variable key during startup, and on a new installation it can establish a first database check value. That first-install behavior cannot establish recovery of the matching original database. [Backend key contract](../future/go-backend-roadmap.md#encryption-at-rest)

## Desired End State

- `recover --context CONTEXT` accepts a selected issuer, hostname, management input Secrets, bundled or overridden images, the restored shared Longhorn handle, and exactly one of a restored history handle or explicit empty history. The existing terminal prompt reads the original passphrase only when the compatible recorded passphrase Secret does not yet exist.
- The shared claim binds the specified surviving RWX filesystem. The history claim binds a distinct surviving RWO filesystem and validates both history tables, or provisions a distinct new encrypted RWO filesystem on explicit opt-in and initializes both tables. The installer verifies the original application-variable key against the existing PostgreSQL check value before applying workloads. It generates replacement-cluster Console and cert-manager credentials once and reuses them when retrying.
- The CLI prints `Cluster recovery complete`, `Console URL: https://HOSTNAME`, and `Verify application serving status in Console.` in that order after both requested deployments are Ready. A failed recovery check, expired rollout or replaced desired revision returns an error before any success line. Completed recovery state is usable by Reconcile.

## Scope

### In scope

- Go operator dispatch, prerequisite and volume validation, static and dynamic binding as selected, credential restoration, checkpoints, and normal runtime apply and readiness observation.
- Checked-in CLI fixtures, component tests for SQLite and existing database-check authentication, and source-checkout runbook guidance with the live rehearsal handoff.

### Out of scope

- Creating or selecting backups for the operator, restoring the matching PostgreSQL backup, changing the trusted credential authority, and adding an application-serving wait or API. Browser, REST and MCP use the existing authorized status read. [Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Serving restoration](../future/go-backend-roadmap.md#observe-live-engines)
- PowerShell retirement, packaged Linux and WSL2 K3s rehearsal, and public distribution. [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md) · [PR 2.5.19](../tickets/PR-2.5.19-verify-public-beta.md)

## Active Project Guardrails

None recorded in the design lens. Return credential diagnostics without exposing passphrase, variable-key or database-password bytes. Keep the recovery copy outside ordinary workload mounts and preserve the application-level authorization already implemented across browser, REST and MCP. [Design lens](../design-lens.md) · [Variable key contract](../future/go-backend-roadmap.md#encryption-at-rest) · [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Impact and Risk Analysis

- A wrong, shared, still-attached, or already-referenced Longhorn device can damage original data. Check both selected volumes and all PV references before the first storage write. Use explicit PV prebinding, selected volume UIDs and separate immutable checkpoints through retry and Reconcile.
- A restored database with no original singleton and no variables can currently become Ready under fresh-start rules. Recovery must prove the existing authenticated record. Verify it with the backend database code in a bounded read-only operation before the first runtime apply.
- A failed or cancelled execution can leave an owned object between create and checkpoint, or one workload waiting after storage is complete. Reuse existing checkpoints, reject foreign and replaced identities, and keep cleanup limited to exact temporary-resource UIDs. No recovery error path deletes or replaces durable state.
- A mode change on retry could place a blank history beside a valid restored claim or reseed shared config. Validate source selection against the stored record before writes. Explicit empty history uses a newly provisioned claim, and restored history only runs `--check-history`.

## Implementation Approach

Keep one versioned bootstrap record and the existing UID, resource-version and ownership protocol. Extend the record's inputs with a recovery source descriptor holding the selected volume handles and UIDs and the explicit history choice. Its presence defines the recovered path. Keep the fresh Initialize digest and ordered checkpoints for fresh installs and use a recovered ordering with static PV checkpoints and no seed stage. Reconcile dispatches completed state verification by that recorded source and consumes the same installed options and rollout infrastructure. This preserves a single checkpoint format and rejects changing an existing record's source.

Use the maintained recovery PVs, mounted history/bootstrap Jobs, and protected recovery-copy Pod. Add a short-lived backend-image Pod for read-only PostgreSQL authentication. It runs the same Go key reader, database TLS settings and authenticated check as backend startup, with the existing-row-only mode before any runtime deployment can create a missing check value. Its mount set contains the durable config subtree, PostgreSQL input projections and restored variable-key Secret. No application API or external release process is needed to fulfill the installer command.

## Phase 1 — Validate the source volumes and checkpoint recovery bindings

### Changes

- [x] `platform/deploy/k3s/cli.go`, `initialize.go` and new `recover.go` — register `recover` and reuse common installation/runtime flags, issuer validation, lowercase hostname, and bundled or independently overridden workload images. Keep `--initial-config` and shared capacity inputs on Initialize. Recover adds `--recovered-volume`, `--recovered-history-volume`, and `--empty-history`. Require exactly one history choice and distinct Kubernetes-valid handles. Use `--history-capacity` only for explicitly empty history, with the existing default. Check invalid combinations before kubectl or a prompt. Use the selected volumes' observed capacities for static claims.
- [x] `initializePreflight` and `recover` — run current prerequisite, active namespace, Pod Security, operator Secret and Certificate admission checks. Read the existing bootstrap record before accepting resources as owned. For each declared restored volume inspect the Longhorn CR in `longhorn-system` for UID, valid positive size, encryption, nonmigratable access model and completed restore. Require `detached` before this installer creates its prebind. Enumerate PVs and refuse any unrelated CSI reference to either selected handle, even by another class or name. An attached volume on retry is eligible only through the exact tracked static PV and its expected claim relationship. Recheck recorded handle, UID, mode, size and restore state on each run. Reject foreign bindings, changed options, fresh or recovery mode changes, and an unowned workload before creating state or reading the passphrase.
- [x] `bootstrap_state.go`, `bootstrap_storage.go` and existing `manifests/{storage,history-storage,recovered-volume,history-recovered-volume}.yaml` — record the source and observed capacities in `bootstrapInputs`, and construct the ordered recovery checkpoints. Use the existing bootstrap-owned egress rule before the shared export is accessible and the existing immutable passphrase path. For each selected static input, render/create the exact retained PV before its claim, pin its UID, render the PVC `volumeName`, and verify the eventual bound PVC/PV/Longhorn identity including capacity, claim reference and UID, CSI handle, access mode, and encryption Secret references. Permit a reserved PV only where its exact stage, ownership annotation, UID when recorded, and geometry agree. Permit an unbound claim reference only for the newborn tracked prebind. Leave the fresh reserved-PV refusal in place. Apply the normal encrypted dynamic history class/claim only on explicitly empty history.
- [x] `platform/deploy/k3s/recover_test.go` and shared `bootstrap_fixture_test.go`/`installer_test.go` — model actual static prebinding and existing customer data in the fake. The bound PV reuses the original restored handle and CR rather than allocating or replacing one. Reject attached/foreign volumes on first use or changed identities on restart. Exercise a create/checkpoint interruption on an owned prebind and prove subsequent binding reuses it.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -run '^TestGoInstallerRecover(Arguments|RejectsStorage|Bindings|BindingRetry)$' -count=1 -timeout=15m` — prove preflight refusal makes no durable writes or prompts, and static ownership survives interrupted compatible recovery.

### Optional developer checks

- [ ] PR 2.5.11 records actual Longhorn handles, volume UIDs, claim UIDs, and PV UIDs on the disposable replacement cluster across prebind and mount. [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Phase 2 — Validate restored files, key and database before runtime apply

### Changes

- [x] `recover.go`, `bootstrap_storage.go` and `manifests/{history-bootstrap,storage-bootstrap}.yaml` — checkpoint the bound history view, run `--check-history` against restored RWO or `--initialize-history` against new RWO, and reuse the validated Job UID and completed status. Run the shared initializer in recovery mode against existing `config/cloud.yaml` and `operator-recovery/variable-encryption-key`. Its recovery path must require the existing regular, non-symlink config file and protected copy. Ensure normal directory permissions without replacing the files or creating a config seed. Leave a failing durable Job and report the affected resource and recovery requirement. Continue with existing keepalive, observed NFS share, trace-only projection and their recorded identities.
- [x] `bootstrap_credentials.go`, `recover.go` and `manifests/variable-key-recovery.yaml` — read the canonical 44-byte base64 copy from the protected `operator-recovery` subpath only. Reuse the temporary recovery Pod template (read-only claim and subpath, no token, bounded lifetime, no persistence of response). Validate its live UID, template and readiness before and after `exec`. Run the existing file type, owners, modes and bounded-size test in the Pod. Create the immutable variable-key Secret through kube stdin and compare canonical key bytes to the response. Reuse and verify a tracked Secret on retry. If the response was lost before checkpoint, verify the owned next Secret against a fresh read of the protected copy before adoption. Use unique Pod names and UID-guarded cleanup with a bounded context independent of caller cancellation, and ensure cleanup runs before workloads are applied. Keep passphrase, recovered variable key and new paired Console key independent.
- [x] `platform/internal/cloudbackend/variables.go` and `platform/cmd/loomspan-cloud/main.go` — reuse the canonical AES key reader and authenticated check query. Factor the existing read/authenticate part from `verifyVariableKey`, retaining first-start insertion for ordinary startup. Add a backend `--check-restored-variable-key` command that loads `cloudconfig.DefaultPath`, connects using the existing PostgreSQL configuration and TLS path, and authenticates the existing singleton using a bounded `SELECT`. It exits nonzero for missing schema or singleton, wrong key, or other invalid connection/input without migrating, installing a new record, reading application data or starting the server. Keep errors bounded to the existing database and key diagnostics.
- [x] New `platform/deploy/k3s/manifests/recovery-key-check.yaml` and `recover.go` — run that backend operation in a short-lived management Pod with the same non-root security as the backend. It gets the read-only config subpath, selected password and optional CA Secret projections, and the read-only variable-key Secret. Omit the Kubernetes token, engine credentials, packs, traces, history and recovery-copy directory. Reuse the existing job/pod validation and polling patterns for the actual template, identity and termination; treat `Succeeded` on the checked UID as the evidence, report a named error on `Failed` or deadline, and UID-guard cleanup before continuing. Check external PostgreSQL on each Recover invocation reaching the runtime gate. A partial record becomes immutable only after this validation and all required storage/credential checkpoints. This leaves a failed database check retryable without changing the restored key or durable data.
- [x] `bootstrap_credentials.go` and `recover.go` — share Console pair/marker, Certificate and immutable finalization logic with Initialize when doing so preserves stage order. Ensure recovery creates no key from random bytes on the application-variable path and reuses existing valid replacement-cluster Console and TLS identities on retry. Store no secret payloads in the checkpoint.
- [x] `platform/internal/cloudbackend/variables_integration_test.go` — exercise existing-only verification against a disposable PostgreSQL fixture with an original check, a different canonical key, and a database with the schema but without the check. Assert failure preserves an existing singleton and a missing singleton remains missing. Use current fixtures, with no new process dependency in the ordinary Go test suite.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -run '^TestGoInstallerRecover(History|Credentials|DatabaseCheck)$' -count=1 -timeout=15m` — verify exact isolated mount/credential wiring, both history operations, credential handling, corrected retry, and no workloads on failure.
- [x] `go -C platform test ./internal/cloudbackend -run '^(TestApplicationHistoryStoreAvailabilityAndRecovery|TestRestoredVariableKeyVerificationIntegration)$' -count=1 -v` — real SQLite always runs. Record actual PostgreSQL execution or the fixture skip explicitly.

### Optional developer checks

- [ ] PR 2.5.11 observes a retained pack, saved uploaded trace, and the existing invocation/operation history on a genuinely restored cluster, then the explicitly empty-history workflow with the two empty tables. [Recovery and backup runbook](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

## Phase 3 — Wait for requested deployments and enable ordinary updates

### Changes

- [x] `platform/deploy/k3s/cli.go`, `recover.go`, `deploy.go` and `rollout.go` — after successful storage/credential verification and cleanup, reuse mounted timeout inspection, validated runtime apply, and the existing requested-revision waiter. Preserve single-hostname browser/REST/MCP routing and internal engine network constraints. An earlier Ready revision cannot satisfy the wait. Output `Cluster recovery complete` then the Console URL and serving status instruction only on nil error from the desired-revision gate. Do not use publication or sign-in state to gate Kubernetes success. A completed bootstrap with an unsuccessful rollout remains eligible for Recover retry and Reconcile.
- [x] `platform/deploy/k3s/reconcile.go` — verify completed recovery checkpoints against their recorded source and static prebinds, using recovery stages and existing complete-mode identity checks. Require all recorded storage, credential and Job objects; do not invoke the recovery-copy Pod or repeat history initialization. Continue through normal Reconcile using requested images, the mounted timeout policy and closed stdin. Direct incomplete recovery state to resume Recover with the original inputs. Keep the fresh-only configuration digest validation for fresh installations.
- [x] `platform/deploy/k3s/README.md` — document the Go Recover command, the matching Postgres and Longhorn backup pair and original passphrase, restored versus explicitly empty history, dry-run/admission/fresh-cluster prerequisites, retry behavior and console status milestone. Keep actual Linux and WSL2 K3s evidence for PR 2.5.11. Record how to observe a retained pack, uploaded trace, existing history, and application restore pending after both deployments are Ready. Keep existing PowerShell recovery available pending cutover.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -run '^TestGoInstallerRecover(Readiness|Reconcile)' -count=1 -timeout=15m` — assert no success lines while either deployment is blocked, expected ordered output at both Ready, and ordinary closed-stdin Reconcile preserving recovered storage and credentials.
- [x] Run the related K3s/CLI/backend suites, help smoke, both Linux builds, and broad safe backend checks in the [testing plan](PR-2.5.5-recover-cluster-testing.md). Record any pre-existing host/fixture blocker with the receiving ticket.

### Optional developer checks

- [ ] During PR 2.5.11, hold application restoration pending with both requested deployments Ready, capture only command output and non-secret identities, then confirm serving status in the existing authorized Console and exercise the authorized REST/MCP status reads where applicable. [Phase 5 evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

## Test Strategy

Use the local command-level fake for context, binding, retry, key access and rollout ordering. Run actual SQLite recovery and explicit-empty tests. Run existing key, retained pack/publication and saved upload component coverage with the designated PostgreSQL fixture only when available, and record any skip. Local fake workloads cannot establish that a restored filesystem mounted, that a PostgreSQL backup matched, or that an application was actually restoring. PR 2.5.11 records those configured-environment results. [Testing plan](PR-2.5.5-recover-cluster-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Recover compatible data, verify retained content/history, exercise explicit empty history, and withhold success for wrong key, invalid history or storage | Operator flags and source-identity validation in `recover`; static/dynamic bindings in `bootstrap_storage.go`; restored-history Job, protected-copy access and read-only existing singleton verification; no runtime apply on failure | Recover bindings, retry, history, credential and database-check fixtures; real SQLite history test; configured PostgreSQL and backend artifact tests where available; live retained-pack, trace and history observations owned by PR 2.5.11 |
| Hold one requested deployment and withhold success; print exact completion, URL and application serving direction once both are Ready even during application restore | Existing mounted policy, apply and desired-revision waiter reused by `recover`; CLI success lines only after the waiter; no status query in installer | `TestGoInstallerRecoverReadiness`, including both roles, stale generation and timeout; PR 2.5.11 observes actual per-application pending restore and Ready workload identities |

## Risks and Rollback/Recovery

- Retry only with the original source selections; reuse proven objects by ownership and UID. A terminal storage Job, wrong recorded passphrase, changed source volume or replaced immutable identity calls for inspection of the backup, binding and current state. Never erase or rebind an existing durable volume to make a retry succeed.
- A failed or timed-out read-only database check can be retried after correcting the database reachability or restoring the original matching database. Preserve original values and ciphertext. A rollout timeout after completed recovery leaves the desired deployments and durable state for Retry or Reconcile.
- Explicit empty history selects a new claim during recovery. A failed restored-history validation cannot silently switch modes or replace a bound recorded claim. Resolve the recovered source before repeating that installation procedure.

## Implementation decisions

- Recover keeps the same progress record for static binding and workload retries. Its recovery source stores Longhorn handles, UIDs and capacities, and the recorded history mode. Reconcile uses the same stage and binding checks for completed recovery records, while fresh Initialize still refuses retained recovery resources.
- Recovery runs the existing singleton authentication in a read-only PostgreSQL transaction and only finalizes the progress record after that check. Recovery requests the original variable key from the protected filesystem only when its Secret checkpoint is missing. Both temporary recovery Pods use UID-guarded deletion and are observed absent before proceeding.
- Shared bootstrap checks the packs, engine traces and manual upload directory roots for symbolic links before adjusting ownership. The engine NFS projection requires a separate trace directory on a restored filesystem.

## References

- [Ticket](../tickets/PR-2.5.5-recover-cluster.md) · [Research](../research/PR-2.5.5-recover-cluster.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)
- [Durable storage](../future/roadmap.md#durable-execution-traces) · [Application-variable key](../future/go-backend-roadmap.md#encryption-at-rest) · [Per-namespace restoration](../future/go-backend-roadmap.md#observe-live-engines)
- [Prior Reconcile handoff](PR-2.5.4-reconcile-requested-revisions.md#risks-and-rollbackrecovery) · [Recovery runbook](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

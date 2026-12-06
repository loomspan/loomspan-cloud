# PR 2.5.4 installation reconciliation implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.5.4-reconcile-requested-revisions.md`
- Research `ai/thoughts/research/PR-2.5.4-reconcile-requested-revisions.md`
- Baseline `ab0077d` on `main`. The research artifact is the only preexisting ticket change.
- Deliver a closed-stdin Go installer Reconcile that verifies the completed installation, applies compatible changes, and reports success once both requested deployments are Ready.

## Current State

`platform/deploy/k3s/cli.go` exposes `check`, `prepare`, and `initialize`. Initialize couples verification of the bootstrap record to the local seed and original backend image. The immutable record already stores namespace UIDs, installer inputs, and ordered resource identities. `bootstrapRun.finish` verifies completed checkpoints, checks the two storage bindings and trace projection, can repair a single missing Console key copy from the marker-verified survivor, and can clean up the recorded seed by UID.

`deployInitialized` reads the mounted file through `inspectInvokeBudgets`, compares the existing backend's timeout arguments with the mounted policy, applies the maintained runtime graph through `applyRuntime`, and calls `waitForDeployments`. It rejects a differing existing timeout policy and refers the operator to Reconcile. `install.ps1` implements the established timeout-policy drain, routing, restart, and obsolete Service cleanup sequence. Its storage record format belongs to the PowerShell path. [Research](../research/PR-2.5.4-reconcile-requested-revisions.md)

## Desired End State

An operator runs `loomspan-installer reconcile --context CONTEXT` with linked immutable image defaults or independent `--backend-image` and `--engine-image` overrides. An optional `--rollout-timeout` uses Initialize's conventions. The command derives the installed hostname, issuer, Secret references and key names, and volume settings from the complete record. It inspects `cloud.yaml` on the existing shared claim. It can finish a deployment after Initialize leaves a complete bootstrap and partial or absent workload applies. There is no prompt or local seed requirement.

Compatible updates retain the storage, data, credentials, and mounted configuration. The first readiness pass returns immediately if both applied revisions are already Ready. Applying the same manifests must preserve the Deployment UIDs and Pod templates and must avoid scaling, waiting for a new rollout, or rotating keys. The bounded inspector still reads current policy because the operator can change the file independently of Kubernetes resource generations. If either requested revision stalls, Reconcile exits nonzero, names the unconfirmed deployment and preserves the update for retry. [Phase 5 Reconcile behavior](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Scope

### In scope

- Go CLI dispatch, installed-state verification, workload updates and requested-revision readiness, coordinated timeout-policy changes, safe obsolete Invoke Service cleanup, fixture coverage, and Go Reconcile instructions.
- Preserve the managed shared RWX claim, encrypted RWO history, trace-only engine projection, historical bootstrap record, and installed operator Secret references. Preserve the existing one-copy Console key repair using the recorded marker. Preserve the serving contract across the browser, REST and MCP routes on the public hostname and the isolated engine listener. [Storage contract](../future/roadmap.md#durable-execution-traces) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

### Out of scope

- Reinitialization, legacy state conversion, storage resizing/rebinding, changes to the installation's host, issuer or Secret references, storage or TLS key rotation, and disaster recovery. Operators can update the contents of their existing named PostgreSQL Secret using the maintained procedure. PR 2.5.5 owns recovery with replacement-cluster credentials. [Installation contract](../../../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface) · [PR 2.5.5](../tickets/PR-2.5.5-recover-cluster.md)
- PowerShell retirement, fixture retirement, or live release or cluster exercises. PR 2.5.11 owns Linux and WSL2 lifecycle rehearsal on disposable K3s, including actual Pod identities and data checks. PR 2.5.19 owns public-path verification. [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md) · [PR 2.5.19](../tickets/PR-2.5.19-verify-public-beta.md)

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply the repository instructions and the developer's local-only execution direction. The pre-v1 release commitment permits breaking release changes and imposes no legacy bootstrap format support. Compatible reconciliation still preserves recorded state. [Phase 5 compatibility scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)

## Impact and Risk Analysis

- Historical seed SHA and bootstrap backend image are evidence of the installed state. The requested backend image and mounted timeout pair may differ. Comparing them to the historical values would prevent ordinary updates. Using runtime inputs to reapply historical storage resources could change storage or trigger a second initialization.
- An unchanged Deployment's readiness applies only to the full requested admitted spec and its current UID and observed generation. An old Pod or the `Available` condition alone can produce a false success.
- The timeout settings govern the Go-to-engine exchange and both public Invoke paths. The old engine must drain before the backend is stopped. Both must be stopped before switching routes. The matching budget-labelled Service and IngressRoute must be admitted before the workloads return. Invalid mounted policy or rejected route admission must leave live workloads in place. [Mission timeout contract](../future/go-backend-roadmap.md#mission-timeout-policy) · [Runbook sequence](../../../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface)
- A failure after drain or after a partial runtime apply can leave one or both deployments scaled to zero. A retry must determine what is still present from resource reads. Any obsolete Service removal must follow a verified route switch and be scoped to the installer-owned budget Services. Operate with the existing single-operator runbook boundary. Use resource identity guards on scaling and cleanup to reject concurrent replacement.

## Implementation Approach

Reuse Go's immutable record as the source of installation settings. Split decoding header/inputs from checkpoint-layout validation if necessary to select the issuer and render the maintained Certificate stages from the same object. Verify all normal prerequisites using the stored settings, and compare live namespace UIDs and all bootstrap checkpoints before runtime inspection or changes. Use the completed bootstrap verification with historical options, temporary seed handling, and one-copy Console repair, keeping the create and prompt branches exclusive to Initialize. The storage keepalive and original Jobs are part of the checkpointed storage setup. Verify with the recorded image where its spec is validated. Use the requested backend image for the temporary inspector, backend Deployment and retention. Use the requested engine image for the engine Deployment.

Split the existing render, routing preflight, and live apply boundary in `deploy.go` so Reconcile can drain safely after successful admission checks without forking the runtime manifests. Add only operation-specific drain and cleanup behavior. Reuse `waitForDeployments` for both operations. The drained-zero check belongs to Reconcile, while the requested Ready check belongs to the existing shared runtime path.

Reconcile keeps the existing replica value when applying each stopped Deployment's new template. A Kubernetes scale update can move ownership of `spec.replicas` to the scale manager. Applying the replacement template at zero avoids a conflict on that field. After admission of the new templates and routing, restore one replica with resource-version and current-replica preconditions, then confirm the resulting requested revision. A retry can resume from zero even when the staged backend arguments already match the mounted policy. [Kubernetes server-side apply conflicts](https://kubernetes.io/docs/reference/using-api/server-side-apply/#conflicts)

## Phase 1 — Select an existing installation and validate recorded state

### Changes

- [x] `platform/deploy/k3s/cli.go` and `initialize.go` — add `reconcile` to help and dispatch. Share image-selection and positive rollout-timeout flag handling with Initialize, with exactly the existing independent override and bundled-digest rules. Reconcile requires the explicit context and rejects provisioning-only flags. Exit 2 for invalid invocation, 1 for incompatible state or rollout failure, and 0 with a ready message and configured Console URL after both deployments are Ready. Do not give the Reconcile execution path a prompt argument.
- [x] `platform/deploy/k3s/bootstrap_state.go` and new `platform/deploy/k3s/reconcile.go` — require one valid completed immutable `loomspan-storage-state` object. Validate saved hostname, issuer, named operator Secret references and keys, capacities and original backend image before using them as arguments or template values. Reuse Initialize's common value validation without requiring a local seed. Build and validate the ordered checkpoints against maintained egress and Certificate manifests. Use `initializePreflight` for cluster, current restricted engine policy, issuer and operator Secret validation. Compare live namespace UIDs with recorded values. Report missing or incomplete state with a named diagnostic and distinguish incomplete Initialize from an incompatible installation that needs recovery.
- [x] `platform/deploy/k3s/initialize.go`, `bootstrap_state.go`, `bootstrap_storage.go`, and `bootstrap_credentials.go` — reuse completed-record verification rather than call the public Initialize entry. Verify retained volume residue and both independent claim/PV/CSI/Longhorn identities, NFS Service and trace projection, original key and passphrase Secret identities, the marker-verified Console key pair, and the three admitted Certificate resources. Do not write to storage, rewrite the completed record, rerun initialization Jobs, or regenerate any key. If one Console copy is missing, use the established repair only after the other recorded prerequisites pass. If the original tracked seed remains from a lost cleanup, delete it by UID after successful identity verification. Its absence is ordinary; a replacement seed blocks the path. Reuse `bootstrapRun.finish` behind an explicit complete-state boundary or extract the common verification as needed. Missing or drifted recorded dependents must fail prior to a policy inspector, scale, live runtime apply, or credential repair.
- [x] `platform/deploy/k3s/reconcile_test.go` — add the first red acceptance test, health/no-op and closed-stdin assertions, and early refusal coverage using the existing Initialize fixture as the seed. Record the evidence for bound data with identity and equality results rather than Secret values.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile(NoOp|RejectsIncompatibleState|Arguments)$' -count=1` proves no prompt, unchanged recorded resources, deliberate scope of writes, and a fault before workload changes.

### Optional developer checks

- [ ] PR 2.5.11 observes actual Pod UIDs, history data, retained packs and traces across a closed-stdin no-op and subsequent rollout.

## Phase 2 — Coordinate runtime and timeout-policy changes

### Changes

- [x] `platform/deploy/k3s/deploy.go` — reuse `inspectInvokeBudgets` and shared runtime rendering, exact routing boundary checks, and server-side nonpersistent preflight. Keep Initialize's existing requirement to direct a policy change to Reconcile. Arrange the shared execution so Reconcile can perform its policy decision and drain after routing dry-run but before applying any live routing or workloads. Continue validating the real admitted results. Preserve routing and chart-independent manifest inputs from the verified recorded state.
- [x] `platform/deploy/k3s/reconcile.go` — compare the installed backend's `cloud` arguments to `budgets.backendArguments()`. If the installed backend is missing and an engine exists, use the established conservative drain. If either known Deployment is already scaled to zero, finish observing that shutdown before reopening traffic. For a changed pair, stop the engine and then Go. Scope each scale to the maintained Deployment and its selected namespace. Check the expected selector and identity. Use an observed resource-version/replica precondition for scale and capture or reread the updated revision before trusting status. Poll for zero desired and observed replicas of the same recorded UID and generation, no terminating replicas, and no remaining selected Pods, including terminated or terminating Pods. Wait through the documented drain with bounded reads and diagnostics naming the stalled deployment. If a deployment is absent when first inspected, confirm its selected Pods are absent before accepting that it is stopped. A replacement or conflicting concurrent change must fail.
- [x] `platform/deploy/k3s/bootstrap_objects.go` — reuse the strict `listObjects` decoder with optional selector arguments for namespaced Pods and Invoke Services. Validate names, namespace, and expected managed labels of any deletion target. `platform/deploy/k3s/reconcile.go` deletes only obsolete management-namespace `loomspan-invoke-<positive budget nanoseconds>` Services with both installer ownership labels. Use the UID returned from the list with `deleteCoreObject`. Apply and verify the new budget Service and IngressRoute before cleanup. Preserve the current Service and all unrelated resources. A failed transition remains retryable from cluster state and does not roll back automatic resource updates.
- [x] `platform/deploy/k3s/rollout.go` and `deploy.go` — reuse the shared wait to verify both returned UID/generation/spec revisions and observed status. The healthy no-op returns in the initial verification pass without sleeps or Pod changes. An image update with unchanged timeout runs normal manifest application without a coordinated scale-to-zero. Report timeout names using the existing pass-local pending tracker. Use the one helper boundary for eventual Recover with PR 2.5.5. [PR 2.5.5](../tickets/PR-2.5.5-recover-cluster.md)
- [x] `platform/deploy/k3s/reconcile_test.go`, `deployment_fixture_test.go`, and `installer_test.go` — extend existing fixture event, generation, held readiness, Pod deletion and scale simulation to cover both old Ready replicas and interrupted coordinated drains. Verify default, maximum, engine and public budgets, API routing order, and retained mount and credential state. Verify denied or altered routing admission causes no scale or live route apply.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile(RequestedRevisions|MissionTimeout|Retry)' -count=1` proves coordinated ordering and repeat behavior.
- [x] `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1` verifies backend budget interpretation, Ready boundary, and real SQLite history behavior.

### Optional developer checks

- [ ] PR 2.5.11 observes actual changed timeout settings, workload drain and revision rollback-free retry, and public browser, REST and MCP ingress from the disposable cluster.

## Phase 3 — Document and verify Go Reconcile

### Changes

- [x] `platform/deploy/k3s/README.md` — add the Go Reconcile command and closed-stdin example in the Go installer preview, document which inputs come from the complete record, and connect the mounted timeout update procedure to the Go command. Record inspection-only resources and operator-visible downtime, stalling deployment errors, and reuse of the same invocation for retry. Preserve the established PowerShell procedure until PR 2.5.11 verifies retirement. Clarify that a compatible retry preserves the installation even during pre-v1 development.
- [x] Record exact test outcomes, local prerequisites or failures, and their follow-on owner in the testing plan. Update phase checkboxes with actual verification. The review covers revised CLI behavior, stored identity and credential checks, timeout consistency across interfaces, and ordered readiness.

### Automated verification

- [x] `go -C platform run ./cmd/loomspan-installer reconcile --help` shows the supported flags and makes no Kubernetes requests.
- [x] `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`, both existing Linux target builds, and Git diff checks pass. `pwsh` enables the existing PowerShell fixture suite.

### Optional developer checks

- [ ] Package the resulting binary in PR 2.5.8 and run the full operational procedure in PR 2.5.11. [PR 2.5.8](../tickets/PR-2.5.8-bundle-linux-installers.md) · [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Test Strategy

Run Go CLI fixtures against the existing fake kubectl process and isolated fixture state. First prove a compatible healthy Reconcile is currently missing. Reuse the versioned bootstrap fixture, initialized durable claims, the existing policy inspector simulation, and held rollout model. Compare stable identities and phase ordering in the event log and avoid outputting Secret values. Keep real SQLite and shipping backend policy checks in existing local suites. The [testing plan](PR-2.5.4-reconcile-requested-revisions-testing.md) specifies expected commands and exit criteria.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Healthy no-op preserves workload and storage identities with no prompt. Wait for the new revision even when an old Pod is Ready. | CLI resolves a complete installed record, leaves selected storage and keys alone, uses existing SSA runtime manifests and waits for both captured revisions. | `TestGoInstallerReconcileNoOp` records stable state and no scale or polling delay. `TestGoInstallerReconcileRequestedRevisions` holds each requested revision with an old Ready replica and checks withheld success. |
| Match settings after a timeout edit. Reject incompatible identity before workload changes. Retry a stalled rollout using the same data and keys. | Verify durable identities before runtime work, then preflight routing and drain/apply the new coordinated policy. Return the stalled deployment on deadline and leave applied state available for retry. | `TestGoInstallerReconcileMissionTimeout`, `TestGoInstallerReconcileRejectsIncompatibleState`, and `TestGoInstallerReconcileRetry` assert budget consistency, refusal ordering, and identity/Secret equality across both rollout and transition failures. |

## Risks and Rollback/Recovery

Maintain the documented single-operator boundary while editing `cloud.yaml` and running the command. Pending desired replicas are safe to retry after removing the reported fault. A failed drain can leave changed replica counts, and a failed live apply can leave part of the desired runtime graph in place. Retry from the same complete bootstrap and mounted configuration. The installer must not silently restore an older configuration or create replacement durable data. For incompatible or absent completed storage, follow the recorded resource fault and recovery procedure. PR 2.5.5 owns the Go disaster recovery path. [Recovery runbook](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery) · [PR 2.5.5](../tickets/PR-2.5.5-recover-cluster.md)

PR 2.5.5 should verify subsequent Reconcile against the completed recovery record. `verifyInstallation` currently calls `inspectBootstrapResidue`, which refuses the retained `loomspan-recovered-data` and `loomspan-recovered-history` PV names used by the PowerShell recovery procedure. Recognize recovered storage through the explicit recorded bindings and UIDs once Recover establishes them. Preserve ordinary Initialize's refusal of untracked retained PVs. [Reconcile verification](../../../platform/deploy/k3s/reconcile.go#L44) · [Bootstrap residue checks](../../../platform/deploy/k3s/bootstrap_state.go#L225) · [Recovery path](../../../platform/deploy/k3s/install.ps1#L603)

## References

- [Ticket](../tickets/PR-2.5.4-reconcile-requested-revisions.md) · [Research](../research/PR-2.5.4-reconcile-requested-revisions.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)
- [Bootstrap state](../../../platform/deploy/k3s/bootstrap_state.go) · [Runtime deployment](../../../platform/deploy/k3s/deploy.go) · [Requested revisions](../../../platform/deploy/k3s/rollout.go) · [PowerShell operator sequence](../../../platform/deploy/k3s/install.ps1)
- [Durable storage](../future/roadmap.md#durable-execution-traces) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy) · [Planned engine shutdown](../future/java-execution-engine-roadmap.md#planned-engine-shutdown)

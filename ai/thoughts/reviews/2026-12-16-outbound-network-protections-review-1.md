# Outbound network protections Code Review — Cycle 1

## Scope and Repository State

Full 5-Step Pipeline. Reviewed main at c1d699d against origin/main and inventoried staged (none), unstaged and untracked changes. Reviewed the guard and CNI, launch, manifests, installer and recovery paths, probes, build and acceptance fixtures, retention, extension integration, tests and operator guidance. Excluded unrelated historical artifact cleanup and preserved existing ticket and data-extension mode changes.

## Findings

### [P1] Check engine admission before bootstrap

- Location: `platform/deploy/k3s/initialize.go:420` and pre-fix `platform/deploy/k3s/deploy.go:272`.
- Scenario: Admission rejects or mutates the guarded deployment while probes pass.
- Impact: Initialize had prompted and persisted bootstrap before the failure. Recover and Reconcile could also reach state changes.
- Evidence: The added no-write assertion failed in TestGoInstallerInitializePolicyInspection.
- Fix: Render the requested engine image and dry-run admission in shared preflight, retaining actual apply validation.

### [P1] Preserve scale ownership when checking admission

- Location: `platform/deploy/k3s/initialize.go:427` and pre-fix `platform/deploy/k3s/deploy.go:272`.
- Scenario: The scale subresource owns zero replicas after a partial drain or maintenance stop.
- Impact: Applying one replica in the dry run conflicted before Reconcile could stage and restart the engine.
- Evidence: Modeling the existing scale ownership rule in dry runs reproduced a conflict on TestGoInstallerReconcileRetry/scale.
- Fix: Omit replicas from the admission-only request. Keep guarded live staging and scale operations unchanged.

### [P2] Require an independent public probe address

- Location: `platform/cmd/loomspan-cloud/probe.go:64` and `platform/internal/engineguard/profile.go:88`.
- Scenario: A different hostname resolves to the permitted shared ingress address. An unrelated ingress address outside the inventory was also accepted as an exception.
- Impact: A local HTTPS response could satisfy the outbound check, and the exception alone did not exclude other ports.
- Evidence: Hostname comparison and IsGlobalUnicast accepted globally numbered infrastructure. TestGuardProbe now covers a globally numbered excluded address, and TestGuardRules rejects uncovered ingress.
- Fix: Require ingress to be otherwise excluded and compare the pinned probe destination against the same exclusions before HTTPS.

## Findings Resolved in This Context

Resolved all three findings. Added an installer rehearsal for mixed revisions, a policy update and rollback preserving durable state. Updated probe guidance. Rechecked the changes and connected paths with no further actionable findings.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1 Private isolation | inet OUTPUT, exclusions, egress, IPv4 inventory | GuardRules, EngineEgress and GuardPreflight | Implemented, live receiver matrix open |
| 2 Public connectivity | DNS and public TCP/UDP rules, independent HTTPS | GuardRules, GuardProbe | Implemented, public protocol tests open |
| 3 Platform | Scoped ingress, unchanged authenticated readiness, pre-share policy and dial-only retries | DeploymentGraph, RetentionDialRetry, engine identities | Implemented, public authorization, Longhorn and CronJob evidence open |
| 4 Inputs and credentials | Central socket boundary and TenantVertexPolicy | InvocationCutoverTest and TenantVertexPolicyTest | Partial qualification, additional providers, translations and redirects open |
| 5 Startup | CNI chain, marker, launcher, restricted pod | GuardSetup, GuardLauncher, lifecycle fixture | Implemented, live startup and controller loss open |
| 6 Operations | Node packaging, protected label, shared preflight and rollout | Bundle, candidate, maintenance, retry and recovery fixtures | Implemented, designated rehearsals open |

## Active Project Guardrails

None recorded in design-lens. Preserved product intent, credential separation and diagnostic fidelity.

## Open Questions and Assumptions

The trusted administrator maintains current route, NAT and node inventory and restricts admission and label writers. The marker attests to setup only.

## Verification Results

- FAIL then PASS — `cd platform && go test ./deploy/k3s -run "TestGoInstallerReconcileRetry/scale|TestGoInstallerInitializePolicyInspection/runtime_deployment" -count=1` — reproduced both admission defects, then confirmed fixes.
- PASS — `cd platform && go test ./internal/engineguard ./deploy/k3s ./internal/cloudbackend ./cmd/loomspan-cloud ./internal/buildtool -run "Guard|EngineEgress|RetentionDial|InstallerBundle" -count=1 && go test ./... -count=1`.
- PASS — `cd platform && go test ./deploy/k3s -run TestGuardRevisionMaintenance -count=1` — added separately after launching the full suite.
- PASS — `python3 execution-engine/build-pinned.py --framework-source ../loomspan-framework` — 80 tests, zero skipped.
- PASS — `git diff --check`.
- PASS — `bash -n execution-engine/verify-image.sh && sh -n execution-engine/src/main/docker/guard-launch.sh`.
- NOT RUN — Designated K3s, image and privileged installation checks. No live environment authorized.

## Residual Risks and Optional Developer Checks

All six live release gates remain open per the testing plan. Offline doubles cannot establish kernel behavior, real translation, provider credentials, actual mounts, node restarts or replacement-cluster recovery.

## Disposition

fixes-applied

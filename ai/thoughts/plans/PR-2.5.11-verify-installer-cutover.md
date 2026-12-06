# PR 2.5.11 installer cutover implementation plan

## Overview

Prove the packaged Go installer on an eligible disposable K3s installation, then retire the PowerShell entry point. [Ticket](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Research](../research/PR-2.5.11-verify-installer-cutover.md)

## Current State

Planning started at `c239c25aa11995703d06693a2728af711e7b5629` with a clean index and pending PR 2.5.9 work. The final source snapshot used `5a3ec003164bd03628a6698cc23cde8cd3b86144` with the changes scoped to this ticket.

`platform/deploy/k3s/cli.go` already exposes the five operations through the packaged executable. `bootstrap_state.go` stores ordered storage and credential checkpoints in the `bootstrap.json` ConfigMap data entry. `bootstrap_storage.go` validates the Longhorn bindings and share, and `rollout.go` checks both requested Deployment UID, generation, template and replica state. The detailed K3s guide's storage snippets still use flat PowerShell checkpoint fields. The release bundle guide lacks the phase's pre-v1 fresh-install disclosure. [Packaged guide](../../../docs/runbook-k3s.md) · [Detailed guide](../../../platform/deploy/k3s/README.md) · [Phase policy](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)

## Desired End State

A checksum-verified bundle works from an unpacked directory. Its installed workloads match the two verified image indexes and their platform manifests. Linux evidence covers all five commands and the adverse storage, rollout and restoration cases. WSL2 evidence covers a separate clean first installation from the Linux bundle in that shell. Cross-node evidence proves real encrypted share locking and rename visibility. After those checks, remove the old installer entry point and its exclusive support, then verify rebuilt bundles and hand the evidence to PR 2.5.17.

## Scope

### In scope

- Packaged documentation, real lifecycle and storage evidence, bundle reassembly, and retirement of `platform/deploy/k3s/install.ps1` after the verification gate.
- Browser serving-status observation using an authorized fixture account. Preserve the public browser, REST and MCP hostname and existing application-scoped authorization. Use the established REST/MCP views for scope verification where the existing rehearsal can do so, without adding interfaces. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

### Out of scope

- Live production targets, replacement host kernels or permanent hypervisor changes, public publication, and unrelated PowerShell build tooling. PR 2.5.18 owns native Arm, and PR 2.5.19 owns anonymous GHCR and public release verification. [Phase completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

## Active Project Guardrails

The design lens records no active project guardrails. Keep the explicit selected context, existing engine network policy and immutable storage records. Record scoped Kubernetes metadata, checksums and equality results. Keep Secret contents, kubeconfigs, the Longhorn share-manager Pod spec, raw credentials and raw operator configuration out of retained evidence. [Design lens](../design-lens.md) · [Longhorn evidence boundary](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites)

## Impact and Risk Analysis

The available Docker and Ubuntu WSL2 host kernel omits `CONFIG_ISCSI_TCP` and `CONFIG_SCSI_ISCSI_ATTRS`. A K3s container on that kernel cannot supply the repo's default Longhorn v1 prerequisites. The existing single-node Phase 1 runner provisions local PVs and different credentials. Reusing it as cutover proof would also conceal the cross-node NFS behavior. Hyper-V read access returned insufficient administrator permission and the WSL2 user cannot access `/dev/kvm`; no separate eligible Linux guests or designated cluster context were established. [Research environment inventory](../research/PR-2.5.11-verify-installer-cutover.md#dependencies-and-operational-constraints)

## Implementation Approach

Use the existing bundle, read-only `check`, and documented lifecycle commands throughout. Do useful documentation and archive verification now. Run the live procedure if a designated eligible fixture becomes available. Keep cluster observations, emulator or fixture results, and later public verification distinguishable in the test evidence.

## Phase 1 — Prepare the shipped runbooks and verify the exact bundles

### Changes

- [x] `docs/runbook-k3s.md` puts the Phase 5 pre-v1 fresh-install policy near the introduction and preserves Reconcile and Recover protection for compatible installations. It retains WSL2 context selection, Supabase/Postgres inputs and two independent image overrides. [Phase policy](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)
- [x] `platform/deploy/k3s/README.md` shows Linux and WSL2 operators how to discover PVs, Longhorn handles, the NFS Service and the trace projection and compare them to the three Go bootstrap facts. The PowerShell examples remain available in separately labeled sections. [Go storage inspection](../../../platform/deploy/k3s/README.md#inspect-go-installation-storage)
- [x] The two-node shell probe selects both nodes by their hostname labels and checks their actual Pod assignment before file and lock checks. The guide distinguishes operator from node registry access. Recovery preserves the matched PostgreSQL and volume backups, original passphrase and variable key, fresh TLS and Console credentials, and explicit `--empty-history` choice. [Trace probe](../../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking) · [Recovery](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)
- [x] `TestInstallerBundleRunbookLinks` covers the extracted disclosure and links, Go bootstrap inspection and POSIX probe. It uses the existing package helpers.

### Automated verification

- [x] The extracted runbook regression failed before the change and passed in the corrected WSL2 bundle verification. Both built archives, sidecars, CLI versions and the amd64 fixture defaults and overrides passed. [Implementation verification](PR-2.5.11-verify-installer-cutover-testing.md#implementation-verification)

### Optional developer checks

None.

## Phase 2 — Execute the eligible disposable rehearsal

### Changes

- [x] Qualified two separately booted disposable Linux guests with `iscsi_tcp`, active `iscsid`, cryptsetup, NFSv4.1, Longhorn 1.13, Traefik 3.8 and a Ready cert-manager issuer. The actual two-node trace probe verified the required NFS isolation. Read-only inspection predates installation. [Guest qualification](PR-2.5.11-verify-installer-cutover-testing.md#disposable-guest-qualification)
- [x] Used the private node-reachable registry and verified both raw indexes and actual installed platform manifests. The engine fix rebuilt its workload index and preserved the retained backend index. [Replacement artifact and runtime evidence](PR-2.5.11-verify-installer-cutover-testing.md#corrected-engine-and-replacement-bundles)
- [x] Ran the Linux lifecycle, independent WSL2 first install and different-node encrypted storage probe. The actual signed-in Console and REST status distinguished cluster readiness from the restored publication's temporary serving unavailability and later serving state. [Recovery](PR-2.5.11-verify-installer-cutover-testing.md#live-linux-recovery-into-a-replacement-cluster)

### Automated verification

- [x] All five real Linux commands passed on eligible guests. WSL2 first install and the two-node lock and rename probe passed against actual encrypted Longhorn mounts. [Linux](PR-2.5.11-verify-installer-cutover-testing.md#live-linux-rehearsal-with-the-corrected-engine) · [WSL2](PR-2.5.11-verify-installer-cutover-testing.md#independent-native-wsl2-first-installation)

### Optional developer checks

None. Linux, WSL2 and cross-node gates are required acceptance.

## Phase 3 — Retire the PowerShell entry point and rebuild

### Changes

- [x] After the required Phase 2 checks, removed `platform/deploy/k3s/install.ps1` and its exclusive tests and helpers. Kept the shared `TestMain` dispatch, `setupKubectlFixture`, fixture handlers and shared manifest assertions.
- [x] Removed active installer script links and legacy instructions, updated the Phase 5 entry-point link, and retained the pinned engine builds and image smoke.
- [x] Rebuilt both Linux bundles with the exact-pin bundler and recorded both checksum pairs, live-matching executables and manifests, and OCI indexes. Preserved the prior candidate archives for audit and handed forward the corrected final pair. [Final artifact handoff](PR-2.5.11-verify-installer-cutover-testing.md#final-post-retirement-bundles-for-pr-2517)

### Automated verification

- [x] Ran the final reference search, bundled guide and archive checks, shared Go fixtures and packaged smoke. Final executables, manifests and image selections matched the live trial bytes. [Final verification and artifact handoff](PR-2.5.11-verify-installer-cutover-testing.md#final-post-retirement-bundles-for-pr-2517)

### Optional developer checks

None. Optional future hardware and public-path checks belong to PRs 2.5.18 and 2.5.19.

## Test Strategy

Use exact retained OCI artifacts and the actual unpacked CLI with scoped fixture kubectl for routine tests. Prove storage, networking, true deployment readiness, and independent app restoration only against eligible disposable infrastructure. Preserve the proof distinction when documenting a missing environment.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code and documentation | Required evidence |
| --- | --- | --- |
| Five Linux outcomes, drift refusal, timeout/retry and recovery with application restoration still pending | Existing CLI, `verifyInstallation`, `requestedDeployment.ready` and app diagnostics | Exact binary and contexts, return/output conditions, two image/index/manifest mappings, Kubernetes identities, then scoped serving status |
| WSL2 first install | Unpacked Linux guide and CLI | Native `kubectl` in WSL2 reaches new installation, correct architecture, operator test inputs and genuine Ready deployments |
| Cross-node encrypted share | Detailed guide trace projections, lock and rename commands | Distinct named nodes, bound encrypted source volume and both mounts, exact contention 91 and release 0, rename contents and temporary path evidence |
| Bundled instructions after retirement | Final two archives, runbook extraction test, removal of installer script and exclusive harness | Checksum and guide review from extracted roots, relative Supabase SQL/config links, beta fresh-install disclosure, packaged calls |

## Risks and Rollback/Recovery

Use matching PostgreSQL/Longhorn backups and never provision against an undisclosed or production context. Scope any injected failure to disposable fixture resources with a defined reversible change. If environment qualification or any required observation is unavailable, keep the PowerShell entry point, record what remains pending and what would unblock it, and preserve local artifact history. When available, repeat the missing live gate before review or a local completion commit.

## Developer-approved engine startup fix

The live Linux rehearsal found that Framework rejects the Cloud wrapper's `loomspan.cloud.engine.termination-message-path` deployment argument under its strict `loomspan` prefix. The developer approved correcting the Cloud-owned wrapper configuration and its manifest directly, rebuilding the engine image index and installer bundles, and rerunning the live rehearsal before independent review and a local commit. Move the wrapper-only settings together to a Cloud-owned prefix outside Framework's `loomspan` tree and update their callers and diagnostics. Keep Framework's strict binding and the documented authenticated readiness requirements. Preserve the original image and bundle identities in the audit evidence and record the replacement image and bundle identities for later tickets. Keep the backend index if its inputs and bytes remain unchanged. Do not sync or publish. [Live evidence](PR-2.5.11-verify-installer-cutover-testing.md#live-linux-rehearsal-after-host-recovery) · [Engine startup and readiness](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## References

- [Detailed K3s operations](../../../platform/deploy/k3s/README.md)
- [Phase 5 installer boundary](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)
- [Installer bundle artifacts](PR-2.5.8-bundle-linux-installers-testing.md#artifact-handoff)

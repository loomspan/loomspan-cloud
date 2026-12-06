# PR 2.5.11 — Prove the installer lifecycle and retire the PowerShell entry point

## Outcome

Operators can use the packaged Go installer, its runbooks and kubectl for the entire installation lifecycle.

## Requirements

Use the same packaged CLI and manifests for local overrides and released defaults. Rehearse both workload overrides from a registry reachable by a disposable K3s cluster, then capture the actual running image identities. WSL2 is the Windows operator path: establish access with kubectl inside that shell and perform a first installation using its Linux bundle. PR 2.5.18 exercises the native Arm runtime when suitable local hardware is available.

Distinguish a prerequisite that check can inspect from evidence requiring two different nodes. Preserve the encrypted shared-volume lock contention/release and atomic rename/visibility procedure. Describe the matching Postgres/Longhorn backups, keys and explicit empty-history decision in the recovery path. Update affected docs and tests before retiring the PowerShell installer. Do not remove unrelated PowerShell build tools.

Extend the existing Linux and WSL2 checks to the packaged entry point before retiring the old PowerShell installer and its obsolete test expectations.

## Acceptance criteria

- [ ] On Linux, verify the five CLI outcomes, including a refused unsafe storage change, requested-revision timeout/retry and recovery with applications still restoring. Record actual resource and workload identities with secrets omitted.
- [ ] From WSL2, use the matching Linux bundle and kubectl context to complete a first installation. If the agreed lifecycle or WSL2 check is unavailable, leave retirement pending.
- [ ] Separately verify the shared-volume contract using pods on two different named K3s nodes. Record lock contention while held, success after release and rename visibility. WSL2 is the administration host for its first-install check; the two-node storage probe can use another eligible cluster.
- [ ] Follow the runbooks from the bundle after retirement. Confirm they name the new entry point, use operator-supplied Supabase/Postgres inputs and explicitly disclose the pre-v1 fresh-install policy.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking)

## Context

Retire only the cluster installer entry point once its Go replacement has passed the agreed checks. PR 2.5.8 can package the candidate first; repeat its bundle checks with the final runbook and transfer the evidence to PR 2.5.17.

Depends on [PR 2.5.5](PR-2.5.5-recover-cluster.md), [PR 2.5.7](PR-2.5.7-build-multiarch-images.md), [PR 2.5.8](PR-2.5.8-bundle-linux-installers.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Deployment cutover depends on real cluster and recovery evidence.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

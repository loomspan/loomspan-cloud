# PR 2.5.4 — Reconcile an existing installation to the requested revisions

## Outcome

Operators can apply or finish an update without replacing valid storage, credentials or configuration.

## Requirements

Carry the selected context, durable cloud.yaml, existing Secret references, capacities and recorded volume identities into a compatible update. Preserve the existing timeout-policy change procedure across ingress, engine and Go. Routine reconciliation reuses the saved passphrase and keys and works with closed stdin. The pre-v1 fresh-install policy doesn't authorize reinitializing a compatible installation during a retry.

For an image change, success means both requested rollouts have reached their desired revisions. An old Ready pod, an accepted manifest or one healthy deployment cannot satisfy this condition. The Go backend's application-publication reconciliation is separate from this operator command.

When a wait times out, report the stalled deployment, leave the applied update in place, and allow a retry. A healthy no-op returns immediately.

## Acceptance criteria

- [ ] Record the workload and storage identities before a no-op Reconcile. Verify no pod restart or credential prompt. For an update, capture the interval with an old pod Ready and show the command waits for the new revision.
- [ ] Change the timeout policy and verify consistent deployed settings. Force an incompatible storage identity and verify the fault is reported before workload changes. Repeat the stalled-rollout retry with the same data and keys.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface)

## Context

Check that a stalled update exits nonzero and names the stalled deployment. After correction the same requested revision becomes Ready and previously stored packs, traces, configuration, keys and history remain usable. [Durable storage contract](../future/roadmap.md#durable-execution-traces)

Depends on [PR 2.5.3](PR-2.5.3-initialize-ready-deployments.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Updates and resumability affect durable state and ordering across deployments.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

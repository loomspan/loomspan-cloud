# PR 2.5.5 — Recover a cluster and report its readiness

## Outcome

Operators can recover a compatible installation after cluster loss and then verify per-application serving status.

## Requirements

The recovery inputs are the matching Postgres database and surviving or restored encrypted filesystems, including the durable YAML and protected application-variable key. The operator provides the original saved passphrase. Rebuild the trace projection and use fresh replacement-cluster TLS and Console credentials. Restore the original variable key so Go can authenticate the database check value. Validate the restored history database, or initialize both history tables empty only on the explicit empty-history path.

Recovery belongs to the cluster operator. Application serving diagnostics belong to the existing authorized Console views. Kubernetes readiness and application-by-application restore progress are distinct milestones.

Print “Cluster recovery complete”, then the Console URL and operator direction to verify application status only after valid recovery and both requested revisions are Ready.

## Acceptance criteria

- [ ] Recover compatible data and verify a retained pack, uploaded trace and existing history records. Exercise the explicit empty-history case separately. A wrong key, unusable history without explicit opt-in, or invalid storage input withholds success.
- [ ] Hold one desired deployment unready after the storage checks pass. Verify neither the completion message nor success URL appears. With both Ready and an application restore still pending, verify the exact message, URL and operator direction to the application's serving status.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

## Context

Verify release of the backend and engine at their requested revisions separately from a successful per-namespace restore. Hand this distinction to PR 2.5.11 for the runbook and WSL2/Linux rehearsals. [Per-namespace restoration](../future/go-backend-roadmap.md#observe-live-engines)

Depends on [PR 2.5.3](PR-2.5.3-initialize-ready-deployments.md), [PR 2.5.4](PR-2.5.4-reconcile-requested-revisions.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Disaster recovery spans database, cryptographic and storage identities.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

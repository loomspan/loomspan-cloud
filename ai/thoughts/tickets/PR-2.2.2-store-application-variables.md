# PR 2.2.2 — Store write-only application variables and recover their encryption key

## Outcome

A Manager can save and rotate private application values. The recovered environment can decrypt existing settings using its original key.

## Requirements

- Support authorized list/set/replace/remove through shared operations and REST. Reads expose names and nonblank configured status only. Concurrent edits use the last saved edit. Encrypt values before Postgres writes using a per-environment key supplied to Go by Kubernetes Secret. On installation save a protected operator-only recovery copy on the shared volume outside workload mounts and include it in the protected off-cluster backup procedure. Restore that key before starting Go against recovered data. Installer reruns must preserve decryptability.

## Acceptance criteria

- [ ] Set, replace and remove a variable, including overlapping edits. Observe only names and configuration status, verify encrypted persisted values, rerun installation and recover using the backed-up key against existing data.
- [ ] Verify the recovery copy is operator-only, excluded from workload mounts and covered by the protected off-cluster backup procedure. A different namespace cannot read or edit this application's settings.

## Context

Builds on the completed Phase 1 Go backend. [Encryption and variables](../future/go-backend-roadmap.md#application-variables) · [Variable corpus](../future/application-variable-conformance.md) · [ZIP variable rules](../future/publication-package-format.md#application-variables) · [Runtime and credentials](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes secret persistence, access boundaries and installer recovery.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

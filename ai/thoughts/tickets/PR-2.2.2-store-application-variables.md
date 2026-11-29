# PR 2.2.2 — Store write-only application variables and recover their encryption key

## Outcome

A Manager can set, replace and remove private application variable values. The recovered environment can decrypt existing settings using its original key.

## Requirements

- Support authorized list/set/replace/remove through shared operations and REST. List only saved names, each with `configured: true`. Removal deletes the entry. Missing pack references appear in validation feedback. Apply the same case-sensitive name grammar and 256 UTF-8 byte limit to edits and Cloud pack discovery. Reject empty or whitespace-only values, preserve accepted strings exactly, and enforce the REST PUT body limit of 64 KiB. Concurrent edits use the last saved edit. Encrypt values before Postgres writes using a per-environment key supplied to Go by Kubernetes Secret. On installation save a protected operator-only recovery copy on the shared volume outside workload mounts and include it in the protected off-cluster backup procedure. Restore that key before starting Go against recovered data. At initial provisioning store an authenticated encrypted check value in Postgres. On startup verify the supplied key against it before readiness. A missing, malformed or wrong key keeps Go unready. Preserve existing ciphertext and the check value on failure. Installer reruns and recovery use the same key. Environment key rotation is outside V1.

- For listing, staging validation and explicit validation, query configured names in the destination namespace. Row presence establishes that a name has a saved nonblank value. These reads do not fetch ciphertext or decrypt variable values. Publish, Restart and restore use the internal value reader for the distinct names referenced by the selected ZIP.

## Acceptance criteria

- [ ] Set, replace and remove a variable, including overlapping edits. Observe only names and configuration status, verify encrypted persisted values, rerun installation and recover using the backed-up key against existing data.
- [ ] Cover names at 256 and 257 UTF-8 bytes (including multibyte characters) through edits and pack discovery, PUT bodies at 65,536 and 65,537 bytes, blank edits preserving the prior value, and exact round trips of nonblank values with whitespace through the internal reader. Verify removal drops the name even if a staged pack references it.
- [ ] Start with a missing, malformed, and correctly sized wrong key against initialized data. Verify readiness fails, then restore the original key and verify existing values decrypt.
- [ ] Verify the recovery copy is operator-only, excluded from workload mounts and covered by the protected off-cluster backup procedure. A different namespace cannot read or edit this application's settings.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Builds on the completed Phase 1 Go backend. [Encryption and variables](../future/go-backend-roadmap.md#application-variables) · [Variable corpus](../future/application-variable-conformance.md) · [ZIP variable rules](../future/publication-package-format.md#application-variables) · [Runtime and credentials](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes secret persistence, access boundaries and installer recovery.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

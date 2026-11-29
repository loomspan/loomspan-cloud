# PR 2.2.1 — Keep publication identity and operation history across repeated publications

## Outcome

Give each accepted operation an independently addressable durable receipt while keeping a stable identity for the published pack. Recovery must be able to tell a never-dispatched operation from one Java may have received.

## Requirements

- Use Publish for the Go engine client method, its result and disposition types, and their callers and tests. Rename the existing client symbols in place as part of this ticket. The wire route is `POST /internal/v1/publish`. [Engine API](../future/execution-engine-api.md#internal-api-requests)
- Keep one receipt per acceptance. Enforce uniqueness of `(namespace, target_version)` among Publish receipts only. The originating Publish receipt owns the version, exact revision and digest, publisher (`actor`) and first confirmation (`confirmed_at`). Each Restart has its own receipt and confirmation time for that same version. Request ID, publication version and process-local generation ID remain distinct.
- Migrate the application's current pointer from target version to the namespace-scoped request ID of the originating successful Publish. Resolve existing pointers through their original Publish rows before replacing the foreign key. When a confirmation qualifies to advance current, point to the originating Publish for the confirmed target, including when confirming a Restart. API responses continue to expose the publication version. Use receipts across both operation types for latest acceptance and last confirmation.
- Publish allocates a fresh opaque version and request ID. Restart allocates a fresh request ID against the selected current version. Under the application row lock (SELECT ... FOR UPDATE), check that the digest names a retained regular file within the application's pack directory and commit the receipt with its revision and digest. That reference protects the bytes. Release the lock before reading and verifying the ZIP for execution. Acceptance precedes validation/placement failure even when the engine is already known offline. A selection warning or already-published result creates neither ID nor version.
- Before Go can send a Publish request to the engine, durably associate the operation with the original pod UID and JVM instance. Support the pre-Restart generation ID or explicit observed absence. A crash after this write permits uncertainty even if no bytes actually left. Preserve this evidence so recovery can close a provably unsent operation using the [existing failed receipt](../future/phase-2-rest-api.md#publication-and-packs) or reconcile a possibly dispatched engine Publish request.
- Record success and update current in one Postgres transaction. Advance current only if no newer Publish or Restart has been accepted, even if still queued. Query latest by acceptance order, last confirmation by confirmation time and operation type, individual outcomes by ID. The administrative file log is best effort. Intermediate schema and API shapes may change across tickets.

- Keep the request actor and acceptance order with the protected revision. A newer acceptance counts even if it subsequently fails. A late success always records the time Go confirmed that specific request. Neither a newer failure nor a later status read can promote the older success to current. Use the existing embedded Goose migration and startup locking conventions. [Confirmation transaction](../future/go-backend-roadmap.md#unconfirmed-publications) · [Database startup](../future/go-backend-roadmap.md#go-backend-configuration)

## Acceptance criteria

- [ ] Exercise the existing Publish path through acceptance, failure, confirmation and by-ID lookup. A newer queued request prevents an older late success from changing current. The late success still updates its own receipt and last confirmation.
- [ ] Represent two Restart receipts against one version and retrieve both independently. After both Restarts succeed, current still references the originating Publish and history shows its actor and confirmation time once. Last confirmation identifies the last Restart. Migrate a Phase 1 current publication and verify its version and original bytes still resolve.
- [ ] At each side of the durable dispatch write, interrupt Go and inspect the committed state. Only the pre-write case establishes that engine Publish was never sent. Admission and simulated pack removal in either order leave an accepted ZIP protected or an unaccepted request asking for re-upload.

- [ ] Start with P durably current. Lose A's engine Publish reply, accept B, then fail B and confirm A. A reads succeeded with its confirmation time, B remains latest and failed, and P remains current for recovery. Verify all three facts from durable state after reopening the store.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Builds on the completed Phase 1 Go backend. [Request schema](../../../platform/internal/cloudbackend/migrations/00004_publication_requests.sql) · [Pack history](../future/go-backend-roadmap.md#pack-history) · [Request ordering](../future/go-backend-roadmap.md#unconfirmed-publications) · [Phase 1 Publish](PR-2.1.6-first-publication.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes persisted identities and the transaction boundary around an external side effect.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

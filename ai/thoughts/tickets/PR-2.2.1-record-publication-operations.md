# PR 2.2.1 — Keep publication identity and operation history across repeated installs

## Outcome

Give each accepted operation an independently addressable durable receipt while keeping a stable identity for the published pack. Recovery must be able to tell a never-dispatched operation from one Java may have received.

## Requirements

- Carry forward Phase 1 acceptance order, namespace-scoped request lookup, current-publication pointer and exact revision/digest references. The existing schema permits only Publish and makes its target version unique per namespace. Allow multiple Restart receipts for a single published version. Preserve original publisher and first confirmation time. Treat request ID, publication version and process-local generation ID as distinct identities.
- Publish allocates a fresh opaque version and request ID. Restart allocates a fresh request ID against the selected current version. Under the application row lock (SELECT ... FOR UPDATE), check the selected ZIP exists and commit its protection and the accepted operation together. Release the lock before engine work. Acceptance precedes validation/placement failure even when the engine is already known offline. A selection warning or already-published result creates neither ID nor version.
- Before Install can leave Go, durably associate the operation with the original pod UID and JVM instance. Support the pre-Restart generation ID or explicit observed absence. A crash after this write permits uncertainty even if no bytes actually left. A queued or pre-Install operation that provably never crossed that boundary can be closed as interrupted. Preserve evidence needed to reconcile after the caller leaves or Go restarts.
- Record success and update current in one Postgres transaction. Advance current only if no newer Publish or Restart has been accepted, even if still queued. Query latest by acceptance order, last confirmation by confirmation time and operation type, individual outcomes by ID. The administrative file log is best effort. Intermediate schema and API shapes may change across tickets.

- Keep the request actor and acceptance order with the protected revision. A newer acceptance counts even if it subsequently fails. A late success always records the time Go confirmed that specific request. Neither a newer failure nor a later status read can promote the older success to current. Use the existing embedded Goose migration and startup locking conventions. [Confirmation transaction](../future/go-backend-roadmap.md#unconfirmed-publications) · [Database startup](../future/go-backend-roadmap.md#go-backend-configuration)

## Acceptance criteria

- [ ] Exercise the existing Publish path through acceptance, failure, confirmation and by-ID lookup. A newer queued request prevents an older late success from changing current. The late success still updates its own receipt and last confirmation.
- [ ] Represent two Restart receipts against one version and retrieve both independently. Pack history retains one original publisher and first-confirmation timestamp. Existing confirmed publications still resolve to the correct original bytes.
- [ ] At each side of the durable dispatch write, interrupt Go and inspect the committed state. Only the pre-write case establishes that Install was never sent. Admission and simulated pack removal in either order leave an accepted ZIP protected or an unaccepted request asking for re-upload.

- [ ] Start with P durably current. Lose A's Install reply, accept B, then fail B and confirm A. A reads succeeded with its confirmation time, B remains latest and failed, and P remains current for recovery. Verify all three facts from durable state after reopening the store.

## Context

Builds on the completed Phase 1 Go backend. [Request schema](../../../platform/internal/cloudbackend/migrations/00004_publication_requests.sql) · [Pack history](../future/go-backend-roadmap.md#pack-history) · [Request ordering](../future/go-backend-roadmap.md#unconfirmed-publications) · [Phase 1 Publish](PR-2.1.6-first-publication.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes persisted identities and the transaction boundary around an external side effect.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

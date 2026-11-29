# PR 2.2.1 implementation handoff

Base commit `05fa9f8766ad047c68455ab4e17bee82e9ff5b53`. The [ticket](../tickets/PR-2.2.1-record-publication-operations.md), [implementation plan](../plans/PR-2.2.1-record-publication-operations.md), and [test plan](../plans/PR-2.2.1-record-publication-operations-testing.md) define the scope.

## Durable identity and dispatch

`00005_publication_operation_identity.sql` migrates the application pointer from version to the namespace-scoped request ID of the successful originating Publish. The migration fails if a non-null old pointer cannot resolve to that origin. The application pointer is foreign-keyed by namespace and request ID. The originating Publish retains its version, revision, ZIP digest, actor and first confirmation. The partial unique index applies to Publish rows. Two independently accepted Restart rows can reference the same exact version and pack.

The developer authorized destructive pre-release migration changes with no active deployments. The migration removes legacy pending rows without an original pod and JVM. Phase 1 could send Publish before writing that identity, so those rows could not establish whether the engine received the request. The migration retains staged data, successful pointers, completed or unconfirmed outcomes, and any pending row with recorded original identity.

`postgresPublicationStore.accept` and `acceptRestart` share the authorized application row lock, retained regular-file metadata check, receipt insertion and uncertain commit handling. Restart pins the current successful Publish. Missing bytes and selection outcomes return before receipt allocation. Accepted requests persist their revision and digest before releasing the row lock. Dispatch reads and hashes the original ZIP through the confined pack store after admission.

`publicationOperations.dispatchPublish` commits the original pod UID and JVM before calling `applicationclient.Client.Publish`. It rechecks placement after the database write and sends only to the selected identity. Missing acknowledgment of the database write or an ineligible placement ends the accepted attempt before an engine send. Outcome writes preserve the marker. Restart-ready storage supports a prior generation or explicit observed absence along with the original engine identity. [Dispatch and confirmation contract](../future/go-backend-roadmap.md#unconfirmed-publications)

`postgresPublicationStore.record` writes success and, when the request is still the latest accepted operation, advances current to the originating Publish in the same transaction. A late success updates that request's outcome and confirmation time even if its successor remains queued or has failed. `latestReceipt` reads by acceptance order and `lastConfirmation` reads by confirmation time. The signed-owner by-ID REST wire and engine `POST /internal/v1/publish` endpoint retain their existing routes.

## Acceptance evidence

| Criterion | Executable evidence |
| --- | --- |
| Exercise Publish admission, failure, confirmation, authorized by-ID lookup, and a later queued operation | `TestPublicationRequestIntegration/durable_requests_and_scoped_REST`, `terminal_transactions_preserve_first_confirmation_and_latest_acceptance`, and `TestPublishPlacement` |
| Preserve Phase 1 current bytes and provenance across migration and same-version Restart receipts | `TestPublicationRequestIntegration/upgrade_keeps_staged_advice_and_pack` migrates a distinct original request and version and compares exact retained bytes and saved validation advice. `restart_receipts_share_origin` reads each distinct Restart and its origin through signed-owner GET, rejects a duplicate Publish version, and verifies last confirmation and the original pointer. |
| Interrupt around the committed dispatch marker and exercise both simulated retention orderings | `TestPublicationDispatchPersistence` terminates a Go fixture process before and after the real SQL marker, then reopens the database to verify the ID, digest, status and engine evidence. `TestPublishPlacement` uses an independent SQL pool to observe the committed marker on wire receipt and checks failed writes and placement change while the marker is blocked. `receipt_protects_ZIP_across_retention` checks both lock orderings. |
| Keep P durably current when B fails and A confirms late | `terminal_transactions_preserve_first_confirmation_and_latest_acceptance/failed_Publish` reopens SQL and verifies P's current version, B's failed latest receipt, and A's separate receipt and later confirmation. |

## Verification

Go commands ran from `platform/` with the disposable loopback PostgreSQL fixture. The broad run additionally enabled local Java integration against the verified pinned wrapper.

- Red `go test ./internal/cloudbackend -run '^TestPublicationRequestIntegration/restart_receipts_share_origin$' -count=1 -v` failed against Phase 1 with SQLSTATE 23514 from the Publish-only operation constraint. After migration and fixture expansion, the same command passed, including a provenance check with distinct original publisher and Restart actor.
- `go test ./internal/cloudbackend -run '^Test(PublicationRequestIntegration|PublicationDispatchPersistence|PublishPlacement|PostgresMigrationIntegration)$' -count=1 -v` passed with all named tests and PostgreSQL subtests, including both interruption boundaries.
- `go test ./internal/cloudbackend -run 'Test(PostgresMigrationIntegration|PublicationRequestIntegration|PostgresOwnerApplicationsIntegration|PostgresStagingIntegration|InvokePlacementIntegration)$' -count=1` passed.
- `go test ./internal/applicationclient ./internal/cloudbackend -count=1` passed.
- `go test ./... -count=1` passed with the local PostgreSQL and Java fixtures.
- `git diff --check` and a Python AST parse of the Phase 1 ingress runner passed from the repository root.

## Handoff

PR 2.2.6 owns historical reviewed selection and the rest of retention eligibility. PR 2.2.7 owns the history and download routes. PR 2.2.8 owns the Restart handler and live capture and confirmation of generation evidence. PR 2.2.9 owns recovery and reconciliation of the original pod and JVM. PR 2.2.10 uses the latest and last-confirmation store queries for status. See the [Phase 2 handoff](../phases/go-backend-phase-2-publication-lifecycle.md#handoff).

The [Phase 1 ingress runner](../../../platform/deploy/k3s/phase1-acceptance/verify.py) resolves the new durable request pointer while keeping publication versions in its evidence. The updated runner passed Python parsing. The integrated ingress and Java replacement walkthrough belongs to [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md). No configured cluster was contacted for this ticket.

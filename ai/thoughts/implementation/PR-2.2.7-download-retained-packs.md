# PR 2.2.7 implementation handoff

## Retained history and exact selectors

Full Cloud registers Manager-authorized GET routes for pack history and downloads. The history operation reads staged revisions and successful originating Publish receipts in one read-only PostgreSQL snapshot. It compares each entry against its own application's staged or originating-publication pointer. It loads saved validation only when requested, including its original completion time. A same-version Restart leaves the originating entry intact, and an older Publish that confirms late appears while its ZIP is retained. [Pack history](../future/go-backend-roadmap.md#pack-history)

History closes the database transaction before verifying stored ZIPs and checks each physical digest once. A download resolves the exact opaque revision ID or publication version within the authorized namespace, then reads the digest-derived path and verifies the bounded original ZIP. It returns the unchanged bytes, lowercase SHA-256 and a private no-store response. Missing and invalid files are unavailable selections. An operational database or filesystem failure returns a JSON 503 without backend details. Both operations work offline and leave file modification times and protection references intact. [Phase 2 REST contract](../future/phase-2-rest-api.md#publication-and-packs)

## Acceptance evidence

| Criterion | Evidence |
| --- | --- |
| Offline history, metadata and advisory feedback | `TestRetainedPackHistoryIntegration` verifies empty arrays, original stager and publisher, original timestamps, independent current markers, omitted and nullable validation, and exact saved diagnostics after an unavailable recheck. A same-version Restart preserves published provenance. A pending Publish has no downloadable version. Missing, nonregular and integrity-invalid files are omitted. An unavailable pack root returns 503. |
| Exact selectors, scope and rollback | `TestRetainedPackRoutes` verifies the authorization and query shape gates. The native history case verifies both selector types, distinct namespaces and authorized reads during Deleting. It downloads the original 1,000,000-byte ZIP by each selector with SHA-256, removes an eligible historical ZIP after reading it, and re-stages and Publishes a former current ZIP after an offline download. It preserves the original file timestamp and provenance across the new revision and version. |
| Late A, successful B and C | `TestRetainedPackLateConfirmationIntegration` drops A's actual mTLS Publish connection and runs the production dispatch and confirmation paths. The fixture moves A's observation time back to release the hold without a minute of wall-clock delay. It confirms B and C before a matching same-JVM observation confirms A. Offline history and downloads retain all three versions, while B's signed by-ID receipt still shows success and C alone remains current. |

## Verification

| Check | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestRetainedPackRoutes$' -count=1 -v` on the baseline | Expected red. The absent route returned text 404 instead of the required 401 Bearer challenge and JSON message. |
| `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackHistoryIntegration\|TestRetainedPackLateConfirmationIntegration\|TestPublicationRequestIntegration\|TestPostgresStagingIntegration)$' -count=1` | Passed with disposable PostgreSQL. |
| `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes\|TestRetainedPackHistoryIntegration\|TestRetainedPackLateConfirmationIntegration\|TestPublicationRequestIntegration\|TestReviewedPublicationIntegration\|TestPostgresStagingIntegration\|TestPostgresExplicitValidationIntegration)$' -count=1` | Passed with disposable PostgreSQL and authenticated local peers. |
| `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes\|TestRetainedPackHistoryIntegration\|TestRetainedPackLateConfirmationIntegration)$' -count=5 -v` | Passed all five runs. |
| `go -C platform test ./... -count=1` | Passed with disposable PostgreSQL and the pinned Java wrapper. |
| `git diff --check` and `git diff --no-index --check -- /dev/null <new-file>` for new ticket files | Passed. |

## Handoff

`retainedPackOperations` exposes namespace-scoped list and download operations for later authorized companion callers. REST authorizes each request before entering those operations. Keep the originating Publish predicates when implementing Restart display and recovery. PR 2.2.12 owns the deployed ingress repeat, and Phase 4 owns production trimming. [Phase 2 closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)

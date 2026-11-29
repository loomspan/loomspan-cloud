# PR 2.2.7 retained pack history and downloads code review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against Cloud commit `fde1a61b79d6985d550139f5e48d524ec5abc6e3`. The checkout contained unstaged route and store wiring, new pack history operations and tests, and ticket pipeline artifacts. The index was empty. This review inspected tracked and new files. No unrelated changes or Java source changes were present in this ticket's diff.

## Findings

### [P2] Keep retained-pack startup errors in the REST envelope

- Location — `platform/internal/cloudbackend/server.go:83`.
- Scenario — The production serving handler receives a pack list or download while runtime initialization is pending.
- Impact — Both routes returned a plain-text 503, so a client using the Phase 2 JSON error contract could not read its message.
- Evidence — The signed startup regression failed with `503 text/plain; charset=utf-8`. The pre-readiness route switch bypassed both handlers even though their shared authorization helper already returned the startup JSON response. [Phase 2 REST contract](../future/phase-2-rest-api.md)
- Fix — Route both GET patterns through the existing startup response path and assert the 503 JSON envelope for each.

### [P3] Identify storage failures in retained-pack logs

- Location — `platform/internal/cloudbackend/pack_history_rest.go:75`.
- Scenario — The authorized request reaches a selected pack, but opening the pack mount fails.
- Impact — The public response correctly returns 503, but its operator log directs troubleshooting to PostgreSQL credentials, TLS, and migrations.
- Evidence — The list and download paths forwarded read failures into the same response helper. That helper used `databaseReason` for every operational error, and ordinary filesystem errors receive its PostgreSQL fallback.
- Fix — Tag operational storage errors at the shared read boundary. Log bounded storage guidance while preserving the database classification for SQL failures and the existing HTTP response.

## Findings Resolved in This Context

Both findings were fixed in this cycle. The pre-readiness integration now uses the same REST helper as publication reads. A local missing-mount regression verifies the storage diagnostic without logging the fixture path. Re-review found no remaining actionable defects.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Offline history, original provenance, independent current markers, optional advice, and Restart preservation | `pack_history.go` reads both projections in one read-only repeatable-read transaction. It selects succeeded originating Publish rows, uses each durable pointer independently, and checks verified file availability after releasing the transaction. | `TestRetainedPackHistoryIntegration` checks exact actor and timestamps, absence versus null versus saved advice after an unavailable recheck, pending receipt exclusion, confirmed same-version Restart, and unavailable ZIP filtering. | Implemented |
| Exact transfer, namespace and query enforcement, and re-publication | `pack_history_rest.go` authorizes before parsing queries. `pack_history.go` scopes both selectors to the authorized namespace. `pack_store.go` verifies confined file identity, size and digest before writing binary response headers. | `TestRetainedPackRoutes`, `TestRetainedPackStorageDiagnostic`, and `TestRetainedPackHistoryIntegration` exercise signed authorization, query shapes, foreign IDs, storage failures, original 1,000,000-byte ZIP and digest, and offline transfer back through Stage and Publish. | Implemented |
| A confirms late after B and C succeed | Version lookup and published history both accept every retained succeeded originating Publish. Only the stored originating request pointer supplies the current flag. | `TestRetainedPackLateConfirmationIntegration` drops A's mTLS response, succeeds B and C, then confirms A by authenticated observation. It downloads all three offline and rereads B's independent receipt. | Implemented |
| No engine dependency, persistent holds, or modification-time updates | The read operations use PostgreSQL and confined file reads. The list shares one availability check per digest. Neither read mutates staging, receipt or retention state. | The native history test checks zero exchanges offline, unchanged mtime, one shared digest across subsequent staging, and removal after an eligible historical download. | Implemented |

## Active Project Guardrails

No active design-lens entries. The maintained platform's instructions require exact original content and authorization boundaries. The binary response returns verified original bytes, saved validation retains its existing projection, and every route checks current Manager access before file selection.

## Open Questions and Assumptions

The Phase 2 permission store grants only owners Manager access. Its native fixture covers unauthorized, inaccessible and unavailable checks. The Manager requirement remains explicit for the role extension in Phase 3. [Application permissions](../future/go-backend-roadmap.md#application-permissions)

## Verification Results

- FAIL — `go -C platform test ./internal/cloudbackend -run '^TestRetainedPackRoutes$' -count=1 -v` reproduced the startup failure before the fix.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPostgresStagingIntegration|TestPostgresExplicitValidationIntegration)$' -count=1 -v` with disposable PostgreSQL.
- PASS — `go -C platform test -race ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration)$' -count=1` with disposable PostgreSQL and the configured C compiler.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and pinned Java.
- PASS — `git diff --check`, the per-file `git diff --no-index --check -- /dev/null` checks for untracked ticket files, and `gofmt -l` for the four files edited in this review.

## Residual Risks and Optional Developer Checks

Filesystem availability can change between listing and download. Each download verifies the ZIP again, consistent with the no-hold contract. Deployed ingress and production trimming belong to their respective later tickets. No optional developer checks for this ticket.

## Disposition

`fixes-applied`. A fresh review must independently assess the resulting change.

# PR 2.2.7 retained pack history and download — Code review cycle 2

## Scope and Repository State

Reviewed the Full Cloud working tree against `fde1a61b79d6985d550139f5e48d524ec5abc6e3`. The index was empty. Scope included the tracked route, startup, pack store, and fixture changes and the new shared operations, REST handlers, integration tests, and ticket artifacts. The sibling Framework pin is unchanged at `f7644166cbd4495f5ff33171f8180bfd2e109424`.

## Findings

No actionable findings.

The REST handlers verify the bearer and current Manager permission before parsing query options or reading metadata. Both selector lookups bind the authorized namespace and exact opaque identifier. The confined reader derives the filename from the stored digest, checks file type and identity, and verifies the complete bounded read before the download writes any headers. Startup and operational failures return the established JSON envelope without exposing local paths. [Authorization](../../../platform/internal/cloudbackend/publication_rest.go#L22) · [Retained routes](../../../platform/internal/cloudbackend/pack_history_rest.go#L14) · [Confined read](../../../platform/internal/cloudbackend/pack_store.go#L100)

Both history projections use one read-only PostgreSQL snapshot. Current markers come from the respective application pointers, and originating Publish provenance comes from the successful receipt. The transaction closes before filesystem access. Verification of each distinct digest reads only one bounded ZIP at a time and leaves the existing storage protection rules intact. The fixtures demonstrate that later removal can make a former history entry unavailable. [History and selector queries](../../../platform/internal/cloudbackend/pack_history.go#L75) · [Pack history contract](../future/go-backend-roadmap.md#pack-history)

## Findings Resolved in This Context

None. This review wrote only this artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Offline history preserves original metadata, independent current markers, optional saved advice and same-version Restart provenance. | `listMetadata` reads both projections in one snapshot. `listStagedPacks` conditionally selects saved feedback and its timestamp. `listPublishedPacks` projects successful originating Publishes. Unavailable files are omitted. | `TestRetainedPackHistoryIntegration` checks empty arrays, omitted and null fields, preserved diagnostics after an interrupted recheck, file availability, source timestamps and Restart provenance. | Implemented |
| Exact bytes and lowercase SHA-256 under either selector, isolated authorization, and ordinary Stage and Publish rollback. | Both handlers call `authorizeManager`. `downloadPackSelector` enforces cardinality and `lookupDigest` scopes both selectors. The handler sets ZIP and digest headers after full verification. | `TestRetainedPackRoutes` covers startup, signed credentials, foreign access and malformed query input. `TestRetainedPackHistoryIntegration` verifies the original 1,000,000-byte ZIP, both selectors, cross-namespace isolation, and signed offline download followed by staging and republishing. | Implemented |
| A loses its reply, B and C succeed, then A confirms late. All three versions remain downloadable and only C is current. | The history and version lookup share `confirmedOriginPredicate`. The published current marker compares the original request ID to the durable pointer. | `TestRetainedPackLateConfirmationIntegration` drops the authenticated engine reply, completes B and C, confirms A on the original JVM, and checks all offline ZIP bodies, original A confirmation time, the unchanged B receipt, and C's current marker. | Implemented |
| Reads preserve file timestamps and create no retention hold. | File and metadata reads use confined read handles and read-only SQL. The per-list availability map deduplicates physical ZIP checks. | The signed native history fixture checks the ZIP modification time and uses the existing protection predicate before removing a previously downloaded historical digest. | Implemented |
| Keep pack-storage failures distinguishable from unavailable selections. | `packUnavailable` maps missing, nonregular and integrity-invalid ZIPs to unretained selections. `writePackReadError` uses storage-specific guidance for operational failures and returns a generic JSON error. | `TestRetainedPackStorageDiagnostic` and native storage subtests verify operational 503, no private path in diagnostics, and 404 for unavailable ZIPs. | Implemented |

## Active Project Guardrails

The design lens has no active entries. The platform fidelity and access instructions apply. The retained reader returns original bytes and saved diagnostics through the authorized scope. ZIP size and digest checks enforce the existing storage boundary. [Platform agent instructions](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPostgresStagingIntegration|TestPostgresExplicitValidationIntegration)$' -count=1 -v` with disposable loopback PostgreSQL. All selected tests and native subtests ran.
- PASS — `go -C platform test -race ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration)$' -count=1` with disposable PostgreSQL and the repository's Windows cgo setup.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned Java wrapper.
- PASS — `git diff --check fde1a61`, `git -c core.safecrlf=false diff --no-index --check -- /dev/null <file>` for each untracked path, and `gofmt -l` for each changed Go source and test file. No whitespace or formatting issues.

## Residual Risks and Optional Developer Checks

The native fixture exercises the signed Full Cloud routes against a loopback PostgreSQL instance and an authenticated local engine double. The closeout ticket owns the deployed ingress repeat. [Phase 2 closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)

## Disposition

`clean`. Required verification passed and this context made no implementation changes.

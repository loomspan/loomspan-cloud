# Retained pack history and download implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.7-download-retained-packs.md)
- [Research](../research/PR-2.2.7-download-retained-packs.md)
- Outcome. A Manager can list retained revisions and publication versions with their provenance and retrieve the exact ZIP offline. The ordinary Stage and Publish operations accept downloaded bytes.

## Current State

`Backend.New` registers the signed Cloud application routes. `authorizeManager` verifies the REST bearer and rereads application permission before returning the scoped application. The application and pack data stores are available together in `startupLoop.run`.

`cloud_staged_revisions` stores revision actor, time, digest and an optional completed validation report with its timestamp. `cloud_publication_requests` records every acceptance and the first success of each originating Publish. `postgresPublicationStore.record` can commit an older success without moving current. A same-version Restart has its own receipt. The current publication pointer references the originating Publish request ID. Existing read helpers resolve one stored digest or receipt.

`packStore` owns namespace confinement and digest-derived filenames. Its exact read verifies file identity, size and SHA-256. The deployed mount is shared by Stage, Publish and these reads. Staging an already-retained digest reuses the file.

## Desired End State

- `GET /packs` returns staged and published arrays for one authorized application. Staged entries carry the original staging actor/time and independent current marker. Published entries carry the original publisher/first confirmation and independent durable current marker. A late success appears while its file remains available.
- `includeValidation=true` projects the last completed saved report and `completedAt`, or JSON null. The default omits the field. Listing never requests validation or an engine observation.
- `GET /packs/download` accepts one exact staged revision ID or publication version. It returns the verified original ZIP and lowercase SHA-256. Missing or unretained selections return 404, and malformed query shapes return 400.
- Each call checks current Manager access. These reads have no publication or staging side effects and establish no retention hold.

## Scope

### In scope

- Shared retained-history and download operations, two Full Cloud REST routes and signed integration evidence. [Phase 2 REST contract](../future/phase-2-rest-api.md#publication-and-packs)

### Later phases

- Framework and browser behavior, the Restart dispatch route, MCP transfer and promotion, membership administration, and production trimming follow their existing tickets and phases. [Restart](../tickets/PR-2.2.8-restart-published-applications.md) · [Phase 3](../phases/go-backend-phase-3-access-and-companions.md) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md)

## Active Project Guardrails

The design lens has no active entries. The platform instructions require original bytes and diagnostics to retain their fidelity and protected operations to enforce access at the boundary.

## Impact and Risk Analysis

| Risk | Planned control |
| --- | --- |
| Download exposes another namespace's retained bytes | Authorize before parsing selectors, query by authorized namespace and exact ID, and pass only the stored digest to the confined pack reader. Keep existing missing and inaccessible application responses indistinguishable. |
| A late confirmation or Restart overwrites origin provenance | Use only succeeded originating Publish rows for published history and version selectors. Compute current using the originating request pointer. |
| Concurrent commits make the two current markers disagree with the returned rows | Read both history projections and their pointer comparisons in one consistent SQL snapshot. Close the transaction before checking files. |
| Removal or corruption causes a partial response or a signed digest for the wrong bytes | Recheck through the ordinary confined verified read for each download. Omit definitively unavailable ZIPs from the list. Construct success headers only after complete verification. |
| Listing touches the full retained set | Check each distinct digest once per namespace and discard read bytes immediately. Skip loading completed report data unless requested. No list call updates file modification times or adds durable protection. |

## Implementation Approach

Use a small pack-read operation wired with the same PostgreSQL handle and `packStore` as Stage and Publish. Give it typed selectors and a typed read result so future companion transfer and promotion can reuse the verified bytes. Keep REST query parsing, binary headers and JSON error mapping in the handlers. Use `authorizeManager` at the REST boundary and scope every shared read to the authorized application supplied by the caller.

List separate staged and originating Publish rows in a short read-only repeatable-read transaction, with the query joining `cloud_applications` by namespace to compute the flags. A left-over physical ZIP without a corresponding retained selector has no list entry. Staged rows sort by descending `staged_at`, then revision ID. Published rows sort by descending first confirmation, then version ID. Ordering breaks equal-time ties without deriving provenance or currency from position. Current flags come from the selected app pointers even if those entries are omitted because their file is unavailable.

Use the existing verified ZIP read to establish downloadable history. Cache its availability by digest for one list request. The number of file checks follows physical ZIPs while metadata remains one entry per revision or confirmed version. A missing, nonregular or integrity-invalid selected file cannot be downloaded and is omitted from history. Preserve 503 for a volume, database or other operational read failure. The error split belongs at the shared read boundary and cannot be inferred from generic error text. This follows the retained/downloadable language in the [pack-history roadmap](../future/go-backend-roadmap.md#pack-history) and the [Phase 2 selector contract](../future/phase-2-rest-api.md#publication-and-packs).

## Phase 1 — Resolve and verify retained reads

### Changes

- [x] Add `platform/internal/cloudbackend/pack_history.go` with the retained-pack operations, staged and published projections, and typed selector/result. Wire the operations in `RuntimeState` and `startupLoop.run` in `startup.go`. Share the configured pack root and existing confined pack storage.
- [x] Query stored staged rows scoped by namespace. Select `revision_id`, `staged_by`, `staged_at`, digest, and a current comparison with `current_staged_revision`. Fetch `completed_report` and `checked_at` only when requested. Decode and project a retained report with `decodeSavedValidation` and `completedFeedback` from `staging.go` and `validation.go`.
- [x] Query successful originating Publish rows scoped by namespace. Select version, actor, confirmation time, digest, and a current comparison with `current_publication_request_id`. Keep late confirmed rows in history whether or not they ever became current. Use the same operation/status predicates when resolving publication versions for download.
- [x] Read both list result sets under one read-only repeatable-read SQL transaction bounded by the existing report query timeout. Check scan and iteration errors, commit before ZIP reads, and allocate empty arrays for an empty list. Verify once per distinct digest and filter unavailable rows without reassigning current markers.
- [x] Use `lookupStagedDigest` for revision downloads. Query the digest of a succeeded originating Publish for version downloads. Reject PostgreSQL-incompatible nonempty ID text as an unknown selector before querying, in line with `lookupStagedDigest` and `readPublicationReceipt`. Do not use a selector or query parameter to build a file path.
- [x] In `pack_store.go`, classify definite file unavailability using the existing `errPackMissing` and a typed/sentinel integrity classification for a nonregular ZIP or SHA-256/size mismatch. Keep actual ZIP reads in `packStore.read`. Treat disappearance of the namespace between its confined metadata and open as missing. A missing pack mount or unrelated I/O error remains an operational failure. Keep existing Stage, Validate and Publish error behavior.
- [x] Return complete verified bytes with their known matching digest from the shared download operation. Do no file or database writes, row locks, or engine calls.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRequestIntegration|TestPostgresStagingIntegration)$' -count=1` with the disposable PostgreSQL variables. Verify offline history, timestamps, independent markers, missing/corrupt ZIP handling, retained progress and byte identity.

## Phase 2 — Add Manager REST routes and transfer evidence

### Changes

- [x] Register `GET /packs` and `GET /packs/download` below the application route in `platform/internal/cloudbackend/backend.go`. Add handlers in `pack_history_rest.go`. Call `authorizeManager` before query validation and any selector/storage read. These Manager reads follow by-ID receipt behavior for a visible application, including the read case while Deleting.
- [x] Parse `request.URL.RawQuery` with `url.ParseQuery`, following variable DELETE's cardinality checks. On list accept no parameters, a single `includeValidation=true` or a single `includeValidation=false`. Reject other keys, unexpected values, malformed escapes or duplicate values with 400 and a useful message. For download accept exactly one known key with exactly one nonempty value. Preserve correct percent decoding and exact opaque selector matching. A valid query for an unknown or unavailable selection returns 404.
- [x] Encode staged entries with an optional nullable validation field and use the existing completion view. An omitted request option or false omits the field. True emits the saved completion object when available and JSON null otherwise. Use `writeJSON` for the list and `writeMessage` for JSON errors, including storage or database unavailability. Do not put file paths or backend diagnostic details in public errors.
- [x] For download, after the scoped lookup and complete bounded verification, set `Content-Type: application/zip`, `X-Content-SHA256` to lowercase hex and `Cache-Control: no-store`. Write the original bytes on the normal 200 response path. Avoid any response conversion or range semantics.
- [x] Add `pack_history_rest_test.go` for the red route and query table. Add `pack_history_integration_test.go` for signed owner/foreign reads, exact binary transfers, staged and published provenance, Restart receipts, late A/B/C confirmation, and download-to-Stage-to-Publish.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration)$' -count=1 -v` with the disposable database. Each required case runs.
- [x] `go -C platform test ./... -count=1` with disposable PostgreSQL and the current pinned Java fixture. `git diff --check` and an equivalent check of new paths pass.

### Optional developer checks

None.

## Test Strategy

Use the Full Cloud handler for the missing-route red check. Reuse native PostgreSQL and signed REST fixtures to prove selector isolation, real origin-row provenance, optional saved advice and exact bytes. Use the authenticated local engine exchange for staging and real Publish where useful. Drive existing publication receipt transitions for same-version Restart and the late A/B/C history case without adding a new production clock seam. The [testing plan](PR-2.2.7-download-retained-packs-testing.md) gives the witness details.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Offline history, optional completed validation, actor/time and Restart provenance | Scoped staged and origin SQL projections, verified file availability, saved validation view, independent pointer comparisons | Offline signed list before and after a store-level same-version Restart. Check emitted fields, saved completed feedback, omitted vs null, filtered files, source pointers and file modification times. |
| Exact download by both selectors, rejection and older-pack round trip | Exact query parser, scoped selector lookup, verified pack read and binary response | Signed owner and foreign selector checks, byte and SHA-256 assertions, malformed shapes, download an old version while offline and stage/publish those same bytes after the local engine returns. |
| A late, B and C successful history | Published filter includes every successful retained originating Publish and current follows originating request ID | Record A as an ambiguous operation, succeed B and C, then confirm A. Read and download all versions, reread B by request ID and check C alone current. |

## Risks and Rollback/Recovery

The history read intentionally establishes no hold. A subsequent download can return 404 if a former list result has been removed. An already opened, verified ZIP can complete its response from the bytes held in memory. This ticket adds no schema or pack format changes, so removing these routes and operations leaves the durable publication and staging data usable.

## References

- [Phase 2 backend boundary](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Pack history, transfer and retention](../future/go-backend-roadmap.md#pack-history)
- [Publication promotion](../future/go-backend-roadmap.md#publication-promotion)
- [Phase 2 pack REST contract](../future/phase-2-rest-api.md#publication-and-packs)

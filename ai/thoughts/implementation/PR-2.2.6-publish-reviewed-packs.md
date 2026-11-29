# PR 2.2.6 implementation handoff

## Explicit revalidation

The Manager-only `POST /validate` route rechecks current ownership and the Deleting state under the application lock. It takes the selected revision's digest and the saved runtime settings out of the transaction, then reads and verifies the original ZIP. The names-only validator sends those bytes and effective settings to the eligible engine. It combines complete engine diagnostics with the ordered authored occurrences of any missing names.

Explicit calls start separate fresh checks. An identical Stage with no saved feedback can share the oldest active check on that revision. The operation owns that check after admission, so disconnecting a waiter has no effect on the result or its durable write. The returned `completedAt` is the same PostgreSQL `checked_at` written with the report. An unavailable check returns a retry message and leaves the previous report and time available. The response identifies the attempted revision even when staging has moved on. [Validate wire contract](../future/phase-2-rest-api.md#publication-and-packs)

## Reviewed publication and retention

Publish compares the request's expected current stage with the actual current stage under the application lock. The expected stage is the selected revision for a first request and the warned-about revision for a confirmation. Each stale response gives the selected and actual IDs and stops before allocation. A matching confirmation allows the retained historical revision to be selected, including an already-published revision, while leaving the staging pointer intact. The accepted receipt still protects the original bytes and still goes through fresh Validate and the independent engine Publish exchange. [Reviewed Publish example](../future/phase-2-rest-api.md#reviewed-publish-example)

`packDigestProtected` checks the current staged revision, the origin of the current publication, and outstanding receipts. Its caller must hold the application lock through the check and any removal. The retention integration test invokes it under that lock and verifies file presence in the temporary pack directory. A historical success or terminal failure alone does not keep a physical file. [Pack history](../future/go-backend-roadmap.md#pack-history)

## Acceptance evidence

| Criterion | Evidence |
| --- | --- |
| Named fresh and interrupted rechecks | `TestPostgresExplicitValidationIntegration` verifies selected original bytes, names-only metadata, saved settings changes, ordered missing paths, exact saved completion time, interruption, cross-namespace and missing selectors, integrity failure, and Deleting at both authorization and lock admission. `TestPostgresExplicitValidationOverlap` verifies independent checks, shared Stage, a disconnected caller, and completion order. Existing Stage tests cover cached invalid results and concurrent duplicate upload and save failures. |
| Staging advances past warning and confirmation | `TestReviewedPublicationIntegration` verifies A/B then A/C warnings with zero receipts, Confirm A/C with original A bytes and captured settings, a durable receipt, and C still staged. It repeats against an absent historical ZIP. |
| Admission protects a shared digest | `TestPublicationRequestIntegration/receipt_protects_ZIP_across_retention` verifies both orders, current staging, pending and unconfirmed receipts across revisions, current publication, and eligibility to remove historical successes or failures after their other references are cleared. |
| Warning precedes already published | `TestReviewedPublicationIntegration` exercises warning and confirmation again after removing the referenced variable and withdrawing placement. It also verifies accepted missing-value, unavailable validation and exact Java rejection results without moving durable current. |
| Placement and timing | `TestPublishPlacement` holds Validate while a terminating pod and replacement overlap. Neither receives Publish and the prior current version remains. Watch tests prove the relist and authenticated-observation gates. The reviewed-publication integration confirms a first publication on a sole nonterminating Ready=False pod with an empty authenticated namespace observation. |

## Verification

| Check | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestValidateRoute$' -count=1 -v` on the baseline | Expected red. The absent route returned text 404 instead of the required signed JSON authorization response. |
| `go -C platform test ./internal/cloudbackend -run '^(TestValidateRoute\|TestPostgresExplicitValidationIntegration\|TestPostgresExplicitValidationOverlap\|TestPostgresStagingIntegration\|TestStagePlacement\|TestPublicationRequestIntegration\|TestReviewedPublicationIntegration\|TestPublishPlacement\|TestPublishCapturedInputsIntegration\|TestEngineDispatchPausesDuringWatchLoss\|TestEngineDispatchEligibility\|TestPodWatch.*)$' -count=1 -v` | Passed against native disposable PostgreSQL and local authenticated peers. |
| `go -C platform test ./internal/cloudbackend -run '^(TestPostgresExplicitValidationIntegration\|TestPostgresExplicitValidationOverlap\|TestReviewedPublicationIntegration)$' -count=5 -v` | Passed all five native runs with the waiter attachment signal and repeated authored paths. |
| `go -C platform test ./internal/cloudbackend -run '^Test(Stage\|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` with `LOOMSPAN_TEST_STAGE_DEADLINE=1` | Passed. Delayed Validate returned a completed report at 11.01s. Silent and partial Stage reports both became unavailable at 30.006s. Publish received 25-second headers within its independent exchange. Its lost-reply cases began confirmation at about 4s and 30s. |
| `go -C platform test ./... -count=1` | Passed the full suite with disposable PostgreSQL and the current pinned Java wrapper, including real Stage and Publish integration. |
| `git diff --check` and whitespace checks on untracked ticket files | Passed. |

## Handoff

`completedFeedback` projects the stored report and timestamp for PR 2.2.7. PR 2.2.8 retains the independent Restart admission path. PR 2.2.9 can extend the outstanding-receipt predicate inside `packDigestProtected` when durable JVM exit releases protection. PR 2.2.12 owns the signed deployed ingress repeat. [Phase 2 closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)

# PR 2.2.12 — Verify the complete publication lifecycle through deployed REST

## Outcome

Reproduce the Phase 2 lifecycle through ingress and close outstanding cross-ticket build and verification work using local commits.

## Requirements

- Use the signed owner-token fixture, real Postgres, single Java JVM and deployed ingress from Phase 1. Exercise the phase evidence via automated tests. Phase 3 adds browser identity, companions, membership and promotion. Phase 4 adds quotas and the manual cross-phase walkthrough.

## Acceptance criteria

- [ ] Through ingress run the same delayed skill in two namespaces on one JVM, one inheriting the default and one at a longer maximum. The first times out and the second succeeds beyond the default. Clear the override during a long call. Observe inherited saved and previous active durations until Restart; after Restart new calls use the default and the admitted call completes on its original deadline. Reject an over-maximum edit unchanged. Demonstrate refused ceiling reduction then successful rollout after drain.
- [ ] Run the worked variable fixture in both namespaces, rotate and Restart one with the same version, then restore on a replacement engine. Verify provider/executor values and isolation across both transitions. Exercise reviewed A with B staged, lost Restart reply, Go interruption on both sides of dispatch and one failed restore alongside a successful one. Reuse earlier automated evidence where it exercises the specified boundary.
- [ ] Confirm a lost response is recoverable through the signed-owner status and by-ID routes. Verify the accumulated ticket evidence including disabled admission, audit history and offline pack transfer, rerunning any checks deferred between local commits.
- [ ] Build Full Cloud and Console-only from the final checkout and record the integrated acceptance results.

- [ ] Trace the Phase 1 Publish→Publish regressions and the mixed Publish/Restart cases to automated results. Include early confirmation and hold expiry, later success and later failure, and replacement before confirmation. For each check distinguish the original receipt, latest accepted request, durably current version and what Framework actually serves. Reuse the [Restart evidence](PR-2.2.8-restart-published-applications.md#acceptance-criteria) and [recovery evidence](PR-2.2.9-recover-intended-publications.md#acceptance-criteria).

## Context

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [store application variables](PR-2.2.2-store-application-variables.md), [apply application variables](PR-2.2.3-apply-application-variables.md), [select mission timeouts](PR-2.2.4-select-mission-timeouts.md), [roll out mission timeouts](PR-2.2.5-roll-out-mission-timeouts.md), [publish reviewed packs](PR-2.2.6-publish-reviewed-packs.md), [download retained packs](PR-2.2.7-download-retained-packs.md), [restart published applications](PR-2.2.8-restart-published-applications.md), [recover intended publications](PR-2.2.9-recover-intended-publications.md), [inspect publication lifecycle](PR-2.2.10-inspect-publication-lifecycle.md), [read application operations log](PR-2.2.11-read-application-operations-log.md). [Application status](../future/go-backend-roadmap.md#application-status) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases) · [Phase 1 ingress harness](../../../platform/deploy/k3s/phase1-acceptance/README.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Integrates the real installer, ingress, Java generation cutover and recovery across the full phase.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. Resolve outstanding Phase 2 build breaks, build both supported profiles and run the accumulated acceptance checks before closing the phase.

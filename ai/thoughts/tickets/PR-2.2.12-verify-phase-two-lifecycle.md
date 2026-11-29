# PR 2.2.12 — Verify the complete publication lifecycle through deployed REST

## Outcome

Reproduce the Phase 2 lifecycle through ingress and close outstanding cross-ticket build and verification work using local commits.

## Requirements

- Use the signed owner-token fixture, real Postgres, single Java JVM and deployed ingress from Phase 1. Exercise the phase evidence via automated tests. Phase 3 adds browser identity, companions, membership and promotion. Phase 4 adds quotas and the manual cross-phase walkthrough.

## Acceptance criteria

- [ ] Through ingress invoke the Phase 1 `echo` skill with `{"text":"slow"}` in two private namespaces on one JVM. Choose test settings on either side of its 33-second delay, for example a 15-second installation default, a 50-second override in the second namespace and a 60-second maximum. The inherited call times out and the overridden call finishes. Have the existing test executor emit `MILESTONE_EXECUTOR_STARTED slow` on entry to the slow branch, before its delay. Record the current marker count after the preceding calls, start another slow call in the second namespace, and wait for a new marker before clearing the override. Verify status shows the inherited saved timeout and the previous active timeout. Restart that namespace while the call is running. The admitted call finishes under its original deadline and a new slow call times out under the inherited deadline.
- [ ] Reject an over-maximum edit and verify the saved selection is preserved. Save a valid override, then restart the installation with a maximum below that override and at or above the installation default. Check the live Invoke route’s read and write timeouts against the budget expected for each installation’s configured maximum, once before and once after the restart. The expected ingress budget is 90 seconds for the example’s initial 60-second maximum. Supply the expected budget for the lowered maximum to the same route check on the second run. Verify that the restored namespace uses the lowered maximum. Check status reports the original override, the limit and the above-limit condition. Verify a Manager can correct the override to a lower value or clear it.
- [ ] Run the worked variable fixture in both namespaces, replace a saved value in one namespace and Restart it with the same version, then restore on a replacement engine. Verify provider/executor values and isolation across both transitions. Exercise reviewed A with B staged, lost Restart reply, Go interruption on both sides of dispatch and one failed restore alongside a successful one. Reuse earlier automated evidence where it exercises the specified boundary.
- [ ] Confirm a lost response is recoverable through the signed-owner status and by-ID routes. Verify the accumulated ticket evidence including disabled admission, audit history and offline pack transfer, rerunning any checks deferred between local commits.
- [ ] Build Full Cloud and Console-only from the final checkout and record the integrated acceptance results.

- [ ] Trace the Phase 1 Publish→Publish regressions and the mixed Publish/Restart cases to automated results. Cite the [Go queue and confirmation tests from PR 2.2.8](PR-2.2.8-restart-published-applications.md#acceptance-criteria) for exact caller deadlines, early release and hold expiry. Use deployed evidence for lost replies, Go interruption and JVM replacement before confirmation. Cover later success and later failure. Across these results distinguish the original receipt, latest accepted request, durably current version and what Framework actually serves. Reuse [recovery evidence](PR-2.2.9-recover-intended-publications.md#acceptance-criteria) collected at the required boundary.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [store application variables](PR-2.2.2-store-application-variables.md), [apply application variables](PR-2.2.3-apply-application-variables.md), [select mission timeouts](PR-2.2.4-select-mission-timeouts.md), [roll out mission timeouts](PR-2.2.5-roll-out-mission-timeouts.md), [publish reviewed packs](PR-2.2.6-publish-reviewed-packs.md), [download retained packs](PR-2.2.7-download-retained-packs.md), [restart published applications](PR-2.2.8-restart-published-applications.md), [recover intended publications](PR-2.2.9-recover-intended-publications.md), [inspect publication lifecycle](PR-2.2.10-inspect-publication-lifecycle.md), [read application operations log](PR-2.2.11-read-application-operations-log.md). [Application status](../future/go-backend-roadmap.md#application-status) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases) · [Phase 1 ingress harness](../../../platform/deploy/k3s/phase1-acceptance/README.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Integrates the real installer, ingress, Java generation cutover and recovery across the full phase.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. Resolve outstanding Phase 2 build breaks, build both supported profiles and run the accumulated acceptance checks before closing the phase.

# PR 2.2.9 — Recover the durably intended publication after Go or the engine restarts

## Outcome

After disruption, recover each eligible namespace independently and let administrators discover the fate of the original operation under its original ID.

## Requirements

- On Go backend restart, reconcile the application's outstanding requests once before dispatching newly accepted Publish or Restart operations. After that pass, ordinary queue and placement rules apply. A predecessor from the old process contributes no dispatch timer, including when the crash occurred during its outbound call. Preserve late confirmation and Delete and ZIP protections while that request could still take effect. [Dispatch hold](../future/go-backend-roadmap.md#unconfirmed-publications)

- Automatic restore creates no Manager receipt and preserves latest operation, last confirmation and pack history. Attempt engine Publish at most once per application per startup or Console reconnection pass. After a lost restore reply, refresh the target JVM's authenticated snapshot. A matching namespace and intended version confirms recovery. Otherwise report “Restore could not be confirmed” and continue with the remaining namespaces. On the next pass, recheck current intent and fresh observations before another attempt. [Recovery sequence](../future/go-backend-roadmap.md#observe-live-engines)

- On Go startup or Console reconnection, skip Deleting applications. Reconcile outstanding requests first. On Go restart record Interrupted before dispatch against each provably unsent ID (including queued work), releasing its Delete and ZIP holds. For a possibly dispatched engine Publish call, request a fresh authenticated observation of the original pod/JVM before restoring. Never retry the original engine Publish request. A matching namespace/version confirms Publish; Restart additionally needs the original JVM/generation test. Persist late success under the original ID, advancing current only if no newer operation was accepted.
- Compare the resulting durable intent with a fresh snapshot. A matching namespace/version keeps its already loaded generation and settings despite intervening saved edits. Otherwise send engine Publish directly with the original current ZIP/version with current destination values/settings and confirm the restore through Console. Recheck outstanding operations and resulting intent if a Manager acts between reading intent and sending restore. Acceptance alone does not make a version current.
- Apply the [original JVM exit evidence rules](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation) to the saved dispatch identity. On confirmed exit, durably close the request to further confirmation and release its Delete and ZIP holds. Keep its original ID and historical `unconfirmed` receipt. Use the durable exit evidence to exclude this receipt when checking ZIP protection. The public `unconfirmed` status alone cannot decide protection. Current staged, current publication and other outstanding receipts can each still protect the same digest. If Go restarts without sufficient exit evidence, retain the request's holds. The replacement observation confirms only its own restore.
- One failed restore reports that application's failure and permits recovery of other namespaces. A Manager can repair settings and Restart the durable version. Leave extra observed namespaces loaded and exclude unintended placements from routing. Honor watch/termination dispatch gates and normal routing: durable current required, then route by ready eligible observed namespace; invocation is not pinned by version.

- Keep same-process late-confirmation handling distinct from startup/reconnect recovery. Receiving a late match records the original request's outcome; it alone does not trigger an engine Publish to correct a difference between the active generation and durable intent. On startup or reconnect, first reconcile outstanding requests on fresh evidence and then compare the resulting intended publication. An observed terminating pod or a disconnected Console alone cannot establish JVM exit. [Recovery sequence](../future/go-backend-roadmap.md#observe-live-engines) · [Late-confirmation example](PR-2.1.6-first-publication.md#acceptance-criteria)

## Acceptance criteria

- [ ] Restart Go during A's 60-second hold with the original JVM still eligible. Leave A unconfirmed on the fresh reconciliation snapshot, then dispatch a newly accepted B before A's former deadline. Verify A is sent only once, keeps its receipt and still protects Delete and its ZIP. Exercise the same rule when Go crashes after dispatch evidence is written but before it observes a reply or starts a timer.

- [ ] Let the target engine apply a restore, drop its Publish reply, and return the intended namespace and version on refresh. Verify recovery succeeds with one engine Publish, no new receipt, and unchanged latest operation, last confirmation and pack history. Repeat with confirmation unavailable: verify the diagnostic, continued recovery of another namespace, and no second Publish in that pass. Supply a matching snapshot on reconnect and verify the diagnostic clears without a new Publish.

- [ ] Crash Go just before and after durable dispatch evidence, while queued, and after Java publishes before success is recorded. Verify original IDs, terminal versus uncertain outcomes, ZIP holds, resulting durable current, and what a new invocation can execute. In the queued case, assert that the authorized by-ID GET returns HTTP 200 with the original request ID, operation and target version, `status: "failed"` and `message: "Interrupted before dispatch"`. [Receipt contract](../future/phase-2-rest-api.md#publication-and-packs)
- [ ] Reconnect to the same matching JVM after a saved edit: zero engine Publish calls. Pause recovery after reading A, accept B, and verify reconciliation rechecks intent before dispatch, including failure of B and an older late confirmation.
- [ ] Lose the reply for candidate B with A current, confirm the original JVM exited, and confirm restore of A on the replacement. Restart Go again. Verify B's original receipt stays unconfirmed and its holds stay released. Repeat for a same-version Restart, including JVM replacement in the same pod. When Go missed the exit and sees only a replacement pod, verify it retains the holds. Reconnection to the original JVM can still confirm an outstanding request.
- [ ] Restore two namespaces with their own variable values and timeout/trace settings. Force one restore to fail, observe the failure, verify the other serves, then correct the failed namespace and Restart it. Deleting namespaces receive no ordinary restore.

- [ ] With P current, A's reply lost and newer B failed, deliver a late same-JVM match for A. Verify no immediate corrective engine Publish. Subsequently replace the JVM and restore P. Verify B remains latest and failed, A retains its confirmed outcome, and the new invocation runs P. In the separate exit-before-confirmation case the replacement must never turn A's unconfirmed receipt into success.

## Context

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [restart published applications](PR-2.2.8-restart-published-applications.md). [Ordered recovery](../future/go-backend-roadmap.md#observe-live-engines) · [Original JVM exit](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation) · [Identity contract](../future/execution-engine-api.md#pod-and-jvm-identity) · [Routing](../future/roadmap.md#starting-point-for-placement-and-routing)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Reconciles durable transactions with uncertain external outcomes and concurrent live traffic.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

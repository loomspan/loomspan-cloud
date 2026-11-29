# PR 2.2.9 — Recover the durably intended publication after Go or the engine restarts

## Outcome

After disruption, recover each eligible namespace independently and let administrators discover the fate of the original operation under its original ID.

## Requirements

- On Go startup or Console reconnection, skip Deleting applications. Reconcile outstanding requests first. On Go restart record Interrupted before dispatch against each provably unsent ID (including queued work), releasing its Delete and ZIP holds. For a possibly dispatched Install request a fresh authenticated observation of the original pod/JVM before restoring. Never retry the original Install. A matching namespace/version confirms Publish; Restart additionally needs the original JVM/generation test. Persist late success under the original ID, advancing current only if no newer operation was accepted.
- Compare the resulting durable intent with a fresh snapshot. A matching namespace/version keeps its already loaded generation and settings despite intervening saved edits. Otherwise install the original current ZIP/version with current destination values/settings and confirm the restore through Console. Recheck outstanding operations and resulting intent if a Manager acts between reading intent and sending restore. Acceptance alone does not make a version current.
- Kubernetes-confirmed exit ends the original Install's ability to take effect. Preserve its historical unconfirmed receipt and ID. A Console disconnect alone permits later same-JVM confirmation. Distinguish a new JVM in the same pod from a reconnect, and a replacement pod from its predecessor even with reused name/address. The replacement observation confirms only its own restore. Scope protection to operations still outstanding; independent current/staged ZIP protection remains.
- One failed restore reports that application's failure and permits recovery of other namespaces. A Manager can repair settings and Restart the durable version. Leave extra observed namespaces loaded and exclude unintended placements from routing. Honor watch/termination dispatch gates and normal routing: durable current required, then route by ready eligible observed namespace; invocation is not pinned by version.

- Keep same-process late-confirmation handling distinct from startup/reconnect recovery. Receiving a late match records the original request's outcome; it alone does not trigger an Install to correct a difference between the active generation and durable intent. On startup or reconnect, first reconcile outstanding requests on fresh evidence and then compare the resulting intended publication. An observed terminating pod or a disconnected Console alone cannot establish JVM exit. [Recovery sequence](../future/go-backend-roadmap.md#observe-live-engines) · [Late-confirmation example](PR-2.1.6-first-publication.md#acceptance-criteria)

## Acceptance criteria

- [ ] Crash Go just before and after durable dispatch evidence, while queued, and after Java installs before success is recorded. Verify original IDs, terminal versus uncertain outcomes, ZIP holds, resulting durable current, and what a new invocation can execute.
- [ ] Reconnect to the same matching JVM after a saved edit: zero Install calls. Pause recovery after reading A, accept B, and verify reconciliation rechecks intent before dispatch, including failure of B and an older late confirmation.
- [ ] Lose the reply for candidate B with A current, replace the JVM, confirm restore of A, and verify B stays unconfirmed. Repeat for a same-version Restart, including JVM replacement in the same pod. Contrast with a disconnect/reconnect to the original JVM that can confirm the request.
- [ ] Restore two namespaces with their own variable values and timeout/trace settings. Force one restore to fail, observe the failure, verify the other serves, then correct the failed namespace and Restart it. Deleting namespaces receive no ordinary restore.

- [ ] With P current, A's reply lost and newer B failed, deliver a late same-JVM match for A. Verify no immediate corrective Install. Subsequently replace the JVM and restore P. Verify B remains latest and failed, A retains its confirmed outcome, and the new invocation runs P. In the separate exit-before-confirmation case the replacement must never turn A's unconfirmed receipt into success.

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

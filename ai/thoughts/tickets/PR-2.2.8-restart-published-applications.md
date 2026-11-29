# PR 2.2.8 — Restart a published application and confirm its new generation

## Outcome

Apply saved settings and rotated variables to the current version while admitted work finishes with the values it captured. Give the Manager a durable receipt even when the engine reply is lost.

## Requirements

- Restart requires Manager access and an existing durable current publication. Before the first publication reject before acceptance with no engine call; a staged revision cannot supply the target. Under the application lock protect the current ZIP and accept a distinct request ID against its existing version. Use the destination's current saved variables and effective settings. A same-version Install prepares a fresh private generation. Other namespaces and admitted calls keep serving. A preparation rejection preserves the active generation and returns its diagnostic.
- Order Publish and Restart dispatches per application using the existing Publish queue. Keep a newer accepted operation behind an unconfirmed predecessor until confirmation or 30s past the end of the 30s confirmation window (60s total). Preserve Publish's queue deadline: after 90s still queued return 202 pending and the stable ID; eligibility exactly at the deadline wins and movement in the queue does not reset it. Use the existing receipt and long-running Publish conventions for the new REST operation, including route budgets sufficient for queue, engine exchanges and confirmation.
- Validate/Install only with exactly one watched, nonterminating pod and an authenticated current-connection snapshot. An empty sole Ready=False engine is eligible. Pause new dispatch while a watch is interrupted and during old/new pod overlap. Before Restart dispatch capture a fresh intended JVM/namespace snapshot, recording generation or absence durably. After Java 204 refresh again. Confirm only on the same JVM when the target version appears with a different generation, or appears after absence. A new Publish's 204 remains definitive.
- On a possibly lost Install reply refresh immediately. Start the 30s confirmation window at detected loss or outbound deadline, whichever comes first. After it expires return 202 unconfirmed with the original ID, continue checking, never resend. A definitively unsent Install fails. Same-version overlapping Restarts may both pass the generation test after the hold deadline. V1 accepts this ambiguity and requires no per-request Java attribution. Preserve latest-accepted versus last-confirmed transaction rules.

- The caller's confirmation clock and the successor's hold clock start at the same loss/deadline event and include time awaiting snapshot refresh. The queued caller's separate 90-second clock starts at its own first queue entry. Preserve the 210-second Go/ingress Publish budget. A queued 202 leaves the operation in place. A user-initiated retry requires current authorization, ordinary selection checks and fresh saved inputs, with a distinct ID on acceptance. [Publish REST timing](../future/phase-1-rest-api.md#publish-and-request-lookup) · [Ordering](../future/go-backend-roadmap.md#unconfirmed-publications)
- Framework rejects a prepared candidate whose base generation became stale. V1 accepts that a delayed older Install can enter preparation after a newer generation is already active and can then replace it on the JVM. Keep Go's acceptance-order transaction check in either case. Framework chooses the active generation when it admits the invocation: work in transit can enter the new generation, while admitted work and its reachable child skills keep their captured generation. [Cutover](../future/java-execution-engine-roadmap.md#publication-and-cutover)

## Acceptance criteria

- [ ] Exercise Restart before first publication, a confirmed Restart after a settings edit, a failed preparation, and lost replies with original namespace present/absent. A 204 alone, unchanged generation, wrong version or another JVM cannot confirm Restart.
- [ ] Overlap Publish→Restart, Restart→Publish and same-version Restarts. Verify release on observation or deadline, stable queued receipts, and acceptance/current ordering after late success and newer failure. Each request remains addressable by its own ID.
- [ ] Rotate a value in one namespace while an old mission runs. New calls use the new generation, older calls and the other namespace keep their values. Restart leaves original publication provenance and pack selectors intact.

- [ ] Lose A's reply with P durable and accept B. When A confirms at second 45 of its wait, release B immediately and keep P durable until B succeeds. Repeat with no confirmation at second 60: B dispatches once, A remains unconfirmed. After B succeeds, a late A success leaves B current. Also fail B before the late A success and verify P stays durable even if new invocations run A. Processing the late confirmation alone issues zero corrective Installs. [Inherited overlap cases](PR-2.1.6-first-publication.md#acceptance-criteria)
- [ ] With multiple predecessors, keep B queued for 90 seconds from first entry. Verify 202 pending, no B Install yet, unchanged queue position and eventual single dispatch. Separately make B eligible exactly at 90 seconds and return its ordinary outcome on the original POST. A lost reply after dispatch starts B's own confirmation wait.
- [ ] Lose both replies for two Restarts of the same version. For each receipt compare its own pre-dispatch evidence with the later same-JVM observation. If both checks pass, both can succeed. No setting attribution to either request is implied. Exercise invocation cutover with an admitted call and one still in transit.

## Context

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [apply application variables](PR-2.2.3-apply-application-variables.md), [select mission timeouts](PR-2.2.4-select-mission-timeouts.md). [Restart confirmation](../future/go-backend-roadmap.md#restarting-an-application) · [Dispatch and timing](../future/go-backend-roadmap.md#unconfirmed-publications) · [Engine cutover](../future/java-execution-engine-roadmap.md#publication-and-cutover) · [Phase 1 queue](PR-2.1.6-first-publication.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes asynchronous admission, concurrent dispatch, engine confirmation and public request semantics.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

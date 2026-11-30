# PR 2.2.10 — Inspect serving status and control admission of new requests

## Outcome

A Manager can recover a lost operation ID, distinguish serving state from request outcomes and enable or disable new invocations.

## Requirements

- Read `restoreFailure` from the placement controller's in-memory diagnostic for this application and its durably intended version. Return `null` when there is no current diagnostic. A subsequent failure replaces the message. Clear it on fresh confirmation of the intended version, including after a Manager Restart, or when a newer version supersedes it. Go rebuilds this status on startup. [Recovery sequence](../future/go-backend-roadmap.md#observe-live-engines)

- Expose Manager-authorized application status, latest accepted Publish/Restart lookup by application ID, and by-ID lookup even after newer operations. Report operation, request ID, target version and progress/outcome including confirmation or failure diagnostic. Separately report time and type of the most recently confirmed Publish/Restart. Read operation receipts and confirmation history from Postgres. Use the Console proxy for the observed namespace and active generation settings. Losing a client response is resolved by reloading latest and following the returned ID. Concurrent Restarts may leave the caller unsure which was theirs; submitting a new request is a user decision.
- Serving status follows actual new-invocation eligibility. Requests disabled takes precedence. With requests enabled and no durable current version show Not yet published, even with an observed leftover namespace. Once published, a disconnect or ineligible placement gives Temporarily unavailable. A pending operation may coexist with Serving. Expose failed restore for that namespace. Show saved trace policy and timeout override/inheritance with its effective duration alongside matching fresh active settings; identify unknown active values when disconnected. Supply the Framework maximum with the namespace settings. For a saved override above it, expose the original value, the above-limit condition and the capped effective duration so the settings screen can explain the limit.
- Implement the Manager enable/disable switch using Phase 1 Invoke admission. Disable rejects new authorized calls before dispatch with HTTP 503 and no Retry-After. Admitted calls finish normally; inspection and publication remain available. Persist the switch across Publish, Restart and Go restart. Enabling resumes ordinary eligibility checks.

- The by-ID GET reads the Postgres receipt scoped by namespace and request ID. Return 200 for a known receipt (including failed ones), with its recorded status, failure message or confirmation timestamp as applicable. Unknown IDs and another application's IDs give the same 404 to an authorized Manager. Polling neither refreshes Java nor dispatches work. If required durable data cannot be read, use the shared 503 rule. [By-ID REST contract](../future/phase-1-rest-api.md#publish-and-request-lookup) · [Unavailable data](../future/go-backend-roadmap.md#go-backend-components)

## Acceptance criteria

- [ ] Lose a response before the caller receives its ID. Recover latest by namespace, read by ID, and show serving status independently. A later confirmation of an older request updates that receipt and last-confirmation time/type while latest still names the newer request. Verify original pack provenance and namespace access.
- [ ] Disable while a call runs. Verify completion, new-call 503 without Retry-After, allowed management writes, persistence across restarts, and ordinary placement checks after enabling.

- [ ] Read an older failed or late-confirmed request while the engine is disconnected. Verify its durable response, identical 404s for missing and foreign IDs, and zero Java calls across the polls.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [restart published applications](PR-2.2.8-restart-published-applications.md), [recover intended publications](PR-2.2.9-recover-intended-publications.md), [select mission timeouts](PR-2.2.4-select-mission-timeouts.md). [Application status](../future/go-backend-roadmap.md#application-status) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases) · [Phase 1 ingress harness](../../../platform/deploy/k3s/phase1-acceptance/README.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes Manager operations and live admission behavior.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

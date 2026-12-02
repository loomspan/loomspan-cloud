# PR 2.2.11 — Read a best-effort application operations history

> [PR 2.3.15](PR-2.3.15-search-application-history.md) changes operations storage, ordering, paging and retention. Managers now search 30 days of SQLite entries newest first. The event definitions and best-effort recording still apply.

## Outcome

Managers can follow pushes, publication outcomes, request-setting changes and variable edits in an application-scoped log even after a ZIP is removed.

## Requirements

- Keep one JSON Lines operations log per application on the shared application-logs mount. Return all entries in append order in one unpaged read. A failed append leaves the authorized operation's actual result intact and attempts to log the namespace, operation and append error for the operator. Manager history survives pack removal.
- Append one `push` with `stagedRevisionId` when staging commits a new revision, including when subsequent validation is invalid or unavailable. Reuse of the current revision and rejection before staging produce no push entry. [Staging rules](../future/go-backend-roadmap.md#staging-revisions-and-validation)
- For Publish and Restart, append acceptance with actor, time, operation, request ID and target version. Append an outcome with that same ID when the receipt becomes `succeeded` or `failed`. This includes late confirmation and failure due to interruption before dispatch. While the receipt is `pending` or `unconfirmed`, acceptance remains its only log event, including when the original JVM exits with the outcome unknown.
- Record effective enable/disable changes and variable set/replace/remove actions. Setting the current switch again produces no entry. Variable entries record actor, time, name and action and omit both values. Future membership, promotion and invocation logging belong to their respective workflows.

## Acceptance criteria

- [ ] Stage concurrent identical uploads and verify a single push for the committed revision ID. Repeat the current upload and reject a malformed upload. Verify the count stays at one. Stage a new revision whose validation is invalid or unavailable and verify its push is present. Read the log in append order.
- [ ] Observe a request progress through pending and unconfirmed to late success. Verify one acceptance and one succeeded outcome under its ID. Repeat with exit before confirmation and verify only acceptance remains. Interrupt a queued request before dispatch and verify a failed outcome under its original ID.

- [ ] Verify Manager-scoped reads and isolation. Observe a push, paired Publish and Restart entries by ID including late confirmation, one entry per effective toggle, and variable set/replace/remove entries with neither value.
- [ ] Force an append failure. Verify the caller sees the original operation result, durable receipts remain readable, and the operator receives a namespace-scoped error. Pack removal leaves log history intact.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [store application variables](PR-2.2.2-store-application-variables.md), [inspect publication lifecycle](PR-2.2.10-inspect-publication-lifecycle.md), [publish reviewed packs](PR-2.2.6-publish-reviewed-packs.md), [apply application variables](PR-2.2.3-apply-application-variables.md), [restart published applications](PR-2.2.8-restart-published-applications.md). [Application status](../future/go-backend-roadmap.md#application-status) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases) · [Phase 1 ingress harness](../../../platform/deploy/k3s/phase1-acceptance/README.md)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Introduces a persisted administrative history and authorized access to it.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

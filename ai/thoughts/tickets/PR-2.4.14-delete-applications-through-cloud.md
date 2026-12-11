# Delete an application from its management page, REST or MCP

## Outcome

An owner can request permanent removal from any Full Cloud interface and recognize the same lifecycle state after reconnecting.

## Requirements

- Use `DELETE /api/cloud/v1/applications/{applicationId}` and `delete_application(applicationId)` for explicit owner requests. Connect the existing application management page to the same operation. Return accepted status only after Deleting is durable (REST 202 with namespace/applicationId and state, MCP equivalent). Expose the persisted lifecycle state through the existing status read used by REST, MCP and the management page. The owner must see Deleting while the engine is offline or dependent files are already gone. A fresh discovery listing drops the row after successful cleanup.
- The browser opens one local confirmation that names the selected application and says its packs, traces and history are permanently removed. Cancel dismisses without a request. “Delete application” submits once with no typed slug. REST and MCP submit directly. Manager has diagnostic and quota access, sees no Delete action and receives the ordinary permission error on direct Delete.
- Present one owner-visible Deleting state throughout active cleanup, after failure or after interruption. Preserve busy-write conflict/retry messaging and reserved-slug conflicts. Do not add new operator-facing states to the owner flow.

## Acceptance criteria

- [x] Use owner REST, local MCP and browser against the same service. Cancel in the browser, then confirm while an invocation drains. Reload or reconnect and see Deleting. A fresh listing omits the application after successful cleanup.
- [x] A Manager can use diagnostics/quotas but cannot see or invoke owner Delete. Busy management writes produce the same actionable conflict across interfaces. Failure and interruption keep the same owner-visible state and reserved slug through REST, MCP and browser.

[Executable acceptance evidence](https://github.com/loomspan/loomspan-cloud/blob/72b941c4cff2bf61e7bc119a0e14af14d025f97d/ai/thoughts/plans/PR-2.4.14-delete-applications-through-cloud-testing.md#step-4-execution-evidence)

## Context

Builds on [PR 2.4.10](PR-2.4.10-show-application-quotas.md), [PR 2.4.11](PR-2.4.11-admit-owner-deletion.md), [PR 2.4.13](PR-2.4.13-finish-application-deletion.md). [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Existing browser management](PR-2.3.10-discover-and-stage-applications-in-the-browser.md) · [Phase 3 discovery/status](../future/phase-3-api.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Owner-only external APIs and a permanent operation require end-to-end review.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

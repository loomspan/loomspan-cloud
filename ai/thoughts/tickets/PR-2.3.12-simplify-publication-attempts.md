# PR 2.3.12 — Run one Publish or Restart at a time per application

## Outcome

A Manager gets the result of one synchronous publication attempt. If another Manager or companion is already publishing or restarting that application, the caller immediately learns which request is active. A lost engine reply ends the attempt with an honest unknown outcome. This removes the V1 cost of queueing work and investigating historical requests.

## Requirements

- Apply the shared Manager permission and application lifecycle checks before exposing the active request ID. Publish and Restart share one slot per application. A busy request returns REST 409 with `publication_in_progress` and the active `requestId`, or the equivalent MCP tool error. It creates no receipt, reserves no target version and triggers no validation or engine write. Other applications proceed independently.
- An accepted attempt retains its durable ID and executes synchronously. A caller disconnect leaves the admitted work and slot intact until Go finishes the attempt. Keep the existing reviewed-revision confirmation, already-published behavior, staging, explicit validation, fresh validation before Publish, variable handling and known-failure diagnostics.
- Keep Restart’s existing prerequisite, ZIP and publication version. After an acknowledged Restart, retain the bounded synchronous same-JVM generation check. Missing evidence at its deadline ends as unknown. For either operation, a lost engine reply after possible dispatch ends immediately as terminal `outcome_unknown` (REST POST 502 with receipt and diagnostic). A request known to be unsent is a failure. Preserve ordinary successful receipts and durable current-publication updates.
- Release the slot and attempt-specific retention and Delete holds at termination. Remove queue admission, successor timers, background request confirmation, historical outcome rewrites and automatic replay. Keep existing deletion drain safeguards. On Go startup, close interrupted active receipts as failed when provably unsent and unknown otherwise. Coordinate live Manager operations with automatic restore. Restore continues to use the last durably confirmed publication.
- Apply these semantics through the shared operation, REST, MCP, receipt/status reads and existing browser status display. Browser Publish/Restart controls remain on their administration UI milestone. Pre-V1 breaking changes are permitted.

## Acceptance criteria

- [ ] With either operation active, an authorized overlapping Publish or Restart receives its ID immediately, including across REST and MCP. The second request creates no work. Disconnecting the first caller cannot free the slot early. Another application can publish. An unauthorized request receives its existing denial without learning the ID.
- [ ] Reviewed Publish, staging and validation produce their existing results. A known rejection records failure and preserves the confirmed publication. Publish success updates the receipt and current publication together. Restart still requires a first publication and confirms the same version using the existing generation evidence after acknowledgement.
- [ ] A lost engine reply yields a terminal unknown receipt immediately. An acknowledged Restart lacking timely proof also ends as unknown. By-ID and latest/status reads, including the browser’s latest-operation display, distinguish it from pending and failed. A fresh Manager request can proceed. Later observations do not change the receipt or cause replay.
- [ ] Backend interruption leaves no stranded slot. Demonstrate both known-unsent and possibly-dispatched outcomes. With A durably current and B possibly installed before its reply was lost, engine replacement restores A and B’s receipt stays unknown. The terminal receipt alone blocks neither ordinary ZIP trimming nor Delete admission.

## Context

[Publication attempts and accepted ordering limitation](../future/go-backend-roadmap.md#publication-attempts) · [Restart evidence](../future/go-backend-roadmap.md#restarting-an-application) · [Staging and validation](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [REST and MCP contract](../future/phase-3-api.md). This cleanup follows PR 2.3.11 and supersedes the earlier Phase 1–2 queue and historical confirmation acceptance cases. A Manager retry may overlap delayed work Java already received.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** The cleanup changes concurrent admission, persisted receipt states, public responses and crash recovery across interfaces.
- **Reassessment triggers:** None.

# PR 2.3.9 — Inspect the last 30 days of application invocations

> [PR 2.3.15](PR-2.3.15-search-application-history.md) moves invocation history to SQLite and adds filtered, snapshot-based paging and the Manager History screen. The routing-time recording rules and 30-day read window still apply.

## Outcome

A Manager can page through recent calls and see who used the application, which skill they requested and whether Go selected an engine, independently of trace retention.

## Requirements

- Use one Go invocation-log component for reads and writes of one JSON Lines file per namespace on the shared volume. Capture the request’s arrival time as it arrives. Once Cloud checks pass, log that time, the requested skill, submitted ordinary parameter values and the routing decision. The timestamp used for ordering and expiry is independent of time spent before append. For each upload record parameter name, supplied filename, content type and byte count only. Exclude binary/base64 file payloads and API-key credentials from the record. Record normalized verified email and server-observed interface separately (REST or MCP in V1). A browser using the REST endpoint is REST. Companion display name belongs to consent. For a key record the authenticated integration ID and its asserted end-user ID.
- Attempt one synchronous append per authorized invocation request that passes Cloud's request checks and reaches routing. Include the routing decision on that invocation record. If Go chooses an engine, record **Engine selected** before dispatch. If routing rejects the request before selecting an engine, including when no engine is eligible, record **Rejected before dispatch**. A subsequent success, failure or lost reply adds no further entry. Exclude authentication and authorization failures from app history. Disabled requests return before logging with no per-request entry in any Go backend log.
- Use the specified exclusive namespace-file lock across processes/pod replacement. Try immediately, retry contention for up to one second, append one complete line, release before engine execution. Under lock insert a separating newline after an existing unterminated tail without altering existing bytes. Other namespaces proceed independently. On append failure report namespace/error in operator logs and continue an otherwise runnable invocation.
- Expose a Manager-only paged read via shared operation, REST and MCP, newest arrivals first. Check access each page. Return records younger than 30 days measured from arrival; expiry is exact even before physical cleanup. Skip malformed terminated records and ignore an unterminated tail for that read. Preserve reader position with equal timestamps and concurrent new arrivals. Return up to 50 entries per page and an opaque continuation cursor when older entries remain. Keep enough position information to resume among equal arrival times. Read this invocation log directly through its owning component. Operations history uses a separate file and retains its existing unpaged API. Keep physical expiry in Phase 4’s five-minute pass, browser administration in the UI workstream, and the separate operations log’s lifecycle intact.

- Attribute the entry to the actual credential and entry point. For example, a signed user can appear as `matt@loomspan.ai (MCP)` while the stored email and interface remain separate. Ignore any client-supplied interface or display name. Phase 3 has no browser Invoke screen; a distinct UI-backed invocation entry point and its tests belong to the V2 playground.

## Acceptance criteria

- [ ] With a writable history file, issue separate requests that succeed, receive an engine failure, and lose the engine reply. For each, verify the invocation record is already present when dispatch begins and remains the only entry for that request afterward, with routing decision **Engine selected**. With no eligible engine, verify one invocation record with **Rejected before dispatch** and zero dispatches.
- [ ] Invoke as one user via REST and MCP and once with an integration. Verify separate trusted identity/interface fields, metadata-only file entries, submitted ordinary values and no companion name. Check the recorded engine selection precedes dispatch and no-engine rejection has its own entry. Disabled calls and failed authorization have the specified exclusions.
- [ ] Exercise concurrent writers, independent namespaces, malformed complete lines, unterminated tail and one-second lock failure. Valid later records remain readable, reads preserve bytes, and an otherwise runnable call proceeds after a logged append error.
- [ ] Use a controlled clock and equal arrival times across a page boundary. At just before 30 days an entry is visible, at expiry it disappears before cleanup. Append while paging; continuing returns each still-eligible original exactly once, refreshing shows the new arrival. Check each interface denies a Caller, and loss of Manager access affects the next page.

- [ ] Have the local MCP fixture supply a companion display name. Read the recorded fields and verify only the verified email and actual interface identify that signed caller. For equal arrival times split across two pages, verify a new arrival appears on refresh while continuing the original cursor returns each still-eligible record exactly once.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [invoke with rotatable integration keys](PR-2.3.4-invoke-with-rotatable-integration-keys.md), [invoke skills with files and execution views](PR-2.3.8-invoke-skills-with-files-and-execution-views.md). [Invocation log and locking](../future/go-backend-roadmap.md#application-invocation-log) · [Phase 4 expiry](../phases/go-backend-phase-4-diagnostics-and-deletion.md) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes persisted user-visible history, concurrent file access and time-sensitive pagination.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.

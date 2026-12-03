# Open and download a retained run by root session ID

## Outcome

An invoker can give a Manager one session ID. The Manager can use it in the browser, REST or a companion to inspect exactly that run.

## Requirements

- Use the Phase 3 application base with `GET /runs`, `GET /runs/{sessionId}` and `GET /runs/{sessionId}/raw` for retained listing, opening and streaming. Expose the same results via the existing Console trace listing, inspection and analysis tools and `LOOMSPAN_read_trace_artifact` ranges. A caller's root session ID is sufficient: use the application-scoped retained list/lookup to resolve that ID to the source-qualified trace ID for the existing detail and range tools. Keep transient imported evidence and persisted uploads distinguishable when their identifiers coincide. Serve shared diagnostic views from application Run History. Each ordinary request and continuation checks current Manager access before revealing history, loading state, file data or errors.
- Show that history is loading during rebuild. Return indexed hits immediately. For a miss during initial scan report “Run history is still loading. Try again shortly.” After it finishes report “No retained trace found for this session.” If the listed file disappeared, open and download report “This trace is no longer available.” until the next scan drops it.
- For an indexed file that exists but cannot be read or parsed, opening returns structured `trace_unreadable` in REST and MCP with “This trace could not be read.” Show the message in the UI. Raw reads still serve the original bytes when only parsing fails, and return the unreadable error when bytes cannot be read. Use the shared download path and keep saved-upload identity separate.

## Acceptance criteria

- [ ] Using signed identities and the same namespace in all interfaces, locate one of several invocations with execution views off, including after engine replacement. Check summary, detailed inspection and downloads. Callers, wrong-app users and revoked users cannot inspect or resume reads.
- [ ] Pause rebuild, verify hit/loading/miss transitions across all three interfaces. Remove a listed file and verify the stale-entry message on open and download, followed by disappearance after scan.
- [ ] Corrupt a listed file: inspection gets the exact unreadable error, download succeeds byte for byte. An actual read failure produces the unreadable error for both. Assemble MCP ranges for a retained file and a different saved upload sharing a trace ID and compare each original.

## Context

Builds on [PR 2.4.3](PR-2.4.3-transfer-traces-through-mcp.md), [PR 2.4.6](PR-2.4.6-index-retained-runs.md). [Run history](../future/go-backend-roadmap.md#look-up-retained-traces) · [V1 diagnosis workflow](../future/v1-prototype-brief.md#inspect-the-application-and-its-runs) · [Console navigation](../future/roadmap.md#console-navigation-and-modules).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** The public contract spans current access, mutable files and three interfaces.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

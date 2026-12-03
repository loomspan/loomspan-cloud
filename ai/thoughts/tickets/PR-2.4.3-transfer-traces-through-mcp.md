# Let companions save, inspect and download trace evidence

## Outcome

A companion can manage the same saved evidence as a browser user and reconstruct a trace without placing the entire file in one MCP response.

## Requirements

- Expose shared import confirmation, list, inspection, and removal with `import_trace`, `LOOMSPAN_list_traces`, `LOOMSPAN_get_trace`, and `delete_saved_upload`. Register the scoped operations on the actual Full Cloud HTTP MCP server as well as the authenticated local server. Preserve existing local trace discovery and inspection. Mark import and single-upload removal as mutations in tool discovery. Scope saved evidence by destination and source. For import send base64-encoded original bytes in one MCP request. Keep the existing request-body limits (Full Cloud 32 MiB, Console-only 1 MiB, including JSON and base64). State the oversized-file alternative in the import tool’s description so it is discoverable even when the HTTP body is rejected before tool dispatch. Direct users to REST or the browser in an import-specific size diagnostic. Keep the ordinary raw-file import validation and Full Cloud save-time quota. Upload chunking, resumable sessions and protocol-wide limit increases are outside V1. Return the save-time duplicate prompt, quota or processor diagnostic from Go. Provide saved file size and current copy’s upload time without uploader attribution.
- Reuse the existing `LOOMSPAN_read_trace_artifact` name, range semantics, encoding, result budget and continuations. Its [current handler](../../../platform/internal/mcpadapter/traces.go) resolves a trace ID to a parsed analysis handle. For persistent files resolve the authorized namespace, source and identifier directly for raw bytes, including when processing would fail. Extend the bounded raw range operation to saved uploads and supply the common selection/transfer path for retained runs in PR 2.4.7. Honor byte zero, returned continuations and final range. Keep raw reads independent of successful analysis. Preserve existing analysis tools for detailed inspection. REST/browser use a single streaming download.
- Every Cloud request, including range continuations, checks the Manager’s current access in the explicitly named application. Reuse Phase 3 signed-user HTTP MCP authentication. Standalone MCP uses its own local credential and offline saved namespaces. The Console-only all-namespaces bulk action belongs to the Trace Storage screen in PR 2.4.4. Individual deletion remains available through MCP.

## Acceptance criteria

- [ ] Discover the tools and exercise import, cancel/confirm overwrite, list size, inspect, raw download and delete with local MCP clients. Within the MCP transport limit match REST outcomes, including processor/compatibility errors, skipped quota configuration and over-quota writes. For both profiles verify a valid trace that fits raw import and quota limits but exceeds the encoded MCP limit leaves no upload via MCP and can be saved through REST or the browser.
- [ ] Read an upload in multiple bounded ranges, assemble the file and compare original bytes, including when analysis rejects its compatibility version. A revoked Manager or another application cannot use the prior selection or continuation.
- [ ] Exercise local reads, ranges and individual deletion with the target offline after a restart. PR 2.4.7 owns the two-source collision check when retained lookup lands.

## Context

Builds on [PR 2.4.1](PR-2.4.1-persist-manual-traces.md), [PR 2.4.2](PR-2.4.2-scope-saved-upload-operations.md). [Trace downloads](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Existing MCP adapters](../../../platform/internal/mcpadapter/) · [Companion credentials](PR-2.3.3-connect-cloud-users-and-companions.md) · [Local file transfer precedent](PR-2.3.5-manage-publications-through-mcp.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Named tools, raw byte transfer and authorization of continuations are external contracts.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

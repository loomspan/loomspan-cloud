# PR 2.3.8 — Invoke published skills with files and administrator-controlled execution views

## Outcome

REST users, integrations and MCP companions can invoke the same skill with equivalent inputs and receive exactly the execution details enabled for their call.

## Requirements

- Expose one MCP tool for all published skills using namespace, skill, arguments and optional files. Accept ordinary REST JSON and REST multipart. A file in MCP supplies filename, content type, base64 data and destination JSON Pointer relative to skill input. For the engine multipart body use one `application/json` part named `request`. Its `files` entries map each binary `part` to a `path` relative to `input`. Preserve a file’s name and content type on its binary part. One authenticated call carries all ordinary input and all files. Preserve bytes and metadata. Reuse Java’s shape-aware mapping rules for object/array parents. Reject missing/ambiguous parts, duplicate destinations, overwrites including explicit null, and array gaps. Empty input object is valid for file-only skills.
- Apply shared Cloud authorization and lifecycle rules once, with the admitted user/roles or verified integration principal. Phase 1 unpublished, disabled, Deleting and routing behavior still governs. Framework selects the generation active when it admits the call. Preserve engine response-loss semantics: known pre-execution rejection, unknown outcome after loss following dispatch, no automatic retry or cancellation on client disconnect. Respect the installation’s synchronous invocation budget.
- Apply both inclusive invocation limits once on the shared path before dispatch: 20 MiB (20,971,520 bytes) and 25 uploaded files. REST JSON counts actual body bytes including syntax/whitespace before trusted metadata. For multipart count the entire caller-facing body, including JSON metadata, binary bytes, part headers and boundaries. An empty file counts once. For MCP measure after decoding and constructing the common body. Keep encoded Full Cloud HTTP admission large enough for supported payloads and framing. Choose its exact cap in implementation. Either exceeded limit yields REST 413 or MCP tool error identifying the exceeded limit and stating the skill did not start.
- Expose the existing per-app `execution_views_enabled` setting through Manager-authorized REST and MCP reads/changes. Default off. Sample once for each invocation. Enabled sends `"executionView": "always"` to the existing Java observer path and returns the available view (explicit null when missing) plus available failure debug and diagnosis. Disabled omits the outbound field and strips all three fields even if Java supplies them. Caller cannot override. The next call sees changes independently of Publish, Restart, trace retention or a running call.
- Preserve exact result string or verbatim engine message, top-level validation issues and any engine-supplied canonical root sessionId on success and failure in both modes. Omit sessionId on pre-session failure. Browser Invoke belongs to the V2 playground. Phase 4 uses the session ID for authorized diagnostics.

- Apply the existing REST admission outcomes before dispatch. No current publication and Deleting return 409. Disabled requests return 503 without Retry-After. No eligible engine or proven-unsent dispatch returns 503; an authenticated engine 503 is a confirmed rejection before execution. If dispatch may have occurred, a timeout, reset or intermediary error alone cannot establish rejection. Return the existing 502 unknown outcome and explain retry could repeat side effects. MCP conveys the same distinctions. Preserve the engine HTTP status for other known failures and the Phase 1 verbatim result/error contract.
- Count the caller body before inserting trusted namespace, identity, roles or view mode. In multipart the metadata part contributes bytes only. The encoded HTTP cap must allow both the valid limit and the one-byte-over test to reach the shared check and yield the specified MCP tool error. Use the installation maximum for the engine/public timeout budgets on both invocation paths.
- For a direct call send issuer `loomspan-cloud`, verified normalized email and the application’s assigned wire roles. For an integration use verified backend issuer, asserted stable subject and asserted wire roles. Only that target’s REST Invoke accepts its key. A view-building failure preserves the original status, result/message and available root session ID. Browser control of the view switch belongs to the administration UI workstream.

## Acceptance criteria

- [ ] Through REST and the Full Cloud HTTP MCP endpoint with a local test client and lightweight engine, observe identical decoded bytes, filename, content type and pointer. Exercise JSON, multipart with only metadata, file-only input, nested arrays and invalid mappings. An integration’s REST file call uses its authenticated backend identity.
- [ ] On each interface accept exactly 25 files including empty files and an exactly 20 MiB complete multipart body. Reject 26 and one byte over with zero dispatches and the contracted message/error. Check JSON raw whitespace at the limit, including without Content-Length. MCP boundary cases traverse real HTTP framing.
- [ ] Manager can toggle and Caller cannot. Inspect outbound requests and caller success/failure on REST/MCP with each setting. Exercise unwanted diagnostics while off, a null view while on, unchanged session ID and validation issues, and switch changes during a running call. Caller-supplied metadata cannot elevate permissions or override visibility.
- [ ] Verify signed Caller execution by REST and MCP, preserved disabled/unpublished rejection, and one dispatch and unknown outcome on a lost engine response. Confirm no browser invocation screen is needed to complete this ticket.

- [ ] Return a post-session skill failure with issues and session ID and a pre-session failure without an ID through both interfaces. Exercise view capture returning null without changing either outcome. Distinguish an authenticated engine 503 from lost contact after dispatch and verify neither triggers a second dispatch.

## Context

Depends on [grant application skill roles](PR-2.3.2-grant-application-skill-roles.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md), [invoke with rotatable integration keys](PR-2.3.4-invoke-with-rotatable-integration-keys.md), [manage publications through mcp](PR-2.3.5-manage-publications-through-mcp.md). [Invoke wire contract and file mappings](../future/execution-engine-api.md#invoke-requests) · [Caller visibility and limits](../future/go-backend-roadmap.md#invocation-response-visibility) · [Response loss](../future/go-backend-roadmap.md#invocation-response-loss) · [Phase 1 REST outcomes](../future/phase-1-rest-api.md#invoke) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes public payloads, synchronous dispatch and a caller-visible diagnostics boundary.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.

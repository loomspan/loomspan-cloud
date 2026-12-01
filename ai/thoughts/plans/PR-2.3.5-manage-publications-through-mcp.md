# Full Cloud Application Management over MCP Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.5-manage-publications-through-mcp.md`
- Research `ai/thoughts/research/PR-2.3.5-manage-publications-through-mcp.md`
- A signed companion can perform existing application operations through Full Cloud MCP with the same access, lifecycle results, and attribution as REST. The HTTP endpoint supports transferring the largest accepted ZIP and waiting for the applicable Publish outcome.

## Current State

The research baseline is `9464c02`. `platform/internal/cloudbackend/application_operations.go` owns Manager admission and delegates durable lifecycle, settings, variables, and history work. `application_memberships.go` and `applications.go` own membership, discovery, and creation. `application_status.go` combines durable status with observed serving state. `publication.go` owns the process-scoped queue and caller wait, including the exact 90-second boundary. `publication_rest.go`, `staging_rest.go`, `pack_history_rest.go`, and the settings and history handlers show the public result and error projections.

The implementation baseline is `d1505d8`. PR 2.3.3 owns the stateless Full Cloud SDK server in `internal/mcpadapter/cloud.go` and the audience and origin checks in `cloudbackend/mcp.go`. PR 2.3.4 supplies the shared Owner integration and key operations. The existing Console-only MCP profile keeps its own transport, limits and credentials.

`cloudbackend/http_policy.go` and `deploy/k3s/manifests/ingress.yaml` currently supply explicit 210-second REST Publish and Restart deadlines. The retrieved prerequisite plans do not supply pack-sized MCP admission or an explicit 210-second MCP ingress policy. The current CI workflow does not provision the disposable PostgreSQL fixture for Cloud HTTP pack tests. [Research](../research/PR-2.3.5-manage-publications-through-mcp.md)

## Desired End State

The Full Cloud server lists and calls the 31 tools from the Phase 3 discovery/access and packs/publication/settings tables through PR 2.3.5, including the existing `list_applications`. Each well-formed scoped operation enters one shared admission for its target and passes the verified email through to attribution. Owner, Manager and Caller retain their existing permissions. Inaccessible and nonexistent targets return the same tool error, distinct from a sufficient-visibility user lacking the required role. Live engine absence still allows durable reads.

The SDK publishes exact input names, required and optional fields, the nullable required mission override, and mutually exclusive download selectors. Result-bearing tools return the contracted fields. History and variables use their normal array envelopes. Mutations whose REST response is 204 return an empty MCP result object. No requested extension introduces an MCP-specific management or lifecycle operation. [Phase 3 wire contract](../future/phase-3-api.md) · [Phase 2 result and settings contract](../future/phase-2-rest-api.md)

## Scope

### In scope

- Full Cloud MCP creation, discovery regression, membership, skill role and integration administration, publication lifecycle, retained pack transfer, settings, variables and operations history.
- Full Cloud HTTP and ingress capacity for the contracted pack and Publish wait. Automated local checks and the required CI disk-to-disk authenticated pack transfer.

### Out of scope

- PR 2.3.6–9 supply promotion, invocation documentation, Invoke and execution views, and invocation history. PR 2.3.8 replaces the interim Full Cloud request cap and accommodates its configured Invoke budget.
- Phase 3 browser work in PR 2.3.10 delivers discovery, documentation, status, staging and validation. Remaining browser management uses the same operations in the administration UI workstream. Browser Invoke belongs to the V2 playground. The lasting integration-bearer scope is target-application REST Invoke. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) · [Application API keys](../future/go-backend-roadmap.md#application-api-keys)

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply `AGENTS.md` and `platform/AGENTS.md`. Preserve accepted authored strings and user-visible diagnostics. Use explicit response shapes so variable reads and access history expose only their contracted fields. Send key material only in the issuance response.

## Impact and Risk Analysis

- Loading Cloud identity from the verified HTTP request for every call prevents a client session, tool argument, or prior application selection from conferring access. Keep role enforcement and write ordering in shared operations so a transport-specific check cannot admit a denied request or revoke an already admitted request.
- Return the original accepted receipt and preserve selection diagnostics, presence of validation and latest-operation nulls, and exact known engine messages. A generic error that drops an accepted ID, a detached wait that returns an acceptance receipt early, or a tool error for completed invalid Stage validation would change user behavior.
- A maximum ZIP produces 1,333,336 standard padded base64 bytes. Give the request envelope additional capacity while enforcing the original byte limit on decoded data. Configure Go and ingress independently so their deadlines allow the 210-second call budget and preserve existing REST and standalone timing.
- Keep publication storage and retries in the existing processes. HTTP cancellation ends the caller wait as supported by the SDK and shared context. It does not erase an accepted receipt or start another attempt. Keep the only wall-clock wait scoped to the HTTP acceptance test and use the existing deterministic queue unit test for deadline equality.

## Implementation Approach

Extend the PR 2.3.3 Full Cloud registration with `mcpadapter.NewCloudServer` and typed `AddCloudTool`. The adapter owns SDK framing and schema enforcement. The `cloudbackend.addCloudTool` callback binds the verified HTTP admission and calls shared operations. It projects public tool errors, using `mcpadapter.CloudToolError` for an outcome that also carries structured data. Explicit JSON schemas cover the download selectors, policy enums and required nullable timeout. Reuse `inputValue` for parsed values and delayed `operationInput` for conversions such as base64 decoding. Schema checks run at the transport boundary and semantic conversion runs within shared admission. Registration adds no owner or role lookup.

Use the existing structured discovery/result style. Project values using the safe wire DTOs from the shared operation or an explicit wrapper. For successes return the contracted structured object with a text fallback from the SDK. Use `IsError` and the corresponding public action/error message for failures, with the existing structured data attached for Publish selection warnings, failed accepted receipts, and Stage preflight diagnostics. For structured error objects, explicitly provide text and structured content without returning an SDK protocol error. An `already_published` selection and receipt statuses `pending` and `unconfirmed` are ordinary results. A failed receipt returned by `get_operation_request` is a successful read. A Stage or Validate result containing completed invalid or unavailable validation is a result with its revision and feedback. Label generic backend unavailability with the applicable retry message while retaining operational logging within Cloud. Do not return raw database, filesystem or verifier errors. No universal additional wire envelope is needed.

## Phase 1 — Serve access, settings, and history tools

### Changes

- [x] `platform/internal/cloudbackend/mcp.go` and new `mcp_application_tools.go` — at server construction register the new tools alongside PR 2.3.3 `list_applications`. Reuse authenticated caller/context extraction on each request. Return an operation-shaped tool result or a retryable unavailable response when the runtime cannot serve the call, matching prerequisite readiness behavior. Keep the same HTTP authentication challenge, Origin policy and stateless operation. Ensure the `/mcp` response path is `Cache-Control: no-store` so the issuance response is not reusable from a cache.
- [x] `mcp_application_tools.go` — `create_application(slug)` calls `state.Applications.CreateApplication` and projects `{applicationId, namespace, existing}`. Map `slugError` and the reserved-slug Deleting result consistently with REST. `list_applications()` continues using `ListApplications`, including a Caller-only membership and an empty array.
- [x] `mcp_application_tools.go` — `list_members(applicationId)`, `set_member_role(applicationId,email,role)`, `remove_member(applicationId,email)` call `ListMembers`, `SetMemberRole`, `RemoveMember`. Only `Manager` and `Caller` are assignable in the role input schema. Use the normalized email on the shared operations. Return `{members}` or `{}`.
- [x] `mcp_application_tools.go` — `list_skill_roles(applicationId)`, `define_skill_role(applicationId,name)`, `delete_skill_role(applicationId,name)`, `list_skill_role_grants(applicationId,email)`, `grant_skill_role(applicationId,email,name)`, and `revoke_skill_role(applicationId,email,name)` map directly to the corresponding `ApplicationOperations` methods from PR 2.3.2. Keep `{skillRoles}`, `{email, skillRoles}`, and empty mutation objects. The shared transactions own assignment cleanup and access audit.
- [x] `mcp_application_tools.go` — `list_integrations(applicationId)`, `create_integration(applicationId,name)`, `issue_integration_key(applicationId,integrationId)` and `revoke_integration_key(applicationId,integrationId,keyId)` call PR 2.3.4 shared methods. Bind the exact committed method signatures. Use its wire lists, explicit null last-used, distinct issuance/listing DTOs and errors for a missing scoped integration/key or a full pair. Verify the bearer gate still rejects prefixed machine credentials for MCP.
- [x] `mcp_application_tools.go` — `get_application_status(applicationId)` calls `Backend.ApplicationStatus`, `get_latest_operation(applicationId)` calls `RuntimeState.LatestOperation`, `get_operation_request(applicationId,requestId)` calls `RuntimeState.PublicationRequest`, and `get_operations_log(applicationId)` wraps `RuntimeState.ApplicationOperationsLog` as `{entries}`. Preserve nullable values and empty arrays from REST, scope the by-ID read, and retain verbatim recorded publication diagnostics.
- [x] `mcp_application_tools.go` — `list_variables(applicationId)`, `set_variable(applicationId,name,value)`, `remove_variable(applicationId,name)` bind to the three shared variable operations. List `{variables}` with name/configuration only. Reuse the existing 65,536-byte edit allowance for the compact JSON projection of the two edit fields. The namespace argument and JSON-RPC framing are outside that projection. The adapter retains the original argument JSON in `mcpadapter.CloudArguments`, making `utf8.Valid`, `json.Valid` and the shared `validJSONUnicodeEscapes` check available before a typed value reaches storage. Preserve accepted values exactly and return `{}` for successful edits.
- [x] `mcp_application_tools.go` — `set_mission_timeout(applicationId,override)` requires `override`, with `string` or `null`, and binds to `SetApplicationMissionTimeout`. `set_trace_policy(applicationId,tracePersistencePolicy)` publishes the contracted enum and binds to `SetApplicationTracePolicy`. `set_requests_enabled(applicationId,requestsEnabled)` requires a boolean and binds to `SetApplicationRequests`. Preserve false and null when explicitly supplied. Leave settings validity, effective duration, and request gating to the shared operations.

### Automated verification

- [x] From `platform/`, `go test ./internal/cloudbackend -run 'TestCloudMCP(ApplicationToolSchemas|ApplicationManagement|OwnerAccess)Integration' -count=1 -v` with the disposable database for the SQL cases. Validate registration, roles, and representative result/error parity at the HTTP boundary.

### Optional developer checks

None.

## Phase 2 — Deliver pack transfer and managed publication waits

### Changes

- [x] `platform/internal/cloudbackend/mcp_pack_tools.go` — `upload_pack(applicationId,zipBase64)` calls `RuntimeState.Stage` with a delayed standard padded base64 decoder. Bound encoded length before allocating a decode buffer and check decoded length against `publicationpack.MaxZIPBytes` after decode. Exactly 1,000,000 decoded bytes pass to ordinary ZIP preflight. Malformed encoding and oversized content yield actionable tool errors and zero side effects. Reuse ordinary staging and validation feedback, including idempotent current-byte reuse.
- [x] `mcp_pack_tools.go` — `list_packs(applicationId,includeValidation?)` calls `ListRetainedPacks`, with optional `false` default. `download_pack(applicationId,stagedRevisionId?,publicationVersion?)` declares a `oneOf` requiring one selector key in each branch, with nonempty string properties and rejection if both or neither are present. Normalize once to existing `packSelector` and call `DownloadRetainedPack`. Return `{zipBase64, sha256}` using standard padded base64 and lowercase hex of the shared digest. `validate_pack(applicationId,stagedRevisionId)` calls `Validate` for that exact revision and uses the shared stage result.
- [x] `mcp_pack_tools.go` — `publish_pack(applicationId,selectedRevisionId,currentStagedRevisionId?)` calls `RuntimeState.Publish` with the reviewed selection, rejecting a present blank/null confirmation. `restart_application(applicationId)` calls `RuntimeState.Restart`. Both synchronously wait on the shared operation, with its original request identity and completion semantics. Use the typed `publicationSelection` to return current stale-warning IDs, `not_yet_published`, `no_staged_revision`, `already_published`, and the re-upload instruction. Keep `failureStatus` internal and include the failed receipt's existing public fields on a terminal tool failure.
- [x] `platform/internal/cloudbackend/mcp.go` — set the Full Cloud SDK HTTP request limit to 2 MiB for pack transfer. Use the SDK or existing PR 2.3.3 body-limiting middleware once and confirm it does not retain a second 1 MiB gate. This allows the maximum standard encoding, the one-byte-over tool error, and normal JSON-RPC framing. PR 2.3.8 supersedes this interim cap.
- [x] `platform/internal/cloudbackend/http_policy.go` — classify POST to the exact Full Cloud `/mcp` path with the existing 210-second `publishBudget` using the production response-controller wrapper. Preserve earlier request deadlines. Give GET, nonmatching paths, protected-resource discovery, and Console-only MCP their existing behavior. Avoid an additional per-tool 30-second deadline.
- [x] `platform/deploy/k3s/manifests/ingress.yaml`, `installer_test.go` and `README.md` — render an explicit exact-path `/mcp` POST route with 210s read/write and the existing Cloud Service. Give it priority 250 between the REST publication and Invoke paths so it wins against the ordinary host route. Preserve the independently installed Invoke route and streaming catch-all. Update `assertIngressManifest` to verify all four rendered rules or reconcile the test with the actual PR 2.3.3 routing if already extended. Document the MCP budget and interim request sizing near existing deployment requirements.
- [x] `.github/workflows/console-ci.yml` — add one focused Ubuntu job for `TestCloudMCPPackTransferIntegration`. Reuse the pinned checkout and Go setup from the existing workflow, with `persist-credentials: false`. Use a disposable PostgreSQL 17 service, health check, dynamic host port, fixture-only login and dedicated `loomspan_test_*` database. Pass `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and a fixture password file in `RUNNER_TEMP`. Run `go test ./internal/cloudbackend -run '^TestCloudMCPPackTransferIntegration$' -count=1 -v` within `platform/`. The test uses Go's local client, a signed issuer and a lightweight engine. Cloud or Supabase credentials are unnecessary.

### Automated verification

- [x] From `platform/`, `go test ./internal/cloudbackend -run 'TestCloudMCP(PackTransfer|QueuedPublish|ReviewedPublish)Integration|TestHTTPResponseBudgets|TestPublishQueueDeadline' -count=1 -v` with the disposable database. The queued test holds the real HTTP call through at least 31 seconds.
- [x] `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` from `platform/` verifies rendered ingress without contacting a cluster. Run the broad local Go suite and Full Cloud command build from the testing plan.

### Optional developer checks

External test-suite companion local-file compatibility remains in its scheduled workstream. [Pack history verification](../future/go-backend-roadmap.md#pack-history)

## Test Strategy

Reuse the signed local issuer, `mcp.StreamableClientTransport`, disposable PostgreSQL, and controlled engine/Console fixtures. Use a real listener or the ticket's assembled production-handler test surface for `tools/list` and tool calls. Verify exact schemas and cap/deadline configuration without waiting for timeouts unnecessarily. For the required queue hold, follow the live fixture's ambiguous-outcome hold and release via an authenticated Console snapshot. Compare representative MCP and REST outcomes using separate interface audiences. Execute the disk round trip in local verification and CI. [Testing plan](PR-2.3.5-manage-publications-through-mcp-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Queued past 30 seconds, released before 90, original success and one dispatch | Same-call `RuntimeState.Publish`, Go and ingress 210-second budget | `TestCloudMCPQueuedPublishIntegration`, `TestHTTPResponseBudgets`, `TestInstallerContract`, `TestPublishQueueDeadline` |
| Disk ZIP at 1,000,000 bytes, invalid encoding/oversize, selectors, reports, version and denied access | Shared Stage/retained operations, input schema, encoded HTTP cap, file hash | `TestCloudMCPPackTransferIntegration` in local checks and CI |
| Manager lifecycle, settings, variable privacy, independent markers, and receipt/actor | Shared status, variables, settings and lifecycle adapters; unchanged durable reads | `TestCloudMCPApplicationManagementIntegration` and `TestCloudMCPReviewedPublishIntegration` |
| Repeat creation, Owner tools, Caller discovery and denial, REST parity | Creation projection, access/integration registrars, per-request signed-user gate | `TestCloudMCPApplicationToolSchemasIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| Confirm A against outdated B and then current C, offline reads, unpublished Restart with no acceptance | Selection warnings preserved, shared fresh validation, history reads independent of engine | `TestCloudMCPReviewedPublishIntegration` |

## Risks and Rollback/Recovery

This ticket changes no SQL migration or durable format. Keep any failing local or CI check actionable through the ticket handoff. Preserve accepted request IDs and existing confirmation/recovery ownership if a client disconnects. If the Full Cloud MCP adapter needs to be reverted, revert its scoped tools, HTTP/ingress policy, and CI test wiring together. The prerequisite shared operations remain available through their prior entry points.

## References

- [Ticket](../tickets/PR-2.3.5-manage-publications-through-mcp.md) · [Research](../research/PR-2.3.5-manage-publications-through-mcp.md)
- [Phase 3 API](../future/phase-3-api.md) · [Phase 1 publication budgets](../future/phase-1-rest-api.md#publish-and-request-lookup) · [Phase 2 lifecycle and settings](../future/phase-2-rest-api.md)
- [Shared permissions](../future/go-backend-roadmap.md#application-permissions) · [Pack history](../future/go-backend-roadmap.md#pack-history) · [Phase 3 completion](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)

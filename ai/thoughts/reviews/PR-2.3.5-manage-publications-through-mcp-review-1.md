# PR 2.3.5 Code Review — Cycle 1

## Scope and Repository State

Reviewed main against `d1505d8`, including the unstaged MCP adapters, transport, ingress, CI and installer changes, and the untracked tool implementations and tests. Excluded the research and planning artifacts for other tickets and the ignored worktrees.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Apply no-store when the MCP response headers are committed

- Location: `platform/internal/mcpadapter/cloud.go:36`, `platform/internal/cloudbackend/mcp_test.go:122`.
- Scenario: A signed companion receives a successful `POST /mcp` result, including a newly issued integration key. The Cloud handler sets `no-store`, then the SDK's Streamable HTTP POST response path overwrites it with `no-cache, no-transform` before committing the response.
- Impact: HTTP caching policy permits storage with revalidation even for the response carrying the key secret. The planned `no-store` policy never reaches the client on the successful JSON path.
- Evidence: A signed `tools/list` call through the actual Go HTTP handler returned HTTP 200 and `Cache-Control: no-cache, no-transform` before the fix. Integration issuance and tool listing share that response boundary.
- Fix: Enforce `Cache-Control: no-store` on the Cloud SDK writer's commit and flush paths, with `Unwrap` preserving `http.ResponseController` access. The signed HTTP regression asserts the committed response header.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Exact tool inventory and schema rules | `mcp_application_tools.go` and `mcp_pack_tools.go` register the 31 operations using typed SDK inputs. Explicit schemas express nullable override, assignment and trace enums, and exactly one download selector. | `TestCloudMCPApplicationToolSchemasIntegration` reads `tools/list` and rejects malformed calls through the signed HTTP server. | Implemented |
| Shared permissions and current actor | `mcp.go` binds only the verified MCP caller. Tools call the shared operations that admit current namespace and permission. The adapter projects inaccessible or unknown applications identically and distinguishes an insufficient role. | `TestCloudMCPOwnerAccessIntegration` checks repeat creation, Manager and Caller denials, role change and removal on an existing session, the integration key exclusion, and privacy of key history. `TestCloudMCPApplicationManagementIntegration` checks attributable writes, variable privacy, and cross-interface settings. | Implemented |
| Maximum pack round trip and revision-specific validation | The 2 MiB encoded limit admits the framed ZIP. `decodeMCPPack` checks the 1,000,000-byte decoded limit and shared Stage and retained pack operations own validation, checks, and provenance. | `TestCloudMCPPackTransferIntegration` transfers through one signed session, writes a second file, compares bytes and SHA-256, and checks malformed/oversized uploads, selector scope, invalid or unavailable validation, and published bytes. The `cloud-mcp-pack-transfer` CI job runs that case with disposable PostgreSQL. | Implemented |
| Original queued, confirmed, ambiguous and failed outcomes | `cloudPublicationResult` returns shared receipts and structured warnings or terminal failures. `http_policy.go` and the installed ingress give MCP POST the 210-second budget. | `TestCloudMCPQueuedPublishIntegration` holds B after acceptance for over 31 seconds, returns the original confirmed result and observes one B dispatch. `TestPublishQueueDeadline` checks exact 90-second eligibility. `TestCloudMCPReviewedPublishIntegration` checks stale reconfirmation, retained selection, failure diagnostics, Restart, and older receipt and pack reads while offline. Installer suite checks the rendered route and timeout. | Implemented |
| Only issuance reveals the secret and responses are not stored in HTTP caches | The shared access store exposes active key metadata, while issuance uses the dedicated response shape. The SDK response writer enforces `no-store`. | `TestCloudMCPOwnerAccessIntegration` verifies issue/list/revoke and history results. `TestCloudMCPAuthentication` verifies the committed response header. | Implemented |

## Active Project Guardrails

- The Design Lens records no active guardrails. Applied the Go roadmap, Phase 3 interface and permission contracts, and the layering in `AGENTS.md` and `platform/AGENTS.md`. Shared services retain permission and action checks. Tool adapters preserve accepted variable strings and the known engine diagnostic and expose only the wire fields of their shared operations.

## Open Questions and Assumptions

- None for the ticket scope. Promotion, documentation, Invoke, execution-view settings, and invocation-history tools belong to their later tickets. Phase 3 browser management scope follows the roadmap and phase handoff.

## Verification Results

- PASS — `go -C platform test -p=2 ./internal/cloudbackend -run '^(TestCloudMCP(ApplicationToolSchemas|ApplicationManagement|OwnerAccess|PackTransfer|QueuedPublish|ReviewedPublish)Integration|TestHTTPResponseBudgets|TestPublishQueueDeadline)$' -count=1 -v` with disposable PostgreSQL. The pre-fix queued Publish case stayed open and passed in 31.40 seconds.
- PASS — `go -C platform test -p=2 ./... -count=1` with disposable PostgreSQL. This broad run began before the cache fix and includes installer coverage.
- FAIL before fix — `go -C platform test -p=1 ./internal/cloudbackend -run '^TestCloudMCPAuthentication$' -count=1` returned HTTP 200 with the SDK cache policy rather than `no-store`.
- PASS after fix — `go -C platform test -p=2 ./internal/cloudbackend ./internal/mcpadapter/... -run '^(TestCloudMCP(Authentication|ApplicationToolSchemasIntegration|ApplicationManagementIntegration|OwnerAccessIntegration|PackTransferIntegration|QueuedPublishIntegration|ReviewedPublishIntegration)|TestStatelessStreamableHTTPInitializesListsAndCallsRuntime|TestHTTPResponseBudgets|TestPublishQueueDeadline)$' -count=1 -v` with disposable PostgreSQL. The final queued case took 31.96 seconds.
- PASS — `git diff --check d1505d8`.
- NOT RUN — The remote GitHub Actions `cloud-mcp-pack-transfer` job. Its test selector was exercised locally with disposable PostgreSQL and the signed HTTP/engine fixtures.

## Residual Risks and Optional Developer Checks

- The GitHub Actions job was not remotely triggered. Its exact disk transfer test passed against disposable PostgreSQL locally. The real companion's local-file walkthrough belongs to `loomspan-cloud-test-suite`.

## Disposition

`fixes-applied`. A fresh independent review is required.

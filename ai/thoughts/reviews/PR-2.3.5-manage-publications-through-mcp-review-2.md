# PR 2.3.5 Code Review — Cycle 2

## Scope and Repository State

Reviewed the current `main` worktree against `d1505d8` in the Full 5-Step Pipeline. Scope includes the tracked HTTP, SDK adapter, installer and CI changes and the untracked application and pack tool implementations and tests. Other tickets’ planning artifacts and isolated worktrees are outside the comparison. The review follows the [ticket](../tickets/PR-2.3.5-manage-publications-through-mcp.md), the [Phase 3 wire contract](../future/phase-3-api.md#packs-publication-and-settings) and the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Publish stays open while queued, then returns the original confirmed receipt after one dispatch | `mcp_pack_tools.go` calls the shared `Publish` operation synchronously. `http_policy.go` and the installer provide the exact MCP POST route a 210-second budget. | `TestCloudMCPQueuedPublishIntegration` completed in 33.08 seconds. It retains the original B request and version after the predecessor clears. `TestPublishQueueDeadline` covers eligibility at exactly 90 seconds. | Implemented |
| Maximum-size disk transfer, retained bytes, selectors and validation | The tool adapter checks both encoded and decoded size prior to staging, reads the shared retained pack, and returns its original bytes and saved digest. The download input schema requires exactly one selector. | `TestCloudMCPPackTransferIntegration` executed through signed HTTP and disposable PostgreSQL. It checks both files and SHA-256, invalid and oversized base64, staged and published selection, saved validation, and caller and wrong-app denial. The schema test exercises invalid selector calls. | Implemented |
| Manager workflow, settings, variables and attribution | The verified caller goes through `addCloudTool` to the same shared write and read operations as REST. Variable listings use the names-only projection. | `TestCloudMCPApplicationManagementIntegration` and `TestCloudMCPReviewedPublishIntegration` exercise non-owner Manager writes, status, variable behavior, durable reads and provenance. | Implemented |
| Creation, discovery, owner administration, credential isolation and no-store response handling | The tool registry binds all operations to the signed user for that HTTP request. Application and key admissions remain in the shared services. The SDK response writer enforces `no-store` on header emission and preserves `ResponseController` unwrapping. | `TestCloudMCPApplicationToolSchemasIntegration` matched all 31 names and their argument contracts. `TestCloudMCPOwnerAccessIntegration` covered repeat creation, key administration and role denials. `TestCloudMCPAuthentication` verified the signed success response policy and audience separation. | Implemented |
| Fresh stale-selection warning, first-publication Restart prerequisite and retained history offline | The MCP adapter projects typed selection outcomes and accepted failure receipts from the shared publication path. Reads keep their independent durable scope. | `TestCloudMCPReviewedPublishIntegration` confirms A against the current C, keeps C staged, checks no admission for unpublished Restart, and compares offline by-ID reads with REST. | Implemented |
| Deployment and CI contract | The rendered ingress has a dedicated POST `/mcp` rule. The focused CI job provisions loopback PostgreSQL and runs the exact local disk-transfer test. | `TestHTTPResponseBudgets` and `TestInstallerContract` passed. The transfer ran locally through the same named test. | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active project-specific guardrails. Shared operations retain access enforcement, accepted variable text and recorded publication diagnostics under the repository and Platform instructions. The reviewed diagnostic fixture verifies the exact engine message including whitespace.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test -p=2 ./internal/cloudbackend ./internal/mcpadapter/... ./deploy/k3s -run '^(TestCloudMCP(Authentication|ApplicationToolSchemasIntegration|ApplicationManagementIntegration|OwnerAccessIntegration|PackTransferIntegration|QueuedPublishIntegration|ReviewedPublishIntegration)|TestStatelessStreamableHTTPInitializesListsAndCallsRuntime|TestHTTPResponseBudgets|TestPublishQueueDeadline|TestInstallerContract)$' -count=1 -v` with disposable PostgreSQL. The signed acceptance cases ran without skips.
- PASS — `go -C platform test -p=2 ./... -count=1` with disposable PostgreSQL.
- PASS — `git diff --check d1505d8`.
- NOT RUN — Remote `cloud-mcp-pack-transfer` CI job. Its exact filesystem and HTTP case passed locally.

## Residual Risks and Optional Developer Checks

The intended live companion local-file walkthrough belongs to `loomspan-cloud-test-suite` at its scheduled milestone. Local verification used a signed HTTP SDK client, loopback service fixtures and disposable PostgreSQL.

## Disposition

`clean`

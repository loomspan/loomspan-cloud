# PR 2.3.8 Code Review — Cycle 2

## Scope and Repository State

Independent Step 5 review in the Full 5-Step Pipeline. Compared the integrated local `main` worktree against `acb784d`, including its tracked and untracked Invoke, Java, deployment, and verification files. The other tickets' plan artifacts and isolated worktrees were outside the implementation scope. The isolated packaged Java wrapper supplied the exact-pin engine for the local HTTP fixture after its provenance was checked.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This review changed only this artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Implementation path | Verification | Result |
| --- | --- | --- | --- |
| Authenticated REST and Full Cloud MCP use one invocation operation, with separately scoped integration assertions | `invocation_rest.go` selects the credential, `mcp_invocation_tools.go` binds the signed MCP caller, and `invocation.go` owns admission and trusted identity. | Signed PostgreSQL `TestPostgresInvokeSkillRolesIntegration`, `TestPostgresIntegrationInvokeIntegration`, `TestCloudMCPInvokeFilesIntegration`, and `TestInvokeAssertionLimitsIntegration` passed. | Implemented |
| Entire JSON or multipart body and uploaded file count are measured before dispatch | `invocation_input.go` bounds the caller body before insertion of trusted metadata. The MCP adapter constructs the same envelope under a separate 32 MiB encoded cap. | `TestInvokeBodyLimit`, signed and integration exact/over assertion tests, and real HTTP MCP 25/26-file and exact/over byte-limit subtests passed. | Implemented |
| Caller-side structural errors stop before dispatch | The shared decoder validates part uniqueness, mapping coverage, pointer syntax, closing boundaries, and file limits. MCP checks base64 before constructing the body. | `TestInvokeFileStructure` and `TestCloudMCPInvokeFilesIntegration` passed, including malformed final boundaries and zero-dispatch structure rejection. | Implemented |
| Java checks the internal envelope, builds repeatable resources from the declared shape, and keeps the independent publication ZIP limit | `InvocationMultipartInput.java` prepares file destinations against the current descriptor. `InvocationController.java` then calls the existing invocation service. `PublicationZipAdapter.java` and `PublicationExceptionResolver.java` enforce the separate 1,000,000-byte pack limit. | `TestInvokeMultipartRealJavaIntegration` launched the packaged engine, observed original Unicode filename and MIME type, and checked both 1,000,001-byte reads. Its four invalid shape cases returned known failures before skill execution. The exact packaged source and retained final Java verification also cover malformed internal envelopes, the publication limit, and ordinary generation cutover. | Implemented |
| Managers control execution views, and the admitted snapshot governs the entire call | `execution_views.go` exposes Manager GET and PUT. `invocation.go` projects the request and response from the same admitted setting. | `TestCloudInvokeExecutionViewsIntegration` passed on both transports for permission checks, forced diagnostics while disabled, null views while enabled, setting changes during a call, and unchanged session IDs and issues. | Implemented |
| Exact result and message, routing outcomes, loss after dispatch, and no retry or changed session outcome | `applicationclient/invocation.go` executes one authenticated HTTP exchange. `invocation_response.go` preserves wire fields and distinguishes verified rejection, proven-unsent, and unknown outcomes. Java view serialization and the pinned Framework mapper preserve the ordinary skill result. | `TestInvokeWire`, `TestInvokePlacementIntegration`, HTTP MCP execution-view and diagnostic precision tests, and `TestInvokeRealJavaIntegration` passed. The Java fixture completed the admitted call once after client disconnect. | Implemented |
| Deployment and public request budgets preserve shared MCP Publish performance and configured Invoke timing | `http_policy.go` carries request arrival and chooses the larger route budget. `invokeMCP` applies the configured Invoke deadline. The installer and acceptance fixture render the same budget and versioned service route. | `TestHTTPResponseBudgets`, `TestInvokeMCPDeadlineAccountsForHTTPArrival`, `TestInvokeBudgetsForHeadersAndBody`, `TestInstallerContract`, and `TestInstallerMissionTimeoutRollout` passed. | Implemented |

## Active Project Guardrails

- The Design Lens records no additional active guardrails. Application permission, integration scope, and diagnostics visibility follow the linked Go backend and engine contracts. Browser Invoke and the browser administration UI remain scheduled for their respective milestones.
- The admitted caller identity and ordinary input are carried separately. The explicit Manager setting controls caller visibility. The response path preserves exact result and message strings, raw diagnostics, issues, and the available root session ID.

## Open Questions and Assumptions

None. The developer-approved Framework fix is present at `982497f6868dc3a2b5e12346116fca16b028afc0`, which includes the catalog prerequisite. The independently checked engine and embedded starter hashes match the preserved build proof. All 13 integrated Java source and fixture files are byte-identical to the exact-pin packaging worktree.

## Verification Results

- PASS — `go -C platform test -p=1 ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s -run 'Test.*(Invoke|ExecutionViews|Ingress|MissionTimeout|ApplicationToolSchemas|HTTPResponseBudgets|InstallerContract)' -count=1 -v` with disposable PostgreSQL, signed local HTTP, and the packaged Java wrapper. Both packaged Java tests ran.
- PASS — `go -C platform test -p=1 ./internal/applicationclient ./internal/cloudbackend -run 'Test(CloudMCP(ReviewedPublish|QueuedPublish|PackTransfer)Integration|PublishQueueDeadline|StreamFlushAndUnboundedWriteDeadline|PublicationClient)' -count=1 -v` with disposable PostgreSQL. The Cloud tests covered exact 1,000,000-byte pack transfer, a 32.44-second queued Publish, stale-selection review, and deadline behavior. No applicationclient tests matched this adjacent selector. The preceding command ran `TestInvokeWire` there.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified 233 files at the exact Framework commit.
- PASS — `Get-FileHash -Algorithm SHA256` and a streaming SHA-256 check using the .NET ZIP reader verified the packaged wrapper, its single embedded Framework starter, and all 13 transferred Java paths against the exact packaging worktree.
- PASS — `git diff --check acb784d`.
- NOT RUN — The opt-in real 75-second `TestInvokeOutboundDeadline`, duplicate Maven packaging, and deployed K3s. Short header/body and arrival-relative timeout tests passed. PR 2.3.11 owns final profile builds and closeout, and the configured environments retain their scheduled verification.

## Residual Risks and Optional Developer Checks

None beyond the scheduled release closeout checks.

## Disposition

`clean`

# PR 2.3.8 Code Review — Cycle 1

## Scope and Repository State

The Full 5-Step Pipeline review covered main relative to `acb784d`, including untracked Invoke sources and tests, the SDK registration and installer composition, the Java controller, multipart mapper and fixtures, and the Framework lock. Untracked plans for other tickets and ignored worktree files were outside implementation scope. The packaged wrapper and adjacent fixture classes from the engine worktree supplied exact-pin verification.

## Findings

No actionable findings remain in this context.

## Findings Resolved in This Context

### [P1] Reject multipart bodies that end after a non-final boundary

- Location: `platform/internal/cloudbackend/invocation_input.go:122`
- Scenario: A signed request contains valid metadata and all referenced file parts, followed by an ordinary next-part delimiter at the end of the body.
- Impact: The public route returned HTTP 200 and dispatched the skill once even though no closing boundary confirmed a complete upload. A client that lost the tail of an upload could therefore cause execution despite the malformed envelope.
- Evidence: The signed HTTP regression in `platform/internal/cloudbackend/invocation_input_test.go:61` reproduced one dispatch with and without CRLF after the non-final delimiter. Go’s multipart reader can return either wrapped EOF while reading a delimiter or plain EOF while reading the missing next headers.
- Fix: Use a distinct reader error when the input stream is exhausted and accept the parser’s own EOF only for a recognized closing delimiter. A genuine closing delimiter at the end of the body still permits omission of its newline. Go measures the original bytes before parsing. Both malformed requests now return 400 with zero dispatches, and both complete variants dispatch once.

### [P2] Substitute the new MCP timeout in the deployed acceptance fixture

- Location: `platform/deploy/k3s/phase1-acceptance/verify.py:419`
- Scenario: The disposable Phase 1/2 acceptance runner renders the shared ingress after PR 2.3.8 adds `__MCP_BUDGET__` to the template.
- Impact: The ingress retains non-duration placeholders in MCP read and write timeouts, defeating a deployed smoke verification that reuses that manifest.
- Evidence: Calling the actual renderer with captured local apply failed at the 55s Invoke policy because both MCP timeout values remained `__MCP_BUDGET__`.
- Fix: Mirror the installer’s maximum of 210s and the public Invoke budget. The same no-cluster renderer check passes with 55s and 230s Invoke policies.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Signed and integration REST assertions count in original JSON and multipart bodies | `invocation_rest.go` supplies the raw body to `readInvocationBody` before trusted metadata. `invokeAdmitted` applies integration assertions only after target-specific admission. | `TestInvokeBodyLimit`, `TestInvokeAssertionLimitsIntegration`, `TestPostgresInvokeSkillRolesIntegration`, `TestPostgresIntegrationInvokeIntegration` | Implemented |
| Shared REST/MCP file parsing and invalid structure rejection | `readMultipartInvoke` and `mapInvokeUploads` validate the full multipart structure, one-to-one mappings, and duplicate or malformed destinations. `encodeMCPInvoke` preserves original argument values and sends decoded file MIME and bytes through that parser. | `TestInvokeFileStructure`, signed `TestCloudMCPInvokeFilesIntegration`, `TestCloudMCPInvokeFileLimitsIntegration`, `TestCloudMCPApplicationToolSchemasIntegration` | Implemented |
| Exact file and body maxima through the actual HTTP MCP endpoint and REST | One shared parser enforces 20 MiB and 25 uploads, including empty files. The outer Full Cloud MCP limit is 32 MiB. | `TestCloudMCPInvokeFileLimitsIntegration` ran all four exact and one-over HTTP cases, and `TestInvokeAssertionLimitsIntegration` independently tested byte-matched REST assertions. | Implemented |
| Packaged engine prepares a repeatable resource and admits once against the actual generation | `InvocationMultipartInput` resolves shape and refuses scalar, explicit null, occupied leaves and gaps. `InvocationController` calls the ordinary service once. `PublicationZipAdapter` separately limits publication bytes. | `TestInvokeMultipartRealJavaIntegration` ran the 1,000,001-byte double-read and original filename/MIME checks and rejected impossible mappings. The exact-pin Java suite evidence covers both ZIP routes, direct malformed envelopes and a publish between preparation and admission. | Implemented |
| Manager setting and one admitted visibility decision, preserving exact failure and success fields | `execution_views.go` gates Admin writes with Manager admission and namespace lock. `dispatchInvocation` makes one setting decision for request and response. The pinned Framework isolates optional view mapping errors. | `TestCloudInvokeExecutionViewsIntegration` exercised both interfaces, modes, null view, exact diagnostics, pre-session vs post-session IDs, and a switch during a running invocation. `TestInvokeRealJavaIntegration` used the verified package. | Implemented |
| Disabled, unpublished, engine rejection, and uncertain response loss remain distinct without retry | `invokeAdmitted` and `dispatchInvocation` check Cloud state and placement. `applicationclient.Invoke` uses one fresh authenticated connection and preserves known vs unknown classification. | `TestInvokePlacementIntegration`, `TestInvokeWire`, and `TestCloudInvokeExecutionViewsIntegration` showed single dispatches, authenticated 503 vs unknown 502, and local rejections. Packaged Java completed one invocation after the public caller disconnected. | Implemented |
| Installation budgets and catalog prerequisite remain coherent | `http_policy.go` retains arrival-based Invoke and max-budget MCP ingress, `install.ps1` renders both route budgets, and `framework-inputs.lock` advances to the catalog-containing view fix. | `TestInvokeMCPDeadlineAccountsForHTTPArrival`, `TestHTTPResponseBudgets`, `TestInvokeBudgetsForHeadersAndBody`, `TestInstallerContract`, `TestInstallerMissionTimeoutRollout`, and independent input/embedded artifact hashes. | Implemented |

## Active Project Guardrails

- No active Design Lens entries. Preserved exact ordinary payload values and exact available engine result, message, session ID and diagnostics within the contracted visibility setting. The caller selector and publication-cutover behavior remained tied to the shared authorization and ordinary Framework admission paths.

## Open Questions and Assumptions

- None for PR 2.3.8. The historical live Phase 1/2 acceptance fixture’s startup configuration predates the earlier Phase 3 Supabase bootstrap change. This review verified its affected ingress renderer without running the fixture against Kubernetes.

## Verification Results

- FAIL before fix — `go -C platform test -p=1 ./internal/cloudbackend -run '^TestInvokeFileStructure$' -count=1 -v` — signed malformed requests returned HTTP 200 and dispatched once each.
- FAIL before fix and PASS after fix — `python -B -` with a stdin capture stub invoking `Fixture.deploy_product` from the deployed fixture through `runpy` for 55s and 230s public policies — checked MCP `readTimeout`, `writeTimeout`, and absence of the unresolved token. No Kubernetes operations were performed.
- PASS after fixes — `go -C platform test -p=1 ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s -run 'Test.*(Invoke|ExecutionViews|Ingress|MissionTimeout|ApplicationToolSchemas|HTTPResponseBudgets|InstallerContract)' -count=1 -v` — signed disposable PostgreSQL, actual Full Cloud HTTP MCP and exact-pin packaged Java tests ran. The opt-in 75-second test was skipped, with short header/body stage and MCP arrival checks passing.
- PASS — PowerShell `Get-FileHash -Algorithm SHA256` — verified 233 materialized inputs against `platform/framework-inputs.lock`. The packaged wrapper and its embedded starter matched the recorded hashes, and all 13 changed Java source and fixture paths matched the build worktree byte for byte. `git -C C:/opendev/code/loomspan-framework merge-base --is-ancestor b2c2865658c174017aef09e012d49e3bbe963f9d 982497f6868dc3a2b5e12346116fca16b028afc0` passed.
- PASS — `git diff --check acb784d`.
- NOT RUN — Another full `go -C platform test -p=1 ./... -count=1`, duplicate Java packaging, and live K3s. The review host had about 15 MiB free after scoped verification. The recorded isolated broad and exact-pin Java evidence, the independently checked matching Java artifacts, and the focused main signed acceptance matrix cover the reviewed behavior. Full final profile validation remains part of Phase 3 closeout.

## Residual Risks and Optional Developer Checks

- Live companion and playground behavior remain assigned to their existing acceptance owners.

## Disposition

- `fixes-applied`. A fresh independent review must verify the current integrated checkout.

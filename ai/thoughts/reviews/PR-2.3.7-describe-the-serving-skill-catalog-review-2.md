# PR 2.3.7 Code Review — Cycle 2

## Scope and Repository State

Reviewed the integrated catalog implementation on local `main` against `68b0bbfa8da6a7e71f5a043a7eee275e1bf732af`. Scope included the unstaged Framework lock and Cloud route, tool, client, proxy, cache, and configuration changes and the new untracked source and tests. Other Phase 3 plans and isolated worktrees were outside scope. The Framework build proof and test log were checked separately from the Cloud implementation.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Identical signed REST and MCP documents regardless of skill grants | `InvocationDocumentation` uses a single fresh Caller admission. The REST handler and the read-only MCP tool both call that operation. `invocationOpenAPI` projects the original schemas and structured policies into one bearer-protected Invoke operation. The SDK receives dynamic structured output and leaves the serialized JSON intact. | `TestInvocationDocumentationOpenAPI`, `TestCloudMCPInvocationDocumentationIntegration`, `TestCloudMCPApplicationToolSchemasIntegration` | Implemented |
| Stage B while A serves, then follow only the observed generation and matching catalog | `observeCatalogNamespace` and `readServingCatalog` check the active authenticated session and namespace, JVM, generation, and publication identity. The final probe and locked comparison reject stale replacement attempts. | `TestCloudMCPInvocationDocumentationIntegration`, `TestEngineCatalogRejectsStaleRefresh` | Implemented |
| Offline and offline-after-restart failure, connected prepublication empty document, and credential denial | The Console probe precedes the lifecycle distinction and any cache use. Both transports authenticate the caller and the shared operation resolves current permissions. REST returns 503 for unavailable documentation and MCP returns its actionable retry error. | `TestInvocationDocumentationAvailabilityIntegration`, `TestCloudMCPInvocationDocumentationIntegration`, `TestInvocationDocumentationRESTRequiresSignedUser`, `TestCloudMCPAuthentication` | Implemented |
| Exact Framework route and fields, zero entries versus 404, deployed mount and durable replacement | The `b2c2865` lock includes the original Framework fixture. The authenticated client uses the namespace catalog route. The cache validates the same wire format, creates a complete temporary file under the catalog mount, then replaces the existing file under the refresh guard. | `TestClientReadsNamespaceCatalogFixture`, `TestNamespaceCatalogEmptyVersusAbsent`, `TestCatalogStore`, `TestInstallerContract`, materialized-input verification and exact-pin build proof | Implemented |
| Same-version Restart refetch, fresh cache reuse, a confirmed first publication without a saved catalog, and revocation | Matching requires both instance and generation even when the publication version is unchanged. The fresh observation gates all disk reads and fresh authorization precedes the observer. | `TestEngineCatalogReuseAndGenerationChange`, `TestInvocationDocumentationAvailabilityIntegration`, `TestCloudMCPInvocationDocumentationIntegration` | Implemented |

## Active Project Guardrails

The design lens records no additional guardrails. The shared Caller operation serves the interface parity contract. Browser consumption remains at the PR 2.3.10 milestone. Output uses the catalog descriptions, schema JSON, and literal role-policy clauses without rewriting them.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test -p=1 ./internal/applicationclient ./internal/cloudbackend ./internal/mcpadapter ./deploy/k3s -run 'Test.*(NamespaceCatalog|EngineCatalog|EngineObservation|CatalogStore|InvocationDocumentation|CloudMCPApplicationToolSchemasIntegration|InstallerContract|CloudMCPAuthentication|StatelessStreamableHTTPInitializesListsAndCallsRuntime)' -count=1 -v` with disposable PostgreSQL. The signed HTTP parity, availability, and schema inventory cases executed.
- PASS — `go -C platform test -race -p=1 ./internal/cloudbackend -run 'Test(EngineCatalog|CatalogStore|CloudMCPInvocationDocumentationIntegration|InvocationDocumentationAvailabilityIntegration)' -count=1 -v` with disposable PostgreSQL and MSYS2 `mingw64`.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified all 233 inputs from `b2c2865658c174017aef09e012d49e3bbe963f9d`. `Get-FileHash` matched the retained exact-pin starter to the SHA-256 in the reactor proof. The retained Maven verification log records six Framework catalog tests and 67 wrapper tests passing.
- PASS — `git diff --check 68b0bbf`.
- NOT RUN — A duplicate Java wrapper Maven build and complete Go and profile builds in this cycle. Implementation recorded the exact-pin producer and wrapper verification. This cycle exercised the integrated Cloud transport, observer, cache, installer, and wire contract. PR 2.3.11 retains the full end-to-end build check.

## Residual Risks and Optional Developer Checks

Browser presentation and the live companion workflow remain at their scheduled milestones. This cycle made no live external requests.

## Disposition

`clean`

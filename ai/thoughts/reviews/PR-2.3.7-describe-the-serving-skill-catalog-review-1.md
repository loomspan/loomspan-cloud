# PR 2.3.7 Code Review — Cycle 1

## Scope and Repository State

Reviewed the staged, unstaged, and untracked catalog changes in the isolated checkout against `d1505d8`. Traced signed REST and MCP requests through shared Caller admission, the authenticated Console observation and catalog request, the cache read and replacement, and OpenAPI projection.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P2] Declare bearer authentication on the Invoke operation

- Location. `platform/internal/cloudbackend/invocation_documentation.go:94`, `invocationOpenAPI`.
- Scenario. An authorized user follows discovery to the OpenAPI document and uses a client that derives authentication from that document. The original operation had credentials only in its description.
- Impact. The generated operation supplied no standard mechanism to attach the required bearer, so an otherwise valid request receives HTTP 401 before admission.
- Evidence. The serialization assertion added to `TestInvocationDocumentationOpenAPI` failed before the fix. The actual Invoke handler requires an Authorization bearer for both signed user sessions and scoped integration keys.
- Fix. Declare a single standard HTTP bearer scheme and require it on the existing POST operation. Omit the scheme on documents with no operation. Keep credential admission and the REST/MCP document unchanged in all other respects.

The verification plan also called for a JSON startup response and a staged alternative with distinguishable input metadata. The route regression now verifies the startup body, and the signed parity test stages a pack with a different authored input schema.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One OpenAPI Invoke path with both published variants, metadata and unfiltered policy across roles | `invocation_documentation.go`, its shared Caller admission and thin adapters | `TestInvocationDocumentationOpenAPI` and `TestCloudMCPInvocationDocumentationIntegration` | Implemented |
| Serving A stays authoritative while staging B, and stale refresh cannot overwrite B | `engine_catalog.go` binds the fetch, ending probe, and replacement to the observed identity and live session | Signed parity integration and `TestEngineCatalogRejectsStaleRefresh` | Implemented |
| Offline, restart, first publication, credential rejection and revocation distinctions | Documentation checks Caller admission before probing, separates lifecycle from the observed version, and requires fresh live Console access for every result | `TestInvocationDocumentationAvailabilityIntegration`, signed parity denial cases, and route startup/authentication tests | Implemented |
| Authenticated client reads the exact producer fixture, distinguishes 200 empty from 404, and keeps cache bytes and namespace integrity | `applicationclient/namespace_catalog.go`, `catalog_store.go`, runtime catalog mount wiring and exact input lock | `TestClientReadsNamespaceCatalogFixture`, `TestNamespaceCatalogEmptyVersusAbsent`, `TestCatalogStore`, and `TestInstallerContract` | Implemented |
| Same-version Restart invalidates the saved catalog, while exact identity match reuses it | Cache match includes instance, generation, namespace, and version | `TestEngineCatalogReuseAndGenerationChange` and signed availability integration | Implemented |

## Active Project Guardrails

- No extra design-lens guardrails are recorded. The common operation preserves original descriptions, schemas, and literal policy roles. It applies Caller admission for every request and uses one role-independent cache. The Phase 3 browser reads the same authenticated endpoint in PR 2.3.10 under the Full Cloud interface contract.

## Open Questions and Assumptions

- No unresolved product decisions. The first confirmed publication check distinguishes a newly created or reused application from a published yet unavailable application. The fresh Console generation selects the document's version and content.

## Verification Results

- PASS — `go test -p=2 ./internal/applicationclient ./internal/cloudbackend ./internal/mcpadapter ./deploy/k3s -run 'Test.*(NamespaceCatalog|EngineCatalog|CatalogStore|InvocationDocumentation|CloudMCP|InstallerContract)' -count=1 -v` — disposable PostgreSQL and signed HTTP tests ran.
- FAIL before fix — `go test -p=2 ./internal/cloudbackend -run '^TestInvocationDocumentationOpenAPI$' -count=1` — the document omitted the machine-readable bearer requirement.
- PASS after fix and coverage updates — `go test -p=2 ./internal/cloudbackend -run 'Test(InvocationDocumentation|CloudMCPInvocationDocumentation)' -count=1` — disposable PostgreSQL was enabled.
- PASS — `go test -race -p=2 ./internal/cloudbackend -run 'Test(EngineCatalog|CatalogStore|CloudMCPInvocationDocumentationIntegration|InvocationDocumentationAvailabilityIntegration)' -count=1` — cache, observer, and signed interface races with disposable PostgreSQL.
- PASS — `go test -p=2 ./... -count=1` — full Go suite with disposable PostgreSQL after the production fix, followed by the focused rerun with the startup and staged-schema assertions.
- PASS — `go build -p=2 -o build/phase3-catalog-loomspan-cloud.exe ./cmd/loomspan-cloud`.
- PASS — `go run ./internal/buildtool framework-inputs verify` — verified 233 materialized files against the exact Framework pin.
- PASS — Compared SHA-256 of the wrapper, the embedded starter stream, and the local exact-pin starter against the build proof and lock. The wrapper contains a byte-identical starter for `b2c2865658c174017aef09e012d49e3bbe963f9d`.
- PASS — `git diff --check d1505d8`.

## Residual Risks and Optional Developer Checks

- Browser presentation and the live companion workflow remain at their scheduled milestones. The exact-pin producer was verified in Step 4. This review independently verified the pinned material and packaged bytes and did not repeat Maven because the change during review affects only Go's OpenAPI document.

## Disposition

- `fixes-applied`.

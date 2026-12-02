# Live invocation documentation testing plan

## Change Summary

Published invocation documentation is built from one authenticated catalog response per request. The returned generation supplies both the schemas and publication version. The current Caller admission, pre-publication empty document, and unavailable response apply across browser, REST, and MCP. The installer no longer provisions or mounts a Go catalog directory.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Engine exchange | A second GET, snapshot refresh, or comparison with another generation makes a valid read fail during cutover | Gated TLS peer and exact per-request counters for both catalog and instance routes |
| Access and parity | A denied request reaches Console or different interfaces present different OpenAPI | Existing REST/MCP authorization and equality checks plus the browser's stable-URL forwarding and rendered text |
| Availability | A failed catalog looks like zero skills, or no publication is inferred from a stale namespace row | Protocol and Console fixtures, exact unavailable responses, and separate assertions for both kinds of empty document |
| Deployment | Go or install still requires a catalog directory, or volume changes disturb sibling data roots | Exact backend mount set and bootstrap root assertions in the fake-`kubectl` suite, plus a scoped source audit |

## Existing Coverage and Environment Constraints

- `engine_catalog_test.go` uses the pinned Framework fixture and a loopback authenticated Console peer. It counts catalog requests and instance probes independently and already has a channel gate. `invocation_documentation_test.go` covers the OpenAPI builder and REST authentication. The Console and wire tests run without an installed cluster or PostgreSQL.
- `invocation_documentation_integration_test.go` uses the local HTTP/MCP and engine fixtures with a real PostgreSQL-backed runtime. `postgresFixtureSettings` skips without the explicit fixture environment, forces loopback, and requires a `loomspan_test_*` database. For opt-in verification, use only a disposable known test server and a test database role with create-database access. The tests isolate and remove their own fixture databases.
- `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` tests the existing authenticated browser path using mocked HTTP responses. Use the installed web test dependencies. The fake-`kubectl` Go suite in `platform/deploy/k3s/installer_test.go` uses local PowerShell and does not contact K3s. The separate real K3s harness is optional.
- The worktree has the materialized Java catalog fixture, web dependencies, and the Windows race-detector compiler path. The PostgreSQL fixture port was unset during planning.

## Failing Test First

- Name — `TestEngineCatalogReadsEveryRequest`, by adapting `TestEngineCatalogReuseAndGenerationChange` before changing production code.
- Type — authenticated loopback Console proxy regression.
- Location — `platform/internal/cloudbackend/engine_catalog_test.go`.
- Arrange, act, and assert — connect the peer with a published catalog, read it twice with the same payload, and demand two catalog GETs. Record the baseline probe count after the peer's handshake and assert zero additional instance probes in the final version of the test.
- Expected pre-fix failure — the first request writes a catalog file. The second request uses it and the peer sees only one catalog GET. Assert the fetch count before the probe count so the red run identifies the reuse directly.

## Tests to Add or Update

### 1. `TestEngineCatalogReadsEveryRequest` and `TestEngineCatalogReturnsCapturedGeneration`

- Type — local authenticated HTTP proxy regression.
- Location — `platform/internal/cloudbackend/engine_catalog_test.go`.
- Proves — every published read makes exactly one catalog GET with zero instance probes caused by the read. A request already admitted can complete from the response captured before Publish or same-version Restart. The next request sees the catalog active on its own read.
- Inputs and fixture — use the existing catalog wire and `catalogPeerGate`. In each cutover scenario, hold A after the peer captures its payload, activate B before releasing A, and use distinct valid schema markers. Use different publication labels for Publish and equal labels for Restart. Assert generation, selected schema, publication label, and catalog/probe deltas for A and B. Check the OpenAPI outputs with the same builder if the regression is at the proxy boundary. Include at least one case where the last Console observation still describes A when a fresh request returns B, so a stale snapshot cannot silently gate the result.
- Boundary isolation — use channels and bounded contexts for synchronization. Keep the session lifecycle active throughout cutover, keep the peer's authenticated stream and mTLS fixture, and measure the docs path's probes separately from any deliberate publication or observer probe. If a test explicitly retires the session before a response is delivered, expect cancellation or unavailability.

### 2. `TestClientReadsNamespaceCatalogFixture` and `TestNamespaceCatalogEmptyVersusAbsent`

- Type — engine protocol regression.
- Location — `platform/internal/applicationclient/namespace_catalog_test.go`.
- Proves — the client still reads the authenticated namespace endpoint, validates protocol and JVM header/body agreement, preserves exact schemas and effective policies, and distinguishes active-empty from absent. Retain the malformed schema, wrong-namespace, wrong-JVM header, malformed policy and opaque version coverage when simplifying the return signature.

### 3. `TestCloudMCPInvocationDocumentationIntegration` and `TestInvocationDocumentationAvailabilityIntegration`

- Type — signed REST and MCP runtime integration with opt-in disposable PostgreSQL.
- Location — `platform/internal/cloudbackend/invocation_documentation_integration_test.go`.
- Proves — the stable authenticated REST document equals the shared MCP result for the same wire response. Two successive authorized reads each fetch once. Staging a ZIP with a changed schema does not change the document. Keep the same full policy/schemas across role sets. Remove membership and use a valid integration key, then assert no catalog or probe increase after denied requests.
- Exercise connected unpublished and staged-only apps with empty `paths`, the existing explanation, no version, and no catalog GETs. Exercise offline before publication, offline after confirmed publication, absent response, malformed response, wrong namespace, and null publication version with no successful-document fallback. Assert REST 503 with existing retry text, equivalent MCP tool error, and one GET per attempted read when the Console connection is available for an invalid catalog. Exercise a versioned empty catalog, successful reconnect/relaunch, and an actual same-version Restart receipt with subsequent fresh reads. Retain the shared OpenAPI builder unit test for full schema and policy shape even when the PostgreSQL suite is skipped.
- Where practical, use the peer's gate with the real Publish or Restart endpoint to hold an authorized docs request across a successful operation on the same live session. Preserve deterministic cutover coverage in the always-runnable proxy test regardless of fixture availability.

### 4. `uses empty documents and discards old catalog bytes after unavailability or removal`

- Type — browser component regression.
- Location — `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`.
- Proves — the browser uses the discovered stable REST route, renders the returned OpenAPI JSON and publication label, and discards prior document bytes on a 503. Use the real empty and retry text from Go and confirm the rendered JSON structurally equals the REST fixture. Retry and access-loss checks remain at the same component boundary.

### 5. `TestInstallerEnforcesEnginePrerequisites` and the existing installer contract suite

- Type — installer manifest and command integration with fake `kubectl`.
- Location — `platform/deploy/k3s/installer_test.go` and `platform/deploy/k3s/phase1-acceptance/verify.py`.
- Proves — the exact Go mount set excludes the catalog mount, and generated bootstrap setup still creates only the required shared data directories. Keep the test's existing assertions for the other mounts and the shared volume. The local Phase 1 acceptance fixture must be able to prepare its data root with no `catalogs` directory. Keep the Framework's `namespace-catalog.json` protocol fixture in the materialized inputs.

## Safe Verification Commands

- Focused red check from `platform` before the production change — `go test ./internal/cloudbackend -run '^TestEngineCatalogReadsEveryRequest$' -count=1`.
- Related tests from `platform` — `go test ./internal/applicationclient ./internal/cloudbackend ./deploy/k3s -count=1`. For Windows race verification in the same shell, use `$env:PATH = 'C:\msys64\mingw64\bin;' + $env:PATH` and `$env:CGO_ENABLED = '1'`, then `go test -race ./internal/cloudbackend -run '^TestEngineCatalog' -count=1`.
- Targeted browser test from `platform/web` — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx`.
- Full safe suite from `platform` — `go test ./...` and `go run ./internal/buildtool verify`. From the repository root run `git diff --check` and `rg -n 'CatalogRoot|/var/lib/loomspan/catalogs|catalogStore|saved catalog|with B cached' platform ai/thoughts/future ai/thoughts/phases`. Review any intentional negative test or current historical cross-reference manually. Expect no active dependency or old behavioral requirement in the results.

## Optional Developer Checks

- With the repository's explicitly configured disposable PostgreSQL fixture, run `go test ./internal/cloudbackend -run '^(TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration)$' -count=1 -v` from `platform`. A SKIP must be reported as such. The standard suites exercise the TLS proxy, builder, browser, and fake installer locally.
- On an explicitly authorized disposable K3s installation, observe startup on a shared volume whose application data directories exclude catalogs. Read published docs through the stable URL and verify that no catalog directory appears. The fake installer checks the generated resources during routine verification.

## Exit Criteria

- [x] The red regression demonstrates single-read behavior is missing before production edits.
- [x] The final proxy tests show exactly one fetch per read, no published-path probes or retries, and correct A and B schema/version pairing across both cutover scenarios.
- [x] Wire and builder checks preserve full schema and policy content. Availability tests distinguish pre-publication, valid empty publication, and engine failure.
- [x] Browser route, rendering, and retry evidence and REST/MCP integration assertions cover shared interface behavior. Any skipped fixture is named with its remaining coverage limitation.
- [x] The fake installer preserves the remaining volume scopes and verifies installation declarations without a catalog directory. The source audit confirms no retained Go catalog state or obsolete contract.
- [x] The broad safe verification passes, with failures or missing prerequisites disclosed and optional configured-environment work reported independently.

## Implementation Verification Notes

- The pre-fix regression failed at the second read with one catalog GET, confirming the former file reuse.
- The local integration tests passed with a disposable PostgreSQL 17 container bound to an ephemeral loopback port. The availability test holds a signed REST read across a successful same-version Restart, checks the original response, and then observes the restarted catalog on a later read.
- The sandboxed Go suite failed unrelated Windows DACL checks. A test that failed inside the sandbox passed when rerun outside it. Broad verification uses the Windows ACL-capable environment.
- The standard build verification requires a clean pinned Framework input tree and Node 24.18.0. The run temporarily moved the pre-existing Maven-generated `.framework-inputs/target` aside and used a temporary, checksum-verified Node binary plus a local cache of packages from the npm lock. The run restores the Maven directory when it exits.

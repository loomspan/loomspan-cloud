# Serving skill catalog testing plan

## Change Summary

Verify one Caller-authorized OpenAPI documentation read through REST and the Full Cloud HTTP MCP endpoint. Check the exact upstream Framework wire contract, fresh observation and full catalog validation, safe on-disk reuse and replacement, and the distinction between no first publication and unavailable authoritative metadata. The planned document is identical regardless of Cloud role or skill-role grants.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Framework compatibility | Matching snapshot version labels can hide different producer source. | Verify the materialized fixture and pinned engine's embedded starter provenance. Exercise the actual two-skill catalog in the Go client. |
| Freshness and concurrency | A cache hit, same-version Restart, session replacement, or stale in-flight refresh could serve or overwrite an obsolete generation. | Controlled authenticated instance/catalog responses, rotation across identities, stale refresh barrier, race detector. |
| Storage integrity | A malformed, interrupted, or cross-namespace cache file might be used to construct a successful document. | Preserve old bytes after controlled failure. Reject mismatched or incomplete file content before serving it. |
| Authorization and parity | Integrations could enter the document route, revoked users could leak cache data, or per-skill grants could filter content. | Full signed REST and MCP read matrix, fresh role revocation, proxy and catalog request observations. |
| Wire and lifecycle | A staged ZIP, intended database version, or absent catalog could be mistaken for serving state. | Stage B while A serves, explicit B switch, held fresh observation with missing namespace, offline/restored fixtures, and metadata-level document assertions. |

## Existing Coverage and Environment Constraints

- `platform/internal/applicationclient/client_test.go` and `get_test.go` have local HTTP, credential, exact compatibility, bounded-body, and protocol-error fixtures. Follow their materialized Framework corpus loader and ensure `namespace-catalog.json` is provided by the new lock. No substitute copy of that fixture is added to Cloud.
- `platform/internal/cloudbackend/engine_observation_test.go` controls authenticated sessions and reconnect. `restart_integration_test.go` runs a mutable generation snapshot and a staged/confirmed publication fixture. `reviewed_packs_integration_test.go` provides the signed user, TLS peer and staging/Publish flow. Extend a shared fixture only where useful for a catalog handler and barrier. Preserve unrelated tests and behavior.
- `platform/internal/cloudbackend/database_integration_test.go` provides `serveFixture`, readiness, and the isolated loopback PostgreSQL gate. PR 2.3.3 and PR 2.3.5 supply signed Full Cloud HTTP MCP setup. Recheck committed helper names. Use separate REST and canonical MCP audience tokens. The SDK `mcp.StreamableClientTransport` test convention is visible in `platform/internal/mcpadapter/server_test.go`.
- The durable cache test uses `t.TempDir()` injection, and `platform/deploy/k3s/installer_test.go` verifies the rendered mount without deploying it. No installed services, network authority or real companion credentials are required. An exact-pin Maven build needs local toolchain dependencies and the sibling Framework Git object. Never use an ambiguous same-version host JAR as proof of the pin.
- No additional active design-lens guardrails are recorded. Fixtures compare Unicode descriptions and JSON schemas/roles without redaction or loss.

## Failing Test First

- Name. `TestInvocationDocumentationRESTRequiresSignedUser`
- Type. Go route regression test through the production Full Cloud handler.
- Location. `platform/internal/cloudbackend/invocation_documentation_test.go`.
- Arrange/Act/Assert. Reuse the signed REST fixture with a ready runtime, target the precise discovery URL path, and send GET with an absent bearer. Require the normal 401 with challenge. Also assert the lookup/observer hook sees no work.
- Expected pre-fix failure. The ready route has no GET handler for `openapi.json` and returns 404. Member role tests can proceed once the route and shared operation exist.

## Tests to Add or Update

### 1. `TestClientReadsNamespaceCatalogFixture` and `TestNamespaceCatalogEmptyVersusAbsent`

- Type and location. Loopback client tests in `platform/internal/applicationclient/namespace_catalog_test.go`.
- Serve the exact bytes of `loomspan-console-fixtures/application-rest/namespace-catalog.json` from the materialized Framework input. Require one authenticated GET to `/_loomspan/observability/v1/namespaces/fixture/catalog` with no query, exactly one expected Console key header, and the expected response instance header. Assert namespace, instance, generation, null publication, both names and descriptions, typed schemas and explicit null output, and policy arrays. Decode JSON-text schemas for assertions so JSON strings cannot pass as nested schema objects.
- Use separate fixture replies for authenticated 200 `entries: []` and the producer's 404 JSON `NOT_FOUND` problem. Check success with an empty array versus the application client failure classification. Negative rows include a different namespace, inconsistent instance header/body, duplicate or other-namespace entry, absent required fields, invalid schema text or policy structure, and end-of-body truncation. Preserve literal policies with empty role alternatives or `DENIED` if added as separate synthesized response.

### 2. `TestEngineCatalogReuseAndGenerationChange`, `TestEngineCatalogRejectsStaleRefresh`, and `TestCatalogStore`

- Type and location. Go observer integration and filesystem tests in `platform/internal/cloudbackend/engine_catalog_test.go` and `catalog_store_test.go`. Use actual observer snapshot parsing and stream-ready fixture setup, a real temporary cache, controllable instance and catalog handlers, and bounded request contexts.
- Seed or fetch A and count both probe and catalog requests. A second read must use a fresh authenticated probe and no additional catalog GET. Change only `generationId` with the same JVM and publication version to model same-version Restart. Require a refetch and new file/content. Repeat on a new instance with version held fixed. Preserve the role-independent cache path and one final file per tested namespace.
- Hold a stale A catalog reply while a fresh authorized read refreshes B and commits B. Release A afterwards. Prove it returns the retryable error, cannot overwrite B, and does not leak A under B's label. Also advance the fixture from A to B between the catalog reply and final probe with no second documentation request to establish independent post-download revalidation. Exercise captured-session replacement or watch loss over the same response barrier, including replacement on the same JVM. Coordinate with channels and context deadlines rather than sleep-based races.
- Force partial or malformed upstream content, one-field mismatches, cancellation, and a cache filename holding another application's otherwise valid file. Verify byte-for-byte preservation of an existing complete cache after refresh failure, no successful stale/cross-app document, and no leaked prepared temporary file. Check separate temporary directory namespaces and exact matching reuse after a genuine proxy restart. A disposable failing store path or controlled cancellation exercises precommit failure without endpoint or mount manipulation.

### 3. `TestInvocationDocumentationOpenAPI`

- Type and location. Pure document projection test in `platform/internal/cloudbackend/invocation_documentation_test.go`.
- Give the two-skill catalog a known Cloud namespace, serving version, instance, and generation. Keep the Framework entry content and policy arrays intact. Verify a valid OpenAPI 3.1 root, fixed format info version, and the version marker. Assert only one populated path and one POST. In JSON `requestBody`, check two object variants, exact local string constants, `required` fields, exact descriptions (including Unicode), parsed object input schemas, two ordered role clauses for `leaf`, unrestricted array content for `model`, parsed leaf output metadata, and omission of model output metadata. Assert the 200 result schema stays a string, not the leaf skill output schema.
- Verify multipart uses that same operation, a required JSON `request` part, binary parts, mappings relative to `input`, optional integration assertion in the metadata part, and caller-facing limits from PR 2.3.8. Validate the empty prepublication and zero-entry active shapes both use object `paths` rather than null. Only the versioned active response carries the version marker.

### 4. `TestCloudMCPInvocationDocumentationIntegration`

- Type and location. Signed REST and Full Cloud HTTP MCP integration in `platform/internal/cloudbackend/invocation_documentation_integration_test.go`. Use the production adapters, disposable PostgreSQL, real multi-audience signed issuer, lightweight controlled Console/engine and its cache root. Confirm the HTTP MCP tool is read-only with exactly one required `applicationId` input, then call it rather than invoking a registration callback directly.
- Arrange a published application with two Caller users and one Manager. Only one Caller receives the full effective role set for the fixture `leaf` entry. Each signed Caller reads discovery and follows the returned URL through REST. Compare both REST JSON documents to both MCP structured results, including full policy arrays and both schemas. Exercise the common operation directly as an admitted Caller. Confirm only the first appropriate read needed a catalog fetch while every read obtained fresh authenticated observation.
- Stage B through the real staging fixture with a distinguishable input schema while A still serves. Both Caller and Manager must keep reading A. Change the observed instance namespace to B and provide its matching catalog only then. Test the interval with B observed and catalog unavailable. Return retryable unavailability during the interval, and B afterwards. If one ordinary lifecycle path records B as intended while A is observed, assert that the metadata follows A rather than the saved intended pointer. Use stable deterministic publication fixtures without dispatching actual skills.
- Present an inaccessible signed user and an unrelated namespace, a correctly issued integration credential, and valid tokens with the wrong interface audience. Verify same 404 for inaccessible and nonexistent applications through user routes, and 401 for ineligible credentials at REST and MCP HTTP. Revoke access for a previously successful user and retry with the same token. Confirm denial occurs before catalog fetch or fresh observable snapshot work for the request. Avoid counting unrelated periodic engine traffic as request-attributable.

### 5. `TestInvocationDocumentationAvailabilityIntegration`

- Type and location. Signed REST and Full Cloud HTTP MCP integration in `platform/internal/cloudbackend/invocation_documentation_integration_test.go`.
- With a confirmed and cached publication, disconnect the observed Console session and check both REST 503 and the ordinary equivalent MCP tool error. Restart the Go backend with the same DB/cache and no current authenticated Console connection. Both must still fail without falling back to the file. Reconnect with a matching fresh session and prove reuse with no catalog GET. Reconnect with another generation to prove a refresh is required.
- Before first publication, use an authenticated instance snapshot with the namespace absent and confirm valid empty paths, explanation, and no version through both interfaces. Stage a pack to verify the same prepublication response. Disconnect or make the authenticated probe fail and verify both return unavailable. Exercise a confirmed but never-cached application while the Console is disconnected, and a connected confirmed app whose first matching catalog cannot yet be acquired. Neither returns an empty prepublication document. A successful versioned zero-entry catalog must remain distinguishable from the engine 404 after confirmation.
- Verify runtime defaults are wired to the expected mount using `TestInstallerContract`. Check the credential-protected REST route returns the normal JSON startup response before any runtime is available.

## Safe Verification Commands

Run Go commands from `platform/`. Apply the existing disposable Postgres environment where specified. Required SQL scenarios may skip without `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and `LOOMSPAN_TEST_PGPASSWORD_FILE`. A skipped required case does not count as acceptance. Ensure backend routes are exercised on loopback. On Windows, use the approved host execution path only if sandboxed Go cannot reach the disposable fixture.

- Materialize and validate inputs. `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework` and `go run ./internal/buildtool framework-inputs verify`.
- Focused client. `go test ./internal/applicationclient -run 'Test.*NamespaceCatalog' -count=1 -v`.
- Focused runtime and interfaces. `go test ./internal/cloudbackend -run 'Test(EngineObservation|EngineCatalog|CatalogStore|InvocationDocumentation|CloudMCPInvocationDocumentation)' -count=1 -v` with loopback PostgreSQL.
- Race run. `go test -race ./internal/cloudbackend -run 'Test(EngineCatalog|CatalogStore)' -count=1 -v`. On Windows, use the repository's MSYS2 `mingw64\bin` on PATH and `CGO_ENABLED=1`.
- Installer. `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1`.
- Broad safe suite and command build. `go test -p=3 ./... -count=1` with disposable PostgreSQL, and `go build -o build/phase3-catalog-loomspan-cloud.exe ./cmd/loomspan-cloud`. Select a native executable suffix on other hosts.
- Pinned wrapper and exact producer evidence. From repository root, `pwsh -NoProfile -File execution-engine/build-pinned.ps1 -FrameworkSource ../loomspan-framework`. Check commit and hashes in the generated proof. If dependency access prevents the isolated command from using Maven, use the already-established local disposable offline reactor pattern with the same exact Git commit and verify packaged embedded starter bytes. Report which exact-pin route ran and any failure. Do not classify a build from a cached same-version Framework binary as verified.

## Optional Developer Checks

None. The Phase 3 browser view and live companion workflow are verified at their documented delivery milestones.

## Executed evidence

- The planned unauthenticated REST regression returned HTTP 404 on the
  base route table and then returned HTTP 401 after registration.
- Signed REST and HTTP MCP tests used the disposable PostgreSQL fixture.
  They followed the advertised URL, compared both callers' full
  documents, staged B while A served, exercised the observed cutover,
  checked inaccessible, revoked and integration credentials, and
  repeated same-version Restart, disconnect and backend restart.
- The Windows race detector passed the storage and observation tests.
  Controlled barriers cover concurrent B refresh, cutover discovered
  only by the ending probe, and authenticated session replacement.
- The exact offline Maven reactor ran `NamespaceCatalogIntegrationTest`
  and all Java wrapper tests. Six Framework and 67 wrapper tests passed.
  The embedded starter SHA-256 matched the jar from the exact archived
  pin. The ignored reactor proof records the pin and both hashes.

## Exit Criteria

- [x] The red REST route case fails as expected before the route exists and passes in the completed change.
- [x] Loopback Go client consumes the exact fixture and distinguishes the successful empty catalog from upstream absence.
- [x] Signed REST and HTTP MCP agree for differently granted Callers and preserve integrity under denial, revocation, and disconnect.
- [x] Fresh observation, staged/serving identity, same-version Restart, stale refresh, failed save, and Go restart cases pass with controlled ordering.
- [x] Mount verification, full Go suite, and Full Cloud command build pass. Framework fixture and packaged producer use the same exact pin.
- [x] Tests use the disposable storage, database, issuer, and engine boundaries. Record the actual configured check results and explicitly call out any unverified required gate.

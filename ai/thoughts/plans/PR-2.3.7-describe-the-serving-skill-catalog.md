# Serving skill catalog implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.7-describe-the-serving-skill-catalog.md`
- Research `ai/thoughts/research/PR-2.3.7-describe-the-serving-skill-catalog.md`
- Outcome. A signed user with Caller access can retrieve the complete invocation document for the application's currently observed generation through REST and MCP. The browser consumes the same authenticated read in PR 2.3.10.

## Current State

- `ApplicationOperations.ListApplications` already emits the absolute authenticated `openapi.json` URL. `authenticateREST`, `RequireApplication`, and `writeOperationError` implement the existing direct-user admission and public error semantics. `Backend.New` and `servingHandler` manage route and startup behavior. The signed Full Cloud MCP composition and typed tool result convention are provided by PR 2.3.3 and PR 2.3.5. Check their final signatures before editing. The in-progress PR 2.3.2 skill grants are separate from documentation admission.
- `Backend.RefreshEngine` refreshes a specific authenticated Pod/JVM over its active Console connection and updates that connection's snapshot. `engineObserver.targetLocked` checks the watched peer and active session. `freshNamespacePublication` currently conflates an unavailable observation with an observed absence, which is appropriate for optional status fields but inadequate for an authoritative document.
- `applicationclient.Get`, `Address`, and `NamespacePublication` already handle secured observable routes and exact generation identity. The Framework source in the local sibling Git object `b2c2865658c174017aef09e012d49e3bbe963f9d` adds the complete catalog and fixture. Cloud is pinned to the earlier `f7644166cbd4495f5ff33171f8180bfd2e109424`. The K3s manifests already supply the catalog volume and its installer assertion.

## Desired End State

The same admitted application gets one OpenAPI document across interfaces and roles. Published documentation carries the serving catalog's publication version and all entry-point schemas and policies. An authenticated, fresh Console observation permits the prepublication empty document. A disconnected, unverified, or mismatched observation yields retryable unavailability. A reusable durable file only avoids the full catalog request when the current observation matches its complete identity.

## Scope

### In scope

- Pin the same Framework object for the catalog fixture corpus and engine build.
- Add the authenticated catalog client, observation guard, atomic Cloud catalog store, document projection, REST route, and MCP tool.
- Verify signed-user access, exact response shape, current serving identity, durable cache use, and the configured mount.

### Out of scope

- PR 2.3.8 implements file dispatch and view-setting behavior. This ticket documents the existing Invoke path and the already settled Phase 3 multipart envelope.
- PR 2.3.10 implements browser navigation and authenticated document display. PR 2.3.11 checks the accumulated interface inventory. The live companion walkthrough remains in the external test suite. [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Active Project Guardrails

None recorded in the design lens. Use the repository's prompt and data fidelity policy to preserve supplied descriptions and schemas. Apply one fresh shared Caller check and keep direct-user credentials mandatory. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Impact and Risk Analysis

- A same-version Restart changes the generation ID. A concurrent Publish can change a generation between the instance probe, catalog read, and file write. A reconnect can replace the authenticated session while retaining an otherwise matching Pod/JVM identity.
- The persistent file is untrusted cache input. A partial, malformed, or cross-namespace file must never become a successful document. The durable mount is shared, so neither role nor caller identity belongs in cache keys.
- Backend and Framework may have the same advertised snapshot version with different catalog support. Pin provenance must establish the engine contains the same producer as the fixture.
- The Framework fixture has null publication version. Decode it as a distinct upstream value. For Cloud documents, only a fresh observation can supply a serving publication. The application's first-confirmation lifecycle is relevant to empty versus unavailable, including eventual slug reuse, but never selects which observed version to document after publication. [Status and slug reuse](../future/go-backend-roadmap.md#application-status)

## Implementation Approach

Add one read path owned by the existing Console proxy and one caller-authorized operation owned by the Cloud API. Reuse `engineObserver` for freshness and cancellation rather than deriving liveness from an on-disk timestamp or maintaining a second polling loop. Cache one validated complete catalog per namespace, with exact instance, generation, and nullable publication identity embedded. Compare stored bytes against a fresh probe. On a miss, fetch the catalog through the captured session, validate it, prepare the replacement file, obtain a fresh same-session observation, and linearize use and rename under the observer's mutex. Keep HTTP work, file reading, parsing, and temporary file writing outside the mutex. The final locked comparison and rename do not permit another known observed generation or session to interleave. No retries are necessary to safely return the retryable error when a request races a cutover. A same-generation concurrent cache refresh may replace the file with equivalent validated content.

Use OpenAPI 3.1 with a fixed `info.version` for the document format. Put the observed publication version in `x-loomspan-publication-version` at the document root and the optional parsed output schema in `x-loomspan-output-schema` on each JSON variant. Omit the publication extension for the prepublication document. Use `json.RawMessage` for parsed, validated schema objects from Framework to preserve their JSON keywords and numeric semantics. Both wire adapters publish the one shared value without role projection or reply envelopes.

## Phase 1 — Pin and consume the authenticated producer

### Changes

- [x] `platform/framework-inputs.lock` — regenerate from the local Framework object `b2c2865658c174017aef09e012d49e3bbe963f9d`. Keep a newer pin only if the prerequisite commits already moved it to a descendant that still contains the catalog fixture and producer. From `platform/`, use `go run ./internal/buildtool framework-inputs lock --source ../../loomspan-framework --commit b2c2865658c174017aef09e012d49e3bbe963f9d`, saving verified UTF-8 output without a BOM. Review the full lock diff and materialize exact digests. The existing `execution-engine/build-pinned.ps1` consumes this same lock and verifies the embedded starter. No new Maven dependency or version override is needed when the locked POM keeps the same snapshot label.
- [x] `platform/internal/applicationclient/address.go` — add `NamespaceCatalogEndpoint`, under the existing observability root, escaping the validated namespace path component. Classify the endpoint family without emitting concrete URL text.
- [x] `platform/internal/applicationclient/namespace_catalog.go` — add `NamespaceCatalog`, entry/policy types and a client method using `Client.Get` with the established credential, transport and bounded complete-response read. A dedicated generous catalog read ceiling, 64 MiB, accommodates escaped schemas beyond small status budgets. An over-limit or failed read yields unavailability, never a truncated success. Require the exact requested namespace and exact instance header/body equality with established response identity validation. Require explicit nullable `publicationVersion`, nonblank generation ID, and an `entries` array where empty is valid. Preserve names, descriptions, JSON input text and explicit nullable output text. Reuse portable identity checks and reject duplicate local names, cross-namespace names, invalid schema JSON, or malformed policy data. Preserve clause order and literal roles, including empty lists, `DENIED`, and `UNRESTRICTED`. Do not evaluate access policy in Go. Let existing `FailureNotFound` carry the upstream 404 and distinguish it from a successful empty active catalog. Reuse body validation for cache reads.
- [x] `platform/internal/applicationclient/namespace_catalog_test.go` — load the materialized Framework fixture with the established local HTTP test client. Assert exact route and credential, cross-namespace and header mismatch rejection, nullable wire values, and the 200 empty versus 404 distinction.

### Automated verification

- [x] From `platform/`, `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework`, `go run ./internal/buildtool framework-inputs verify`, and `go test ./internal/applicationclient -run 'Test.*NamespaceCatalog' -count=1 -v`.
- [x] From the repository root, `pwsh -NoProfile -File execution-engine/build-pinned.ps1 -FrameworkSource ../loomspan-framework`. Verify `execution-engine/target/pinned-framework.json` reports the selected commit and exact starter/wrapper hashes. Where an isolated Maven repository cannot use upstream dependencies, use the existing disposable exact-pin reactor pattern, archive sources by Git object, test the wrapper and compare the packaged starter bytes. A pre-existing wrapper built at the old pin does not prove this ticket.

### Optional developer checks

None.

## Phase 2 — Bind cached catalog reads to fresh observations

### Changes

- [x] `platform/internal/cloudconfig/config.go`, `platform/internal/cloudbackend/backend.go`, and `startup.go` — use `cloudconfig.CatalogRoot` for `/var/lib/loomspan/catalogs`. Provide a `StartupDependencies.CatalogRoot` override for disposable fixtures, following the pack and operations-log paths. Bind the storage to the proxy path in startup or the immutable runtime state passed to it. Keep the existing deployment mount and bootstrap. No new database table, cache replication, or readiness dependency is needed.
- [x] `platform/internal/cloudbackend/engine_observation.go` and new `engine_catalog.go` — add an observer-owned fresh read returning the captured active session, watch epoch, and a present or absent namespace row separately from connection/error state. Reuse `RefreshEngine`'s serialized authenticated probe and its existing bounded context. Require the same eligible connected session around the probe and final compare, including the active-stream indication used by `recoveryTarget` and current watch epoch. Catalog work belongs to the captured session and inherits cancellation. Account for its in-flight network request as existing refresh does. Recheck the active namespace identity from the current snapshot, including absence and nullable version where applicable. Leave the existing optional status behavior intact, sharing the underlying observation helper only if its existing eligibility cases are preserved.
- [x] `platform/internal/cloudbackend/catalog_store.go` — read the bounded complete catalog on demand from `<validated-namespace>.json` under the mounted root and decode with the same identity and content checks. Treat an absent, malformed, or mismatched file as a cache miss. Never return one namespace's cached document for another. On refresh, close a same-directory temporary file containing the complete validated wire bytes before attempting `os.Rename` into the final path. Remove temporary files on failure or cancellation. Preserve prior bytes if fetching, validation, preparation, final identity checks or rename fail. Do not remove the prior file to make replacement work. Final cache-hit check and final refresh compare/commit run under observer ownership, using scope, watch epoch, session and four catalog identity fields. A second authenticated probe after the miss fetch and file preparation catches a cutover even if no other request has probed the new generation. A healthy matching file uses one fresh probe with no catalog GET.
- [x] `platform/internal/cloudbackend/invocation_documentation.go` — add `Backend.InvocationDocumentation`. It takes the active runtime, verified user and requested namespace, calls `RequireApplication(..., CallerPermission)` once, and passes the admitted namespace to the proxy. Acquire a fresh authenticated observation even for an unpublished app. After that succeeds, use the existing confirmation query with its short DB context to test only whether the admitted app has **ever obtained its first current confirmed publication** under V1. Use the result solely as the lifecycle gate for the prepublication document. With no current confirmation, recheck the observation and return the unversioned empty document (including staged-only and the later slug-reuse case). Once the application has a current confirmation, require an observed row with nonnull publication version. Use that observed version, even when it differs from the saved intended version. When the observed row or matching catalog is absent, return a single retryable documentation-unavailable error. An authenticated matching versioned catalog with zero entries returns a versioned empty document, distinct from engine 404. Keep the verified role out of the document and cache key.
- [x] `platform/internal/cloudbackend/engine_catalog_test.go` and `platform/internal/cloudbackend/catalog_store_test.go` — cover same identity reuse, subsequent generation and instance changes, response mismatches, concurrent refresh and disconnect, and preservation of the last valid bytes. Use deterministic fixture barriers to make the stale-fetch race independent of sleeps.

### Automated verification

- [x] From `platform/`, `go test ./internal/cloudbackend -run 'Test(EngineObservation|EngineCatalog|CatalogStore)' -count=1 -v` and `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1`.
- [x] Run the cache and observation tests with `-race` when using the repository's Windows MSYS2 toolchain.

### Optional developer checks

None.

## Phase 3 — Expose the common document

### Changes

- [x] `platform/internal/cloudbackend/invocation_documentation.go` — render a document with nonnil `paths` and required OpenAPI information. Unpublished status describes “This application has no published skills yet.” For a nonempty catalog, use exactly the deployed, application-specific `POST /api/cloud/v1/applications/{applicationId}/invoke` path, substituting the assigned namespace and reusing the existing route prefix. The JSON media type has `oneOf` object variants in catalog order. Each requires `skill` and `input`, uses the variant's exact local `skill` const, parsed input schema, description, full `x-loomspan-access-policy`, and parsed optional output schema metadata. Describe the integration `caller` assertion when calling Invoke with a scoped integration key. Keep HTTP 200 `result` a string regardless of an entry's output schema, and document the optional canonical session ID and configured execution-view behavior using the shared Phase 3 contract.
- [x] The same operation describes multipart `request` with `application/json` part encoding, skill and input object fields, the optional `files` mapping objects with `part` and JSON Pointer `path`, and arbitrary named binary parts with filename and content type. Describe optional integration `caller` within the request part and the inclusive body/file limits. Multipart placeholders differ from final JSON input because files may fill missing fields. Do not model them as prepopulated final inputs or invent another invocation path. [Phase 3 invocation ticket](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md)
- [x] `platform/internal/cloudbackend/invocation_documentation_rest.go`, `backend.go`, `server.go` and `application_memberships.go` — register GET and use one shared route suffix for discovery and lookup. Reuse the normal signed-user adapter and operation errors. Successful document responses return JSON with no-store caching. Route startup returns the existing normal retryable response. Map proxy failure to a retryable 503 JSON message with no private filesystem or engine detail. Integration credentials are excluded by the signed-user path.
- [x] `platform/internal/cloudbackend/mcp.go` and the application tool registry introduced by PR 2.3.5 — register read-only `get_invocation_documentation(applicationId)` with a required string. Use signed MCP caller context, the same shared operation, the document as structured content and a text fallback, and the same actionable retry message in a tool error. Ensure dynamic schema fields serialize as JSON objects and arrays instead of being restricted by inferred SDK schemas. Compare the actual handler names and method signatures to the committed preceding tickets before coding.
- [x] `platform/internal/cloudbackend/invocation_documentation_test.go` and `invocation_documentation_integration_test.go` — exercise signed production REST and HTTP MCP plus shared operation and renderer cases. The PR 2.3.10 browser uses the discovery URL with browser credentials and reads the returned JSON. It needs no additional permission rule, separate cache, or schema producer.

### Automated verification

- [x] With disposable PostgreSQL, run `go test ./internal/cloudbackend -run 'Test(InvocationDocumentation|CloudMCPInvocationDocumentation)' -count=1 -v` from `platform/`.
- [x] Run `go test -p=3 ./... -count=1` from `platform/` with the configured disposable database and `go build -o build/phase3-catalog-loomspan-cloud.exe ./cmd/loomspan-cloud`. Select a native executable suffix on other hosts.

### Optional developer checks

None. Live companion verification is outside this ticket's repository checks.

## Implementation evidence

- The isolated implementation uses the committed PR 2.3.3 Full Cloud
  authentication boundary. The shared operation lives in
  `cloudbackend/invocation_documentation.go`. The MCP registration and
  callback live separately so PR 2.3.5's newer registry can register the
  same tool without moving the SDK into `cloudbackend`.
- The decoder preserves publication labels exactly, including empty and
  whitespace labels used in the Framework producer's compatibility tests.
  It distinguishes explicit null from a missing field, validates both
  schema objects and checks roles as literal JSON strings without
  interpreting their policies.
- The exact `b2c2865658c174017aef09e012d49e3bbe963f9d` offline Maven
  reactor executed six Framework catalog tests and 67 Java wrapper tests.
  The packaged wrapper embeds a byte-identical starter from that reactor.
  Its starter SHA-256 is
  `88bfac42c9c4b68c22d80fc00888b46cff8883080f103eb9db136705cb5a0c28`.

## Test Strategy

Use the pinned Framework fixture for boundary fidelity and the existing loopback Console, signed identity, HTTP MCP and disposable PostgreSQL fixtures for the user-visible cases. Change only outer fixture identity when mapping its entries to a local published application. Test race boundaries with controlled HTTP barriers and compare bytes surviving failures. [Testing plan](PR-2.3.7-describe-the-serving-skill-catalog-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| One real path with two exact JSON variants and same document for two signed Callers of different skill grants | Common operation, OpenAPI rendering, both thin adapters | `TestInvocationDocumentationOpenAPI` and `TestCloudMCPInvocationDocumentationIntegration` |
| Show A while B staged, change only following B observation, preserve newer catalog across a stale refresh | Observed generation decides content, same-session compare/atomic commit | `TestCloudMCPInvocationDocumentationIntegration` and `TestEngineCatalogRejectsStaleRefresh` |
| Cache/offline/Go restart and prepublication distinctions, access and credential denial | Fresh observation gate, first confirmed lifecycle, normal access adapters | `TestInvocationDocumentationAvailabilityIntegration` and signed denial matrix |
| Exact Framework request and fields, zero entries vs 404, mounted cache and partial/cross-app rejection | Typed client, reuse of decoder on disk, catalog root | `TestClientReadsNamespaceCatalogFixture`, `TestNamespaceCatalogEmptyVersusAbsent`, `TestCatalogStore`, and `TestInstallerContract` |
| Same-version Restart, matching reuse, first publication without a saved catalog, and revoked access | Generation/instance comparison, mandatory probe, and access before proxy | `TestEngineCatalogReuseAndGenerationChange`, availability and signed denial integration cases |

## Risks and Rollback/Recovery

Reverting the ticket would restore the previous lock as well as the Cloud consumer. A partial catalog file is never an authoritative input. An unavailable proxy leaves the last complete catalog on disk for potential reuse after an exact fresh match, and no migration or replay is needed. Reconcile the immediately preceding committed code before Step 4, especially signed MCP adapters and fixture setup; untracked or in-progress artifacts from other tickets are outside the ticket's diff.

## References

- [Ticket](../tickets/PR-2.3.7-describe-the-serving-skill-catalog.md) · [Research](../research/PR-2.3.7-describe-the-serving-skill-catalog.md)
- [Directory and freshness contract](../future/go-backend-roadmap.md#namespace-skill-catalog) · [Invocation documentation contract](../future/go-backend-roadmap.md#invocation-documentation) · [Phase 3 wire contract](../future/phase-3-api.md#documentation-invoke-and-invocation-history)
- [OpenAPI browser consumer](../tickets/PR-2.3.10-discover-and-stage-applications-in-the-browser.md) · [Execution-engine catalog producer contract](../future/execution-engine-api.md#integration-contracts)

# Live invocation documentation implementation plan

## Overview

- Ticket — `ai/thoughts/tickets/PR-2.3.14-read-invocation-docs-from-the-engine.md`
- Research — `ai/thoughts/research/PR-2.3.14-read-invocation-docs-from-the-engine.md`
- The developer approved the Full 5-Step Pipeline. The initial untracked ticket belongs to the developer. The research and plans are pipeline artifacts.

An authorized caller receives a document built from the one catalog Java returns for the request. Publish and Restart can proceed concurrently. Full Cloud drops its catalog storage dependency.

## Current State

The stable REST route and the MCP tool call `Backend.InvocationDocumentation`. The browser follows the URL provided by signed-user application discovery. `RequireApplication(..., CallerPermission)` precedes engine I/O. `currentConfirmedPublication` reads the application's successful Publish pointer. The current catalog reader also consults the proxy's namespace snapshot, compares the fetched identity and publication to that snapshot, and checks again before replacing a file. `applicationclient.Client.NamespaceCatalog` already validates the requested namespace, the wire payload, and body-to-header JVM identity. The OpenAPI builder already distinguishes a versionless unpublished document from a versioned catalog with zero entries.

## Desired End State

Each authorized published read issues one catalog GET and uses the resulting entries and publication version together. If A is captured and B becomes active during the read, return A, including after a same-version Restart, and let the next request use its own response. Before a first confirmed publication, availability comes from a fresh authenticated Console check and the empty document keeps its explanation and omits a publication version. Failures yield the existing retryable response through the shared operation. The four application data roots on the shared volume continue to support packs, engine traces, manual uploads, and application logs.

## Scope

### In scope

- Go documentation operation, its Console catalog and availability paths, and its existing REST, browser, and MCP contracts.
- Catalog-specific Go store, startup state and configuration, installer provisioning and mount, fixtures, and governing text.

### Out of scope

- Java wire format changes, Java generation management, publication orchestration, status and restoration observations, and changes to the OpenAPI layout or access model.
- Operator data migration or manual removal of historical directories on an existing volume.

## Active Project Guardrails

The design lens records none. `AGENTS.md` applies the Full Cloud interface contract across all three surfaces. `platform/AGENTS.md` preserves source data and calls for coordinated internal changes without compatibility shims.

## Impact and Risk Analysis

- Use the database pointer only for the first-publication prerequisite. The ticket makes the engine response authoritative for the version and generation of a published read. A newly recreated application with a reused slug can still have a previous deletion generation visible in Console. The confirmed-publication check keeps that application's empty document independent of the old generation. [Application permissions and slug-reuse acceptance](../future/go-backend-roadmap.md#application-permissions)
- Keep connection admission and retirement semantics independent of cutover. Validate the HTTP exchange and bound its lifetime, then use its result even if observations advance. Holding the observer lock or a publication lock through network I/O would prevent independent progress.
- Generic Framework catalogs accept `publicationVersion: null`. For an application with a confirmed Cloud publication, require a catalog publication label before building OpenAPI. Otherwise the builder would turn the invalid Cloud result into the pre-publication success. Preserve opaque string labels as defined by the wire decoder.
- Keep authentication and current Caller authorization before DB classification and any Console request. Every authorized role receives full schemas and policies. Integration keys remain on the dedicated invocation path. [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Implementation Approach

After Caller authorization, query `currentConfirmedPublication` within the existing bounded request and SQL budgets. For a confirmed publication, the proxy uses the current eligible, stream-connected Console session. Under the observer mutex select the session and enroll the in-flight request, then release the mutex and use the existing session cancellation and client credential pattern. Call `Client.NamespaceCatalog` once. Its protocol validation includes requested namespace, generation and publication fields, entries, and the response's JVM ID agreement with its own HTTP header. Build directly from the valid result with a non-nil publication version. The published path needs neither an instance probe nor a separate namespace snapshot, and completes after the validated catalog read without a second check or retry.

On `sql.ErrNoRows` use the existing fresh authenticated availability semantics for the versionless empty document. Select a connected session and refresh its instance for this branch only. Check that the session is still eligible and connected for that verification, with the existing watch epoch guard where needed. This availability check needs no namespace row or generation match. An SQL error or unavailable Console maps to the shared retryable error. The unchanged REST response and MCP tool handling carry that outcome to all three surfaces.

## Phase 1 — Serve the live catalog

### Changes

- [x] `platform/internal/cloudbackend/invocation_documentation.go` — update `Backend.InvocationDocumentation` with authorization, first-publication classification, and separate live availability and single-catalog paths. Keep `invocationOpenAPI` as the document builder.
- [x] `platform/internal/cloudbackend/engine_catalog.go` — replace `catalogObservation`, `readServingCatalog`, and related disk and generation checks with a single live catalog read and the pre-publication availability check. Preserve observer request enrollment and cancellation. Keep watcher epoch and general `RefreshEngine`/status/restoration code in `engine_observation.go` where used.
- [x] `platform/internal/applicationclient/namespace_catalog.go` — remove the raw body result from `Client.NamespaceCatalog` and update its callers and `namespace_catalog_test.go`. Preserve validation and testable decoding of the pinned Java fixture. Update any decoder comment that describes the former store.
- [x] `platform/internal/cloudbackend/engine_catalog_test.go`, `invocation_documentation_test.go`, and `invocation_documentation_integration_test.go` — replace cache-dependent assertions and exercise single reads, A/B cutover, and error mapping as detailed in the testing plan. Keep exact OpenAPI content and access coverage.

### Automated verification

- [x] From `platform`, `go test ./internal/applicationclient ./internal/cloudbackend -count=1` exercises the wire and proxy tests, with database integration conditional on the repository's fixture opt-in.
- [x] From `platform/web`, `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` verifies the stable browser URL, empty state, retry, and removal of an earlier document on a failed read.

### Optional developer checks

- None in addition to the configured fixture observations in the testing plan.

## Phase 2 — Remove the catalog storage dependency and align the contracts

### Changes

- [x] `platform/internal/cloudbackend/catalog_store.go` and `catalog_store_test.go` — remove the store and its persistence tests. Remove `RuntimeState.catalogs`, `StartupDependencies.CatalogRoot`, and initialization in `startup.go`, `cloudconfig.CatalogRoot` in `platform/internal/cloudconfig/config.go`, and overrides or disk assertions in the docs fixtures.
- [x] `platform/deploy/k3s/manifests/backend.yaml`, `storage-bootstrap.yaml`, `installer_test.go`, `phase1-acceptance/verify.py`, and `README.md` — remove the `catalogs` mount and directory provisioning and fixture requirements. Preserve checks for the active shared volume and its other mount scopes.
- [x] `ai/thoughts/future/go-backend-roadmap.md` — align Invocation documentation and Namespace skill catalog with the single live read, version provenance, pre-publication distinction, and failure semantics. `ai/thoughts/future/execution-engine-api.md` — describe one generation-scoped snapshot returned by the catalog endpoint and consumed directly. `ai/thoughts/future/roadmap.md` — remove catalog storage from shared volume access and layout.
- [x] `ai/thoughts/phases/go-backend-phase-3-access-and-companions.md` — specify successive fetches, cutover during Publish and same-version Restart, stable interface parity, and offline or invalid response cases. `ai/thoughts/phases/go-backend-phase-4-diagnostics-and-deletion.md` — remove catalog files from application deletion acceptance. Keep the historical superseded ticket and Java wire fixture.

### Automated verification

- [x] From `platform`, `go test ./deploy/k3s -count=1` verifies that rendered installer resources and mount scopes satisfy the fake-`kubectl` contract.
- [x] From `platform`, `go test ./...` and `go run ./internal/buildtool verify` exercise the integrated source and the repository's standard local verification. Run `git diff --check` from the repository root.

### Optional developer checks

- On an explicitly configured disposable K3s fixture, install on a volume without a catalog directory, observe that bootstrap does not add one, and read documentation after publication.

## Test Strategy

Use the pinned wire fixture and gated TLS peer for deterministic request counts and cutover, existing signed-user REST/MCP integration for shared authorization and compatible responses, and the existing browser test for forwarding and rendering. Count catalog GETs separately from instance probes. Use the fake-`kubectl` suite for automated deployment evidence.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| One fetch per authorized read, matching interfaces, staging has no effect, denied callers never reach Console | `InvocationDocumentation`, existing signed-user route and tool, authenticated `Client.NamespaceCatalog` | Proxy request counts, REST/MCP document equality and staged/denied cases, browser stable-route fixture |
| A's schema/version survives Publish and same-version Restart, next read uses its response | Direct result from the session-scoped `Client.NamespaceCatalog` call and builder | Channel-gated A/B scenarios with distinct schema markers and version cases. Assert no document-path snapshot probes or retries. |
| Connected empty before first publication, versioned published empty, and retryable unavailable outcomes | `currentConfirmedPublication` classification, existing Console availability semantics and shared error | Protocol and proxy negative cases, REST/MCP availability tests, browser 503/retry fixture |
| No catalog directory, mount, store, or cache | Removed startup state, store and installer entries. Updated roadmap, engine contract and phase acceptance. | Repeated fresh GETs, fake installer mount/provisioning assertions and repository search for obsolete references |

## Risks and Rollback/Recovery

Catalog outages directly affect published docs and surface through the existing retryable response. Recovery uses the next normal request after Console reconnects. The installer no longer depends on a catalog directory, and the change performs no data deletion in an existing cluster. Reverting the change would restore the previous Go and installer definitions together and require that installer provisioning run before launching the reverted workload.

## References

- [Ticket](../tickets/PR-2.3.14-read-invocation-docs-from-the-engine.md) · [Research](../research/PR-2.3.14-read-invocation-docs-from-the-engine.md)
- [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation) · [Namespace skill catalog](../future/go-backend-roadmap.md#namespace-skill-catalog) · [Restart](../future/go-backend-roadmap.md#restarting-an-application)
- [Engine integration contracts](../future/execution-engine-api.md#integration-contracts) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Shared volume](../future/roadmap.md#durable-execution-traces)

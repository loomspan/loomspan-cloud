# PR 2.3.14 Code Review — Cycle 1

## Scope and Repository State

Reviewed all 22 tracked working-tree changes and the untracked ticket, research, implementation plan, and testing plan. The index was clean. The comparison base was checkout HEAD `e38ac63`. Its one commit ahead of `origin/main` belongs to PR 2.3.13, the existing Restart behavior used by this ticket. The reviewed changes cover Go authorization and catalog retrieval, response validation, storage removal, installer manifests, contracts, and the related Go and browser fixtures.

## Findings

No actionable findings.

The REST and MCP admission paths verify signed-user credentials and reach the shared operation, which queries current Caller access before making catalog or observation requests. The browser follows the discovered stable REST URL. The OpenAPI builder preserves complete skill schemas and access policies across Caller roles.

Published reads enroll on an eligible, connected Console session under the observer mutex, then release it before the bounded authenticated GET. Session retirement still cancels incomplete I/O. The decoder checks the namespace and the body and header instance IDs. After successful decoding, the published path uses the catalog's own version and entries without an observation or retry. The pinned Java source captures the generation under its monitor, then derives entries and version from that capture after releasing the monitor.

The confirmed publication query distinguishes the pre-publication response, including a staged-only application or a recreated slug with an old engine generation. Only this branch probes Console availability. Invalid or absent published catalogs and missing publication labels follow the retryable error path. The former store, startup state, mount, and provisioned directory are gone. The shared volume and the lightweight observations for other operations remain in use.

## Findings Resolved in This Context

None. No implementation artifacts changed during this review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One catalog fetch per authorized published read, shared document, staging independence, and access checked on each read | `platform/internal/cloudbackend/invocation_documentation.go:14`, REST and MCP handlers, `platform/web/src/cloud/applicationApi.ts:80` | `TestEngineCatalogReadsEveryRequest` counts reads and probes. Signed REST and MCP integration compares full documents and covers roles, staging, removed membership, and integration-key rejection. The browser component verifies the stable URL and rendered JSON. | Implemented |
| A remains authoritative when B activates during Publish or same-version Restart, and later reads use their own responses | `platform/internal/cloudbackend/engine_catalog.go:33`, `platform/internal/applicationclient/namespace_catalog.go:63`, OpenAPI builder | `TestEngineCatalogReturnsCapturedGeneration` gates A, verifies separate Publish and Restart version/schema pairs and exact catalog/probe counts, then reads B. The signed integration exercises REST across a successful same-version Restart. | Implemented |
| Connected pre-publication and staged-only empty docs, versioned published empty docs, and retryable unavailable outcomes | `platform/internal/cloudbackend/invocation_documentation.go:20`, `platform/internal/cloudbackend/engine_catalog.go:9`, shared REST and MCP error mapping | Go availability and OpenAPI tests cover the empty document cases. PostgreSQL integration exercises offline, absent, malformed, wrong-namespace and null-version results. The browser component renders the error and drops the old document. | Implemented |
| Catalog data is request-scoped and installation requires no catalog directory | Removed Go storage and configuration, `platform/deploy/k3s/manifests/backend.yaml`, `platform/deploy/k3s/manifests/storage-bootstrap.yaml`, Phase 1 fixture, engine and Go contracts, and phase acceptance | Exact installer mount scopes and bootstrap root assertions passed. Repeated Console reads and the source audit establish continued request-scoped retrieval. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific entries.
- The shared Go operation applies current application permission to browser, REST, and MCP under the Full Cloud interface contract.
- The existing protocol and builder preserve source text, schemas, and policy data. Store, configuration, test, and installer callers changed together without a compatibility shim.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go test ./internal/applicationclient ./internal/cloudbackend ./deploy/k3s -count=1` — Protocol, Go backend, and fake installer suites.
- PASS — `go test -race ./internal/cloudbackend -run '^TestEngineCatalog' -count=1` — Authenticated Console reads and cutover tests under the Windows race detector.
- PASS — `go test ./internal/cloudbackend -run '^(TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration)$' -count=1 -v` — Both integration tests executed against a disposable PostgreSQL container bound to loopback. The verification command removed its container and temporary credential file.
- PASS — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` — 12 component tests.
- PASS — `go run ./internal/buildtool verify` — Frontend typecheck, 642 frontend tests, frontend build, and the included full `go test ./...`. Windows ACL checks ran outside the sandbox. The command used the pinned temporary Node runtime and offline npm cache. The pre-existing Framework Maven target directory was temporarily isolated and restored.
- PASS — `git diff --check` — No whitespace errors. Git emitted line-ending notices for three existing Markdown files.
- PASS — `rg -n 'CatalogRoot|/var/lib/loomspan/catalogs|catalogStore|saved catalog|with B cached' platform ai/thoughts/future ai/thoughts/phases` — Exit code 1 indicated zero matches. The remaining `catalogs` installer test reference asserts its absence.

## Residual Risks and Optional Developer Checks

A disposable K3s smoke installation on a shared volume without a catalog directory remains optional. The fake installer exercises the generated bootstrap and exact mount set, and the signed PostgreSQL fixture serves documents without a catalog root.

## Disposition

`clean`

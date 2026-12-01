---
date: 2026-11-30
repository: loomspan-cloud
branch: main
commit: 0775c06fc8eb7c8e817e25817bd3b94ed1939dda
ticket: ai/thoughts/tickets/PR-2.3.11-verify-phase-three-access-and-companions.md
tags: [go, cloud, mcp, browser, phase-3, verification]
---

# Phase 3 access and companion closeout research

## Research Question

Which committed operations and executable fixtures establish the current verification baseline, where do browser, REST and MCP converge, and what combined evidence remains dependent on the preceding Phase 3 tickets?

## Summary

The committed baseline includes scoped membership, direct-user skill roles, REST lifecycle operations and an existing Go-to-Java Invoke fixture. The working tree also contains an in-progress Full Cloud OAuth, HTTP MCP and browser authentication composition. Its observed MCP inventory contains one discovery tool. The wire contract enumerates the later application tool surface and closeout comparisons. Most Phase 3 acceptance evidence requires the final forms of the preceding tickets, while existing fixtures already cover important authorization and lifecycle boundaries.

## Repository State

Research started on November 30, 2026 at 18:11 PST in `C:\opendev\code\loomspan-cloud` on `main`, at the local PR 2.3.2 commit `0775c06fc8eb7c8e817e25817bd3b94ed1939dda`. The preceding PR 2.3.1 commit is `9464c02`. The working tree was already dirty with PR 2.3.3 changes across the Full Cloud command, startup, browser profile, build tooling, frontend dependency files and in-progress Go and TypeScript authentication code. Other Phase 3 research and plan artifacts were untracked. Observations about those files describe the working-tree snapshot. No test, build, deployment, or external service call was run in this research step.

## Current Behavior and Data Flow

### Authentication, admission and REST

- `platform/internal/cloudauth/verifier.go:19,74,162,192` verifies signed bearers and compares the requested audience by exact string or array membership. REST expects `authenticated`. Verified identity supplies the normalized email used by Cloud admission.
- `platform/internal/cloudbackend/backend.go:25-67` registers collection creation and discovery, member and skill-role administration, Stage, Validate, Publish, Restart, operation receipt and status reads, retained pack list and download, operations history, Invoke, variable operations, and mission timeout, trace policy and request-enable settings. The last profile/authentication routes in this listing are from the working tree.
- `platform/internal/cloudbackend/application_operations.go:28-113` contains shared lifecycle and retained-pack operations. `platform/internal/cloudbackend/applications.go` and `application_memberships.go:47` supply current permission checks and discovery. Discovery returns the scoped application ID, namespace, role and public-origin-derived documentation URL. A URL in discovery is evidence of the link shape. The authenticated OpenAPI endpoint and catalog comparison are pending PR 2.3.7.
- `platform/internal/cloudbackend/invocation.go:30-64` centralizes Invoke admission and dispatch. The committed role change obtains current membership and application skill roles at admission and supplies caller identity to the engine. The Java wrapper `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationService.java:33-58` prepends the Spring role prefix, returns canonical session IDs on known outcomes when present, and has an existing observer path. The baseline includes no issued integration key path, public multipart parity or invocation history.

### HTTP MCP and browser profiles

- Working-tree `platform/internal/cloudbackend/mcp.go:13-91` defines the production `/mcp` handler and OAuth protected-resource routes, derives the canonical MCP audience from the public origin, checks it for each request and calls shared discovery. It uses the official Go SDK with stateless Streamable HTTP and currently registers only `list_applications`. The observed 1 MiB limit is a transitional value. PR 2.3.5 accounts for the disk ZIP round trip and the larger application inventory. PR 2.3.8 owns the final encoded Invoke allowance and decoded limits.
- Working-tree `platform/internal/cloudbackend/browser.go:10-50` supplies browser profile and session handling. `platform/internal/webhost/routes.go:12-48` handles standalone profile discovery and the SPA host. `platform/web/src/app/modules.tsx:23,78` already groups navigation and routes through a profile's modules. `platform/web/src/cloud/CloudSessionProvider.tsx` and `auth.ts` were in progress. PR 2.3.10 owns tab-local application selection, discovery, invocation documentation, and Manager status, staging and validation.
- Existing local Console-only MCP uses `platform/internal/mcpadapter/server.go:67`. Its diagnostic tool inventory and pairing credentials differ from the Full Cloud application contract. Its tests can establish standalone behavior while Full Cloud `tools/list` evidence must cross the authenticated production HTTP endpoint.

### Operation coverage and pending combined paths

The [Phase 3 wire contract](../future/phase-3-api.md) supplies the REST methods, MCP argument names and permission levels. The [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) and the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) govern the browser delivery dates.

| Capability | Current source or preceding provider | Closeout relationship |
| --- | --- | --- |
| Collection creation and discovery | REST committed. MCP discovery in progress under PR 2.3.3 and MCP creation in PR 2.3.5. | A signed Caller sees the authorized application and follows the returned documentation URL. |
| Members and direct skill grants | REST and shared checks in PRs 2.3.1 and 2.3.2. MCP surface in PR 2.3.5. | Owner grants and revokes Caller. Caller Invoke works before revocation. Publish denial changes from 403 to the same 404 as a missing application. Check receipt and dispatch counters. |
| Integrations and keys | Issuance, two-active-key cap, rotation and REST Invoke credential scope belong to PR 2.3.4. MCP administration belongs to PR 2.3.5. | Exercise both active keys against the finished surface. Only the presented key advances on successful target authentication, including skill failure. Docs, MCP, management and wrong-target attempts leave timestamps and dispatch counts unchanged. |
| Stage, list/download packs, Validate, reviewed Publish, Restart, receipt/latest/status reads | Existing shared REST operations. MCP exposure and exact 1,000,000-byte disk round trip under PR 2.3.5. | Reuse ticket lifecycle tests. The inventory distinguishes optional list validation, mutually exclusive download selectors, required selected revision and optional stale-selection confirmation, and durable request lookup. |
| Promotion | PR 2.3.6. | Reuse deterministic retry, later restaging, destination checks and unchanged serving-publication evidence. |
| Variables, timeout, trace policy, request enablement and operations history | Existing REST. MCP counterparts under PR 2.3.5. | Full inventory covers required nullable timeout override and receipt/history details. Disabled Invoke must add no per-request Go log entry once PR 2.3.9 lands. |
| Catalog and OpenAPI | PR 2.3.7, including Framework catalog producer pin and observation-sensitive cache. | Compare the actual REST OpenAPI response from discovery with MCP `get_invocation_documentation`. Reuse current-generation and disconnect coverage. |
| Invoke and execution-view setting | Committed REST Invoke and backend request routing. PR 2.3.8 adds public multipart, MCP Invoke and REST/MCP view control. | Reuse HTTP-MCP decoded size/count and pinned production Java multipart evidence. The ordinary result of the admitting generation supplies the outcome if Publish changes the shape between preparation and admission. |
| Invocation history | PR 2.3.9. The existing operations log is separate. | Reuse expiry/paging checks. Combined traversal identifies verified REST and MCP emails and the integration's authenticated ID and asserted end-user ID. |
| Administration and browser Invoke | Phase 3 browser scope covers sign-in, discovery/selection, docs, status, staging and validation. | Remaining browser management, including reviewed Publish, Restart and promotion, belongs to the administration UI. Browser Invoke belongs to the V2 playground. |

The closeout comparison includes the arguments required by each tool, optional arguments, JSON types, and behavioral selector rules. The wire table specifies exactly one pack download selector and different source/destination application arguments for promotion. The contract keeps ordinary Invoke inputs in the `arguments` object and optional uploaded files separate. This inventory comparison is distinct from checking representative calls: a successful call alone does not establish tool discoverability or its published schema. The phase evidence ties disabled requests, per-call admission and integration key timestamp changes to production entry points rather than standalone storage or transport helpers.

## Existing Tests and Fixtures

- `platform/internal/cloudbackend/database_integration_test.go:244-298` gates DB integration on explicit disposable loopback PostgreSQL and supplies a real server fixture. The variables are `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and `LOOMSPAN_TEST_PGPASSWORD_FILE`. A routine Go pass can skip these tests without the fixture.
- `platform/internal/cloudbackend/application_memberships_integration_test.go:62,155,216,296` covers membership/discovery, shared settings parity, the non-owner Manager lifecycle, and membership change during admitted Publish. `application_skill_roles_integration_test.go:41,214` covers grants, cleanup and direct Invoke's admitted role snapshot. Those tests provide earlier acceptance evidence for the roles portion of the closeout.
- `platform/internal/cloudbackend/reviewed_packs_integration_test.go:200,320,382`, `pack_history_integration_test.go:124,376` and `application_status_integration_test.go:38,185` cover explicit validation, reviewed publication, retained pack history, late confirmation, status and durable lifecycle history. `operations_log_integration_test.go:87` covers the separate operations log.
- `platform/internal/cloudbackend/invocation_integration_test.go:37` exercises Go placement with loopback engines. `invocation_java_integration_test.go:21,108-160` exercises packaged Java through REST for known success and failure, session IDs, validation rejection and canceled-client behavior. This fixture takes an absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. PR 2.3.8's future real Java multipart acceptance verifies the additional multipart behavior.
- Working-tree `platform/internal/cloudbackend/mcp_test.go:9` covers protected-resource metadata. `platform/internal/cloudauth/verifier_test.go:74,113,136,192` and `jwks_test.go:26,68,127` cover local key cache and HTTPS/JWKS. `platform/internal/mcpadapter/contracts_test.go:21,133` provides a standalone inventory example. The complete Full Cloud tools-list and combined Caller workflow are pending.
- `platform/web/src/app/routes.test.tsx:34-45` exercises shared registration and standalone exclusion of Cloud routes. `platform/web/e2e/shell.spec.ts:11`, `pairing.spec.ts:3,18` and `mcp-settings.spec.ts:5` exercise the embedded Console-only shell, pairing and MCP settings. Browser closeout depends on the component and integration evidence PRs 2.3.3 and 2.3.10 supply.

## Dependencies and Operational Constraints

- `platform/README.md:29-46,61-75,124` describes materializing and verifying the exact sibling Framework input Git object, the profile build commands and the browser E2E command. `.github/workflows/console-ci.yml:32,83-111,136-148` shows the current independent checks and build matrix. The working-tree build pipeline at `platform/internal/buildtool/pipeline.go:42-65` composes locked dependency install, frontend type-check and test, asset generation/verification, Go tests and the chosen binary. The current module and frontend lock govern toolchain versions.
- The local issuer, Console and engine fixtures and official Go MCP client satisfy Cloud's normal automated companion verification boundary. The [verification roadmap](../future/go-backend-roadmap.md#verification-across-phases) and the [pack-history acceptance contract](../future/go-backend-roadmap.md#pack-history) assign live companion selection, setup, actual email sign-in and local-file publish/download compatibility to `loomspan-cloud-test-suite` and schedule manual acceptance after all four backend phases. The separate hosted issuer verification criterion is tracked in the PR 2.3.3 artifacts. It is outside this research step and does not change PR 2.3.11's fixture boundary.
- PR 2.3.8's [implementation plan](../plans/PR-2.3.8-invoke-skills-with-files-and-execution-views.md) records a pending Framework dependency decision. The catalog-bearing pin can fail while mapping an optional execution view before returning the original success. A second Invoke could repeat the skill and violate the single-dispatch contract. Closeout cannot count the view-failure acceptance from a Cloud fixture alone while the required underlying behavior remains unresolved.
- `platform/internal/cloudconfig/config.go:18-20` and `platform/deploy/k3s/manifests/backend.yaml:48-61` establish the shared pack, engine trace, manual upload, application log and catalog roots. The [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#handoff) preserves namespace ownership and the caller's root session ID for authorized trace lookup. Phase 4 owns diagnostic subscriptions and rechecks, trace import/lookup, deletion/drain and five-minute physical expiry, including expiry of invocation records alongside preservation of operations history.

## Open Questions

- Which early-ticket acceptance checks and executable names have landed when closeout begins? Source and verification need to be reconciled with the final preceding commits, particularly the in-progress MCP, catalog, Invoke, invocation history and browser paths.
- The status of the exact Framework view-mapping prerequisite and any earlier explicitly deferred checks remains unsettled at this snapshot. Those outcomes can affect what closeout evidence is executable.

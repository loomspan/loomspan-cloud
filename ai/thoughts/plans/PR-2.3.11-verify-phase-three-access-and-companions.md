# Phase 3 Access and Companions Closeout Implementation Plan

## Overview

- Ticket — [PR 2.3.11](../tickets/PR-2.3.11-verify-phase-three-access-and-companions.md)
- Research — [current checkout and evidence](../research/PR-2.3.11-verify-phase-three-access-and-companions.md)
- Outcome — Verify the combined release through the production Full Cloud REST and HTTP MCP entry points, the browser workflows, the integration credential path, and both profile builds.

## Current State

At planning, PRs 2.3.1 and 2.3.2 are committed through `0775c06`. Other worktree changes are in-progress authentication changes and earlier or later pipeline artifacts. They provide context and remain outside this ticket's implementation diff. `platform/internal/cloudbackend/backend.go` registers the committed application REST routes, and `application_operations.go` and `invocation.go` supply their shared operations. The pending `mcp.go` handler registers discovery through the SDK. The committed repo contains SQL/loopback backend fixtures in `database_integration_test.go` and publication/engine fixtures in `reviewed_packs_integration_test.go`. Full Cloud catalog, invocation, management-tool and history tests described below require the corresponding earlier commits.

## Desired End State

The real HTTP MCP inventory matches the [Phase 3 wire contract](../future/phase-3-api.md). Signed users use each interface with its own audience, and Cloud checks membership on each operation. Cross-interface tests demonstrate the Caller workflow and integration isolation using actual application routes and data. A closeout evidence document records those checks, preserves the browser and Phase 4 handoffs, and points to the actual earlier tests and build results that complete the release.

## Scope

### In scope

- Reconcile each required earlier behavior and deferred test against the actual prerequisite commits.
- Extend existing tests for gaps that require the combined release. Fix ticket-scoped integration and build breaks with focused regressions.
- Capture the REST/MCP/browser delivery matrix, local verification outcomes and live-suite handoff in `ai/thoughts/implementation/PR-2.3.11-verify-phase-three-access-and-companions.md`.

### Out of scope

- Live companion setup or execution, actual Supabase email sign-in, and complex integration scenarios assigned to `loomspan-cloud-test-suite`.
- Browser reviewed Publish, Restart, promotion and other future administration UI operations. Browser Invoke is delivered by the V2 playground.
- Phase 4 diagnostics subscriptions, rechecks, trace import/lookup, deletion and physical retention cleanup.

## Active Project Guardrails

None are recorded in [the design lens](../design-lens.md). Apply `AGENTS.md`, `platform/AGENTS.md` and the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces). Preserve prompt and data fidelity, authorization, local test isolation and profile boundaries. The development-stage policy permits fixes in place and fixture updates.

## Impact and Risk Analysis

- A fixture can pass while an endpoint, schema or profile is absent in the shipped composition. Exercise `Backend.Serve` and its HTTP route registration using real loopback HTTP and the official MCP client. Verify both canonical builds and the browser fixtures.
- A shared path wired to the wrong audience, identity or app can appear correct with one test credential. Use an owner, a separately signed Caller with two audience-specific tokens, a control application and a two-key integration. Compare application IDs, engine and receipt counters, timestamps and trusted history fields.
- An integration suite can report green with database/Java cases skipped. Record actual case-level execution using fixture gates and the exact Framework input provenance. Reusing a same-version but different snapshot starter invalidates engine evidence.
- The developer assigned hosted Supabase compatibility to `loomspan-cloud-test-suite` in PR 2.3.3 and authorized the narrow Framework view-mapping fix and Cloud pin update in PR 2.3.8. Before closeout, record the hosted handoff and identify the matching Framework pin and regression evidence in committed artifacts. A Cloud mock returning a null view does not cover mapper failure in Framework.

## Implementation Approach

Extend the first existing production-boundary test that owns each assertion. Add a combined test in the Cloud backend package only when existing cases cannot show the sequence across REST, MCP, storage and engine dispatch. Derive expectations from the normative contract and independently authored test data. Use a single durable check table to reference previous test cases and the actual verification commands/results. Avoid a second tool registry or composite distributed harness.

## Phase 1 — Establish the committed prerequisite baseline

### Changes

- [x] Recheck commits and diffs for PRs 2.3.1–2.3.10, then inspect actual entry points in `platform/internal/cloudbackend/backend.go`, the MCP registry rooted at `mcp.go`, the shared operation files, and `platform/web/src/app/modules.tsx`. Reconcile planned symbols and tests against the final names before executing the focused commands.
- [x] In `ai/thoughts/implementation/PR-2.3.11-verify-phase-three-access-and-companions.md`, create one row per Phase 3 wire operation with REST method/path, MCP name/arguments, minimum role or credential, the browser delivery milestone and direct evidence. Include creation and discovery, access/keys, settings and variables, pack/lifecycle/promotion, documentation, Invoke and both histories. Record any previous ticket's deferred checks and their closure.
- [x] Read the final `platform/framework-inputs.lock`, verify that the exact Git object is present locally, and record that pin for both Go corpus and wrapper provenance. Recover any missing fixture prerequisites using documented build paths and disposable local resources.

### Automated verification

- [x] `go run ./internal/buildtool framework-inputs verify` from `platform/` succeeds with the committed lock.
- [x] From `platform/`, `go test ./internal/cloudbackend -list .` confirms the chosen focused test names match the checkout. Record actual execution separately in Phases 2–3.

### Optional developer checks

None.

## Phase 2 — Prove the public release paths and repair integration gaps

### Changes

- [x] Extend the production HTTP schema check started by PR 2.3.5, planned as `TestCloudMCPApplicationToolSchemasIntegration` in the Cloud MCP integration tests. Compare the complete inventory and each input schema against the [wire tables](../future/phase-3-api.md). Cover all 37 currently specified tools and apply the published download selector rule as a schema assertion where expressed and a runtime call assertion in all cases. Preserve prior pack size and timer tests.
- [x] Add or extend a combined `TestPhaseThreeCallerWorkflowIntegration` in `platform/internal/cloudbackend/phase_three_integration_test.go`. Compose `postgresFixtureSettings`, `postgresIsolate`, `serveFixture`, the reviewed-pack/observation fixture and the local signed issuer and HTTP MCP client. Publish via the fixture's ordinary route before adding a Caller. Compare the returned discovery URL and REST/OpenAPI/MCP responses. Use separate audience tokens for the same verified email, exercise both Invoke routes, then prove the denied Publish 403 and post-revocation 404 leave receipts and dispatch counters unchanged. Check invocation history from the owner for verified email and entry-point interface.
- [x] Extend the PR 2.3.4 integration-key HTTP fixture or use `TestPhaseThreeIntegrationKeyScopeIntegration` in the same closeout test file if needed. Scope probes include the actual docs, HTTP MCP and management paths and another application's REST Invoke. Cover both keys, one successful and one known skill failure, independent timestamps and matching integration issuer across keys. Read invocation history for authenticated integration ID and asserted end-user ID. Capture backend per-request logging and counters around a disabled invocation, using the PR 2.3.9 test when it crosses production routes.
- [x] Retain production operation ownership. If a check exposes a wiring break, repair at its existing interface or shared-service owner, and extend the first regression fixture covering the broken contract.

### Automated verification

- [x] From `platform/`, run the signed PostgreSQL selector in the [closeout evidence](../implementation/PR-2.3.11-verify-phase-three-access-and-companions.md#local-verification). It includes `TestCloudMCPApplicationToolSchemasIntegration`, `TestPhaseThreeCallerWorkflowIntegration`, and the extended `TestPostgresIntegrationInvokeIntegration`.
- [x] `git diff --check` from the root.

### Optional developer checks

None.

### Isolated implementation evidence

The combined tests reuse the existing catalog peer with an optional Invoke handler and mark its pod ready when exercising the invocation path. `TestPhaseThreeCallerWorkflowIntegration` follows the actual discovery URL path through the local HTTP fixture. `TestPostgresIntegrationInvokeIntegration` covers the two-key scenario without adding a second key lifecycle harness. The exact 37-tool inventory uses the SDK's paginated iterator and checks each nested file field and the constrained selectors. The required integrated rerun stays in the verification checklist.

The local Phase 1/2 acceptance fixture generated its Cloud startup configuration without a publishable key and replaced the pod's full environment while adding the issuer CA. The fixture now uses a synthetic publishable key and preserves the rendered local HTTPS public origin alongside the CA. A fixture-only Python invocation of the existing config and manifest renderers passed with fake apply, decode, and Docker boundaries.

## Phase 3 — Reuse earlier evidence, build both profiles and record the handoff

### Changes

- [x] Reuse tests for Manager admission/revocation, scope-aware rotation and unchanged issuer, promotion retry/later restaging, current-generation documentation and disconnect, the 1,000,000-byte disk round trip, each decoded MCP file/count boundary and both view modes. Rerun verified earlier selectors against the final checkout. Reuse PR 2.3.8's production Java multipart regression and its Framework prerequisite evidence. Accept ordinary outcome from the generation that admits the skill, including when a changed shape yields an ordinary invocation error.
- [x] Reuse the browser component and lightweight tests from PRs 2.3.3 and 2.3.10 for named consent, Caller docs, Manager status/staging and tab selection. Run Console-only profile and standalone checks using the canonical build and existing Playwright suite. Reuse history paging/expiry checks from PR 2.3.9.
- [x] Complete the evidence document. Record earlier ticket commit/test references, local commands, pass/fail/skip as observed and genuine external blockers with owning ticket and exact affected checks. Record Phase 4 namespace scoping, publication version and root session ID/trace lookup linkage. Reconcile the existing shared mount roots under `/var/lib/loomspan/` in `platform/deploy/k3s/manifests/backend.yaml` against the runtime paths for `packs`, `engine-traces`, `manual-uploads`, `application-logs` and `catalogs`. Name the five-minute physical expiry handoff for invocation history and preserve operations history.
- [x] Name external-suite scenarios and owners: intended companion selection/setup, actual signed-in and signed-out Supabase email consent, named callback and token exchange, automatic Caller discovery and real invocation, and the same-session local-file transfer after one sign-in with no token copying. Schedule follows the roadmap's cross-phase acceptance. Carry browser administration and V2 programs as separate delivery milestones.

### Automated verification

- [x] `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` from `platform/`, with the toolchain and fixtures in the testing plan. Both canonical commands execute the full Go suite. Use `GOFLAGS=-p=1` for the Windows verification host.
- [x] `npm --prefix web run test:e2e` after canonical asset and binary generation. Verify the Java wrapper and matching pinned artifact through the successful workflow rechecked from PR 2.3.8.
- [x] `git diff --check` from the root. Ensure this ticket's evidence is truthful and all required coverage is accounted for before review.

### Optional developer checks

None. External acceptance remains owned by the named suite.

## Test Strategy

Prioritize focused SQL/HTTP fixtures for permissions, dispatch, schema and timestamp checks. Use earlier browser component, Go and Java suites for precise behavior, then prove final profile composition through canonical builds and existing browser E2E. The [testing plan](PR-2.3.11-verify-phase-three-access-and-companions-testing.md) defines execution and skip boundaries.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Complete MCP contract and equivalent docs | Production registration and shared docs referenced per operation | HTTP schema check and combined Caller docs comparison |
| Caller can discover, document and invoke, with 403 then identical 404 | Existing membership, Invoke, Publish and receipt handlers | Combined REST/MCP sequence with no mutation or dispatch on denial |
| Earlier phase requirements, including 1,000,000-byte pack and Invoke limits/view modes | Prerequisite commit/test links and exact Framework pin | Existing HTTP and Java selectors rerun with fixture gates |
| Browser/profile, history and builds | Delivery/evidence matrix and confirmed binaries | Existing component, Go history, Playwright and canonical build commands |
| Integration-key scope and later browser ownership | Existing target REST Invoke authentication and handoff sections | Both keys, skill failure, cross-interface/target denials, independent last-used checks |

## Risks and Rollback/Recovery

Keep the fixture database, browser outputs and generated engine package local and disposable. When an earlier accepted behavior fails, reproduce it in isolation before updating a fixture or changing shared code. If a required upstream or toolchain input is unavailable, record the exact affected verification and keep that criterion open under the pipeline protocol. Preserve earlier commits and unrelated changes. The orchestrator commits only this completed ticket after independent review.

## References

- [Phase 3 wire API](../future/phase-3-api.md)
- [Phase 3 completion evidence and handoff](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)
- [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#handoff)
- [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases)
- [Platform build and test entry points](../../../platform/README.md)

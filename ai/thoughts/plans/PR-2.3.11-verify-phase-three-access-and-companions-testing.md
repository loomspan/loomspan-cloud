# Phase 3 Access and Companions Closeout Testing Plan

## Change Summary

Verify the completed Full Cloud application surface in the shipped HTTP composition, both browser profiles and the matching Java wrapper. Extend earlier tests where a combined path lacks evidence, and record results in the [implementation plan's closeout evidence document](PR-2.3.11-verify-phase-three-access-and-companions.md).

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| REST and HTTP MCP | Production routes or published argument schemas differ from the wire contract | Real SDK handshake and `tools/list`, selector calls and discovery link followed through REST |
| Auth and shared admission | Language, audience or role differences allow a denied action to mutate a receipt, dispatch or update key metadata | Signed Caller before/after revocation, audience swaps, two provisioned keys, unrelated application, backing state and counters |
| Routing and logging | Disabled request reaches execution or leaves a request entry, or history attributes the wrong principal | Shared Invoke through both transports, history reads, captured Go logger and independent application/engine checks |
| Package and generation | Correct payload or view mode appears to pass with the wrong Framework artifact or a test double that cannot reproduce production behavior | Committed pin, end-to-end HTTP boundaries and prior real Java multipart and Framework mapping evidence |
| Browser and release composition | Component passes with mismatched embedded routes, pairing or auth | Named consent and role-specific component fixtures, standalone Playwright, both canonical builds |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/database_integration_test.go` provides `postgresFixtureSettings`, `postgresIsolate` and `serveFixture`. Supply disposable loopback `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and absolute `LOOMSPAN_TEST_PGPASSWORD_FILE` for a dedicated `loomspan_test_` database with permission to create isolated fixture databases. Use the available approved host path if sandbox loopback prevents the disposable connection. Capture verbose results for required fixtures so a skipped test cannot be treated as a pass.
- `applications_rest_test.go` supplies `newRESTIssuer`; use its signed claim fixture and PR 2.3.3's canonical resource audience helper. `reviewed_packs_integration_test.go` already composes backend routes with loopback engine and controlled Console observations. Use PR 2.3.5's local SDK client and PR 2.3.7's catalog setup when committed. Start tests with fresh applications and temporary roots for logs, catalogs and packs.
- Read each committed prerequisite testing plan and corresponding verification result before choosing selectors. Planned names below reflect this planning baseline and must be matched to the implementation. PR 2.3.8 owns the Framework view-mapping failure check and packaged Java multipart. Use its verified build and classpath with an absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR`, the matching pin and Java 21. Keep its evidence open if the Framework prerequisite is unresolved.
- `platform/go.mod`, `platform/web/package.json` and the canonical build command govern toolchains and locked frontend dependencies. The planned checkout uses Go 1.26.5, Node 24.18.0 and npm 12.0.2. Windows race checks, where reused from applicable earlier plans, use the MSYS2 GCC path and cgo documented in `platform/AGENTS.md`.
- The developer assigned hosted Supabase compatibility to `loomspan-cloud-test-suite` in PR 2.3.3. The Phase 3 fixture checks use an in-process signed issuer and make no calls to external production endpoints.

## Failing Test First

- Name — `TestPhaseThreeCallerWorkflowIntegration`, or an existing test that already follows the same sequence.
- Type — Go HTTP/SQL integration.
- Location — `platform/internal/cloudbackend/phase_three_integration_test.go` if a new case is needed.
- Arrange/act/assert — Publish with signed Owner, grant Caller, obtain Caller discovery via production HTTP MCP, follow the returned documentation URL with the REST-audience token, and compare the MCP document. Repeat the full access and revocation sequence below.
- Expected pre-fix failure — This is integration closeout of already delivered features. A complete prerequisite checkout may pass on the first run. Lack of a preceding release feature yields a route/tool/schema or operation mismatch, which must be attributed to its prerequisite. For an actual integration defect, first isolate and record the failing assertion before repairing it.

## Tests to Add or Update

### 1. `TestCloudMCPApplicationToolSchemasIntegration`

- Type and location — Extend the PR 2.3.5 authenticated Streamable HTTP integration test in `platform/internal/cloudbackend`.
- Proves — Exact application tool name set from all 37 entries in the current wire contract. Independently list names, property types, required and optional fields, array element contracts, nullable timeout override, trace policy values, and all constrained selectors or confirmations that the wire contract defines. Check `list_applications` has no namespace input, `promote_pack` requires both named applications, `invoke_skill` accepts ordinary `arguments` and optional file objects with all four documented properties, and history has optional cursor.
- Inputs and edge cases — Use SDK `ListTools` and collect all pages if a cursor is supplied. Verify both valid download selectors and reject missing/both without side effects. Check that a stale-selection confirmation belongs to Publish's optional fields, and reuse its existing behavioral regression. Empty or unknown namespace handling remains in the existing relevant route tests. Apply schema digest or golden shape only if it is maintained independently of the production registration.

### 2. `TestPhaseThreeCallerWorkflowIntegration`

- Type and location — Go production HTTP/SQL plus local Console and engine, named above.
- Inputs — Owner and Caller, two applications, signed REST/browser audience `authenticated`, signed MCP audience equal to the fixture installation's canonical public /mcp URL, a known published namespace and catalog skill. Bind HTTP to loopback. Assert the discovered absolute URL uses the configured public origin and exact application path. Navigate that returned path through the fixture's local address, or use its established local-only transport mapping.
- Proves — REST and MCP audience swaps reject without lookup or dispatch. Owner grants Caller, both authenticated discovery routes return the shared app and role, actual REST docs are structurally equal to the MCP docs, Invoke succeeds via both interfaces and an owner history read shows the same verified email with distinct REST and MCP values. Fixture MCP client identity can include a name; history omits that name.
- Edge cases — Attempt the same valid REST Publish selection as Caller before and after revocation. Compare the second denial with the response for an absent application using the same input and credentials. Verify 403 then matching 404. Capture real Publish receipt counts and engine dispatch totals immediately before and after both denials. Check both discovery surfaces remove the inaccessible app. Reuse disabled/logging coverage from item 3.

### 3. `TestPhaseThreeIntegrationKeyScopeIntegration` or the prior integration-key fixture

- Type and location — Extend `TestPostgresIntegrationInvokeIntegration` in `platform/internal/cloudbackend/integration_keys_integration_test.go`.
- Inputs — One integration, two active keys, target application and different existing application with an eligible engine. Use signed Owner listing or the existing exact-clock persistence fixture to read both `lastUsedAt` values. Use a controllable test clock if available, or existing storage fixture setup to establish distinguishable starting times and verify actual progression.
- Proves — Successful target authentication with key A and then key B updates only the presented key. The second call can dispatch and return a known skill failure. Both calls use the same stable issuer and verified integration ID and use the supplied end-user ID. Read invocation history through its real management route.
- Edge cases — Use a fresh request at each rejected surface: target docs, production /mcp, representative management route, Invoke on the other application. Auth, role and wrong-target outcomes follow their existing contracts and leave both timestamps and total dispatch count unchanged. Keep earlier key-rotation, audit and secret-handling coverage. With a known eligible engine and an authenticated user, disable requests and send Invoke, verify its disabled contract, unchanged dispatch/application log counts, and no per-request entry in the captured Go logger. Use an isolated logger to exclude unrelated startup or background messages from that assertion. Test through existing PR 2.3.9 coverage if it meets the same conditions.

### 4. Earlier ticket evidence and released profiles

- Non-owner Manager admission and revocation — `TestPostgresApplicationMembershipLifecycleIntegration` and `TestPostgresApplicationMembershipAdmissionIntegration` in `application_memberships_integration_test.go`. Keep `TestPostgresInvokeSkillRolesIntegration` in the final run.
- Rotation and audited key lifecycle — Reuse PR 2.3.4's focused integration cases, with stable issuer proven at dispatch. Item 3 adds finished-surface exclusions and history if absent.
- Pack lifecycle and transfer — Reuse PR 2.3.5's production HTTP cases including the exact 1,000,000-byte disk round trip and queued Publish timing. Reuse PR 2.3.6's cross-interface promotion retry and later restaging, with final source bytes, receipts and serving state.
- Catalog and Invoke — Reuse PR 2.3.7's observation, generation change and offline cache checks. Reuse PR 2.3.8's test groups for JSON/multipart, exact decoded length and count, controls and response views, and Java end-to-end multipart. Confirm each MCP size case goes through actual Full Cloud HTTP. A publish between input preparation and admission can change the shape. Verify the normal outcome from the admitting generation in the existing test without adding a generation equality condition.
- History — Reuse PR 2.3.9's Manager pagination, expiry, denied access, booking of one record before dispatch and disabled request checks. Item 2 and item 3 close remaining cross-interface attribution gaps.
- Browser — Reuse PR 2.3.3's named consent and profile component tests and PR 2.3.10's Caller docs, two independent tabs and Manager status/staging/validation/reconnect tests. Check Console-only shell, pairing and MCP settings using the Playwright suite. Verify both canonical builds embed the expected profiles and route assets.

## Safe Verification Commands

- From `platform/`: `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework`, then `go run ./internal/buildtool framework-inputs verify`. Read the committed lock and use a local object containing exactly that pin.
- Identify named Go cases from the actual prerequisite commits: `go test ./internal/cloudbackend -list .`. Run the combined tests and all reconciled earlier selectors with disposable PostgreSQL. The focused combined command is `go test -p=1 ./internal/cloudbackend -run '^(TestCloudMCPApplicationToolSchemasIntegration|TestPhaseThreeCallerWorkflowIntegration|TestPostgresIntegrationInvokeIntegration|TestPostgresInvocationHistoryIntegration|TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration)$' -count=1 -v`. Include the actual PR 2.3.5 disk transfer and PR 2.3.8 HTTP limit selectors in the result log.
- Verify the chosen Java artifact through the original pinned wrapper build command in the successful PR 2.3.8 evidence. Use the matching exact-source reactor or repository's documented pinned build. Run wrapper tests and package the current engine with that pin. With the packaged artifact and disposable PostgreSQL set, from `platform/` run `go test ./internal/cloudbackend -run 'TestInvoke(RealJava|MultipartRealJava)Integration' -count=1 -v`, or the reconciled exact selectors from the prerequisite.
- Run `go test -p=3 ./... -count=1` from `platform/` with the required fixture gates. Keep unrelated explicitly extended fixture modes unset unless exercised by an earlier required check. Run affected browser components with `npm --prefix web test -- src/app src/cloud` after reconciling the actual Phase 3 test paths.
- Run `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud` from `platform/`. These include the locked frontend install, type-check, unit suite and built asset verification. Run `node web/node_modules/@playwright/test/cli.js install chromium` only if the locked Chromium is missing, then `npm --prefix web run test:e2e`. Provision missing non-production toolchain dependencies through the repository's documented mechanisms when authorized. A genuine external blocker has its exact command and effect recorded.
- Run `git diff --check` at the repository root. Record actual commands, outcomes and executed fixture tests, including any skipped or repeated commands and why.

## Optional Developer Checks

None. The closeout evidence names the external suite and its cross-phase schedule without reporting its live scenarios as run. Required local verification remains distinct from the PR 2.3.3 hosted decision.

## Exit Criteria

- [x] Prerequisite commits, fixture definitions and Framework pin match the tests executed.
- [x] Real HTTP schema, selector, docs and Caller workflow checks cover the final wire contract. Denials leave receipts and dispatch state unchanged.
- [x] Integration scope and last-use checks prove the finished auth boundaries, and history/disabled logging assertions cross production routes.
- [x] Every required earlier evidence row has executable proof from the final checkout or an explicitly documented unresolved external prerequisite. No skipped required assertion is reported as passed.
- [x] Both canonical profile builds and affected browser, Go and engine suites are accounted for. Release composition and receipt/session filesystem handoffs are preserved.
- [x] Deferred live scenarios and browser administration/V2 and Phase 4 ownership appear in the handoff. Routine checks use local disposable fixtures.

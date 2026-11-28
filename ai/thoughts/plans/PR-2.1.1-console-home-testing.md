# Console home testing plan

## Change Summary

Cloud takes over the tracked Console module, its local diagnostics and native packages. One Framework commit supplies the root POM version and both producer-owned fixture corpora. Standalone retains the existing browser, REST, MCP, and engine trust boundaries. Full Cloud composes the shared Go engine client in a separate entry point that exposes no standalone endpoints. The implementation plan is `ai/thoughts/plans/PR-2.1.1-console-home.md`. The design lens records no active guardrails. Preserve the module's diagnostic data fidelity rules.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Provenance | Same SNAPSHOT string could conceal mixed POM/corpus revisions or an older starter. Checkout conversion could change fixture bytes. | Local exact-object materialization and independent path/hash comparison. Real smoke compiles pinned Framework source directly. |
| Clean build | Source verification might still depend on a sibling checkout, module imports, old linker symbols, or generated assets. | Isolated Cloud source snapshot, canonical build, exact binary/asset version, full Go/frontend checks and separate full-cloud build. |
| Standalone access | Moved handlers could mix credential realms or bypass loopback and TLS validation. | Existing paired browser/REST, local MCP and outbound Go security regression tests, then built-binary browser smoke. |
| Profile wiring | Standalone links could diverge from routes or Full Cloud could initialize the standalone access realm. | Module registration test and handler/composition boundary test with shared proxy reference and route absence. |
| Package and CI | Wrong platform contents, lost workflow checks, or release publication during the move. | Native package and smoke, workflow declaration tests, inventory of existing producer and legacy release steps. |

## Existing Coverage and Environment Constraints

- `internal/applicationclient/client_test.go` has exact fixture compatibility, upstream API key, CA, hostname, redirect and transport cases. `internal/console/observability_integration_test.go` covers fixture bytes and bad target version through the composition. `internal/browserapi/security_integration_test.go`, `internal/webhost/host_test.go` and `internal/mcpadapter/server_test.go` exercise pairing, loopback, local REST, MCP and credential separation.
- The locked web graph supplies Vitest coverage, React router tests and Playwright Chromium. The unmodified `web/e2e/target-context.spec.ts` behavior uses a test double. `web/e2e/portable-trace-import.spec.ts` consumes a real trace fixture for browser rendering. Keep both tests. A provider-free Spring Boot smoke supplies the actual Java-to-Go endpoint, artifact, and UI integration check.
- Required versions are Go 1.26.5, Node 24.18.0, npm 12.0.2. The research checkout has a cached exact Go toolchain available via `GOTOOLCHAIN=go1.26.5` and cached Chromium. Installed Node seen by research was 24.22.1. Locate or provision the exact Node executable on PATH before canonical verification and check all three reported versions. Use npm and Playwright caches where possible. The existing file byte equality tests depend on raw fixture bytes. Windows race coverage requires a cgo compiler.
- The isolated Java smoke uses Java 21, Maven and the pinned Framework JSLT dependency. Reuse the existing pinning procedure from Framework `ai/scripts/install-jslt.ps1` if its prerequisite is missing. Use the local Maven dependency cache where available. The test builds the pinned source as its own Maven project, so the old installed `loomspan-spring-boot-starter` SNAPSHOT cannot substitute for it. Run tests against loopback with temporary profiles and generated test credentials. Native package verification runs on the host matching that package.

## Failing Test First

- **Name** — Clean Cloud standalone build and pinned inputs
- **Type** — Build acceptance smoke
- **Location** — `loomspan-console/internal/buildtool/frameworkinputs_test.go` for the input behavior and an isolated Cloud checkout for the end-to-end command
- **Arrange, act, assert** — Copy the Cloud source snapshot to a new scratch directory with no adjacent Framework checkout. Run the pin verifier, then canonical build with separately materialized inputs and assert the standalone executable reports `1.0.0-beta.10-SNAPSHOT`. Run the same fixture verification against a synthetic local repo with a distinct unpushed commit and a newer HEAD. Compare exported bytes only to the recorded commit.
- **Expected pre-fix failure** — The initial Cloud checkout has no `loomspan-console` build home or pin verification. When exercising the first focused test after import, the old `buildtool` resolves the Cloud root `pom.xml` and fails before the frontend build.

## Tests to Add or Update

### 1. `TestFrameworkInputsMaterializePinnedCommit` and `TestFrameworkInputsRejectMixedSet`

- **Type** — Git-backed Go test and local clean-source acceptance check.
- **Location** — `loomspan-console/internal/buildtool/frameworkinputs_test.go` and existing `productversion_test.go`.
- **Proves** — The archive comes from the specified local commit, even if another commit is checked out, with both corpus trees and the direct root POM. Verification recognizes missing directories/files, extra members, changed bytes, redirected paths, or a POM from another input set. A failed refresh retains the previous valid set. The version parser continues to distinguish the direct project version from parent and dependencies.
- **Inputs and isolation** — Use a temp Git repo with two commits, mixed newline bytes, and small synthetic corpora. Include an unpublished local pin with no remote and an unavailable object case. Verify the real staged inputs independently against the full pinned Git archive and record counts `206` and `25` and the POM's bytes. Test clean source using a fresh scratch copy of existing tracked and explicitly included ticket files without caches, generated assets, or a sibling source tree. Pass the external local Git object store only to the materializer. Start the executable from a separate temporary directory without the inputs to establish runtime independence.

### 2. Console-only navigation and route registration

- **Type** — Vitest/router integration and Playwright regression.
- **Location** — new or adjacent `loomspan-console/web/src/app/routes.test.tsx` and existing `web/e2e/shell.spec.ts`.
- **Proves** — Every visible link targets an enabled module route. Existing group labels, order, diagnostics URLs, and unknown-route behavior remain usable. Narrow a test module selection and observe both the omitted navigation and route together. Console-only renders no management link, section or placeholder. Confirm that a Cloud management deep link reaches the existing not-found page.
- **Inputs and isolation** — Reuse memory router and existing paired session/provider doubles. In Playwright pair the actual built Console and assert the visible shell reports the pinned version and serves verified hashed assets.

### 3. `TestFullCloudWiresSharedProxyWithoutStandaloneRoutes`

- **Type** — Go in-process composition test and binary build check.
- **Location** — `loomspan-console/internal/cloudbackend/backend_test.go` and `cmd/loomspan-cloud/main.go`.
- **Proves** — The Cloud operation handler, placement controller and router share the same proxy where they need observation. The proxy constructs the moved `applicationclient.Client` using the linked version and network policy. The Full Cloud handler serves `404` for `/`, `/mcp`, `/api/console/v1/bootstrap`, `/api/console/v1/pairing/exchange`, and a representative protected diagnostics endpoint. Use the standalone route methods for these checks. Startup can compose and cancel without listeners, Console profile paths or credential files.
- **Inputs and isolation** — Build the Cloud binary separately. Use `httptest.ResponseRecorder` for Cloud handler assertions and the existing local transport test pattern if exercising the proxy constructor. Confirm entry-point dependency closure contains the shared client and no standalone host composition with `go list -deps ./cmd/loomspan-cloud`.

### 4. Exact version, client security and standalone local regression

- **Type** — Existing Go unit and integration tests with migrated fixture paths.
- **Location** — `loomspan-console/internal/applicationclient/client_test.go`, `internal/console/observability_integration_test.go`, `internal/browserapi/security_integration_test.go`, `internal/mcpadapter/server_test.go`, `internal/webhost/host_test.go`, and `internal/mcpcredential` tests.
- **Proves** — `TestClientConsumesCommittedInstanceFixtureOnlyAfterExactCompatibility` and `TestScopeOpenArtifactRejectsIncompatibleTarget` enforce both version branches. `TestScopeOpenArtifactStreamsJavaProducedFixtureBytesThroughCompositionRoot` checks the producer corpus through the actual Go path. `TestTransportUsesOptionalCustomCAWithoutWeakeningVerification` exercises trusted success, missing CA rejection and wrong hostname rejection. `TestHostRejectsNonLoopbackAddress`, browser pairing and MCP runtime tests retain each trust realm. Existing tests cover independent missing and wrong credentials and required browser request controls. Run the separate locked SDK conformance command for MCP.
- **Inputs and isolation** — Only temp profiles, local HTTP/TLS test servers, synthetic credentials, and real pinned producer fixtures. Preserve exact fixture content, HTTP warning and deliberate version mismatches.

### 5. Known run served by the pinned Framework JVM

- **Type** — Local two-process browser end-to-end test.
- **Location** — `loomspan-console/web/e2e/framework-target.spec.ts`, `web/e2e/fixtures/framework/ConsoleKnownRunSmokeTest.java`, and `scripts/verify-framework-target.ps1`.
- **Proves** — Build and start the moved executable with temporary profile, workspace and `127.0.0.1:0`. Pair Chromium, enter the local JVM address and its synthetic Framework application key, connect and assert `COMPATIBLE` and `ESTABLISHED`. Find and open trace `trace-single-attempt-success` / session `session-single-attempt-success` in `default` and assert a stable run detail drawn from the completed artifact. Validate that a request without the target key is rejected before a successful authenticated connection. Close the browser, Go process and Java context on completion or failure.
- **Inputs and isolation** — Use Framework commit `4046cbcf5fb00df8967381706585336221b0aefc`, its source and test configuration in a temporary tree, and the unmodified pinned `single-attempt-success.ndjson`. Seed its catalog via the real activation runtime with the artifact’s exact completion timestamp. The real catalog assigns the current publication time. No provider calls or configured target. Use a process-level timeout and loopback binding for both processes. Normal browser regression runs independently of the JVM smoke. The explicit smoke command fails when its required target environment is absent.

### 6. Console workflow and native package verification

- **Type** — Existing and updated Go declaration tests, workflow inspection, local package/boot smoke.
- **Location** — `loomspan-console/internal/buildtool/projectdeclarations_test.go` and existing package/smoke tests, `.github/workflows/console-ci.yml`, `.github/workflows/console-release.yml`, and `ai/thoughts/implementation/PR-2.1.1-console-home.md`.
- **Proves** — CI preserves its affected race, official skill, native MCP, protocol conformance, browser and Playwright diagnostics jobs. The package workflow remains read-only and manually dispatched. Each supported platform has its original package and checksums; the native Windows ZIP on this host smokes with its pinned release, asset manifest, runtime docs, license, tool skill and pairing bootstrap. Hosted macOS verifies its DMG and native ad-hoc package. Hosted aggregate verifies the names and checksums from each runner. The workflow and handoff account for Framework-owned tests, scripts, legacy signing/publication triggers and cutover consumers.
- **Inputs and isolation** — Use local artifacts and test profiles. Validate platform-conditional steps and expected checksums. No GitHub run, tag, package/release publication, signing credentials, notarization, reconciliation or deployment is invoked in the local pipeline.

## Safe Verification Commands

Run from `loomspan-console/` unless the working directory is specified. Repeat the canonical build in the isolated Cloud snapshot described above. Use `--source` with the full local Framework repository path when testing the isolated copy. Run the package/smoke commands on the current host with its expected native artifact name.

- **Inputs** — `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool framework-inputs version`.
- **Focused Go** — `go test ./internal/buildtool -run 'TestFrameworkInputs|TestReadProductVersion|TestConsoleWorkflows'` and `go test ./internal/cloudbackend ./internal/applicationclient ./internal/console ./internal/browserapi ./internal/webhost ./internal/mcpcredential ./internal/mcpadapter`.
- **Focused browser** — `npm exec -- vitest run src/app/routes.test.tsx` from `web/`, and after canonical build, `npm --prefix web run test:e2e -- shell.spec.ts portable-trace-import.spec.ts target-context.spec.ts` from the module. Use `npx playwright install chromium` from `web/` if the locked browser is absent.
- **Full safe Console suite** — `go run ./internal/buildtool verify`, `go run ./internal/buildtool build`, `npm --prefix web run test:e2e`, and `go run ./internal/buildtool mcp-conformance`. The canonical verify/build commands both include `go test ./...`, frontend type checks/coverage and asset verification.
- **Pinned skill** — `uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console` with the source workflow's Python 3.13 and uv 0.11.7.
- **Race coverage** — `go test -race ./internal/agentskills ./internal/agenteval ./internal/buildtool` with `CGO_ENABLED=1` and `C:\msys64\mingw64\bin` on PATH when using the available Windows cgo compiler. Hosted native/race jobs are verified after push if unavailable locally.
- **Known run** — `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework` after `build`, with the locked browser available.
- **Full Cloud** — `go run ./internal/buildtool build-cloud` and `go list -deps ./cmd/loomspan-cloud`.
- **Windows package** — `go run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT`, then `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip`. For macOS/Linux, use the matching documented `tar.gz` names and run `hdiutil verify` on the macOS DMG. Each platform checks matching individual SHA-256 sidecars.
- **Final scope** — `git diff --check`, `git status --short` in Cloud and `git -C ../../loomspan-framework status --short` from the module. Verify the original Framework source, workflow and producer test paths are still present at the pin.

## Optional Developer Checks

- After push, inspect the hosted jobs, including pin acquisition/read access, other native runners and package checksums. Record which hosted runs await push. The local pipeline must verify the real native package on the current host and the workflow declarations.
- A developer may additionally use an approved non-production HTTPS Framework endpoint. Local Go TLS and real JVM smoke supply the required automated evidence. Cross-profile visual comparison begins when authorized Cloud diagnostics exist.

## Exit Criteria

- [x] The clean Cloud build gate demonstrates missing behavior at baseline, and focused migration tests report the expected rejection cases after implementation.
- [x] The complete pin input set matches raw Git bytes; the POM, Console fixtures and variable fixtures all come from `4046cbcf5fb00df8967381706585336221b0aefc` and have documented locations and refresh procedure.
- [x] Canonical builds and safe suites pass in Cloud with exact toolchains. The standalone and Full Cloud commands build from Cloud. Standalone reports the unchanged version and serves embedded UI in a clean-source build without the old Console source tree.
- [x] Browser pairing, REST, MCP, loopback and transport credentials are exercised. A real local pinned Framework target serves the known run to the built browser UI. Full Cloud registration does not expose standalone routes, and Console-only nav has no Cloud management entries.
- [x] Host-native package and smoke pass. Documentation accounts for both old workflows and Framework producer/cutover consumers. Hosted pending work and any allowed carried check are recorded with the ticket's required evidence and receiving ticket.
- [x] Verification uses temporary local fixtures and processes. Release publication, deployment and explicitly optional developer observations remain outside the routine local gates.

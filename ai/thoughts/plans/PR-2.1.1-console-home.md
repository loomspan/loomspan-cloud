# Console home implementation plan

## Overview

- Ticket — `ai/thoughts/tickets/PR-2.1.1-console-home.md`
- Research — `ai/thoughts/research/PR-2.1.1-console-home.md`
- Outcome — Cloud builds, verifies, and packages the existing standalone Console. A developer can pair a browser and inspect a known Framework run. The Full Cloud entry point composes the same engine client in its own process and trust boundary.

## Current State

Cloud `main` was clean at triage and now contains the untracked pipeline research artifact. Framework `main` remains clean at `4046cbcf5fb00df8967381706585336221b0aefc`. Its root POM declares `1.0.0-beta.10-SNAPSHOT`, and its public `SkillTemplate.invoke` returns `SkillInvocationResult`. The same commit contains Console subtree `8e4a964054b08fe605830b607149c018d35154e1`, Console corpus tree `29a1ea2d8a3a6fdb1974fa4f4e14fc0f24cc6000`, and variable corpus tree `29c5caed40e01843b289941d70a3d94c73f76fd0`. Cloud has Java `execution-engine/` and no Go or Console build home yet.

Framework's `loomspan-console/internal/buildtool` reads the parent POM and root license. Its Go tests, agent-evaluation harness, and browser tests reach the Framework root fixture corpus through relative paths. `cmd/loomspan-console` calls `internal/console.Run`, which composes local profile and workspace, browser pairing, exact MCP route credentials, and an outbound Framework client. `internal/applicationclient.Client.decodeInstance` enforces exact compatibility. `web/src/app/routes.tsx` and `App.tsx` currently list routes and navigation independently. Framework's buildtool and Playwright use a built executable and capture important local behavior. The current target E2E is a Node double. The Framework Java artifact integration test exercises the real controller with a seeded trace.

## Desired End State

- Cloud's `loomspan-console/` is the Go module and contains both command entry points. Canonical standalone verification, build and native packaging resolve their assets in Cloud and use the same POM version and fixture inputs from the recorded Framework commit.
- Console-only preserves the existing diagnostic routes, navigation, local security, and target compatibility. It supports authenticated HTTPS with certificate and hostname verification and retains the existing warning on HTTP targets. A paired browser inspects the pinned `single-attempt-success.ndjson` run served by a real local Framework JVM.
- Full Cloud builds with the shared `applicationclient` and an in-process component graph. Its handler registers zero standalone routes and startup opens zero standalone listeners or profiles. Deployable startup arrives in PR 2.1.2. Authorized Cloud operation modules are added by their owning tickets.
- The migration handoff records the source, pin, both corpora, commands and evidence, workflow ownership, and Framework cutover inventory. The traceability table covers the six acceptance criteria.

## Scope

### In scope

- Cloud import, fixture materialization and verification, linked version, standalone profile registration, and Full Cloud composition.
- Console CI, nonpublishing native package verification, real local target smoke, and migration handoff.

### Out of scope

- Framework source or workflow retirement, producer corpus changes, and remote pushes or releases.
- Cloud listener deployment, readiness, mTLS discovery, authentication, namespace authorization, new diagnostics, publication, and invocation.

## Active Project Guardrails

- None recorded in `ai/thoughts/design-lens.md`.
- Preserve the migrated module's `AGENTS.md` instructions on diagnostic data fidelity, exact compatibility, and avoiding compatibility shims.

## Impact and Risk Analysis

- The existing SNAPSHOT coordinate also identifies older Framework source. Derive the Go/asset version from the pinned POM, and compile the real smoke target directly from the pinned source in an isolated temporary tree. An installed starter with the same coordinate provides no provenance.
- Windows checkout conversion can alter corpus bytes. Materialize raw Git archive bytes. Compare full relative paths and bytes through the lock, including both corpora and the POM. A single ignored input root gives all three inputs one refresh boundary.
- A copied Framework workflow could publish on a version tag or run both repositories' checks. Keep the Console package workflow read-only and manually dispatched, and let each repository own its checks.
- Calling standalone startup from Full Cloud would create browser, MCP, profile and target state outside the Cloud authorization model. Compose the transport only and use in-process dependency sharing for the Cloud components. Keep access selection at the two entry points and route/nav registration at the browser profile composition.

## Implementation Approach

Preserve the module subtree layout and adopt `github.com/loomspan/loomspan-cloud/loomspan-console` as its module and import path. The two Go commands share module-internal packages. Separate executable roots make profile access explicit and leave the standalone CLI and browser workflow intact. Cloud's proxy uses `applicationclient.New` directly with the linked release version and a supplied network policy. Standalone continues to own its selected target, application credential lifecycle, and UI session. An empty Cloud API handler is available for later registration without binding a socket at this checkpoint. Give the placement controller and router the same proxy reference; add their first behavior in their owning tickets.

Use one tracked `loomspan-console/framework-inputs.lock` for the 40-character Framework commit and SHA-256 hashes of the root POM and all corpus files, with sorted slash-separated paths generated from raw archive bytes. Materialize all inputs under the ignored Cloud-root `.framework-inputs/` and verify hashes and exact membership without a Framework checkout. The build checks the inputs and reads `.framework-inputs/pom.xml` using the existing direct-version parser. A developer can supply a local source object store before pushing, and CI can obtain the same commit into a temporary bare repository. Keep the version itself out of any independent build-version declaration. Preserve fixture fields and deliberate mismatch vectors. Use the pinned POM or corpus to derive expected versions where a test currently hardcodes the running release. The Console skill's existing release metadata is a checked packaging input and stays coordinated with that version.

## Phase 1: Import the Console and establish pinned inputs

### Changes

- [x] `loomspan-console/` — import the tracked subtree of Framework commit `4046cbcf5fb00df8967381706585336221b0aefc` through `git archive`. Retain Go, UI, module-owned fixtures, runtime docs, tests and package assets. Record the source revision and inventory changes made for Cloud. Update `go.mod`, internal imports and `internal/buildtool/runner.go`'s `-X` symbol to the Cloud module path.
- [x] `.gitignore`, `.gitattributes`, `LICENSE` — adapt only the Console output exclusions, ignore the materialized input/scratch root, preserve the embed placeholder and applicable Framework line-ending rules, and copy the canonical Apache-2.0 license byte-for-byte for the packaged license check.
- [x] `loomspan-console/framework-inputs.lock`, `loomspan-console/internal/buildtool/frameworkinputs.go` and `frameworkinputs_test.go` — add `framework-inputs materialize --source <git-repo>`, `framework-inputs verify`, and `framework-inputs version`. Resolve the lock's exact commit and archive only `pom.xml`, `loomspan-console-fixtures/`, and `loomspan-variable-fixtures/`. Extract into owned staging, accept regular files/directories within that tree, compare exact paths and hashes, and replace the managed input directory only after validation. Preserve valid previous inputs on a rejected refresh. Use Git argv and raw streams so Windows line endings stay byte-identical. Document the procedure to regenerate the lock from a chosen commit and review all three inputs together.
- [x] `loomspan-console/internal/buildtool/{main,paths,productversion}.go` — resolve Cloud's lock and `.framework-inputs` from the module, run verification before consuming source inputs for `verify`, `build`, `package`, `smoke`, and `build-cloud`, and expose the canonical POM version through `framework-inputs version` for workflow assertions. Existing `--expected-version` remains an assertion. `internal/agenteval/server.go` and the Go fixture references under `internal/{applicationclient,browserapi,console,mcpadapter,observability,traceanalysis}` point to `.framework-inputs/loomspan-console-fixtures`.
- [x] `loomspan-console/web/e2e/{shell,target-context,portable-trace-import}.spec.ts` and `web/src/observability/TracePlans.test.tsx` — update root paths for the POM and corpus. Find remaining consumers with `rg 'loomspan-console-fixtures|loomspan-variable-fixtures|pom\.xml|loomspan-framework/loomspan-console' loomspan-console .github` and preserve legitimate provenance, target labels and cross-project docs. The linker, the asset manifest and the target compatibility check all use the same version input.

### Automated verification

- [x] From `loomspan-console/`, `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool framework-inputs version` report the pin, validate the full 206- and 25-file corpora plus POM, and return `1.0.0-beta.10-SNAPSHOT` respectively.
- [x] `go test ./internal/buildtool -run 'TestFrameworkInputs|TestReadProductVersion'` proves exact-commit materialization and fail-closed behavior for missing, changed, or mixed inputs. Run the acceptance build from an isolated tracked Cloud snapshot with no Framework Console checkout beside it.

### Optional developer checks

- None.

## Phase 2: Register profile access and compose Full Cloud

### Changes

- [x] `loomspan-console/web/src/app/{routes.tsx,App.tsx,modules.tsx}` and adjacent app tests — choose Console-only's modules once when composing its router. Have each module declare route elements together with its top-level navigation items and optional section label. Flatten enabled modules into children and pass those selections to the shell. Preserve order, headings, nested trace detail/import URLs, settings, pairing wrapper, and accessibility. Render section labels only for groups with enabled navigation. Keep standalone presentation/providers in the standalone shell and the diagnostic view components available for future Cloud adapters.
- [x] `loomspan-console/cmd/loomspan-console/main.go`, `internal/console/service.go` — keep the standalone root responsible for `console.Run`, browser pairing, local REST and MCP, and loopback. Use the existing `applicationclient.New` path, preserving exact-match behavior, refused TLS certificates, separate credentials, workspace ownership and explicit HTTP warning.
- [x] `loomspan-console/cmd/loomspan-cloud/main.go`, `internal/cloudbackend/backend.go`, `internal/cloudbackend/backend_test.go` — add a Full Cloud composition root and a constructor that wires the Cloud operation handler, Console proxy with shared `applicationclient.New`, and placement controller/router with the same proxy. The startup boundary can wait for process cancellation and expose the handler in-process for PR 2.1.2. Keep the Cloud registration empty at this checkpoint. Prove that composition starts without a Console profile, webhost, paired browser handler or local MCP adapter. Keep observation, placement, routing and Cloud authorization behavior in the later tickets.
- [x] `loomspan-console/internal/buildtool/{main,runner}.go` — add `build-cloud` to link `cmd/loomspan-cloud` with the pinned version using the maintained release linker symbol. The checkpoint Cloud command needs Go and pinned source inputs. Its handler serves no browser assets at this stage.

### Automated verification

- [x] `go test ./internal/cloudbackend ./internal/webhost ./internal/browserapi ./internal/mcpcredential ./internal/mcpadapter ./internal/applicationclient ./internal/console` verifies Cloud composition and migrated standalone boundaries, exact versions and certificate checks.
- [x] `go run ./internal/buildtool build-cloud` builds the Full Cloud command. Go tests exercise its handler with `httptest` and get `404` for `/mcp`, pairing/bootstrap, and a local diagnostic route. Standalone route/nav tests preserve accessible labels and assert there are no Cloud management paths or sections.

### Optional developer checks

- Comparing the same trace in both profiles becomes applicable once authorized Cloud diagnostic routes land in Phase 4. Standalone browser smoke remains required here.

## Phase 3: Port build, workflow and package verification

### Changes

- [x] `.github/workflows/console-ci.yml` — port affected race, the official Console skill validator, native local MCP/buildtool checks, locked MCP conformance, and canonical build/Playwright jobs. Use pinned actions, exact toolchains, Cloud working directories and nonpersisted read access for the Framework pin in jobs that need corpora. Fetch the pinned commit to a temporary Git object store using the same lock, then run the local materializer. If the source is private, use a narrowly scoped repo read credential on trusted workflow events and record the hosted prerequisite. Keep closed forks or missing credentials explicit. Use the canonical `build` for E2E and preserve failure evidence upload. Java corpus and Framework skill/version steps stay documented on the Framework side.
- [x] `.github/workflows/console-release.yml` — port migration package verification with manual dispatch and `contents: read`. The three native hosts build/extract/smoke supported packages, verify sidecars and macOS DMG, and feed only checksum evidence to exact-name and combined `SHA256SUMS` validation. Keep package binaries on the runners. Record old Apple signing/notary configuration and tag/publish/aggregate distribution steps in the handoff for release cutover. Use the no-secret ad-hoc macOS verification path during migration.
- [x] `loomspan-console/internal/buildtool/projectdeclarations_test.go` — retain applicable toolchain, license, skill contract, action pin, platform matrix and packaging assertions. Move copied Framework documentation/skill/version assertions into the cutover inventory, where their existing runnable Framework copies are identified. Update workflow assertions to require the new exact-pin acquisition, read-only permissions and absence of a publishing path.
- [x] `loomspan-console/web/e2e/framework-target.spec.ts`, `loomspan-console/web/e2e/fixtures/framework/ConsoleKnownRunSmokeTest.java`, `loomspan-console/scripts/verify-framework-target.ps1` — automate a provider-free browser smoke. Archive the pinned Java source into temporary storage and insert the Cloud-owned smoke harness only there. Run `mvn -Dtest=ConsoleKnownRunSmokeTest test` against that source with JDK 21. Use the existing `ObservabilityArtifactIntegrationTest` pattern to start Spring on `127.0.0.1:0`, require a synthetic Framework observability key, and publish the pinned fixture under its recorded identity with the exact completion timestamp from the artifact. The real catalog assigns a fresh publication time. While the Java process serves, invoke the locked Playwright CLI through Node with `web/` as its working directory. The browser pairs, connects with the test key, sees a compatible target, opens the known run, and verifies detail from the original artifact. Cleanup closes both processes and their temporary profiles/trees on success or failure. Keep fake-target E2E and Go TLS checks as independent regression coverage.
- [x] `loomspan-console/README.md`, `ai/thoughts/implementation/PR-2.1.1-console-home.md` — document prerequisites, exact commands, workflows, full verification evidence, the source pin and both corpus locations, local pre-push and hosted paths, ownership and cutover inventory. Identify Framework producer tests and remaining consumers in `scripts/loomspan_version.py`, its script tests, and `.github/workflows/publish.yml` with the exact Console dependencies still present. Hand off the command/composition, pinned source and known run to PRs 2.1.2, 2.1.3 and 2.1.7, and `.framework-inputs/loomspan-variable-fixtures/` to PR 2.1.5. Use the ticket's Pipeline notes procedure for a qualifying carried check.

### Automated verification

- [x] `go run ./internal/buildtool verify`, `go run ./internal/buildtool build`, and `npm --prefix web run test:e2e` pass in the moved module. `go run ./internal/buildtool mcp-conformance` and the official pinned skill validator pass in Cloud. The running binary and Playwright shell show `1.0.0-beta.10-SNAPSHOT`.
- [x] `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework` passes after the Console build. An exact local pin and real JVM are required for this check.
- [x] On Windows amd64, `go run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` produces the real ZIP and checksum, and `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip` validates their contents and startup. Hosted Linux and macOS native runs and aggregate evidence await developer push and manual dispatch.

### Optional developer checks

- Direct the same standalone binary at a developer-designated non-production HTTPS Framework target if an approved endpoint and test credentials are available. Default automation uses local test processes and test certificates.

## Test Strategy

Reuse existing applicationclient, browserapi, MCP, profile, webhost, fixture parity, replay and browser tests. Add focused regression coverage for the lock, module selection and Full Cloud composition. Use real browser and Java processes for the one existing-run acceptance path. Use host-native package verification and workflow policy checks for the migration. The testing plan names the specific tests, setup and exit criteria.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Clean Cloud checkout, verified fixture directories and pinned POM version | Lock, materializer, pointed consumers, retained producer paths | Isolated Cloud snapshot, full path/hash proof, representative Go/browser checks and linked executable version |
| Both source workflows accounted for, Cloud checks and native package verified | CI and package workflows, migration ownership and cutover table | Workflow declaration tests, canonical verification, MCP, native package/smoke; hosted evidence pending push |
| Exact unchanged compatibility version | Pinned POM through linker and asset manifest to `applicationclient` | Fixture match, mismatch rejection, shell version and real Framework probe |
| Standalone binary and UI build in Cloud | Moved module, lock, buildtool and tracked embed placeholder | Canonical clean build, frontend coverage and E2E |
| Known run in browser and preserved standalone trust | `console.Run`, existing local adapters and real-JVM smoke harness | Real Java browser smoke, existing pairing/MCP, localhost and trust-root/hostname tests |
| One Full Cloud composition and no standalone/Cloud route crossover | `cmd/loomspan-cloud`, `internal/cloudbackend`, Console-only module registration | Cloud build, handler route absence, shared proxy test and standalone nav/deep-link tests |

## Risks and Rollback/Recovery

- A failed materialization gives the missing path, unexpected member or hash mismatch and leaves the tracked lock and previous verified input set intact. The Windows directory swap retries transient permission failures while it holds the refresh reservation. Retry with the exact local object. A deliberate pin refresh updates the lock's complete input set in one reviewed change.
- Exact Node and package caches may need provisioning. Keep exact Go/Node/npm gates. Record actual failures and recover using the pinned versions, then repeat tests. Do not substitute an arbitrary matching SNAPSHOT jar for pinned Java source.
- Both legacy Framework workflows and the old module stay available during Cloud verification. A Cloud-side rollback can revert the local migration commit without altering Framework history or triggering release publication.

## References

- `ai/thoughts/tickets/PR-2.1.1-console-home.md`, `ai/thoughts/research/PR-2.1.1-console-home.md`, `ai/thoughts/phases/go-backend-phase-1-first-application.md`
- `ai/thoughts/future/roadmap.md` Console profiles and modules, `ai/thoughts/future/go-backend-roadmap.md` components and proxy, and `ai/thoughts/future/execution-engine-api.md` observation boundary
- Framework `loomspan-console/{README.md,AGENTS.md,internal/buildtool,internal/applicationclient,internal/console,web/src/app}`, `.github/workflows/{console-ci,console-release}.yml`, `src/test/java/ai/loomspan/internal/observability/web/ObservabilityArtifactIntegrationTest.java`

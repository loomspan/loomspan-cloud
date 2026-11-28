---
date: 2026-11-28
repository: loomspan-cloud
branch: main
commit: 6ad1b9d9508d717f834b3c7a758e0453cade2051
ticket: ai/thoughts/tickets/PR-2.1.1-console-home.md
tags: [console, framework, go, build, migration]
---

# Console home research

## Research Question

What does the current Framework Console need to build, package, and inspect a known run, and which pieces of that path belong to Console, Framework, and Full Cloud?

## Summary

Cloud has a Java engine module and no current Go module, Console source, or GitHub workflow. The sibling Framework has a 542-file tracked Console module and contains both Framework-owned fixture trees. Its current commit introduces the public `SkillInvocationResult` used by PR 2.1.3 and advertises `1.0.0-beta.10-SNAPSHOT`, the exact version the current Console and committed fixtures expect. Console already separates the engine transport, target state, and diagnostic services from the local browser and MCP adapters at package level. Its sole executable currently composes all of them together with loopback listening, local credentials, and workspace management.

## Repository State

- Read-only inspection began at `2026-11-28T01:18:35-08:00`. Cloud `main` matched the locally recorded `origin/main` at `6ad1b9d9508d717f834b3c7a758e0453cade2051` and had an empty porcelain status. The only tracked application module was `execution-engine/`.
- The sibling `loomspan-framework` working tree was clean. Its `main` and locally recorded `origin/main` both identified `4046cbcf5fb00df8967381706585336221b0aefc` (`Return the session ID from skill invocations`, committed `2026-11-25T20:09:30-08:00`). Source paths in the sections below are relative to Framework unless marked Cloud.
- The direct version in `pom.xml:9` is `1.0.0-beta.10-SNAPSHOT`. `src/main/java/ai/loomspan/api/SkillInvocationResult.java:6` declares the public result record with `text` and `sessionId`, and `src/main/java/ai/loomspan/api/SkillTemplate.java:27` returns it from `invoke`. The earlier in-use Maven coordinate has the same string, so coordinate equality alone establishes version compatibility and leaves the actual resolved starter revision undetermined.
- `git ls-tree 4046cbcf5fb00df8967381706585336221b0aefc loomspan-console loomspan-console-fixtures loomspan-variable-fixtures` reports the source tree `8e4a964054b08fe605830b607149c018d35154e1`, Console corpus tree `29a1ea2d8a3a6fdb1974fa4f4e14fc0f24cc6000` (206 files), and variable corpus tree `29c5caed40e01843b289941d70a3d94c73f76fd0` (25 files). A checkout, archive, or blob comparison can identify that commit from a local repository without pushing it. The version input in the same object set is the root `pom.xml`.

## Current Behavior and Data Flow

### Build inputs and version

From `loomspan-console/`, `go run ./internal/buildtool verify` and `go run ./internal/buildtool build` resolve the module and its parent using `internal/buildtool/paths.go:21`. `internal/buildtool/main.go:51` reads the parent POM through `productversion.go`. The runner requires Go 1.26.5, Node 24.18.0, and npm 12.0.2. It installs the locked web graph, validates the Console debugging skill and stored agent-evaluation replay, runs frontend type checks and coverage, cleans and rebuilds generated assets, generates and verifies their manifest, and runs `go test ./...`. `build` links the version into `internal/release.productVersion` and produces the native executable under `build/`. `web/e2e/shell.spec.ts:8` also reads the parent POM and checks the displayed runtime version. The `verify` step does not run Playwright E2E. The Framework CI separately builds an executable from verified assets, installs Chromium, and runs that suite.

`cmd/loomspan-console/main.go:65` validates the linked release and embedded assets before entering service startup. The tracked placeholder under `internal/webassets/generated/` satisfies the embed directive and does not provide a runnable production UI. `go run ./internal/buildtool package --expected-version VERSION` runs the native build and packages the executable, Apache 2.0 license, runtime README, and six-file `loomspan-console` debugging skill. `package.go:56` obtains `LICENSE` from the parent tree. `projectdeclarations_test.go:110` checks the canonical SHA-256 digest `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30`, which matches Framework's tracked file. Cloud has no tracked root `LICENSE`. `smoke.go:25` checks the checksum, archive content and permissions, extracted version and local startup/pairing bootstrap. Windows amd64 uses ZIP, Linux amd64 and macOS arm64 use tar.gz, and macOS also builds a DMG. Full native packaging and macOS image/signing verification depend on their host platforms.

### Standalone entry point and engine boundary

`cmd/loomspan-console/main.go` calls `internal/console/service.go:54`. The latter initializes the local profile/workspace and lifecycle, gives the target manager a factory using `applicationclient.New` with the linked product version (line 118), builds the diagnostic services, and prepares paired browser and local MCP handlers inside the loopback host (lines 251–324). The `internal/profile` package owns local profile files and locks. It models local storage, independently of the roadmap's deployment-profile selection.

`internal/webhost/host.go:25` validates an explicit `127.0.0.1` address. `internal/webhost/routes.go:11` dispatches exact `/mcp`, `/api/console/v1/` local browser REST, and static/SPA routes separately. `internal/browserapi/router.go:98` applies Host and Origin checks, then routes ordinary JSON POST requests and the paired raw-download path. Pairing establishes the process-local session cookie. Tab and CSRF controls apply to protected operations. `internal/mcpcredential` and `internal/mcpadapter` enforce that the exact MCP route is enabled and uses its own persisted local bearer key. `README.md:206` describes pairing and `README.md:237` documents the MCP realm. The outbound Framework application key is a third, separate credential held in memory by `internal/target/credentials.go` and sent in the Framework API-key header.

`internal/applicationclient/client.go:51` uses a direct connection with optional additional trust roots, minimum TLS 1.2, standard certificate/hostname verification, and no redirects or environment proxy. Its transport sets no client certificate. The current address parser allows HTTP and HTTPS, and `README.md:161` describes the persistent UI warning for HTTP; verified authenticated HTTPS is already supported. The client probes `/_loomspan/observability/instance`, then `client.go:200` requires exact equality of the advertised `consoleCompatibilityVersion` and the linked value before decoding the rest of the snapshot. `target/context.go:327` coordinates scope and probe state, and `target/scope.go:38` checks scope identity for upstream requests. The Framework `ObservabilityRestController.java:50` loads the starter release version through `LoomspanReleaseVersion` from filtered build metadata, authenticates and authorizes the instance read, and returns that value with the JVM and namespace snapshot. Framework also owns skill, active execution, trace, artifact, and activity streaming routes. It has no dependence on the Go Console process for serving those routes.

### Full Cloud boundary

Current frontend route definitions at `web/src/app/routes.tsx:15` and navigation at `web/src/app/App.tsx:35` are separate static standalone lists. The shell wraps diagnostic screens in paired-session, target, observation, and activity providers. It has no Cloud management section. Direct local target controls, pairing routes, workspace details, and MCP credential settings all assume the standalone trust realm. The source contains no Full Cloud entry point or composition, and starting `console.Run` would start the standalone realm and listener.

Cloud `ai/thoughts/future/go-backend-roadmap.md:7` specifies one process with Cloud API, Console proxy, placement controller, and router. `ai/thoughts/future/roadmap.md:195` specifies shared diagnostics backed by profile-specific access, and line 218 groups the routes and navigation entries of each enabled module. The current ticket establishes the composition boundary. PR 2.1.2 owns deployable startup, PR 2.1.3 owns Cloud mTLS and authenticated observation of a watched engine, PR 2.1.4 owns the first Cloud caller authentication, and later phases own shared Cloud diagnostic and companion access. The source does expose reusable transport, observation DTOs, and diagnostic packages. The local listener, trust realm, and single selected-target state are separate concerns from eventual Cloud caller and namespace authorization.

## Key Components

- `loomspan-console/go.mod:1` declares `github.com/loomspan/loomspan-framework/loomspan-console`. Internal imports and the linker flag name that module. `internal/buildtool/runner.go:58` and `.github/workflows/console-ci.yml:136` are distinct linker call sites.
- `loomspan-console/internal/buildtool/projectdeclarations_test.go:81` checks the pinned official skill validator and workflow text. Lines 133 and 180 include Framework documentation and skill-source checks. Line 252 checks pinning, least privilege, legacy Maven version lookup, upload paths, and release workflow structure. Its assertions bind source verification to both products' present layout.
- `loomspan-console/internal/agenteval/server.go:181` reads the shared instance fixture for its evaluation target. Other references to the producer corpus appear in Go tests for applicationclient, browserapi, console, MCP, observability, and traceanalysis. Browser E2E and `web/src/observability/TracePlans.test.tsx:4` consume shared traces and expected JSON. The module's own `browser-fixtures/`, package testdata, agent skill, agent-evaluation data, and Windows resource are tracked Console assets.
- `loomspan-console/.node-version`, `web/package*.json`, `mcp-conformance/package*.json`, `skills-ref-validation/{pyproject.toml,uv.lock}`, and `internal/buildtool/` pin dependencies and supply separate frontend, MCP protocol, skill validation, and native packaging inputs. `.gitignore:63` excludes generated assets and build products. The Framework root `.gitattributes:1` enforces LF for text, including byte-compared corpora. Cloud's checkout has `core.autocrlf=true`, so checkout and raw archive are observably different acquisition paths without equivalent attribute rules.

## Affected Areas

| Source workflow and steps | Current ownership and dependencies |
| --- | --- |
| `console-ci.yml:16` affected race | Console-owned race checks of agentskills, agenteval and buildtool. The buildtool tests include Framework documentation and workflow-policy assertions. |
| `console-ci.yml:29` agent skill and `console-release.yml:24` validate | The official validator and the `loomspan-console` skill check belong with Console. The `loomspan-docs`, `loomspan-install` and `loomspan` skills plus `scripts/loomspan_version.py check` and script unit tests belong to Framework. Both jobs currently run all checks together using Python 3.13 and pinned uv 0.11.7. |
| `console-ci.yml:52` native MCP | Console-owned local credential/lifecycle and runtime skill/buildtool tests on Linux and Windows amd64 and macOS arm64 and amd64. |
| `console-ci.yml:81` MCP conformance | Console-owned conformance command using the locked npm graph and a local adapter manufactured by `internal/buildtool/mcp_conformance.go`. No Java target is launched. |
| `console-ci.yml:101` verify | JDK 21, pinned JSLT install and `./mvnw test` are Framework-facing. Buildtool verification, version-linked E2E executable, Chromium and Playwright are Console-owned. The build-time version and test corpus come from Framework. Playwright failure-evidence upload is a Console CI diagnostic step. |
| `console-release.yml:41` version and publication gate | The source derives the POM version from Framework and permits publication on a matching non-SNAPSHOT `v*` push. Manual dispatch runs validation and packaging without the final publication. This ticket authorizes migration package checks without publishing or triggering a release. |
| `console-release.yml:55` native package | Console owns build, extraction/smoke, DMG verification, and archive checksums. The old workflow optionally uses Apple signing/notary credentials on macOS and uploads archives and individual checksum artifacts for aggregation. |
| `console-release.yml:161` aggregate and `:201` publish | The old aggregate validates the four exact archive/image names, matching sidecars, and combined `SHA256SUMS`, then uploads the release set. Its tag-only publish job requests `contents: write` and uses `gh release create`. The legacy trigger and any later publish cutover are distinct from exercising local or CI packaging. |

## Existing Tests and Fixtures

- Framework producer coverage lives in `src/test/java/ai/loomspan/internal/runtime/trace/ConsoleTraceFixtureCorpusTest.java` and `src/test/java/ai/loomspan/internal/observability/web/Console{Rest,Sse,Artifact}FixtureCorpusTest.java`. The variable fixture consumer is `src/test/java/ai/loomspan/internal/serialization/VariableMarkerFixtureTest.java`. The source CI exercises them through `./mvnw test`; regeneration stays with Framework. Cloud `ai/thoughts/tickets/PR-2.1.5-stage-and-validate.md:35` uses the same pinned variable corpus to check ordered discovery and diagnostics.
- `internal/applicationclient/client_test.go:68` tests a committed snapshot fixture against exact version matching. Line 186 exercises additional CA roots, untrusted-peer rejection, and hostname verification. `internal/console/observability_integration_test.go:94` serves a real fixture's bytes through a Go fake target and the composed application client. Line 173 exercises incompatible target rejection. `internal/webhost/host_test.go:33`, `internal/browserapi/security_integration_test.go:16`, and `internal/mcpadapter/server_test.go:31` cover loopback, browser pairing/protected operations, and local MCP protocol behavior. These files are near the restored application entry point.
- `web/e2e/fixtures/consoleProcess.ts:44` spawns the built executable using an isolated temporary profile and work directory. `web/e2e/target-context.spec.ts:184` pairs a real browser, connects to a local Node HTTP test double for Framework, and navigates to its traces. `web/e2e/portable-trace-import.spec.ts:12` imports `loomspan-console-fixtures/traces/single-attempt-success.ndjson` with no target, and line 29 tests mismatch rejection during import. That fixture reports trace ID `trace-single-attempt-success`, session ID `session-single-attempt-success`, namespace `default`, and the same compatibility version as the POM.
- Actual Java server coverage exists in `ObservabilityArtifactIntegrationTest.java:58`, which creates a trace using the Framework writer and downloads it through the real Spring controller. Its `streamsRepresentativeFixtureByteForByte` test also serves pinned traces through that controller. Existing Java integration tests have their own short-lived server and the Playwright suite uses fake targets. Neither test family alone verifies a browser against a running pinned Framework JVM. The Java test supplies a deterministic, provider-free pattern for serving a known run locally.

## Dependencies and Operational Constraints

- The local shell reports Go 1.26.1, Node 24.22.1, and npm 12.0.2. `GOTOOLCHAIN=go1.26.5` selects a cached exact Go toolchain and `go version` confirmed it. Cached Playwright Chromium binaries exist (including `chromium-1234` and its headless shell), as do the sibling's installed web dependencies. Exact Node 24.18.0 was not found on the inspected PATH or common local tool/cache locations. Source installation uses `npm ci`; caches and later verification determine whether network access is needed. The sibling's generated assets and dependencies are outside Cloud's clean-checkout proof.
- Local Maven 3.9.6 uses Java 21.0.2, and an installed Framework starter SNAPSHOT exists under the user's Maven cache. That file's presence does not establish the pin used. `execution-engine/pom.xml:18` currently names the same snapshot coordinate. PR 2.1.3 owns resolving and verifying the starter from the shared exact commit. No builds, tests, live target actions, or hosted workflows ran in research.
- A selective `git archive` of the local commit supplies the exact root POM and corpus bytes without a sibling Console tree. CI needs read access to the Framework repository/object and an available commit. An unpublished Framework object exists only in the developer's object store or a transferred bundle/archive. Neither Cloud hosted CI execution nor the old remote release trigger was exercised.

## Historical Context

- Framework history identifies `2ca9caf` as the latest change to the Console module before the candidate pin. `4046cbc` changes the invocation API and uses the same Console subtree. Cloud history contains PR 1 deployment examples under `management-backend/` and `deploy/k3s/` at `75358f8`; current PR 2.1.2 and PR 2.1.3 explicitly treat them as historical patterns.
- The original Framework module and its `console-ci.yml` and `console-release.yml` remain in place for this ticket. Framework's version tool still references the Console skill, fixture files, and stored evaluations (`scripts/loomspan_version.py:19`, `:127`, `:138`, `:151`), and `scripts/tests/test_skill_install_contract.py:14` expects the legacy skill path. Existing consumers must be accounted for at Framework cutover. The independent Framework `publish.yml` also imports the root version reader.

## Open Questions

- The acceptance check needs a browser against a real Framework target. The repository contains a known transcript and a local Java controller test pattern, but no existing browser-to-pinned-JVM harness. The local smoke transport, target startup, deterministic run setup, and exact Node availability remain verification choices for planning.
- The existing standalone client accepts non-loopback HTTP with a warning. The ticket and roadmap call for verified authenticated HTTPS capability to remote targets. Neither says to remove the existing HTTP choice. Any requirement to reject remote HTTP would change observable standalone behavior.
- Cloud operations have no authorized standalone diagnostic equivalents at this checkpoint. The ticket defines the ownership boundary and first in-process composition. The shape of the entry point and which inert components need concrete instances are planning decisions within that boundary.

## Step Report: 1_research_codebase

STATUS: complete
ARTIFACTS:
  - ai/thoughts/research/PR-2.1.1-console-home.md
SUMMARY: Traced Framework source and corpora to one local revision, documented profile boundaries and workflow ownership, and identified executable verification and local prerequisites.
DECISIONS:
  - Used clean Framework HEAD as the research baseline because it introduces the required public API and contains both fixture corpora and the authoritative root POM.
DEVELOPER QUESTION: none
EVIDENCE: none
RECOMMENDATION: none
NEXT: Run implementation and test planning using this artifact.

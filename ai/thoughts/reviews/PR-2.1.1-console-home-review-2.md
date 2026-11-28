# PR 2.1.1 Console Home Code Review — Cycle 2

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against the ticket, the Phase 1 and Go backend contracts, the four non-review artifacts, and Cloud baseline `6ad1b9d9508d717f834b3c7a758e0453cade2051`. Cloud had a modified acceptance checklist and untracked Console sources, workflow and root build inputs, and pipeline artifacts. The staged diff was empty. The Framework worktree was clean. The review compared Cloud's 555 module files to the 542-file pinned Framework subtree, accounting for module imports, moved fixture consumers, route and navigation changes, the replaced app test, and new build, Cloud and smoke files.

The review traced fixture acquisition through build verification, the POM version parser, both link targets, the embedded standalone asset check, and the engine/client match check. It followed browser pairing, loopback REST, independent local MCP credentials, outbound target TLS, Cloud startup cancellation, and package/CI ownership through their callers and tests.

## Findings

No actionable findings remain after the fixes below.

## Findings Resolved in This Context

### [P2] Restore the original Unicode trace test inputs

- Location: `loomspan-console/internal/traceanalysis/service_test.go:837` and `loomspan-console/internal/traceanalysis/plan_update_test.go:105`.
- Scenario: Run the imported trace-analysis tests for the closed status vocabulary and exact plan notes.
- Impact: The status tests had lost the specific case-folding lookalikes that could be normalized to accepted ASCII values. The plan assertions also stopped using the original multibyte CJK character while still passing against their changed expected value.
- Evidence: A decoded UTF-8 comparison against the pinned Git blobs found six changed non-ASCII lines in these files after accounting for module and fixture path changes.
- Fix: Restore the deliberate long-s status values and the original CJK plan-note character. The non-ASCII lines now exactly match the pin, and the full trace-analysis suite passed after the fix.

### [P3] Use the locked Playwright CLI in the module README

- Location: `loomspan-console/README.md:117`.
- Scenario: After the clean Console build, follow the Chromium setup for the browser regression suite or the new pinned Framework JVM smoke from the module directory.
- Impact: The unqualified command resolved outside `web/` and did not select the locked Playwright CLI in the documented working directory. That can leave the Chromium revision required by the browser tests unavailable.
- Evidence: With the exact Windows toolchain, installed `web/` dependencies and an empty offline npm command cache, the original dry run failed seeking a registry package. The local CLI dry run selected Chromium `1234`.
- Fix: Document `node web/node_modules/@playwright/test/cli.js install chromium` from `loomspan-console/`, using the same locked CLI entry point as the JVM smoke harness.

## Acceptance-Criteria and Plan Conformance

| Criterion or plan decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Build from clean Cloud sources with one Framework pin and both producer corpora | `framework-inputs.lock`, `internal/buildtool/frameworkinputs.go`, `README.md`, implementation handoff | Built from a disposable source-only snapshot with no adjacent Framework Console source. Compared all 232 managed input paths and SHA-256 values to the actual pinned Git blobs. Confirmed both legacy workflows, the public `SkillInvocationResult`, and all five identified producer/fixture Java tests are still present in the pinned Framework tree. | Implemented |
| Port Console checks and packaging with a Framework cutover inventory | `.github/workflows/console-ci.yml`, `.github/workflows/console-release.yml`, `.github/scripts/materialize-framework-inputs.sh`, implementation workflow inventory | Go workflow declaration checks, Windows race and official skill checks, locked SDK conformance, Windows native archive and smoke, and static comparison with both Framework workflows. | Implemented |
| Keep the existing linked compatibility and reject mismatched targets | `internal/buildtool/runner.go`, `internal/applicationclient/client.go`, `internal/console/service.go` | Both `--version` commands printed `1.0.0-beta.10-SNAPSHOT`. Go exact-match and mismatch integration tests, browser shell, and portable trace rejection passed. | Implemented |
| Build standalone and its locked browser UI from Cloud | `cmd/loomspan-console`, `internal/webassets`, `web/package-lock.json` | Canonical scratch build passed all Go packages, frontend typecheck, 612 Vitest cases, and embedded integrity verification. Browser regression passed all 40 cases. | Implemented |
| Inspect a known Framework run while preserving the standalone access realms | `internal/console`, `internal/webhost`, `internal/browserapi`, `internal/mcpadapter`, `internal/applicationclient`, pinned JVM smoke | Focused Go tests exercised non-loopback rejection, pairing and independent credentials, untrusted CA and wrong hostname rejection. The JVM browser smoke exercised anonymous rejection, paired connection, and viewing the recorded run response. | Implemented |
| Compose Full Cloud in process and keep profile routes together | `cmd/loomspan-cloud`, `internal/cloudbackend`, `web/src/app/{App,modules,routes}.tsx` | Cloud composition test used real standalone route methods and paths to assert 404, startup canceled, and `go list -deps` showed the shared application client. Route-module and browser tests covered disabled navigation, deep links, and no Cloud management in standalone. | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active project-specific guardrails. Root `AGENTS.md` directs the migration through the roadmap's profile and engine contracts.
- The Console module's diagnostic data-fidelity guardrail holds through unchanged observer and diagnostic implementations and byte-identical producer inputs. Production compatibility comparison remains exact. New code uses the existing application client and standalone access rules.

## Open Questions and Assumptions

- The phase and ticket place deployable listener/readiness, Cloud mTLS and Cloud authorization in later tickets. The checkpoint's empty Cloud router and cancellation-only process follow that boundary. The existing standalone unencrypted-target warning carries through the move.

## Verification Results

Commands ran from the Console module unless otherwise indicated. The clean-source snapshot started with the tracked embed placeholder and without generated assets or installed frontend dependencies. The local Framework checkout served as the materializer's Git object store. Tools used Go 1.26.5, Node 24.18.0, npm 12.0.2, JDK 21 and uv 0.11.7.

- PASS — `go run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` and `go run ./internal/buildtool framework-inputs version` — acquired 232 files and returned `1.0.0-beta.10-SNAPSHOT` in the clean snapshot.
- PASS — `go run ./internal/buildtool framework-inputs verify` and independent `git ls-tree -r -z` / `git cat-file blob` comparison — matched 206 Console fixtures, 25 variable fixtures and the direct POM with all lock entries. Framework status remained clean.
- PASS — `go test -count=1 ./internal/buildtool ./internal/cloudbackend ./internal/applicationclient ./internal/console ./internal/browserapi ./internal/webhost ./internal/mcpcredential ./internal/mcpadapter` — independently exercised the pin and workflow declarations, both profiles, exact compatibility, TLS, REST and MCP access.
- PASS — `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud`, `./build/loomspan-console.exe --version`, `./build/loomspan-cloud.exe --version`, and `go list -deps ./cmd/loomspan-cloud` — verified the canonical pipeline, built both executables, and checked their version and the Cloud dependency boundary.
- PASS — `npm --prefix web run test:e2e` — all 40 browser regression tests passed.
- PASS — `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource C:/opendev/code/loomspan-framework` with `MAVEN_ARGS=-o` — one Playwright test and one Maven test passed against the compiled pinned Java target.
- PASS — `go test -race -count=1 ./internal/agentskills ./internal/agenteval ./internal/buildtool` and `uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console` — Windows race checks and the official skill validator passed.
- PASS — `go run ./internal/buildtool mcp-conformance` — all five protocol scenarios passed. The pinned Windows runner emitted the documented libuv closing assertion after successful results in several subprocesses. The existing wrapper accepts that exact Windows-only teardown condition.
- PASS — `go test -count=1 ./internal/traceanalysis` and `gofmt -l internal/traceanalysis/plan_update_test.go internal/traceanalysis/service_test.go` — all trace-analysis tests passed with the restored source inputs, and neither edited Go test needed formatting. A repeated comparison with the pinned Git blobs found each original non-ASCII line intact.
- FAIL — `npx playwright install --dry-run chromium` with installed web dependencies and an empty offline npm command cache — the former command attempted registry resolution from the module directory.
- PASS — `node web/node_modules/@playwright/test/cli.js install --dry-run chromium` with the same installed dependencies and empty command cache — the new command resolved the project-local Playwright executable and the locked Chromium `1234`.
- PASS — `go run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` and `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip` — the post-fix build again ran the canonical frontend and Go gates, built the native ZIP, and verified its contents and booted the extracted package. An independent `Get-FileHash` comparison matched SHA-256 `3f31b27a12f14dd74b7fc0e76442d4106346ec5fd43b093e80d74a6fb20e1daa` to the sidecar.
- PASS — `git diff --check` and `git diff --cached --check` from the Cloud root.

## Residual Risks and Optional Developer Checks

- NOT RUN — hosted Console CI and the manual native-package workflow — hosted Framework pin access, Linux and macOS native packaging, macOS DMG and aggregate checksums await developer push and manual dispatch. Windows packaging and workflow declaration tests provide local evidence.
- A developer-designated non-production HTTPS Framework endpoint remains optional. The local Go TLS tests and real loopback JVM smoke independently cover TLS verification and the browser inspection path. The cross-profile trace design check becomes applicable when authorized Cloud diagnostics land in Phase 4.

## Disposition

- `fixes-applied`. The fixes restored the imported test cases and corrected the browser setup instructions. A fresh independent review is required.

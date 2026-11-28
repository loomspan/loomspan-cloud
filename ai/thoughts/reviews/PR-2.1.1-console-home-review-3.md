# PR 2.1.1 Console Home Code Review — Cycle 3

## Scope and Repository State

Reviewed Cloud work against `6ad1b9d9508d717f834b3c7a758e0453cade2051` on
`main`. The staged diff was empty. The tracked ticket update and untracked
Console module, workflows, root build support, and pipeline artifacts belong to
this ticket. The application review compared the Cloud sources with the pinned
Framework Console subtree, accounting for the Go module path changes and the
declared line-ending rules. Framework was clean and its Console source,
workflows and producer test paths were present at the pin.

Traced standalone startup, browser route and menu registration, pairing, REST
and MCP credentials, the outbound client and its compatibility and TLS checks,
the Full Cloud composition, pinned build inputs, and the native and hosted
packaging entry points. The release workflow limits migration execution to a
read-only manual package run and uploads checksum evidence. The JVM smoke uses
disposable processes, a generated test credential and loopback.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Both Framework corpora and direct POM version from one commit, with an independent clean-source build | `loomspan-console/framework-inputs.lock`, `internal/buildtool/frameworkinputs.go`, module README and migration handoff | Independent blob-ID and SHA-256 comparison for all 232 files. The named pin is an exact commit with `SkillInvocationResult`. Local and simulated hosted materialization, isolated build, and producer-path inventory. | Implemented |
| Account for both source workflows, run Cloud-owned local checks and exercise packaging | `.github/workflows/console-ci.yml`, `.github/workflows/console-release.yml` and the migration handoff's owner and cutover inventory | Workflow declaration tests, clean Windows package and smoke, race checks, locked browser and MCP checks, and official skill validation. Hosted runner requirements are recorded. | Implemented |
| Preserve exact compatibility version and reject different versions | Verified POM to linker and asset manifest, then `internal/applicationclient/client.go:200` | Both linked commands report `1.0.0-beta.10-SNAPSHOT`. Exact compatibility/mismatch Go tests, embedded browser shell, and the pinned Java connection. | Implemented |
| Build standalone and its embedded UI in Cloud | `internal/buildtool/pipeline.go`, `cmd/loomspan-console`, and the tracked embed placeholder | The clean-source package run executes the canonical standalone build phases. It installs locked dependencies, type-checks, runs 612 frontend tests and all Go tests, verifies assets and links the executable. The packaged binary starts in an isolated profile. | Implemented |
| Known run in the browser, separate local credentials, loopback and TLS verification | `internal/console/service.go`, `internal/webhost`, `internal/browserapi`, `internal/mcpadapter`, `internal/applicationclient` and the pinned JVM smoke | Chromium opens the actual pinned Framework run. Go tests prove pairing, credential separation, loopback binding, trusted CA success, and rejection of untrusted and wrong-host certificates. | Implemented |
| Full Cloud uses the moved client in one process and profiles do not expose each other's routes | `cmd/loomspan-cloud`, `internal/cloudbackend` and `web/src/app/modules.tsx` | Linked Full Cloud build, dependency closure, composition and handler tests, and route/menu browser tests. | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active project-specific guardrails.
- The Console instructions preserve diagnostic data and exact compatibility.
  The moved code retains the diagnostic transport and protection boundaries.
  Framework corpus bytes match their original Git objects.

## Open Questions and Assumptions

- PR 2.1.2 owns deployable Cloud listener and readiness. The current executable
  composes the shared proxy with the Cloud API, placement controller and router
  and waits for cancellation. Cloud caller authentication, namespace authority
  and authenticated Cloud engine discovery remain with their named tickets.

## Verification Results

Commands below ran from the Console module in a disposable Cloud source copy unless otherwise noted. The copy started with neither generated assets nor an adjacent Framework checkout. The pinned Framework object store was passed by absolute path to the materializer. The verification used Go 1.26.5, Node 24.18.0 and npm 12.0.2.

- PASS — `go run ./internal/buildtool framework-inputs materialize --source <local Framework repository>`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool framework-inputs version` — verified the 232 inputs from `4046cbcf5fb00df8967381706585336221b0aefc` and direct POM version `1.0.0-beta.10-SNAPSHOT`.
- PASS — independent Python comparison against `git ls-tree -rz` — exact names and bytes matched the Git blob IDs and SHA-256 lock for the POM, 206 Console fixture files, and 25 variable fixture files.
- PASS — `bash ../.github/scripts/materialize-framework-inputs.sh` using Git Bash in a separate disposable copy and file-only Git URL mapping — exact pin fetched from the local Framework store. The resulting files passed `go run ./internal/buildtool framework-inputs verify`.
- PASS — `go run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` — executed the canonical standalone build phases, including all Go tests, frontend types and 612 frontend tests, UI generation and asset integrity checks. Produced the Windows amd64 ZIP and checksum.
- PASS — `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip` — verified extraction, content, checksum and pairing startup. Independent SHA-256 matched the sidecar.
- PASS — `go run ./internal/buildtool build-cloud`, `go list -deps ./cmd/loomspan-cloud`, and each built executable's `--version` — the Full Cloud dependency graph includes the moved application client and excludes the standalone web host, browser API and MCP adapter. Both standalone and Full Cloud reported `1.0.0-beta.10-SNAPSHOT` from outside the module.
- PASS — `npm --prefix web run test:e2e` — 40 browser tests, including pairing, two tabs, Console-only routes, portable fixture compatibility, target rotation and MCP setup.
- PASS — `go run ./internal/buildtool mcp-conformance` — five locked protocol scenarios returned zero failed assertions. The existing Windows-only accommodation handled the runner's known post-result libuv assertion.
- PASS — `uv run --offline --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console` — official validator on Python 3.13 and uv 0.11.7.
- PASS — `go test -race ./internal/agentskills ./internal/agenteval ./internal/buildtool` — all three packages passed using Windows cgo and MinGW.
- PASS — `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource <local Framework repository>` — Java 21 and Maven compiled the source from the exact pin. Chromium observed unauthenticated rejection, paired with the built Console, authenticated and connected to Framework, and inspected the recorded response of `trace-single-attempt-success` in `default`.
- PASS — `git diff --check` and `git -C ../loomspan-framework status --porcelain` in the Cloud worktree — no tracked whitespace errors and a clean Framework tree.
- FAIL, recovered — initial sandboxed `go test ./internal/buildtool ./internal/cloudbackend ./internal/applicationclient ./internal/console ./internal/browserapi ./internal/webhost ./internal/mcpcredential ./internal/mcpadapter` could not apply Windows ACL protections. The first sandboxed `go run ./internal/buildtool build` could not install the locked npm graph. The same Go tests and build phases passed in the native ACL-capable environment with the local package cache.
- NOT RUN — hosted Console CI and manual package workflow, including Linux and macOS native packages and checksum aggregation. These checks await the developer's push and manual dispatch. The workflow declarations, file-only pin simulation, and local Windows native checks ran here.

## Residual Risks and Optional Developer Checks

- Hosted access to the Framework pin, native Linux and macOS artifacts, and the
  aggregate checksum job await hosted runs. No release or external target was
  invoked. A developer-designated HTTPS target remains optional. Local TLS
  tests and the real JVM smoke establish the transport and browser behavior.

## Disposition

- `clean`

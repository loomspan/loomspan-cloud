# PR 2.1.1 Console home code review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against clean Cloud baseline `6ad1b9d9508d717f834b3c7a758e0453cade2051`. The ticket checklist was the only tracked working-tree change. The review included the untracked workflows, bootstrap script, repository declarations, pipeline artifacts, and complete Console module. The index was unchanged. Compared the 542-file Framework source archive with the Cloud import after accounting for mechanical Go module relocation and traced the remaining changes through their callers. The sibling Framework checkout reported clean at `4046cbcf5fb00df8967381706585336221b0aefc`.

Reviewed the standalone loopback host, paired browser REST boundary, independent MCP authorization, outbound TLS and version check, and the new handler and module selection. Also reviewed the version and fixture lock, refresh and verification failure paths, hosted read credential handling, build and packaging workflows, and disposal of local browser and Java test processes.

## Findings

No actionable findings remain after the fix and re-review.

## Findings Resolved in This Context

### [P2] Verify Windows packages with a checksum command available in Git Bash

- Location: `.github/workflows/console-release.yml:104`
- Scenario: The Windows matrix produces and smokes a valid ZIP, then its Git Bash step calls `shasum` unconditionally. The tested Windows Git Bash has `/usr/bin/sha256sum` on PATH and has no `shasum` command on PATH.
- Impact: The native job can stop after a successful package build and prevent combined checksum verification.
- Evidence: Running the original Bash block on the produced ZIP exited 127 with `shasum: command not found`. Running the fixed block directly from the workflow against the same ZIP reported `OK`.
- Fix: Prefer `sha256sum -c` when present and use `shasum -a 256 -c` on hosts with the latter command. Require both branches in `internal/buildtool/projectdeclarations_test.go:197`.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Clean Cloud source builds with the unchanged version and both Framework corpora from one pin. Framework keeps producer ownership. | `framework-inputs.lock`, `internal/buildtool/frameworkinputs.go`, migrated Go/browser fixture paths, and implementation handoff | Compared materialized copies of 206 Console and 25 variable fixtures and the root POM directly to Git blobs. Confirmed producer test paths at the pin. Ran a canonical build in an isolated Cloud-only source copy. | Implemented |
| Account for old CI and release steps and exercise Cloud-owned checks and package verification. | `.github/workflows/console-ci.yml`, `.github/workflows/console-release.yml`, and the workflow and cutover inventory | Workflow declaration and race tests, official skill validation, MCP protocol conformance, Windows native package and startup smoke, and actual Git Bash checksum step. Hosted checks remain recorded for push and manual dispatch. | Implemented |
| Exact compatibility remains unchanged and a mismatched target is rejected. | Verified POM supplies the `release.ProductVersion()` linker value and the existing client compares exact values. | Exact match and mismatch application-client and composed Console tests. The isolated executable and E2E shell reported `1.0.0-beta.10-SNAPSHOT`. | Implemented |
| Build the standalone executable and embedded UI from Cloud. | `cmd/loomspan-console` and the canonical asset manifest and build pipeline | Isolated canonical build and linked version run from an empty runtime directory. Both build and packaging exercised Go tests, frontend type checking and 612 Vitest tests. | Implemented |
| Inspect a known run through Console-only and preserve local credentials, loopback and certificate verification. | Standalone composition and browser/MCP policy, shared Framework transport, and `scripts/verify-framework-target.ps1` | Loopback, paired REST, local MCP, exact bytes and TLS trust tests. The actual pinned JVM denied an unauthenticated request, and paired Chromium authenticated, opened the known trace and displayed its recorded response. | Implemented |
| Full Cloud shares the moved client and has no standalone paths. Console-only has no Cloud management routes or menus. | `cmd/loomspan-cloud`, `internal/cloudbackend/backend.go`, and `web/src/app/modules.tsx` | Full Cloud build, dependency closure, startup cancellation, shared proxy and absent-route tests. Router tests verified that a module contributes both its routes and its links and that a Cloud management deep link is absent. | Implemented |

Paths in the table without a leading `.github/` are rooted in `loomspan-console/`, except the implementation handoff.

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- The module's diagnostic fidelity rule applies. The imported content kept the pinned bytes and standalone runtime authorization and transport policies were preserved. The Full Cloud handler starts with an empty operation registry until its own authorization and scoped operations land.
- The review remained within the Full 5-Step Pipeline. Package verification keeps read-only repository permissions and manual dispatch.

## Open Questions and Assumptions

None affecting this ticket's disposition.

## Verification Results

Commands run from `loomspan-console/` unless indicated. Used Go 1.26.5, Node 24.18.0, npm 12.0.2, Java 21, Python 3.13 and uv 0.11.7 from local caches.

- PASS — `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool framework-inputs version` — Verified 232 files and printed `1.0.0-beta.10-SNAPSHOT`. A separate `git ls-tree -rz` and `git cat-file --batch` comparison proved exact membership and raw bytes against the pinned Git object.
- PASS — `go run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework`, `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool build` — Ran in a new source copy with only the tracked embed placeholder and without prior managed inputs, installed dependencies, or a sibling source tree. The built executable ran `--version` from a separate empty directory.
- PASS — `go test -count=1 ./internal/buildtool -run 'TestFrameworkInputs|TestReadProductVersion|TestConsoleWorkflows'` and `go test -count=1 ./internal/cloudbackend ./internal/applicationclient ./internal/console ./internal/browserapi ./internal/webhost ./internal/mcpcredential ./internal/mcpadapter`.
- PASS — `go test -race -count=1 ./internal/agentskills ./internal/agenteval ./internal/buildtool` with the native cgo compiler.
- PASS — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version` and `go list -deps ./cmd/loomspan-cloud` — Confirmed the linked version, Cloud composition and moved client. The dependency list omitted the standalone listener, Console composition, browser REST and MCP adapter.
- PASS — `go run ./internal/buildtool package --expected-version 1.0.0-beta.10-SNAPSHOT` and `go run ./internal/buildtool smoke --expected-version 1.0.0-beta.10-SNAPSHOT --archive dist/loomspan-console-1.0.0-beta.10-SNAPSHOT-windows-x86_64.zip`.
- FAIL then PASS — Git Bash `--noprofile --norc -se` with the original and corrected `Verify native checksums` step bodies on stdin — The original failed with exit 127. The corrected workflow verified the generated ZIP.
- PASS — `go run ./internal/buildtool mcp-conformance` — All client scenario checks passed. The pinned dependency emitted its existing Windows libuv shutdown assertion after successful scenario output. The existing runner also requires the successful check counts.
- PASS — `uv run --offline --frozen --project skills-ref-validation --python 3.13 skills-ref validate ./agent-skills/loomspan-console`.
- PASS — `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework` with Maven offline — Pinned Framework source compiled and the real Chromium smoke passed.
- FAIL then PASS — `npm --prefix web run test:e2e` — The initial run had one five-second pairing timeout and 39 passes while two clean builds were in progress. The full rerun after the JVM build passed all 40 tests, including the pairing case.
- PASS — `git diff --check` in Cloud and `git -C ../loomspan-framework status --short` from the Cloud root. Inspected pending untracked source separately against the pinned Framework import.
- NOT RUN — Hosted GitHub Actions, macOS/Linux native packaging and aggregation — Await developer push or manual dispatch and hosted access to the Framework pin.

## Residual Risks and Optional Developer Checks

- Verify hosted access to the Framework pin and the other native runners after the developer pushes. The macOS DMG and combined checksum artifact depend on those runs.
- A developer may exercise an approved non-production HTTPS target. Local tests exercised authenticated HTTPS with test CAs and both untrusted-certificate and hostname rejection.

## Disposition

- `fixes-applied`

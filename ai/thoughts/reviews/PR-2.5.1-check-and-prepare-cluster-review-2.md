# PR 2.5.1 code review — cycle 2

## Scope and Repository State

Reviewed ticket-scoped changes against `7accd49` in the local Cloud checkout. No staged work was present. The review included the untracked Go command, CLI and resource checks, the checked-in namespace manifest, the modified kubectl fixture, the runbook and the research and plans. Previous review artifacts were excluded. The [Phase 5 installer contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud) governs this cluster operator workflow. The browser, REST and MCP paths continue to serve application users under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Findings

### [P2] Confirm the engine Namespace retains restricted Pod Security after apply

- Location `platform/deploy/k3s/prepare.go:33`.
- An existing cluster can have namespace mutation admission that replaces the submitted engine enforcement label with `baseline`. The API apply still succeeds and returns the stored Namespace.
- Prepare checked the response only for resource names and deletion state, so it reported success with weakened engine Pod Security. That violates the ticket's Prepare acceptance criterion.
- A fixture changing the enforcement to `baseline` reproduced exit zero and the success message while preserving the original submitted manifest in the request trace.
- Verify the returned engine namespace enforcement label and fail with a namespace-specific diagnostic when it differs from `restricted`.

### [P3] Assert independent verified observations at the start of their report lines

- Location `platform/deploy/k3s/cli_test.go:115`.
- In the missing, forbidden or malformed resource cases, the expected exit is already nonzero. The substring `verified  Traefik deployment` matches `unverified  Traefik deployment` too. The case could therefore pass despite misclassifying an independent healthy prerequisite.
- Anchor the asserted independent status rows to the preceding newline. The report prints the context before any prerequisite row.

## Findings Resolved in This Context

Prepare now checks the engine enforcement label from the existing apply response. `TestGoInstallerPrepareWeakenedEngineNamespace` exercises the false success and verifies a single apply with the restricted label in its submitted manifest. The check fixture now requires exact status boundaries for the independent observations. The runbook describes how to handle an admission change. A fresh pass over the diff found no remaining actionable issues in this context.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Fresh and failed checks identify the explicit context, distinguish statuses and make zero writes. | `Run` requires and prints the context. `inspectCluster` and `readResource` issue only named reads, and the report distinguishes deferred live checks and operator-provisioned inputs. | `TestGoInstallerArguments`, `TestGoInstallerCheckBeforePrepare`, `TestGoInstallerCheckCapabilities` and the check-after-prepare fixture assert status and read boundaries. | Implemented |
| Prepare permits operator inputs and repeat Prepare preserves them and restricted engine Pod Security. | `prepare` submits only the two Namespace documents with server-side apply, checks the returned namespace identities, deletion timestamps and engine enforcement. | `TestGoInstallerPrepareRepeat` compares both Secret objects and namespace settings after repeat apply. Conflict, terminating namespaces and weakened admission responses exercise failure and retry boundaries. | Implemented |
| Initialization can recheck current prerequisites without depending on a stored result. | `inspectCluster` uses the named current kubeconfig context and takes the designated issuer. It holds no persisted result. | Fixture runs Check from fresh and prepared state. PR 2.5.2 owns the Initialize caller. | Implemented |

## Active Project Guardrails

The design lens records none. The operator supplies the kubectl context and issuer. The CLI reads no install Secrets, emits no resource payloads, and leaves storage and workload ownership to later tickets. There is no additional Go module dependency or compatibility shim. The retained PowerShell entry point remains the current full lifecycle implementation until PR 2.5.11 establishes cutover evidence.

## Open Questions and Assumptions

No developer decision is required. The local fake establishes the command boundary and the specified response handling. Kubernetes admission, field ownership and effective storage behavior require a disposable cluster rehearsal.

## Verification Results

- FAIL as expected before the fix — `go test ./deploy/k3s -run '^TestGoInstallerPrepareWeakenedEngineNamespace$' -count=1` returned exit zero and printed the success message.
- PASS — `go test ./deploy/k3s -run '^TestGoInstaller' -count=1`.
- PASS — `go test ./deploy/k3s ./cmd/loomspan-installer -count=1`, including the PowerShell installer fixtures.
- PASS — `go run ./cmd/loomspan-installer --help`.
- PASS — `go build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-review2-$installerArchitecture") ./cmd/loomspan-installer` with `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` set to `amd64` and `arm64`.
- PASS — `git diff --check`.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify`. Step 4 recorded Windows ACL failures and the pinned Node version blocker in [implementation verification](../plans/PR-2.5.1-check-and-prepare-cluster-testing.md#implementation-verification).

## Residual Risks and Optional Developer Checks

PR 2.5.11 owns live Linux and WSL2 rehearsal, real namespace admission and server-side field ownership, and cross-node file locking. Combined-platform verification remains assigned to PR 2.5.6 and PR 2.5.17 on a host with the required tools and Windows ACL support. PR 2.5.19 owns public-path verification.

## Disposition

`fixes-applied`. A fresh independent context must review the updated diff.

# PR 2.5.1 K3s cluster check and namespace preparation review, cycle 3

## Scope and Repository State

Reviewed the local working tree against clean starting commit `7accd49` on `main`. The index had no changes. Product changes include the installer executable, argument parsing, prerequisite inspection, kubectl wrapper, namespace application, local fixtures, and the checkout instructions. The ticket, research, implementation and testing plans, Phase 5, and the relevant installation and storage contracts define the expected behavior. No live cluster was used.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Check a fresh cluster, including missing prerequisites, with zero writes and distinct statuses | `cli.go:24` requires a context and valid issuer name. `check.go:26` reports named observations and live verification limits. `kubectl.go:61` issues a named GET without stdin and distinguishes empty, invalid, and failed results. | `TestGoInstallerArguments` proves bad input and help make no kubectl calls. `TestGoInstallerCheckBeforePrepare` checks healthy, missing, forbidden, and malformed responses, exact read-only arguments, and unchanged state. `TestGoInstallerCheckCapabilities` checks version, readiness, provider, timeout schema, and issuer boundaries. | Implemented |
| Prepare namespaces before operator Secret provisioning and preserve inputs and engine Pod Security on repeat | `prepare.go:15` applies the two embedded Namespace documents using the existing field manager. It checks the response for both namespace identities, absence of deletion, and restricted engine enforcement. The manifest contains only the two names and the engine enforcement label. | `TestGoInstallerPrepareRepeat` checks the submitted resources and preserved Secret documents and security labels, then runs a read-only Check after Prepare. The apply-failure, terminating-namespace, and weakened-enforcement tests withhold success. | Implemented |
| Keep deployment prerequisites distinct from installation inputs and runtime behavior | `check.go:26` reports live-only observations and the post-Prepare inputs separately. `inspectCluster` can supply fresh observations to Initialize in PR 2.5.2. The runbook links to the live probe and input provisioning. | The fresh fixture omits installation namespaces and Secrets. The check succeeds when the named API evidence exists and diagnoses live-only observations independently. | Implemented |

## Active Project Guardrails

The design lens has no active guardrails. The command is an operator installation workflow under the Phase 5 contract. The browser, REST, and MCP contract continues to apply to application capabilities. The CLI uses the operator's explicit kubeconfig context and existing kubectl authentication. It avoids Secret and Longhorn share-manager Pod reads and emits prerequisite diagnostics without dumping resource payloads. The Phase 5 cutover ticket owns PowerShell retirement. [Phase 5 installer scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud) · [Application interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Open Questions and Assumptions

None requiring a developer decision. The fixture models submitted resources and selected response data. Kubernetes field ownership, admission, issuer behavior, and cross-node storage semantics remain runtime observations.

## Verification Results

All Go commands below ran from `platform`.

- PASS — `go test ./deploy/k3s -run '^TestGoInstaller' -count=1` — 16.525 seconds.
- PASS — `go test ./deploy/k3s ./cmd/loomspan-installer -count=1` — the K3s package, including the PowerShell fixtures, took 131.982 seconds. PowerShell 7.6.9 was available.
- PASS — `go run ./cmd/loomspan-installer --help` — printed both supported commands.
- PASS — `$env:GOOS='linux'; $env:GOARCH='amd64'; $env:CGO_ENABLED='0'; go build -o (Join-Path ([System.IO.Path]::GetTempPath()) 'loomspan-installer-review3-amd64') ./cmd/loomspan-installer`.
- PASS — `$env:GOOS='linux'; $env:GOARCH='arm64'; $env:CGO_ENABLED='0'; go build -o (Join-Path ([System.IO.Path]::GetTempPath()) 'loomspan-installer-review3-arm64') ./cmd/loomspan-installer`.
- PASS — `git diff --check` and `git diff --cached --check` — no tracked whitespace errors. `gofmt -l` produced no output for the new Go files or the changed fixture.
- NOT RUN — `go test ./...` and `go run ./internal/buildtool verify` — Step 4 recorded Windows ACL failures in unchanged standalone packages and a required Node.js 24.18.0 toolchain unavailable on this host. The original checkout also contains an extra generated Framework directory. These failures leave combined-platform verification pending. The targeted installer tests and builds ran independently. [Implementation verification](../plans/PR-2.5.1-check-and-prepare-cluster-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns Linux and WSL2 runtime rehearsal on disposable K3s, actual repeated namespace apply and admission, and the two-node lock contention, release, and atomic rename checks. PR 2.5.2 owns fresh prerequisite validation during Initialize, including when the operator skips Check. [Installer rehearsal](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Initialize](../tickets/PR-2.5.2-initialize-storage-and-credentials.md)
- PRs 2.5.6 and 2.5.17 own combined-platform verification with the pinned toolchain and a host supporting Windows ACL tests. PR 2.5.19 owns public release verification. [Independent versioning](../tickets/PR-2.5.6-version-cloud-independently.md) · [Candidate verification](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md) · [Public release](../tickets/PR-2.5.19-verify-public-beta.md)

## Disposition

`clean`. Both acceptance criteria have executable fixture evidence, the related tests and builds passed, and this context made no implementation changes.

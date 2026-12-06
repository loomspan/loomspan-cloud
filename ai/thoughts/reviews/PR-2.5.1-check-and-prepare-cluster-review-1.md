# PR 2.5.1 code review — cycle 1

## Scope and Repository State

Reviewed the PR 2.5.1 work against the clean local baseline `7accd49` on `main`. The ticket diff contains the Go entry point and its K3s package, the kubectl fixture changes, the runbook preview, and the pipeline artifacts. The index was clean. The namespace manifest and the PowerShell lifecycle entry point are shared baseline inputs. This is the operator installation interface defined in [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud).

## Findings

### [P2] Withhold Prepare success while a namespace is terminating

- Location: `platform/deploy/k3s/prepare.go:15`
- Scenario: An operator repeats Prepare while one of the installation namespaces is being deleted. A metadata patch can succeed even though the namespace cannot accept new objects.
- Impact: The initial implementation printed that both namespaces were prepared and returned success. The operator could then fail to provision the next installation input in `loomspan-management`, or continue toward Initialize with a terminating engine namespace.
- Evidence: A kubectl 1.36.1 call to a loopback HTTP fixture returned exit 0 and included the Namespace deletion timestamp in its JSON apply response. It also raised a deletion warning on stderr. The original code ignored apply output and the process runner dropped stderr on successful exits. The new Go fixture regression reproduced exit 0 for either terminating namespace before the fix.
- Fix: Ask the existing server-side apply for JSON and verify both Namespace responses. Return a specific retry diagnostic for a deletion timestamp. Keep the same manifest, field manager and single apply call.

## Findings Resolved in This Context

The P2 finding is resolved. Both fixtures for an in-progress namespace deletion now report the affected namespace and a nonzero exit after exactly one apply. The runbook says to wait for deletion before retrying. Re-review of the entire ticket-scoped change found no further actionable issues in this context.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Check can run before Prepare and distinguish verified, missing and unverified results without cluster writes. | `cli.go` prints the explicit context, `check.go` inspects seven named resources, and `kubectl.go` distinguishes empty replies, command failures and malformed JSON. Live-only observations remain unverified. | `TestGoInstallerCheckBeforePrepare` proves the exact get-only command sequences, empty manifest input and unchanged fixture across success, absence, Forbidden and malformed JSON paths. `TestGoInstallerCheckCapabilities` covers version, readiness and capability checks. | Implemented |
| Prepare creates both namespaces before inputs, and repeating it preserves the Secrets and restricted Pod Security. | `prepare.go` applies only the existing namespace manifest through `loomspan-installer` server-side field ownership and checks the response for deletion. The manifest declares only the named namespaces and the engine enforcement label. | `TestGoInstallerPrepareRepeat` proves the two exact Namespace documents, one apply per run, rejection of incidental writes via the command trace, preservation of operator Secret fixtures and labels, and a read-only check in the prepared cluster. | Implemented |
| Explicit targeting and failure behavior. | Both verbs pass the chosen context in the argv and retain the operator kubeconfig. Prepare reports success only after the apply response confirms both namespaces. | `TestGoInstallerArguments`, `TestGoInstallerPrepareApplyFailure`, and `TestGoInstallerPrepareTerminatingNamespace` exercise input validation, no force apply, explicit retry after conflicts, and blocked success during deletion. | Implemented |

## Active Project Guardrails

- No active design lens guardrails. Checks inspect prerequisite resources without reading installation input Secrets or Longhorn share-manager Pods. The namespace-only apply contains no credential values. The existing installation path stays available until its explicit PR 2.5.11 retirement gate.

## Open Questions and Assumptions

None requiring developer resolution. Fixture coverage establishes the CLI and kubectl request boundary. Kubernetes admission, field ownership and end-to-end capability verification belong to the scheduled configured-cluster rehearsal.

## Verification Results

All Go commands below ran from `platform`.

- FAIL as expected before the fix — `go test ./deploy/k3s -run '^TestGoInstallerPrepareTerminatingNamespace$' -count=1` — both terminating namespaces returned exit 0 before response validation.
- PASS — `go test ./deploy/k3s -run '^TestGoInstaller' -count=1`.
- PASS — `go test ./deploy/k3s ./cmd/loomspan-installer -count=1` — the related installer packages and shared PowerShell fixtures passed.
- PASS — `go run ./cmd/loomspan-installer --help`.
- PASS — `go build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-review1-$installerArchitecture") ./cmd/loomspan-installer` — `GOOS=linux`, `CGO_ENABLED=0` and `GOARCH` set to `amd64` and `arm64` in separate builds.
- PASS — `git diff --check` from the repository root.
- NOT RUN in this context — `go test ./...` and offline `go run ./internal/buildtool verify`. Step 4 recorded environment failures in existing Windows DACL tests and an offline build that needs a different pinned Node version after clean Framework materialization. [Implementation verification](../plans/PR-2.5.1-check-and-prepare-cluster-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns the live Linux and WSL2 lifecycle rehearsal, real server-side namespace apply and admission behavior, and the cross-node locking and rename probe. No live cluster was contacted.
- PRs 2.5.6 and 2.5.17 own the platform verification in an environment with the required toolchain and Windows ACL support. PR 2.5.19 owns public-path verification.

## Disposition

`fixes-applied`. A fresh independent context must review the updated ticket diff.

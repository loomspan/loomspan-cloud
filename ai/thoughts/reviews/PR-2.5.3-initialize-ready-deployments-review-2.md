# PR 2.5.3 Initialize a usable Full Cloud deployment — Review cycle 2

## Scope and Repository State

Reviewed the installer and runbook changes on `main` relative to `a24da06`. The index was empty. The diff includes changes to CLI dispatch, bootstrap helpers, the retention manifest, the checkout runbook, and the new deployment and rollout files and fixtures. Independently traced the installer through Kubernetes requests, the backend policy command, the maintained manifests, and their runtime probes. Verification used local build and fixture paths.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context changed only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Implementation evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Initialize checks live prerequisites after a stale Check or with Check skipped | `initialize.go:29` and `:302` read required cluster resources before the bootstrap transaction. Invalid cluster state precedes the prompt and workload applies. | `TestGoInstallerInitializePreflight` removes the Longhorn CSI prerequisite on both paths and asserts that no write or prompt follows. | Implemented |
| Withhold the URL while either requested deployment is pending. Report a named failure and preserve state on timeout. | `rollout.go:19` captures both admitted identities. `rollout.go:43` requires exact UID, generation and spec with current and consistent replica counts within one deadline. `cli.go:117` prints the URL only after that gate. | `TestRequestedDeploymentReady`, `TestGoInstallerInitializeRequestedReadiness`, `TestGoInstallerInitializeRolloutTimeout`, and `TestGoInstallerInitializeReportsUnconfirmedDeploymentOnTimeout` cover stale counts, substituted revisions, both hold-and-release orders, timeout naming, and equivalent state after retry. | Implemented |
| Bundled digest pair and independent image overrides | `platform/cmd/loomspan-installer/main.go:12` passes the link-time values. `initialize.go:242` resolves each selection before any Kubernetes access. | `TestGoInstallerInitializeImageArguments` and `TestGoInstallerInitializeImageSelection` exercise invalid inputs, the linked executable, both loopback override references, and a one-sided override. The fixture verifies exact Deployment and companion workload references. | Implemented |
| Preserve routing, isolation, mounted settings and retention | `deploy.go:70` inspects the mounted policy with a bounded, UID-checked Pod lifecycle. `deploy.go:165` preflights routing admission and applies the maintained identity, policies, Services, Deployments and retention with the verified policy. The public host routes through Go and the engine retains its internal listener, authenticated readiness probe and trace-only mount. | `TestGoInstallerInitializeDeploymentGraph`, `TestGoInstallerInitializePolicyInspection`, `TestGoInstallerInitializePreservesRoutingOnAdmissionFailure`, and the backend policy and readiness tests. | Implemented |

## Active Project Guardrails

- The Design Lens records no active guardrails.
- Browser, REST and MCP continue through the Go backend on one HTTPS hostname. The engine listener and retention endpoint remain internal. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Placement and routing](../future/roadmap.md#starting-point-for-placement-and-routing)
- The installer reads only structured budget output from the temporary Pod. Bootstrap inputs and durable state follow the PR 2.5.2 paths. The Go Initialize contract changes directly at this checkpoint, and the earlier PowerShell installer remains available until the stipulated cutover checks. [Phase 5 installer contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Open Questions and Assumptions

None for the ticket. The rollout gate observes Kubernetes Deployment status. Application sign-in and publication remain separate checks. The reachable loopback registry fixture verifies reference selection without exercising image pulls.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`. The K3s package completed in 409.529 seconds, including the PowerShell installer fixtures.
- PASS — `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- PASS — `go -C platform run ./cmd/loomspan-installer initialize --help`.
- PASS — `go -C platform build -o $target ./cmd/loomspan-installer` for `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH=amd64` and `arm64`. Set `$target` to `Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-253-review2-$architecture"` for each architecture.
- PASS — `gofmt -l` over changed and new Go files produced no output. `git diff --check` and `git diff --cached --check` passed.
- NOT RUN — `go -C platform test ./...` in this review. Implementation recorded existing Windows ACL failures, and this review uses the affected installer, Console CLI and backend suites. [Implementation verification](../plans/PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification)
- NOT RUN — `go -C platform run ./internal/buildtool verify`. `node --version` returned 24.22.1 and the repository requires 24.18.0. PRs 2.5.6 and 2.5.17 own combined-platform verification with the pinned tools.

## Residual Risks and Optional Developer Checks

- PR 2.5.8 verifies default and override behavior from unpacked bundles. PR 2.5.11 checks admission, candidate image pulls and running identities, supported Linux and WSL2 installation, and mounted storage behavior on disposable K3s. PR 2.5.19 verifies public GHCR defaults. [Bundles](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Local cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Public release](../tickets/PR-2.5.19-verify-public-beta.md)

## Disposition

`clean`. All three acceptance criteria have executable evidence. This context found no actionable issues and made no implementation changes.

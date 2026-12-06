# PR 2.5.3 code review — cycle 1

## Scope and Repository State

Reviewed the PR 2.5.3 working tree against local commit `a24da06`, including the unstaged and untracked installer code, manifests, fixtures, runbook, and planning artifacts. The staged diff was empty. Traced Initialize from option parsing and fresh preflight through storage checkpoint validation, mounted policy inspection, runtime admission, deployment status polling, and the success message. No live Kubernetes context was used.

## Findings

### [P1] Check routing admission before changing active resources

- Location — [Runtime application](../../../platform/deploy/k3s/deploy.go#L215).
- A retry can find both workloads still running after a prior interruption. Kubernetes admission can change the next engine ingress policy or internal Service response. The original flow validated an IngressRoute dry-run but applied the policy and Services live before validating the admitted specs. An unwanted broader policy or externally exposed Service therefore took effect before Initialize rejected the response.
- A routing fixture initialized successfully, then mutated the admission response on a retry. Both the live policy and the live Service changed in their respective cases despite the CLI returning failure.
- Dry-run the engine ingress policy, the internal Services, and the IngressRoute before live runtime writes. Check live responses as well because admission and state can change after a dry-run.

### [P2] Identify the workload whose readiness read expired

- Location — [Readiness wait](../../../platform/deploy/k3s/rollout.go#L43).
- When one poll observed the backend Ready and the engine pending, a later poll could observe the engine Ready and run out of time before reading the backend. The original pending map retained the prior backend result, resulting in an empty timeout diagnostic.
- A fixture returned an old Ready backend observation, released the held engine, and then blocked the final backend read. Initialize printed `timed out waiting for requested deployments:` without a deployment.
- Track outstanding deployments per polling pass. Clear a deployment only after that pass confirms its requested revision Ready.

## Findings Resolved in This Context

Both findings have regression coverage. The routing test verifies that a failed dry-run preserves the installed object and stops before runtime apply. The deadline test verifies that a blocked read after a previously successful observation names the backend and withholds the Console URL.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Detect missing prerequisites after a stale Check or with Check skipped | `initializePreflight` inspects the selected context on every Initialize before writes or prompt | `TestGoInstallerInitializePreflight` demonstrates both paths and zero writes | Implemented |
| Gate the success URL on both requested workloads and retain state after timeout | Runtime apply captures each Deployment UID, generation and spec. Polling requires current observed generation and total, updated, available and Ready replica counts for the admitted pair | `TestGoInstallerInitializeRequestedReadiness`, `TestGoInstallerInitializeRolloutTimeout`, `TestRequestedDeploymentReady`, and the intermediate-read timeout regression | Implemented |
| Exercise immutable defaults and independent overrides | The installer entry point passes the two compiled defaults and Initialize resolves the selected pair before bootstrap | `TestGoInstallerInitializeImageSelection` runs the linked executable with synthetic digest defaults and uses a reachable loopback endpoint for override references. Fake kubectl verifies submitted references | Implemented |
| Preserve mounted settings, one public hostname, internal engine access, and retention | Mounted policy drives the maintained ingress and workload templates. The management Services stay internal, the engine has no Service, the engine API policy allows the Go pods, and the retention worker and TLS service are applied | `TestGoInstallerInitializeDeploymentGraph`, `TestGoInstallerInitializePolicyInspection`, the admission retry regression, and the real backend policy/readiness and SQLite tests | Implemented |

## Active Project Guardrails

- The design lens has no active entries. The deployment preserves one HTTPS hostname for browser, REST and MCP through Go, with engine communications internal. No application authorization or interface semantics changed. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Placement and routing](../future/roadmap.md#starting-point-for-placement-and-routing)
- Evidence keeps synthetic fixture credentials local and tests the named Kubernetes resources, runtime manifests, and readiness output. The command uses the mounted configuration and existing resource identities.

## Open Questions and Assumptions

The live routing apply still validates admission after the dry-run. Neither request is a transaction across Kubernetes resources. Exercise real admission and runtime behavior during the disposable-cluster rehearsal.

## Verification Results

- Expected pre-fix failure — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializePreservesRoutingOnAdmissionFailure$' -count=1` reproduced unwanted writes to the policy and Service.
- Expected pre-fix failure — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeReportsUnconfirmedDeploymentOnTimeout$' -count=1` reproduced the empty timeout diagnostic.
- PASS — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitialize(PreservesRoutingOnAdmissionFailure|ReportsUnconfirmedDeploymentOnTimeout)$|^TestGoInstallerInitializePolicyInspection$/ingress_dry-run_denied' -count=1 -v`. Confirmed both routing subtests, the timeout case, and the corrected ingress-denial fixture. The first post-fix run exposed that the fixture's IngressRoute denial matched every dry-run. Scoping it to the IngressRoute restored the intended failure path.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`, including existing PowerShell fixtures and all Go Initialize cases.
- PASS — `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- PASS — `go -C platform run ./cmd/loomspan-installer initialize --help`.
- PASS — `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-253-review1-$arch") ./cmd/loomspan-installer` with `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` set to each of `amd64` and `arm64`.
- PASS — `git diff --check`, `git diff --cached --check`, and `gofmt -l platform/deploy/k3s/deploy.go platform/deploy/k3s/rollout.go platform/deploy/k3s/deployment_fixture_test.go platform/deploy/k3s/deployment_test.go platform/deploy/k3s/installer_test.go`.

## Residual Risks and Optional Developer Checks

- PR 2.5.8 verifies default and override selection from unpacked bundles. PR 2.5.11 owns running image identities, real Kubernetes admission, encrypted mounts, and Linux and WSL2 lifecycle checks. PR 2.5.19 owns released GHCR pulls. [Bundle ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Cutover ticket](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Public-path ticket](../tickets/PR-2.5.19-verify-public-beta.md)
- Full Go and buildtool verification were not repeated. Step 4 recorded local Windows ACL failures and unavailable pinned Node.js 24.18.0, with combined-platform verification deferred to PRs 2.5.6 and 2.5.17. [Implementation verification](../plans/PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification)

## Disposition

`fixes-applied`. A fresh reviewer must verify the resulting implementation before commit.

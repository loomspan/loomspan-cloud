# PR 2.5.3 Full Cloud Initialize deployment testing plan

## Change Summary

Initialize proceeds from a completed bootstrap to the mounted-policy runtime graph. It chooses both workload images from the installer defaults or explicit overrides and withholds success until the exact backend and engine Deployment revisions are Ready. Both successful and failing paths use the normal Go CLI dispatcher. [Implementation plan](PR-2.5.3-initialize-ready-deployments.md) · [Ticket](../tickets/PR-2.5.3-initialize-ready-deployments.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Invocation and image identity | Validation failure after writes or an implicit mutable reference; wrong image selected for a workload or companion Job | CLI argument fixture and linked-binary entry-point check; exact submitted image values for defaults, overrides and a one-sided override |
| Storage and prerequisite gates | Stale Check grants permission to write; a rollout timeout rolls back valid data | Fresh preflight false states and event ordering; before/after identity and credential comparisons around held or stalled rollouts |
| Policy and public interfaces | Runtime uses seed data, mismatches the mounted budget, or routes browser, REST and MCP or internal endpoints incorrectly | Inspector fixture, dry-run checks, selected manifests, existing real backend policy test |
| Requested rollout | Aggregate status or a substituted revision satisfies readiness | Held backend/engine fixtures; unit evidence for exact generation, UID, spec and replica accounting; named nonzero timeout |
| Operator scope | Product success requires publication, external sign-in, live secret disclosure or an engine endpoint exposed to the Internet | Success with only workload probes; fixture verifies engine remains internal, existing permissions and retention, plus synthetic inputs only |

## Existing Coverage and Environment Constraints

- The fake kubectl executable runs via `TestMain` and records events in a temp directory. `setupInitialize` creates prepared fixture namespaces and a synthetic YAML input, invokes the real CLI dispatcher, and injects an in-memory prompt. `runFakeBootstrap` validates the explicit fixture context and simulates Longhorn binding and job/credential writes. Extend these fixtures with the new resources and controlled Deployment status. Existing PowerShell tests check routing, mounts, engine credentials, budget transition, and retention. [Shared fixture](../../../platform/deploy/k3s/installer_test.go) · [Bootstrap fixture](../../../platform/deploy/k3s/bootstrap_fixture_test.go) · [Initialize tests](../../../platform/deploy/k3s/initialize_test.go)
- `platform/cmd/loomspan-cloud/main_test.go` already exercises actual `--print-invoke-budgets` policy generation and backend readiness after startup configuration recovers. The Java snapshot readiness script already supplies the required authenticated probe. Use the real fixtures or functions for their own behavior and inspect the probe configuration in the Go installer manifests. [Backend tests](../../../platform/cmd/loomspan-cloud/main_test.go) · [Java readiness script](../../../execution-engine/src/main/docker/snapshot-readiness.sh)
- Local fixture images and synthetic credentials prove manifest selection and control flow. Use a per-test loopback registry fixture serving `/v2/` for override reference availability and confirm its reachable endpoint before use. Fake kubectl examines the submitted references and never pulls images. Deployment and recording actual node/pod image identities use PR 2.5.11’s disposable cluster procedure. There is no implicit kubeconfig access, no real credentials, no remote registry, and no reliance on a Docker daemon in routine tests. [Cutover acceptance](../tickets/PR-2.5.11-verify-installer-cutover.md#acceptance-criteria)
- The previous ticket recorded sandbox Windows ACL failures in unrelated workspace/profile tests and a pinned Node requirement of 24.18.0 for buildtool verification. These are prior observations. Confirm current outcomes in implementation and preserve the exact failure, cause and receiving ticket for any remaining deferred build. [Prior verification](PR-2.5.2-initialize-storage-and-credentials-testing.md)

## Failing Test First

- Name and location — `TestGoInstallerInitializeDeploymentGraph` in `platform/deploy/k3s/deployment_test.go`.
- Type — command integration via the existing fake kubectl.
- Arrange a prepared fixture with the existing valid backend override and synthetic bootstrap resources. Make the first assertion check for a server-side submission of both product Deployment manifests after fresh preflight and storage completion. Before implementation, use only the baseline flag set so the failure proves the missing workload stage. Update the test to pass both image flags once registered.
- The current Initialize completes the bootstrap and exits without applying either product Deployment or printing the Console URL.

## Tests to Add or Update

### 1. `TestGoInstallerArguments` and `TestGoInstallerInitializePreflight`

- Location — `platform/deploy/k3s/cli_test.go` and `initialize_test.go`.
- Reuse the stale-Check and skipped-Check variants. With stale Check, first confirm the fixture Check succeeds, then remove its required prerequisite. With Check skipped, remove the equivalent prerequisite directly.
- Require nonzero status naming the missing or unverified dependency, no success URL, and no persistence or workload mutation. Verify the explicit context on each fixture invocation.
- Exercise missing image pairs, malformed explicit value, explicit empty override, malformed active default and an invalid or zero rollout timeout. Require CLI argument exit status and zero kubectl events or prompt. Check and Prepare run with no build defaults. Preserve invalid input, namespace, issuer, Secret and Certificate-admission tests.

### 2. `TestGoInstallerInitializeImageSelection`

- Location — `platform/deploy/k3s/deployment_test.go` and a command-level linked-binary test in `platform/cmd/loomspan-installer` or the existing fixture runner.
- Provide two distinct synthetic `registry.fixture.invalid/…@sha256:` index identities as build defaults and invoke Initialize with no image flags. Assert exact full refs in returned or submitted backend and engine Deployments, including registry and digest. Confirm selected backend also reaches the bootstrap Jobs, keepalive, policy inspector and retention.
- Run with two explicit registry overrides. Construct them from a disposable loopback listener serving a test `/v2/` endpoint, confirm local reachability, then close servicing at test cleanup. Use distinct refs for each role and the opposite pair as defaults to verify precedence. Exercise one explicit override with the other role remaining on its default. Fake kubectl simulates status only and does no image retrieval.
- Build a Linux or host-native installer with `-X main.defaultBackendImage=… -X main.defaultEngineImage=…` and prove those values reach Initialize via the actual command. Run it with pre-completed synthetic bootstrap state so no tty or live Secret is needed. If the test uses a host binary that cannot run on the runner, exercise the link/run path with the native target separately from cross-builds. PR 2.5.8 reruns the same default/override check in unpacked archives using actual candidate references.

### 3. `TestGoInstallerInitializeDeploymentGraph`

- Location — `platform/deploy/k3s/deployment_test.go` and existing bootstrap fixtures.
- Capture the policy inspector create, read and log request, its UID-guarded cleanup, required dry-run, and actual server-side apply operations. Verify runtime writes follow the storage record and preflight, and restrictive engine ingress and identity precede engine workload. Use the selected context and inherited field manager.
- Supply inspector budgets different from the initial local YAML. Confirm all four ingress routes bind the configured hostname, HTTPS/websecure and correct ingress Secret. Confirm the Publish/Restart 210s budget, browser and general paths, REST Invoke and MCP budgets, readiness and retention exclusions, matching service/Pod budget label, configured Go startup args, and MCP publication floor and high-budget branch.
- Verify engine has the maintained authenticated snapshot readiness command, no engine Service or public ingress, existing Go-only selector/port policy and trace-only mount. Verify backend uses `/readyz`, separated settings/history/shared mounts, distinct credential references, configurable password and optional CA item, and existing internal retention Service and CronJob. A success case has no published-app fixture.
- For a retry with changed mounted timeout values and an existing backend, require a named Reconcile diagnostic without runtime routing change. Verify exact managed workload values in the non-mutated case and rejection if the fixture substitutes explicit engine/Go readiness or mount fields in the returned Deployment.

### 4. `TestGoInstallerInitializePolicyInspection`

- Location — `platform/deploy/k3s/deployment_test.go`; add fast budget parsing checks there or in a focused package test.
- Exercise the inspector Pod terminal success, failed phase, status timeout, inconsistent or malformed JSON, budget label mismatch, and wrong mounted source or admitted Pod command. Include a canonical subsecond duration and overflow bounds via shared timeout validation. Use successful log data with only the budget record.
- Check cleanup of the original UID and refusal to delete a replacement, including error or canceled inspection paths. Assert a failed or mismatched response withholds the URL and runtime writes while completed bootstrap state remains.
- Force the IngressRoute dry-run to fail or change a required managed field. Assert no runtime applies follow. Force one runtime apply failure, check the resource name and withheld success, and confirm completed storage remains usable.

### 5. `TestGoInstallerInitializeRequestedReadiness` and `TestGoInstallerInitializeRolloutTimeout`

- Location — `platform/deploy/k3s/deployment_test.go`; update the shared fixture status handler in `bootstrap_fixture_test.go` or a neighboring fixture helper.
- Capture distinct UIDs and generations for both successful applies. In subtests hold the backend and engine in turn by returning a controlled sequence of status snapshots. The fixture sets the other deployment Ready immediately. Require multiple reads of the held one and verify the CLI has emitted no success while it remains pending. Release the hold by deterministic fixture state or read count before the monotonic deadline. Require exact configured Console origin and successful status only after both requested objects pass. Use an explicit gate or a command event synchronization path, rather than relying on an arbitrary sleep as evidence of a hold.
- Include an old Ready replica plus an updated unready replica and misleading aggregate Available condition; current aggregate ready/available counts cannot mask an extra total replica. Include stale observed generation, zero ready/available, changed UID/generation, or incompatible observed spec. Use a small unit-level table for count combinations where launching a second full bootstrap adds no evidence.
- Keep a rollout pending through the bounded wait. Require nonzero command status, the stalled Deployment resource name, no URL, applied objects still in place, unchanged durable state, and no cleanup other than the original inspector and ordinary bootstrap seed cleanup. Use the sent apply/requested generation and the final fixture state as evidence. Avoid timing-sensitive assertions that include bootstrap time in the rollout deadline.

### 6. Bootstrap and product probe regressions

- Keep historical bootstrap storage and credential assertions in `initialize_test.go`, including retry preservation, invalid bootstrap state, policy preflight and failure before mutation. Adapt successful CLI expectations to the normal finished Initialize and use the bootstrap function boundary where a test covers only its completed state. Maintain PowerShell fixture coverage until PR 2.5.11.
- Run `TestReadInvokeBudgets` and `TestFullCloudReadinessRecoversOnSameListener` for the existing real backend behavior. Keep `TestApplicationHistoryStoreAvailabilityAndRecovery` in the related run for the bootstrap handoff.

## Safe Verification Commands

- Failing test first — `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeDeploymentGraph$' -count=1`.
- Focused — `go -C platform test ./deploy/k3s -run '^TestGoInstaller(Arguments|Initialize)' -count=1`.
- Existing real probe and storage coverage — `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- Related suite — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`, including legacy installer fixtures if PowerShell is present.
- CLI help — `go -C platform run ./cmd/loomspan-installer initialize --help`.
- Native linker smoke — build through `go -C platform build -ldflags "-X main.defaultBackendImage=registry.fixture.invalid/cloud@sha256:1111111111111111111111111111111111111111111111111111111111111111 -X main.defaultEngineImage=registry.fixture.invalid/engine@sha256:2222222222222222222222222222222222222222222222222222222222222222" -o PATH_IN_TEST_TEMP ./cmd/loomspan-installer`. The test supplies a real temporary output path and runs under the fixture's explicit context. Separately compile Linux amd64 and arm64 with CGO disabled and temporary output paths. Report the exact native and cross-build invocations that ran.
- Full safe Go suite — `go -C platform test ./...`. Run for the actual outcome and identify unrelated local failures precisely. Combined-platform `go -C platform run ./internal/buildtool verify` depends on the pinned tools; record the specific unavailable prerequisite and receiver PR 2.5.6 or 2.5.17 if it cannot run.
- Verify terminal output, diff scope and whitespace with `git diff --check` and `git diff --cached --check`.

## Optional Developer Checks

- PR 2.5.11 runs the local image retrieval and records the actual running image IDs, certificate and Pod admission, lifecycle from Linux and WSL2, and encrypted mounts on disposable K3s. Record whether a suitable disposable cluster and registry were available during this ticket, explicitly distinguish fixture override selection from real runtime pulls, and preserve the receiving ticket if the latter cannot run now. An available Docker CLI alone is not this topology.
- PR 2.5.8 repeats both candidate defaults and override entry-point selection from each unpacked bundle. PR 2.5.19 exercises published GHCR references and Full Cloud browser diagnostics. No publication or public network test is part of this run.

## Exit Criteria

- [x] The deployment graph fixture initially fails for missing runtime application after bootstrap.
- [x] Fresh preflight blocks writes with skipped or stale Check. The initialized fixture demonstrates both image paths, one hostname through Go, mounted resource and credential boundaries, and retained durable identities on rollout failure.
- [x] Holding either requested workload gates the URL, releasing it produces the configured URL, and deadline expiry names the pending Deployment with nonzero status while leaving bootstrap and workload state usable.
- [x] Existing related fixtures and backend readiness tests pass. CLI help and Linux target builds pass. Broader verification failures or unperformed checks have an observed cause and receiving ticket.
- [x] The evidence distinguishes fixture state, linked-binary checks, and actual cluster or registry-image runs. No external deployment, publication or operator context is used in automated tests.

## Implementation Verification

- Before the change, `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeDeploymentGraph$' -count=1` failed for the expected reason. Initialize completed bootstrap without applying either product Deployment.
- `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitialize(DeploymentGraph|ImageSelection|RolloutTimeout)$' -count=1` passed. The image test built a host executable from `platform` with `go build -ldflags "-X main.defaultBackendImage=registry.fixture.invalid/cloud@sha256:1111111111111111111111111111111111111111111111111111111111111111 -X main.defaultEngineImage=registry.fixture.invalid/engine@sha256:2222222222222222222222222222222222222222222222222222222222222222" -o <test-temp>/loomspan-installer.exe ./cmd/loomspan-installer` and ran that binary against the explicit fake context with completed bootstrap.
- Final graph and admission coverage passed with `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitialize(DeploymentGraph|PolicyInspection|RequestedReadiness|RolloutTimeout)$' -count=1`. This included rejection of ingress and workload changes, a UDP mutation on the backend Service, asymmetric holds, and durable state across timeout and retry.
- After updating the earlier bootstrap-only expectation, `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeStorageRetry$' -count=1` passed. The retry preserves every original resource besides its completed bootstrap seed, then applies runtime objects.
- Final `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1` passed, including the Go and PowerShell K3s fixtures, the linked-image selection test, and the corrected storage retry test. The K3s package took 421.442 seconds.
- The earlier `go -C platform test ./...` run failed at that old bootstrap-only assertion and on unrelated Windows DACL protection checks. The installer assertion passed its targeted rerun after correction. The unchanged application-client TLS classification test reported an unavailable target in the broad run and passed three isolated repetitions with `go -C platform test ./internal/applicationclient -run '^TestTransportUsesOptionalCustomCAWithoutWeakeningVerification$' -count=3`. PRs 2.5.6 and 2.5.17 own repeating combined-platform checks in an environment that can protect Windows test workspaces.
- `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1` passed.
- `go -C platform run ./cmd/loomspan-installer initialize --help` passed with both image flags and the readiness deadline option. Both target builds passed using `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` set to `amd64` and `arm64` in turn. The build command was `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-253-$installerArchitecture") ./cmd/loomspan-installer`.
- Combined-platform `go -C platform run ./internal/buildtool verify` requires Node.js 24.18.0. The platform Go and npm versions match their pins, while the host supplies Node.js 24.22.1. PRs 2.5.6 and 2.5.17 own verification with the pinned tools and clean materialized Framework inputs.
- The loopback registry fixture verifies installer image selection by reference. No disposable K3s context was supplied. The local Docker Desktop endpoint was unavailable, and no candidate images were pulled. PR 2.5.8 owns the unpacked bundle check. PR 2.5.11 owns local image pulls and running image identities, admission, Linux and WSL2 lifecycle, and storage probes. PR 2.5.19 owns public GHCR verification.

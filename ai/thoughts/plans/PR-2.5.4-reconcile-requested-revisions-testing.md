# PR 2.5.4 installation reconciliation testing plan

## Change Summary

Verify that Go Reconcile can update or finish a compatible installation from the immutable Go bootstrap record and mounted `cloud.yaml`, with closed stdin. A no-op preserves the same workload revisions, and an image update waits for both new revisions even while an older Pod is Ready. A timeout-policy change drains both old workloads and switches the matching public transport before starting either replacement. Every refusal or retry must preserve the recorded volumes, mounted data and credential values. [Ticket](../tickets/PR-2.5.4-reconcile-requested-revisions.md) · [Implementation plan](PR-2.5.4-reconcile-requested-revisions.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Installed inputs and storage | Bootstrapping from a different seed, using default capacities, or replacing an existing binding could discard durable state. | Bootstrap nondefault capacities and Secret keys with a Go fixture once, then reconcile without provisioning flags, seed or input stream. Compare recorded resources and force binding mismatches before the policy inspector can run. |
| Secrets and TLS | A retry can rekey the installation or copy an invalid surviving key. | Compare values in memory and record only equality. Assert a single copy repairs using the existing marker. Check incompatible credentials fail before deployment mutations. |
| Requested readiness | Older Ready Pods or a single healthy Deployment can cause premature success. | Hold each revision with an old Ready replica and release it after observing new admitted specs. Inject a timeout and then retry the same revision. |
| Coupled timeout policy | The old engine, backend, or public path can serve under inconsistent settings. | Assert dry-run, full engine drain, full backend drain, correctly linked Service and route, obsolete Service cleanup, then replacements. Assert stored `cloud.yaml` inspection and matched backend args and ingress budgets. |
| Retry safety | A partially completed drain or apply can leave zero replicas or stale Invoke Services. | Interrupt after one workload is stopped and after a requested revision is applied. Verify the retry applies the intended state without creating volumes or keys. |

## Existing Coverage and Environment Constraints

`setupKubectlFixture` and `TestMain` in `platform/deploy/k3s/installer_test.go` run the Go test executable as fake kubectl under an isolated context. `initialize_test.go` configures the Go bootstrap and records compatible encrypted bindings, credential checks and failures. `deployment_test.go` checks selected images, the mounted-policy inspector and requested readiness. `deployment_fixture_test.go` simulates Deployment generation and observed replica state. The older `TestInstallerMissionTimeoutRollout` and `TestInstallerRejectsStorageDrift` exercise the established PowerShell ordering and refusal cases. Keep those tests running while `pwsh` is available.

The fake does not start containers, execute the storage Job or reproduce actual controller and server-side apply semantics. Compare fixture-side mounted content and synthetic identities. Existing backend tests cover real SQLite files, mounted policy, and readiness. Actual Pod UIDs, trace and pack access, encryption and network enforcement belong to PR 2.5.11 on a disposable environment. Use the previous Windows ACL and Node.js observations only to interpret results that recur. [Research](../research/PR-2.5.4-reconcile-requested-revisions.md) · [PR 2.5.3 verification](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification) · [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Failing Test First

- Name `TestGoInstallerReconcileNoOp`.
- Type Go CLI integration through the existing fake kubectl.
- Location `platform/deploy/k3s/reconcile_test.go`.
- Arrange an initialized Go installation with healthy backend and engine, nondefault distinct capacities, named input Secrets and an optional CA key. Snapshot durable and workload state. Run `reconcile --context <fixture>` with the same image pair and a prompt that fails the test if called. Require exit 0 and the existing Console hostname, unchanged identities and Pod templates, no scaling, and no extra read pass to wait for a new revision. Set no initial configuration path and supply no operator input.
- Expected pre-change failure is invalid command or missing Reconcile dispatch. Prove this failure before implementing the CLI path.

## Tests to Add or Update

### 1. `TestGoInstallerReconcileArguments`

- In `platform/deploy/k3s/reconcile_test.go`, use existing argument/help fixture assertions. Prove that help, missing context, invalid timeout or image, and unavailable default for a missing override have defined outputs and produce no kubectl event. Reject unsupported provisioning flags and extra positional arguments. Verify linked default and independent override behavior through the full fixture runs.
- For successful closed stdin, use a built binary with a closed/nil stdin against an isolated fixture prepared by the test, or use the in-process CLI with a failing prompt callback and an executable invocation to verify the command's wiring. Keep the fixture context explicit and assert the same context is reported and used for each kubectl event.

### 2. `TestGoInstallerReconcileNoOp`

- In `platform/deploy/k3s/reconcile_test.go`, extend the red test to compare the record UID and data, StorageClass, claim and PV UIDs, Longhorn handles and UIDs, share Service and trace binding identities, original credentials and their Secret UIDs, the durable YAML fixture, installed Certificate UIDs, and recorded keepalive. Delete the local seed path before running Reconcile. Compare stored values and serialize only equality results.
- Verify the runtime graph uses the installed hostname and operator-supplied Secret/key settings, with read-only config, separate read/write history, and the trace-only engine mount. Change the requested backend image in an update case and confirm the checkpointed keepalive and recorded backend image are still historical.
- Require no runtime Deployment template changes, no scales, no new observed generation, no added rollout-poll iteration, no bootstrap or credential writes, and no prompt. The temporary read-only policy inspector can be created and removed by UID. Allow admission dry-runs and idempotent applies. Assert the stable simulated revision and template. PR 2.5.11 checks actual Pod UIDs.

### 3. `TestGoInstallerReconcileRequestedRevisions`

- In `platform/deploy/k3s/reconcile_test.go`, reuse the held fixture in `deployment_fixture_test.go` to run compatible image updates. In separate subtests hold engine and backend. For the held resource represent new admitted Deployment generation and old Ready availability with missing updated/observed revision evidence. Prove success and URL are absent after reading both requested Deployment statuses. Release the hold, verify the new admitted generations are observed and each requested image reached its intended Deployment, then require success and the Console URL.
- Confirm a changed image alone does not scale both deployments down. Capture context, references, and generation/replica facts without originating image pulls or real cluster requests. Existing `TestRequestedDeploymentReady` covers status shapes and a changed UID or spec.

### 4. `TestGoInstallerReconcileMissionTimeout`

- In `platform/deploy/k3s/reconcile_test.go`, set mounted policy through the existing inspector simulation. Use realistic timeout values with public budget below and above 210 seconds, plus a change in the default alone while the maximum and Service name remain the same. Inspect the generated backend args, `loomspan.ai/invoke-budget-ns` selector and labels, MCP timeout floor, REST Invoke per-route read/write budgets and the existing streamed/default and Publish/Restart routes on the same hostname. Use `TestReadInvokeBudgets` and the canonical inspector payload to verify the maximum plus 15 second engine budget and plus 30 second public budget use the same mounted pair. Runtime carries forward the isolated engine snapshot and public/browser routing.
- Reuse and extend the scale and selected Pod fixture in `installer_test.go` and `deployment_fixture_test.go`. Hold each old Pod for a read after the zero-scale status. Require no backend scale while an engine Pod remains and no live route switch while either Pod remains. Compare event order for all dry-run routing checks, engine drain, backend drain, new Invoke Service, new IngressRoute, eligible obsolete Service cleanup, and both desired applies. Test matching labels with a malformed or unrelated Service name and a valid name without ownership labels. Keep the current Service and all noneligible Services. Require the old eligible Service deletion to carry its UID.
- Simulate `spec.replicas` ownership moving to the scale manager. Apply the replacement templates at the observed zero count and verify that both new templates are admitted before either guarded scale up. Verify retry when the backend is already staged but failed to start.
- Exercise altered Kubernetes routing admission and invalid mounted policy. Confirm no `scale`, live runtime apply or managed Service delete. Include a potential stale or replaced Deployment observation in the drain fixture when convenient to exercise the resource identity guard. Avoid wall-clock sleeps as synchronization when an event predicate or controllable mock observation can establish ordering.

### 5. `TestGoInstallerReconcileRejectsIncompatibleState`

- In `platform/deploy/k3s/reconcile_test.go`, table-drive early refusals through existing fixture mutation helpers. Include missing, incomplete or malformed state, replaced namespace or both claim/CSI modes' identity checks, a drifted or absent trace projection or share endpoint, a missing or replaced passphrase or variable key, and invalid or disagreeing Console copies. Assert errors identify the relevant recorded state or resource and withhold success. Check the operation log for no new inspector, scale, live apply or repair. Read-only requests and server dry-run Certificate preflight are allowed.
- For one missing Console key copy with an otherwise valid record, assert the new copy matches the surviving marker-bound value. Check both persist without a second write on a repeat. A state/storage failure with one missing copy must withhold repair until validation succeeds. Never include base64 Secret payloads, file contents or keys in failures.

### 6. `TestGoInstallerReconcileRetry`

- In `platform/deploy/k3s/reconcile_test.go`, allow an update to be admitted and hold one requested revision through a bounded timeout. Require nonzero status, the specific stalled deployment, no URL, intact desired requests and unchanged stored identities. Clear the hold and repeat with the same inputs. Require stable new Deployment UID and generation, no new scale for the image-only retry, preserved records and Secret values, and success.
- Simulate incomplete runtime apply after Initialize completed bootstrap, with one or both Deployments absent. Reconcile with no local seed and verify completion after the normal requested wait. Interrupt the coordinated policy rollout once after engine scale-to-zero or later during routing/cleanup. Verify a retry preserves the same data, safely completes drain, applies the new pair, and leaves no eligible stale Service. The fixture can fail a scale or live apply deterministically without waiting through a real engine termination window.
- Reuse existing fixture evidence for durable mount identity and verify both real SQLite tables in `internal/cloudbackend/application_history_test.go`. A fake deployment does not establish successful recovery of application-serving state. PR 2.5.5 and PR 2.5.11 own the corresponding recovery and configured-environment verification.

## Safe Verification Commands

Run these from the repository root. The fixture commands must use fake kubectl and require no registry, PostgreSQL instance, Supabase, or cluster context.

- Failing test first `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcileNoOp$' -count=1`.
- Focused `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile' -count=1`.
- Backend evidence `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1`.
- Related Go and PowerShell coverage `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`.
- CLI smoke `go -C platform run ./cmd/loomspan-installer reconcile --help`.
- Linux builds in a child PowerShell process using `$env:GOOS = 'linux'`, `$env:CGO_ENABLED = '0'`, and `$env:GOARCH` set to `amd64` and `arm64` in turn. Run `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-pr254-$env:GOARCH") ./cmd/loomspan-installer` for each target. Record the output and exit. Build success establishes target binary generation. PR 2.5.11 and PR 2.5.18 handle configured runtime claims. [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md) · [PR 2.5.18](../tickets/PR-2.5.18-verify-native-arm-beta.md)
- Full safe Go suite `go -C platform test ./...`. Record actual results and diagnose changed-package failures. Prior unchanged Windows workspace ACL errors were recorded for follow-on combined-platform verification. Check pinned local requirements before `go -C platform run ./internal/buildtool verify`. If blocked, record the actual local pin or input issue and receiving PRs 2.5.6 and 2.5.17.
- Git and format checks `git diff --check`, `git diff --cached --check`, and `gofmt -l` on touched Go files.

## Optional Developer Checks

- PR 2.5.11 owns the disposable Linux and WSL2 cluster procedure. Record actual backend and engine Pod UIDs and generations before and after no-op, during an old Ready-to-new-revision update, during a refused storage identity change, and after reuse following a timeout. Confirm stored pack, trace, YAML and SQLite history access. Use equality results for credentials. Check route read/write budgets and actual browser, REST and MCP paths on the same public origin. [Installer cutover ticket](../tickets/PR-2.5.11-verify-installer-cutover.md)
- PR 2.5.8 owns unpacked binaries and PR 2.5.19 owns released defaults and real public image pulls. No sync or public operation is part of this run. [Installer bundle](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Public beta](../tickets/PR-2.5.19-verify-public-beta.md)

## Implementation Verification

- Before implementation, `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcileNoOp$' -count=1` failed with exit 2 and `Unknown command "reconcile"`.
- `go -C platform test ./deploy/k3s -run '^TestGoInstallerReconcile' -count=1` passed. The no-op exercised a checkout CLI with closed stdin and exact equality of installed objects. Held and expired revisions withheld the URL. Policy transitions observed both Pod drains before routing switched, guarded obsolete Service cleanup by UID, and staged both stopped templates before restarting them. Retries preserved the original storage and credentials. Refusals named the retained PV, missing or changed recorded resource, or rejected routing prerequisite before any dependent workload change.
- `go -C platform test ./cmd/loomspan-cloud ./internal/cloudbackend -run '^(TestReadInvokeBudgets|TestFullCloudReadinessRecoversOnSameListener|TestApplicationHistoryStoreAvailabilityAndRecovery)$' -count=1` passed the backend budget and readiness checks and the real SQLite history test.
- `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1` passed, including the existing PowerShell installer fixtures. The K3s package took 583.7 seconds.
- `go -C platform run ./cmd/loomspan-installer reconcile --help` passed. With `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` set to `amd64` and `arm64` in turn, `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-pr254-$env:GOARCH") ./cmd/loomspan-installer` passed for both targets.
- `git diff --check`, `git diff --cached --check`, and `gofmt -l` on the touched Go files passed.
- `go -C platform test ./...` passed the K3s package in 550.4 seconds and passed `internal/applicationclient`. The broader run exited nonzero after reproducing the existing Windows sandbox failure `path DACL is not protected` in unchanged profile and workspace tests, including `internal/agenteval`, `internal/traceanalysis`, and `internal/workspace`. PRs 2.5.6 and 2.5.17 own combined-platform verification on a host that supports the required ACLs.
- `go -C platform run ./internal/buildtool verify` was deferred to PRs 2.5.6 and 2.5.17. The local module Go and npm versions were 1.26.5 and 12.0.2. The build tool requires Node.js 24.18.0, and the host supplies 24.22.1.

## Exit Criteria

- [x] The no-op acceptance test first fails because Reconcile is missing, then passes with closed stdin, unchanged storage and durable installation configuration, no prompt, and unchanged requested workload generations.
- [x] Each old Ready hold withholds success until both requested revisions are verified. A timed-out request preserves its desired state and names the unready deployment. A compatible retry retains storage and keys and resolves the same request.
- [x] A timeout edit is reflected across engine exchange, backend, MCP and REST ingress budgets. Neither workload restarts until both old workloads drain and new routing is applied. A refusal occurs before live workload changes when storage or preflight is incompatible.
- [x] The local targeted and related suites, CLI help, cross-builds, and diff checks pass. Broader verification outcomes and any environmental blockers identify exact commands, causes and receiving tickets.
- [x] No routine verification uses live clusters or exposes credential bytes. Fixture evidence and configured-environment observations are reported separately.

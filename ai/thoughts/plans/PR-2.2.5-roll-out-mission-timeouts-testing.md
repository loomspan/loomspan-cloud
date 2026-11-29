# Installation restart and Invoke transport budgets testing plan

## Change Summary

Prove the mounted policy is the single source for installed Invoke transport budgets. Verify that the normal installer restarts both processes when that policy changes and exposes the new maximum only through matching ingress. Keep engine drain and other routes independent of the installed policy.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| YAML and budget calculation | Defaults applied together, parse drift, fractional rounding, or duration overflow | Table tests for shared inspector and startup decoding |
| Server and client timing | Fixed constants remain on the real path, or an earlier request deadline is lost | HTTP middleware and authenticated loopback tests, plus signed deployed Invokes |
| Workload restart | Changed YAML leaves old Pods serving, scale returns before old Pods exit, or invalid config causes downtime | Production PowerShell against the local fake kubectl |
| Traefik convergence | New high-budget Go pods receive traffic from an old lower-budget Invoke router | Rendered route/service isolation and installed old/new live budget checks |
| Startup after edit | Preflight reads a different mounted pair from the pod or reload applies it early | Readiness retry and existing reload tests, running and restarted fixture behavior |
| Saved settings | Lowering the maximum rejects the installation or overwrites a stored override | Signed REST and real authenticated Engine generation evidence with Postgres |
| Shutdown | Transport increase widens shutdown or new Go terminates before Java can drain | K3s property/grace assertions, pinned lifecycle tests, and engine-first installer ordering |

## Existing Coverage and Environment Constraints

`platform/internal/cloudbackend/http_policy_test.go` covers exact POST routes, preservation of earlier deadlines, incomplete uploads and stream behavior. `invocation_deadline_test.go` has opt-in real-time TLS checks. `platform/deploy/k3s/installer_test.go` runs the real PowerShell installer with a scoped local kubectl fixture. `phase1-acceptance/verify.py` uses disposable K3s, real Traefik, signed owners, real Postgres and a pinned Java wrapper. Its existing preset uses the same 33-second slow echo and checks the actual priority-200 route.

The Go configured integration suite needs the locally prepared database and the verified PR 2.2.4 Java JAR. The K3s smoke run needs that JAR and adjacent test classes and provenance, Docker with its local daemon, cached images matching the runner's digest allowlist, Python 3.13, PowerShell, OpenSSL and the checked Traefik CRD/RBAC fixture input. It uses the existing uniquely named node and ephemeral loopback port. Its node uses prebound host storage. The production Longhorn path is covered for command ordering and preservation by installer fixture tests. No external cluster or operator Secret is required.

## Failing Test First

- Name `TestHTTPResponseBudgets` with a configured 120s installation maximum case.
- Type HTTP middleware unit test.
- Location `platform/internal/cloudbackend/http_policy_test.go`.
- Arrange, act, assert by passing an Invoke POST through the production-serving policy against an initialized startup maximum of 120s. Capture the handler's request deadline and the writer deadlines. Expect approximately 150s from request start.
- Expected pre-fix failure is the current 90s deadline. Make the setup use the real production selection path and avoid overwriting the runtime from inside the handler. Also add a fake Reconcile red case if practical before editing the installer. It must repro a changed pair with no scale and a fixed 90s ingress value.

## Tests to Add or Update

### 1. `TestMissionTimeoutStartupConfig` and `TestReadInvokeBudgets`

- Type parser and budget unit tests.
- Location `platform/internal/cloudconfig/config_test.go`, with command output coverage in `platform/cmd/loomspan-cloud/main_test.go`.
- Confirm absent fields produce 60s/120s and 135s/150s budgets. Confirm 60s max produces 75s/90s. Confirm larger and smaller maxima change both clocks, including a nonwhole duration that yields a nonwhole budget.
- Prove explicit units, separate defaults, zero/negative failures, equality, duplicate fields, and both the largest representable maximum plus 30s and the next nanosecond. Require the error to name the maximum setting. Check the input form and canonical JSON output against the actual production command.
- Test the timeout-only inspector without DB or credentials, including valid unrelated fields and policy errors. Verify the startup reader still validates unrelated fields and reports invalid startup through existing paths. Check no raw config text appears in stdout for a failed query.

### 2. `TestHTTPResponseBudgets`, startup readiness, and `TestInvokeOutboundDeadline`

- Type server unit and integration, authenticated local HTTP/1.1 and TLS.
- Locations `platform/internal/cloudbackend/{http_policy_test,startup_test,invocation_deadline_test}.go` and `platform/internal/applicationclient/invocation_test.go`.
- Derive deadlines from a stable installed pair and prove the actual production path sets both upload and response socket deadlines. Include matching routes, wrong verb, extra path, existing 210s Publish, earlier request deadline, stream flushing and the inclusive upload limit.
- Initialize Go with an expected pair that differs from the durable file. Observe 503 readiness and zero DB dials until a corrected file is read. Verify readiness succeeds. While serving, edit the same startup pair and reloadable values, then assert only reloadable values change.
- Use small supplied budgets in normal tests to prove stalled headers and incomplete bodies expire and report the existing unknown outcome after exactly one exchange. Preserve the existing opt-in 75s delay test at max 60s. Cover smaller and larger installed budgets and that the regular Console peer header timeout does not truncate a longer authorized engine exchange. Keep a bounded future endpoint capable of cancellation and avoid sleeps near scheduler tolerances where existing fixture channels can coordinate.
- Check Validate and engine Publish still use separate 30s contexts and public Publish 210s. Use existing tests and settings symbols, rather than making these operations part of the dynamic Invoke policy.

### 3. `TestInstallerMissionTimeoutRollout` and existing installer suite

- Type production PowerShell contract tests against local fake kubectl.
- Location `platform/deploy/k3s/installer_test.go`.
- Feed realistic policy values from the fake inspector. Assert it reads the durable mount and uses the requested Cloud image, IAM token disabled, no Secret/application/trace/recovery mounts, bounded wait and cleanup on failure. In Initialize/Recover assert bootstrap/recovery config comes from the mounted claim.
- Verify that a policy validation or exact ingress dry-run error causes no scale or Deployment application and preserves storage/Secrets.
- For a changed pair, assert engine scale-to-zero and old pod exit precede stopping Go. Simulate a terminating Pod after controller replica status changes and require the installer to wait. Require matching Service and ingress writes before either replacement Deployment is started. Check old and new pod labels and disjoint Service selectors after maximum change. Verify the normal router excludes precisely Invoke and readiness. Assert exact public seconds and native Service routing.
- Cover growth, reduction, default-only change with the same maximum, unchanged pair, absent workload, already-zero replicas, and interrupted install before/after rendering. Use fake sequencing failures to prove upstream errors stop downstream writes and a rerun can converge. Check ordinary Reconcile retains existing storage identities and does not inspect Postgres or generation state.
- Inspect the Java Deployment for the ordinary shutdown path, explicit 75s termination grace, and absence of any configuration overriding the 60s drain from the timeouts.

### 4. Disposable ingress policy rollout

- Type integrated signed REST under the real K3s Traefik, Go backend, Postgres and Java engine.
- Locations `platform/deploy/k3s/phase1-acceptance/verify.py` and `verify.ps1`.
- Reuse the pinned runner's existing fixture images, workload mutation boundaries, TLS signed owner fixture, durable mount and cleanup. Select the new timeout rollout route explicitly. Record active Traefik priority-200 deadlines and use actual HTTP round trips, including a successful invocation through the correct router, as evidence.
- In a single JVM, stage/publish in two private namespaces. At configured default 15s/max 60s, verify the inherited 33-second call reaches Framework mission timeout and the 50s-override call succeeds. Assert live read/write 90s. Use unique stable response evidence and authenticated snapshot observations rather than elapsed wall time alone.
- Edit the durable startup pair to 40s/90s without restart. Apply a would-be-too-large Manager override to record the old public policy still rejects above its limit. Confirm the live route remains 90s. When needed stage a fresh revision to prove the running Go process still publishes with the old default after the edit, rather than inferring startup retention solely from an already active generation.
- Restart both workloads normally in the fixture and prove changed Go Pod UID and Java instance identity. Observe live read/write 120s. Publish a changed revision in the inherited app, record active 40s, and confirm the same slow call now succeeds. Set or retain an explicit 50s saved override for the second namespace under the increased maximum.
- Edit to 15s/25s and restart both again. Observe live read/write 55s and a valid authenticated route. Check the saved 50s DB value is unchanged. Publish a fresh revision for that namespace. Confirm active 25s on its new Java generation and the timeout response for the same slow call. For this ticket, use explicit fresh publishes to populate replacement engines. Automatic recovery of the prior version, in-transit application Restart, and its status views are exercised in the Phase 2 closeout.
- Confirm replacement runtime cannot use an old Invoke service after a budget change. Probe the newly rendered Pod and Service policy pairing and capture each live router value after convergence. Keep the fixture node, Secrets, ingress and file updates isolated and clean them using the existing cleanup.

### 5. Fixed shutdown drain

- Type pinned Framework lifecycle and settings integration tests, plus K3s configuration contract.
- Locations `execution-engine/src/main/resources/application-k3s.properties`, `platform/deploy/k3s/manifests/engine.yaml`, and the pinned Framework test sources.
- Check the published K3s profile supplies `loomspan.shutdown.timeout=60s` while the engine Deployment allows 75s for ordinary termination. Verify `FrameworkExecutionLifecycleTest` and `FrameworkShutdownIntegrationTest` cover admission closure, shared drain deadline, existing mission deadlines and interruption at the drain limit. Use `LoomspanSessionPropertiesTest` to prove separately bound mission and drain properties. Keep the tests independent of installer timeout increases and decreases. Avoid slowing the default Go suite with a minute-long fixed-drain wait.

## Safe Verification Commands

- Focused Go — `go -C platform test ./internal/cloudconfig ./cmd/loomspan-cloud ./internal/applicationclient ./internal/cloudbackend -run 'MissionTimeout|InvokeBudgets|HTTPResponseBudgets|InvokeOutboundDeadline' -count=1`.
- Installer — `go -C platform test ./deploy/k3s -count=1`.
- Full Go — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned Java integration environment. Use the required local loopback permissions. Continue to treat the scheduler-dependent long timing tests as opt-in.
- Long engine budget regression — with `LOOMSPAN_TEST_INVOKE_DEADLINE=1` use `go -C platform test ./internal/cloudbackend -run '^TestInvokeOutboundDeadline$' -count=1 -timeout=4m`.
- Java — use the verified PR 2.2.4 offline reactor and local Maven cache. Run `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl framework '-Dtest=FrameworkExecutionLifecycleTest,FrameworkShutdownIntegrationTest,LoomspanSessionPropertiesTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. Record the actual reactor path and number of executed tests.
- Ingress — from `platform/`, run `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -MissionTimeoutRollout`. Pass the existing `-OpenSsl`, `-TraefikCrds`, and `-TraefikRbac` parameters when needed for the local Windows environment. The existing mode can be exercised separately for the Phase 1 route, trace and request-size walkthrough.
- Run `git diff --check` and the repository's PowerShell parser/Python syntax checks for changed scripts.

## Optional Developer Checks

Observe the same Reconcile sequence on a designated Longhorn and cert-manager installation when available. Record this as supplemental. The ticket's executable comparison uses real K3s/Traefik, Java and Postgres plus production installer command tests.

## Exit Criteria

- [x] The dynamic public Invoke deadline test reproduces the previous fixed deadline before implementation and passes afterwards.
- [x] Startup, CLI inspection, public Go and engine Invoke agree on one validated maximum, preserve precision and reject budget overflow safely.
- [x] Fake kubectl verifies the production installer ordering, graceful stop, selector isolation, preflight failure and retry behaviors.
- [x] Real ingress verifies increase and decrease for signed requests and both read/write budgets. A lower maximum preserves a saved override and the new Java generation uses the cap.
- [x] The fixed drain and termination grace have separate evidence. The existing bounded Publish, upload, stream and invocation outcome contracts pass related regressions.
- [x] The broad safe Go suite, pinned Java tests and diff checks pass.
- [x] All deployment checks use only the isolated local fixture. The PR 2.2.12 handoff carries forward restoration and in-flight Restart obligations.

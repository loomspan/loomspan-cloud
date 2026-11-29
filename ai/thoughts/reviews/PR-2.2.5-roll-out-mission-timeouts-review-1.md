# PR 2.2.5 Code Review — Cycle 1

## Scope and Repository State

Cloud `main` was at `07daf0e4f4f0a327d308ccdea3b6072d395da2da`. The review covered the unstaged Go transport, startup, and installer changes, the untracked timeout-inspector and Invoke Service manifests, the deployed fixture, and related tests and documentation. The index had no staged changes. The Java wrapper used Framework pin `f7644166cbd4495f5ff33171f8180bfd2e109424`. This ticket changes no Framework source or engine shutdown configuration.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. The reviewed implementation is unchanged.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Independent test evidence | Result |
| --- | --- | --- | --- |
| Derive all Invoke budgets from the startup maximum with independent 30s Validate and Publish clocks | `cloudconfig/config.go:41` adds the 15s and 30s allowances, checks the range, and shares the timeout decoder with the inspector. `cloudbackend/http_policy.go:14` and `cloudbackend/invocation.go:34` apply the policies at the serving and authenticated engine boundaries. | CLI and HTTP checks covered defaults, 60s maximum, fractional input, overflow and earlier deadlines. Real-clock tests covered delayed headers, partial bodies, the 75s exchange, and independent Validate and Publish deadlines. | Implemented |
| Keep edited settings dormant until an installation restart | `cloudbackend/startup.go:109` retains the starting policy across config reloads. Its startup loop checks the installed pair before DB initialization. | Corrected-file readiness passed on the same listener. With a newer file mounted, signed requests still enforced the old policy and a fresh publication still reported 15s on the same JVM. | Implemented |
| Use the same procedure for increases and decreases, with matching budgets before replacements serve | `deploy/k3s/install.ps1:608` inspects the policy and dry-runs the ingress. At line 627 it stops and waits for Java, then Go, and applies the Invoke Service and route ahead of both Deployments. The Service and replacement Pod share a budget-specific selector. | The production installer with fake kubectl verified dry-run failure, drain ordering, resume, and Service isolation. The real Traefik fixture verified 90s, 120s and 55s live read and write budgets. Both restart steps proved new Go and JVM identities and no ready endpoints on the previous Invoke Service. | Implemented |
| Preserve a saved override across a lower maximum and reuse the same 33s skill in two private namespaces | The installer concerns itself with the installation pair. Go's existing settings resolution caps an override for new publications. `deploy/k3s/phase1-acceptance/verify.py:575` exercises both namespaces using signed ingress calls and authenticated generation snapshots. | At 15s/60s, the inherited call stopped in 15.235s and the 50s override completed in 33.088s. Under 40s/90s, the inherited call completed in 33.132s. Lowering the maximum to 25s retained the saved 50s and the new generation stopped its call in 25.200s. The cutoff checks matched Java and REST sessions and verified retained traces. | Implemented |
| Keep the shutdown drain independent of mission policy | `execution-engine/src/main/resources/application-k3s.properties:13` fixes the Java drain at 60s. `deploy/k3s/manifests/engine.yaml:19` allows 75s for ordinary termination. | The pinned Java suite passed all 36 shutdown, lifecycle and session-property tests on rerun. The production installer and real K3s fixture exercised termination with the ordinary scale path. | Implemented |

## Active Project Guardrails

The design lens has no active entries. The change maintains the existing authorization and capture boundaries. The installer inspector has a read-only configuration mount, no service-account token, and no credential, recovery or trace mount. It emits calculated policy values and the installer accepts only canonical durations and label digits.

## Open Questions and Assumptions

None. The ticket and roadmap anchor the transport allowances at a 60s maximum. The implementation plan applies those allowances to other supported durations within Go's representable range.

## Verification Results

- PASS — `go -C platform test ./internal/cloudconfig ./cmd/loomspan-cloud ./internal/applicationclient ./internal/cloudbackend ./deploy/k3s -run 'MissionTimeout|InvokeBudgets|HTTPResponseBudgets|InvokeOutboundDeadline|Installer' -count=1`.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the rebuilt pinned Java wrapper.
- PASS — `go -C platform test ./internal/cloudbackend -run '^Test(Invoke|Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` with both real-clock flags enabled and disposable PostgreSQL. Delayed Invoke succeeded at 32.014s. Lost headers and partial body expired at 75s. Silent Validate expired at 30s independently of Publish.
- FAIL then PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl framework '-Dtest=FrameworkExecutionLifecycleTest,FrameworkShutdownIntegrationTest,LoomspanSessionPropertiesTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. The first run, concurrent with full Go and K3s startup, timed out in the existing two-second `deadlinePublishesLockFreeMissionCutoffAndCancelsRegisteredFuture` test. The rerun after the full Go suite finished passed all 36 tests. The cache and reactor were `execution-engine/target/pr215-offline-pin` and `execution-engine/target/pr224-reviewed-pin`.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -MissionTimeoutRollout -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Used the pinned wrapper from the reviewed reactor. The disposable fixture `loomspan-phase1-8d2ba7cb9b5b` completed and cleaned up.
- PASS — `git diff --check`, PowerShell AST parsing of the installer and fixture wrapper, and Python AST parsing of the deployed fixture.

## Residual Risks and Optional Developer Checks

Actual Longhorn and cert-manager installation observation remains supplemental. The installer command tests and disposable K3s acceptance exercised different boundaries and together establish the required sequence and live ingress behavior. Automatic restore and a mission in flight across application Restart remain owned by the Phase 2 closeout.

## Disposition

`clean`. All ticket requirements have independent executable evidence. This review made no implementation-artifact changes.

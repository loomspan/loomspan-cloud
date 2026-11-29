# PR 2.2.5 implementation and verification

## Installed timeout policy

The mounted `startup` policy supplies the engine Invoke deadline and both public Invoke budgets. Go adds 15s for the engine exchange and 30s for Go and Traefik. Startup and inspection share the positive-duration, default/maximum, and overflow checks. The installer runs `loomspan-cloud --print-invoke-budgets` in a temporary Pod that mounts only the durable config subdirectory read-only. It passes the inspected pair in the replacement Go Deployment arguments. Go remains unready if the live mount differs from that pair.

Reconcile validates the new ingress before scaling workloads. For a changed pair, it stops Java first, waits for the Deployment controller and selected Pods to finish, then does the same for Go. It applies the Invoke Service and ingress before the replacement Deployments. The Invoke route uses a ClusterIP Service whose name and selector carry the exact public budget in nanoseconds. The ordinary router excludes the exact Invoke POST shape. A previous router continues to refer to its previous Service, whose selector cannot match a replacement Pod with a different public budget. Reconcile applies the same sequence for increases and decreases and can resume after a partial stop.

Java's K3s runtime continues to supply the fixed 60s drain. The engine Deployment has a 75s Kubernetes termination grace period. Public Publish uses 210s and the engine uses separate 30s exchanges for Validate and Publish.

## Verification

| Command | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestHTTPResponseBudgets$' -count=1` | Expected failure on the baseline with the updated test. Invoke received the old 90s deadline when the test expected 150s. |
| `go -C platform test ./internal/cloudconfig ./cmd/loomspan-cloud ./internal/applicationclient ./internal/cloudbackend -run 'MissionTimeout\|InvokeBudgets\|HTTPResponseBudgets\|InvokeOutboundDeadline' -count=1` | Passed with CLI boundary checks, readiness recovery on the same listener, and small-budget header and partial-body expiry. The long clock test runs separately. |
| `go -C platform test ./deploy/k3s -count=1` | Passed with the production script and local kubectl double. Verified invalid policy and dry-run failure before scaling, controller and Pod exit ordering, scoped inspector mounts and cleanup, increased/decreased/default-only policy, unchanged reconciliation, failed partial stop and retry, and matching selector and route rendering. |
| `go -C platform test ./... -count=1` | Passed with disposable PostgreSQL and the rebuilt pinned Java wrapper. |
| `go -C platform test ./internal/cloudbackend -run '^TestInvokeOutboundDeadline$' -count=1 -v -timeout=4m` | Passed with `LOOMSPAN_TEST_INVOKE_DEADLINE=1`. A 32.006s delayed reply succeeded. Lost headers and a partial body each returned 502 unknown in 75.001s with one Java exchange. An earlier parent deadline expired in 1.000s. |
| `go -C platform test ./internal/cloudbackend -run '^Test(Stage\|Publish)OutboundDeadline$' -count=1 -v -timeout=6m` | Passed with disposable PostgreSQL and `LOOMSPAN_TEST_STAGE_DEADLINE=1`. Silent and incomplete Validate expired at 30s. Publish accepted 25s response headers after a separate 11s Validate. Silent Publish prompted an immediate refresh at 30s and returned the unconfirmed receipt at 60s. |
| `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl framework '-Dtest=FrameworkExecutionLifecycleTest,FrameworkShutdownIntegrationTest,LoomspanSessionPropertiesTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` | Passed 36 tests. Used the pinned reactor under `execution-engine/target/pr224-reviewed-pin` and the verified offline settings and repository under `execution-engine/target/pr215-offline-pin`. |
| `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -MissionTimeoutRollout -OpenSsl C:/msys64/mingw64/bin/openssl.exe` | Passed from `platform/` with the PR 2.2.4 pinned wrapper. Started an isolated K3s node with real Traefik, PostgreSQL, Java and signed REST, and removed the disposable resources on exit. |
| `git diff --check` and PowerShell and Python syntax checks | Passed. |

## Deployed ingress results

| Installed default and maximum | Engine exchange | Live Traefik read and write | Signed Invoke result |
| --- | --- | --- | --- |
| 15s / 60s | 75s | 90s | Both namespaces published on one JVM. The inherited 15s generation returned HTTP 500 in 15.189s. The saved 50s override returned HTTP 200 in 33.072s. |
| 40s / 90s | 105s | 120s | A replacement Go Pod and JVM served a fresh 40s generation. The inherited slow call returned HTTP 200 in 33.181s. |
| 15s / 25s | 40s | 55s | A second replacement Go Pod and JVM retained the 50s saved override. The new generation reported the 25s cap and returned HTTP 500 in 25.161s. |

After the first mounted file edit, the live route kept its 90s budgets, a 70s override returned HTTP 400, and a newly published inherited generation still reported 15s. The successful increase and decrease each verified the admitted IngressRoute's native-LB Service reference, the replacement Pod's budget label, a distinct ClusterIP and the previous Service's empty ready endpoints. Each timeout result matched the Java call's status, namespace and session ID and retained an ONERROR failure trace.

The successful run was `loomspan-phase1-574629d9f045` using Framework `f7644166cbd4495f5ff33171f8180bfd2e109424`. Earlier attempts exposed test assumptions about the public error message, Traefik's internal Service alias and Kubernetes' null representation for an empty EndpointSlice. The successful run verified the public result against Java and checked the admitted Service by its Kubernetes name.

## Handoff

[PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md) supplies automatic restoration after JVM replacement. [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md) exercises restoration under a reduced maximum and application Restart while an admitted call is in flight. Reuse the existing disposable runner, live Traefik route check and the signed owner client. Operators can supplement the automated tests by observing Reconcile on a designated Longhorn and cert-manager installation.

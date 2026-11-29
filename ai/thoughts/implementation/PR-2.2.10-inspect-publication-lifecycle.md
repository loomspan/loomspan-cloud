# Inspect serving status and control admission

## Manager status and chronology

The signed Manager routes expose status and the latest accepted operation. Latest and by-ID remain durable reads and work with Java offline. Status reads the authorized application, originating successful Publish, latest acceptance and latest confirmation in one bounded read-only PostgreSQL snapshot. The latest receipt is ordered by acceptance. The last confirmation is ordered by confirmation time and includes its operation. Empty results use explicit JSON nulls.

Status projects serving through the current invocation gate. Disabled admission takes precedence, followed by absence of a successful origin, then placement availability. A pending receipt and a different live version can coexist with Serving. A fresh authenticated snapshot supplies both active settings from one namespace row. A Ready=False pod can supply those settings while remaining ineligible for Invoke. A disconnected or failed fresh probe leaves the active fields null. The settings refresh uses the existing ten-second Console exchange budget, including time waiting behind another refresh. The signed status route reports only a restore diagnostic for the durable version.

Successful fresh snapshots clear matching diagnostics for the same eligible session. Clearing compares the diagnostic entry captured before the probe with the current entry so that a concurrent replacement is preserved, even when its text is identical. The same refresh path serves successful Manager Restart and clears the prior diagnostic before returning the confirmed receipt.

## Request admission

The new signed settings PUT accepts an explicit boolean and returns empty 204 for either a committed change or a matching value. The writer takes the existing application row lock and rechecks ownership and Deleting before changing the switch. It returns an effective-change flag only after commit for [the operations log ticket](../tickets/PR-2.2.11-read-application-operations-log.md). The Invoke gate already checks the saved switch before dispatch. An admitted call finishes normally while new signed calls return JSON 503 with `requests_disabled` and no `Retry-After`. Publish, Restart and status remain available.

## Acceptance evidence

| Criterion | Executable evidence |
| --- | --- |
| Recover a lost receipt with independent serving and confirmation | `TestApplicationLifecycleHistoryIntegration` cancels the signed caller after Java receives Publish A. Its latest and by-ID reads recover the original pending ID while P is Serving. A TLS connection drop leaves A uncertain, B fails, and A then confirms. Status keeps B latest, reports A's confirmation and allows Invoke to reach the observed A while PostgreSQL still names P. A later same-version Restart supplies the confirmation type without changing pack provenance. |
| Preserve and enforce the disabled switch | `TestApplicationRequestsAdmissionIntegration` lets an admitted call finish, rejects new calls before dispatch, permits Stage, Publish and Restart, and opens a fresh Go serving lifetime over the same database and pack root. Re-enabling preserves the ordinary disconnected and connected placement outcomes. `TestApplicationRequestsSettingsREST` covers exact booleans, malformed and oversized bodies, owner access, concurrent equal writes and the post-authorization row lock race with Deleting. |
| Read historical receipts without Java | `TestApplicationLifecycleHistoryIntegration` polls older failed and late-confirmed IDs after disconnect, verifies equal missing and foreign 404s, and observes zero additional engine probes or exchanges during the durable reads. |
| Report fresh settings and recovery failure | `TestApplicationLifecycleStatusIntegration` covers disabled and Deleting precedence, leftover namespace, Ready=False and Ready=True, a failed fresh probe, saved versus active settings, and an above-limit saved override. It witnesses diagnostic replacement and clearing, an immediate disconnect, and required SQL lookup failure. `TestPublicationRecoveryRealJava` verifies signed status for an independently recovered namespace and one failed restore followed by confirmed Manager repair. |
| Recognize new routes before readiness | `TestApplicationLifecycleRoutes` exercises startup JSON and the ready bearer challenge for each new method. |

## Verification

| Command | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestApplicationLifecycleRoutes$' -count=1 -v` | Baseline reproduced plain-text 503 for all three unregistered startup routes. Passed after registration and startup handling. |
| `go -C platform test ./internal/cloudbackend -run '^(TestApplicationLifecycle(Routes\|HistoryIntegration\|StatusIntegration)\|TestApplicationRequests(SettingsREST\|AdmissionIntegration)\|TestPublicationRequestIntegration\|TestInvokePlacementIntegration\|TestPublicationRecoveryRealJava\|TestRestartRealJavaIntegration\|TestEngineObservationReconnectAndRefresh\|TestMissionTimeoutSelectionPreservesCappedOverride)$' -count=1 -v` | Passed with disposable PostgreSQL and pinned Java. The native and Java tests executed. |
| `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationLifecycle(HistoryIntegration\|StatusIntegration)\|TestApplicationRequests(SettingsREST\|AdmissionIntegration)\|TestPublicationRecoveryRealJava)$' -count=1` | Passed against disposable PostgreSQL and pinned Java, including immediate diagnostic clearing after Manager Restart. |
| `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationLifecycle(HistoryIntegration\|StatusIntegration)\|TestApplicationRequests(SettingsREST\|AdmissionIntegration)\|TestEngineObservationReconnectAndRefresh)$' -count=3` | All three runs passed on the final source. |
| `go -C platform test ./... -count=1` | Passed on the final source with disposable PostgreSQL and pinned Java. The cloudbackend package completed in 133.603 seconds. |
| `go -C platform run ./internal/buildtool framework-inputs verify` | Passed all 232 locked inputs. The PR 2.2.9 wrapper's SHA-256 and Framework commit matched the adjacent provenance record and Cloud pin. |
| `git diff --check`, `gofmt -l` on changed Go sources and all new-file whitespace checks | Passed. |

## Handoff

- [PR 2.2.11](../tickets/PR-2.2.11-read-application-operations-log.md) can append request-switch events from the effective change returned by `setRequestsEnabled`. Equal concurrent writes produce one committed change.
- [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md) owns the deployed combined acceptance of lost response recovery, disabled admission, and the saved and active timeout view.

# Application operations history

## Manager access and storage

The Full Cloud API serves an unpaged `entries` array at `GET /api/cloud/v1/applications/{applicationId}/operations-log`. The route checks current Manager access before opening the log, returns an empty array for a new application, and uses the shared JSON response for startup and storage failures. The [Phase 2 wire contract](../future/phase-2-rest-api.md#settings-status-and-history) defines the event fields.

One file per namespace lives at `/var/lib/loomspan/application-logs/<namespace>.operations.jsonl` on the existing shared mount. The runtime serializes same-namespace appends and confines access to regular files below that root. A reader samples the open file size and returns complete entries in file order. A later append separates an interrupted tail while preserving existing bytes. Reads skip malformed complete lines and ignore an unterminated tail. Log mount failures leave readiness and committed operation results intact.

## Commit boundaries

- Stage writes `push` after the transaction inserts a new revision and before the first validation attempt. The log uses the saved revision ID, actor, and time. An identical Stage, rejected upload, or explicit recheck has no push event.
- Publish and Restart write acceptance before dispatch, using the saved actor, acceptance time, request ID, and version. A new committed terminal transition writes one outcome using the same ID. Success uses the stored confirmation time. Startup classification writes failure outcomes for queued requests interrupted before dispatch. Pending work, unconfirmed work, proven exit with unknown outcome, and automatic restore leave publication history without a terminal event for that work.
- Concurrent equal requests-setting writes produce one event for the change. Variable writes classify set or replacement by row existence, and DELETE logs removal only when it removed an entry. Variable events contain the authored name, actor, action, and time.
- An append failure sends the operator a warning with namespace, action, and file error. A process interruption between the SQL commit and append can omit an entry under the [best-effort operations-log contract](../future/go-backend-roadmap.md#application-operations-log). Authoritative receipts remain readable.

## Acceptance evidence

| Acceptance criterion | Executable witness |
| --- | --- |
| Concurrent identical Stage and changed revisions with invalid or unavailable advice | `TestApplicationOperationsLogIntegration/committed_actions_in_append_order` overlaps signed uploads on one held validation exchange. It checks one push for the exact revision and saved time, no extra push for replay or rejection, and a new push with unavailable advice. |
| Pending or unconfirmed acceptance, late success, unknown exit, and queued failure | `TestRetainedPackLateConfirmationIntegration` inspects one acceptance before and after a real lost reply, then pairs it with one late success. `TestPublicationRecoveryProcess` checks the failed outcome under the interrupted ID across another Go startup and acceptance-only history for a marked original after exit. `TestPublicationRecoveryRestore` checks unchanged history for matching and initially unconfirmed restore observations. |
| Manager scope, paired Publish and Restart, requests switches, and variable actions | `TestApplicationOperationsLogRoutes` checks signed authorization and JSON boundaries. `TestApplicationOperationsLogIntegration` checks separate applications, paired events with database times, parallel duplicate toggles, and exact variable fields in the REST response and raw file. |
| Best-effort append and independence from ZIP retention | `TestApplicationOperationsLogIntegration/append_failure_preserves_operation_and_receipt` obstructs only the application log and checks the original Stage, switch and Publish results, durable by-ID receipt, and scoped operator warning. The append-order subtest checks that removing an unprotected ZIP and restarting Go preserves the full history. |

## Verification

| Command | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestApplicationOperationsLogRoutes$' -count=1 -v` on the baseline | Expected red. The signed request returned 404. |
| `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogRoutes\|TestApplicationOperationsLogStore)$' -count=1 -v` | Passed route, confinement, concurrent append and torn-line checks. |
| `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogIntegration\|TestRetainedPackLateConfirmationIntegration\|TestPublicationRecoveryProcess\|TestPostgresStagingIntegration\|TestPostgresApplicationVariablesIntegration\|TestApplicationRequestsAdmissionIntegration)$' -count=1 -v` | Passed with disposable PostgreSQL, including signed mutation and receipt evidence. |
| `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogRoutes\|TestApplicationOperationsLogStore\|TestApplicationOperationsLogIntegration\|TestRetainedPackLateConfirmationIntegration\|TestPublicationRecoveryProcess\|TestPublicationRecoveryRestore\|TestPostgresStagingIntegration\|TestPostgresApplicationVariablesIntegration\|TestApplicationRequestsAdmissionIntegration)$' -count=3 -v` | Passed all three final-source repetitions with disposable PostgreSQL in 14.868s. |
| `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationOperationsLogStore\|TestApplicationOperationsLogIntegration\|TestRetainedPackLateConfirmationIntegration\|TestPublicationRecoveryProcess\|TestPublicationRecoveryRestore)$' -count=3` | Passed all three repetitions in 13.319s. |
| `go -C platform test -race ./internal/cloudbackend -run '^TestPublicationRecoveryProcess$' -count=3` | Passed all three repetitions after the test explicitly waited for reconciliation on the second Go startup. |
| `go -C platform test ./... -count=1` | Passed with disposable PostgreSQL and pinned Java. The final-source cloudbackend package completed in 132.329s. |
| `git -c core.safecrlf=false diff --check`, `git -c core.safecrlf=false diff --no-index --check -- /dev/null <each untracked file>`, and `gofmt -l <changed Go files>` | No whitespace or formatting findings. |

## Handoff

PR 2.2.12 owns the disposable ingress walkthrough. Its audit checks can read `/operations-log` using the signed owner and compare receipt IDs with `/requests/{requestId}`. The signed native tests above establish the append-failure, concurrent Stage, and late-outcome boundaries. The existing installer provisions the logs directory and mounts it for the Go workload. The deployed audit walkthrough can use the pinned Java artifact and fixture classes documented in the [recovery handoff](PR-2.2.9-recover-intended-publications.md#pinned-local-fixtures).

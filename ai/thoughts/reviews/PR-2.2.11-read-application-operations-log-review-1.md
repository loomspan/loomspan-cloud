# PR 2.2.11 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree against the clean PR 2.2.10 commit `3b2e090b1791618990e12a1cff330dce15349127`. There were no staged changes. The scope covered the untracked operations-log store, route, and tests, the tracked startup and mutation wiring, the live and recovery receipt transitions, and the research, plans, and implementation handoff. The shipped K3s Deployment already uses one writable shared log mount for the single Recreate Go workload.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle adds only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Independent verification | Result |
| --- | --- | --- | --- |
| A newly committed Stage produces one push, including when validation is invalid or unavailable. Reuse and rejection produce no push. | `staging.go:118` appends from the new-revision branch after commit and before validation. Explicit validation leaves that branch untouched. | `TestApplicationOperationsLogIntegration/committed_actions_in_append_order` holds native validation across two uploads, compares stored revision and time, exercises an invalid result, a replay, a rejected ZIP, an explicit recheck, and an unavailable result, and verifies file order. | Implemented |
| Pending and unconfirmed work retains only acceptance until a terminal result is known. Late success and interrupted queued work use the original receipt ID. | `publication_store.go:180` appends acceptance within the publication admission gate. The conditional transition at `publication_store.go:410` appends only a newly committed terminal outcome. `publication_recovery_store.go:35` collects only the failed queued rows for outcome logging after the classification commit. Exit closure leaves an unknown result unconfirmed. | `TestRetainedPackLateConfirmationIntegration` witnesses the actual dropped Java reply through local TLS and reads one late success. `TestPublicationRecoveryProcess` checks original ID, failed queued work, no duplicate on another startup, and acceptance-only history after proven exit. `TestPublicationRecoveryRestore` verifies direct restore leaves Manager history unchanged. | Implemented |
| Managers can read their application history, including paired Publish and Restart, effective requests toggles, and variable actions without values. | `operations_log_rest.go:7` authorizes with the shared Manager gate before opening the derived namespace file. `application_settings_rest.go:39` uses the committed change indicator. `variables.go:162` classifies under the owned-application lock and records the authored name. | `TestApplicationOperationsLogRoutes` exercises signed scope, same 404 for foreign and missing applications, starting and unavailable JSON 503, Deleting reads, and an exact empty response. The native log test checks pairs, de-duplicates parallel same-value toggles, and verifies exact variable field sets in both raw and signed results. | Implemented |
| Failed append preserves the operation result and emits a namespace-scoped operator warning. History survives pack removal. | `operations_log.go:38` warns with action, namespace, and file error. Each mutation reaches append after transaction commit. `startup.go:111` wires a separate application-log mount from the pack store and leaves readiness independent of log access. | The native obstruction test verifies Stage, the requests setting, and the original failed Publish receipt despite append errors, captures each scoped warning, and checks isolation. The append-order test removes an unprotected pack and rereads the identical history after a Go restart. | Implemented |
| Concurrent reads return whole entries in append order and preserve existing bytes. | `operations_log.go:47` serializes same-namespace appends, rejects nonregular files, and writes one line. `operations_log.go:85` limits reading to the sampled size and skips malformed lines and the incomplete tail. | `TestApplicationOperationsLogStore` checks concurrent snapshots against prefixes of final file order, tests filesystem isolation and nonregular entries, and checks recovery around malformed and torn bytes. | Implemented |

## Active Project Guardrails

- The design lens has no active project entries. The Phase 2 contract defines the event fields. The log records the variable name and does not read the previous value to classify a change.
- The filesystem reader preserves existing bytes. The Manager authorization and namespace validation run before attempting application storage access.

## Open Questions and Assumptions

The deployed single-writer invariant supports the per-process namespace lock. The file represents best-effort history. A process stop between a committed database transition and its append can omit the event while leaving authoritative state available.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationOperationsLogRoutes|TestApplicationOperationsLogStore|TestApplicationOperationsLogIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRecoveryProcess|TestPublicationRecoveryRestore|TestPostgresStagingIntegration|TestPostgresApplicationVariablesIntegration|TestApplicationRequestsAdmissionIntegration)$' -count=3 -v` with the disposable loopback PostgreSQL fixture. All three repetitions passed in 14.548s.
- PASS — `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationOperationsLogStore|TestApplicationOperationsLogIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRecoveryProcess|TestPublicationRecoveryRestore)$' -count=3` with the local C compiler and disposable PostgreSQL. All three repetitions passed in 16.449s.
- PASS — `go -C platform test ./... -count=1` with disposable loopback PostgreSQL and the pinned Java wrapper. All packages passed, including cloudbackend at 132.293s and K3s installer tests at 81.345s.
- PASS — `git -c core.safecrlf=false diff --check 3b2e090`, `git -c core.safecrlf=false diff --no-index --check -- /dev/null <each untracked file>`, and `gofmt -l <changed Go files>` reported no whitespace or format issues.

## Residual Risks and Optional Developer Checks

PR 2.2.12 owns the deployed ingress audit witness. The signed native suite used disposable database, pack, and log roots. No optional checks remain for this ticket.

## Disposition

- `clean`

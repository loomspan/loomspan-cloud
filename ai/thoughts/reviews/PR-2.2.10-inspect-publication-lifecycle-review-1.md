# PR 2.2.10 Code Review — Cycle 1

## Scope and Repository State

Reviewed Full 5-Step Pipeline ticket [PR 2.2.10](../tickets/PR-2.2.10-inspect-publication-lifecycle.md) against clean baseline `48d68c37d9f2353f06415f19ad59e8356296d030`. The index was empty. Scope included the eleven tracked changes and five untracked Go files, plus the research, plans, and implementation handoff. Traced the unchanged authorization, Invoke, receipt, and recovery callers that the new routes depend on. [Phase 2 REST contract](../future/phase-2-rest-api.md) · [Application status](../future/go-backend-roadmap.md#application-status) · [Phase 2](../phases/go-backend-phase-2-publication-lifecycle.md)

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context added only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Recover the original receipt after a lost response, and show serving independently of latest acceptance and last confirmation | `application_status.go:33` reads the owner, successful origin, latest acceptance and last confirmation from one bounded repeatable-read transaction. `publication_store.go:340` orders receipt lookup by acceptance and `publication_store.go:354` orders confirmations by confirmation time. `application_status.go:107` uses the Invoke target and durable publication gate. | `TestApplicationLifecycleHistoryIntegration` cancels the signed caller after Java receives Publish A, recovers its pending ID and shows the prior application Serving. Later B fails, A confirms and can serve, and B remains latest while the original durable version and pack provenance are preserved. The test also verifies Restart confirmation type and foreign access. | Implemented |
| Disable new requests while admitted work finishes, then persist the switch through publication and restart | `application_settings_rest.go:16` applies current Manager authorization and validates an explicit boolean. `application_settings.go:17` serializes the effective change with the existing Deleting check and returns it after commit. `invocation.go:20` checks the saved switch before dispatch. | `TestApplicationRequestsSettingsREST` verifies authorization, input failures, concurrent equal writes and a write racing Deleting. `TestApplicationRequestsAdmissionIntegration` checks the admitted result, exact Java call counts, the disabled JSON 503 without Retry-After, continued management, new Go lifetime persistence and ordinary placement after enabling. | Implemented |
| Read durable historical receipts and latest acceptance while Java is disconnected | `publication_rest.go:122` uses the existing scoped by-ID query. `application_status_rest.go:29` uses the shared durable latest query. Both return the standard required-data failure envelope. | `TestApplicationLifecycleHistoryIntegration` reads failed and late-confirmed IDs offline and checks missing and foreign 404 parity, with zero Java probes or exchanges across the polls. `TestPublicationRequestIntegration` independently covers scoped request storage and receipt chronology. | Implemented |
| Report nullable active settings, saved values, and a version-scoped restore diagnostic | `engine_observation.go:170` bounds the refresh including queue wait, then checks the eligible session again before copying the namespace row. `engine_observation.go:238` clears a matching captured diagnostic during authenticated refresh. `publication_recovery.go:38` scopes the diagnostic to the durable version. | `TestApplicationLifecycleStatusIntegration` checks the serving precedence, required SQL failure paths, saved and active settings, a capped override, probe failure, diagnostic replacement and clearing, and a subsequent disconnect. `TestPublicationRecoveryRealJava` witnesses the failed restore, unaffected second namespace, and clearing on confirmed Manager Restart. | Implemented |
| Recognize status, latest and request settings before readiness | `backend.go:38` registers the read routes, `backend.go:48` registers the setting, and `server.go:85` preserves the JSON startup response for the three patterns. | `TestApplicationLifecycleRoutes` checks startup JSON 503 and the ready bearer challenge for all three routes. | Implemented |

The owner-only Manager scope follows Phase 2. The shared write exposes the effective-change result for the next ticket's audit append. [Operations log ticket](../tickets/PR-2.2.11-read-application-operations-log.md)

## Active Project Guardrails

The design lens has no active project-specific entries. The application read and write paths reuse current Manager authorization and scoped database reads. The review verified that recorded diagnostics remain available through the authorized boundary, with no change to diagnostic content or data-fidelity rules. [Design lens](../design-lens.md) · [Platform instructions](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationLifecycle(Routes|HistoryIntegration|StatusIntegration)|TestApplicationRequests(SettingsREST|AdmissionIntegration)|TestPublicationRequestIntegration|TestInvokePlacementIntegration|TestPublicationRecoveryRealJava|TestRestartRealJavaIntegration|TestEngineObservationReconnectAndRefresh|TestMissionTimeoutSelectionPreservesCappedOverride)$' -count=1 -v` — signed, native PostgreSQL, and pinned Java paths executed in 60.662s.
- PASS — `go -C platform test -race ./internal/cloudbackend -run '^(TestApplicationLifecycle(HistoryIntegration|StatusIntegration)|TestApplicationRequests(SettingsREST|AdmissionIntegration)|TestEngineObservationReconnectAndRefresh)$' -count=3` — three repetitions on disposable PostgreSQL in 11.914s.
- PASS — `go -C platform test ./... -count=1` — the configured full suite passed with disposable PostgreSQL and pinned Java. The cloudbackend package completed in 133.550s.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — all 232 locked inputs verified. PowerShell SHA-256 and Framework commit comparisons passed against the adjacent wrapper provenance.
- PASS — `git diff --check`, `git -c core.safecrlf=false diff --no-index --check -- /dev/null <untracked-file>` and final-newline checks for each new file, and `gofmt -l` on all changed Go files.

## Residual Risks and Optional Developer Checks

None for this ticket. Combined signed ingress acceptance remains in [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md).

## Disposition

`clean`

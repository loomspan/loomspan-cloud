# PR 2.2.9 Code Review — Cycle 5

## Scope and Repository State

Reviewed the working tree and index against `aa91c664ee97a591e0aa830805b38eb38553f0df`. Scope included the migration, cutoff and receipt updates, publication queue, authenticated observer, restore lifecycle, signed REST handlers, native and deployed tests, and the disposable Java gate. Examined new recovery files alongside tracked changes. The index was empty. Changes made in this context are confined to the shutdown response, its signed regression, and its handoff.

## Findings

No actionable findings remain after the fix below and re-review.

## Findings Resolved in This Context

### [P2] Return JSON 503 when shutdown prevents queue admission

- Location — `platform/internal/cloudbackend/publication_rest.go:109`
- Scenario — A signed Publish or Restart completes authorization and body parsing as the shared server lifetime is canceled. Queue acquisition sees the canceled lifetime and returns `errPublicationUnavailable`.
- Impact — The handler sees the canceled request and returns before writing a status. The caller can receive an empty HTTP 200 even though no durable receipt exists.
- Evidence — `TestPublicationRESTShutdownBeforeAdmission` cancels the shared lifetime at EOF, after authorization. Both routes reproduced the empty 200. The regression verifies JSON 503 and zero admissions.
- Fix — Route the unavailable admission error through the existing shutdown response while the process lifetime is canceled. Client-only cancellation and accepted-receipt recovery retain their established behavior.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Executable witness | Result |
| --- | --- | --- | --- |
| Old Go hold and outbound call do not delay new acceptance | Startup cutoff, `ensureStartup`, and the process-local queue | Native child interruption and deployed `afterMarker` and `oldHoldNewerFailure` boundaries | Implemented |
| Lost restore reply, namespace isolation, and clear on matching reconnect | Direct Publish once per session, same-target refresh, and version-scoped diagnostic in `publication_recovery.go` | `TestPublicationRecoveryRestore` checks both reply-loss outcomes, no additional sends, and another namespace | Implemented |
| Before and after dispatch write, queued successor, and apply before acknowledged | `classifyInterrupted`, `recordDispatch`, and original-ID receipt reads | `TestPublicationDispatchPersistence`, `TestPublicationRecoveryProcess`, and the deployed marker and queued boundaries | Implemented |
| Same JVM reconnect keeps settings and concurrent acceptance or confirmation forces a recheck | Original marker query precedes the comparison snapshot. `reserve` serializes the final decision with the application lock and queue admission | Native restore, acceptance race, confirmation claim race, and later-Restart snapshot tests | Implemented |
| Exact exit closes the original receipt, uncertain exit keeps holds | `provesExit`, `closeExitedPublication`, and the shared outstanding predicate | Native watch, authenticated refresh and hold tests, plus deployed exact termination and missed exit | Implemented |
| Restore two namespaces independently and skip Deleting | Active-only selection and destination-scoped variable/settings resolution | `TestPublicationRecoveryRealJava` restores one namespace, reports the other, verifies signed Restart repair, and leaves Deleting unserved | Implemented |
| Preserve durable current and latest failed operation after older late success | Terminal acceptance-order guard and the separate recovery pass | Native Restart ordering and deployed `oldHoldNewerFailure` and `replacementAfterNewerFailure` | Implemented |

## Active Project Guardrails

No project-specific design-lens guardrails are recorded. The routes retain Manager authorization and application scoping. Recovery selects the durable originating pack by namespace and resolves referenced values for that namespace. Kubernetes status and same-Pod authenticated JVM observations have separate proof conditions. The Java fault gate remains test-only and enabled only by the disposable fixture profile and setting.

## Open Questions and Assumptions

None. The pinned wrapper and compiled fixture classes matched the existing Framework lock during preflight.

## Verification Results

- FAIL before fix — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRESTShutdownBeforeAdmission$' -count=1 -v` — empty HTTP 200 for both routes.
- PASS — `go -C platform test ./internal/cloudbackend -run '^TestPublicationREST(ShutdownBeforeAdmission|DuringShutdown)$' -count=5 -v` — signed 503 before admission and original 202 receipt afterward.
- PASS on entry — `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration|PublicationRESTDuringShutdown)' -count=1 -v` — native PostgreSQL, pinned Java and signed REST.
- PASS — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationREST.*Shutdown)' -count=1` — disposable PostgreSQL and the local issuer.
- PASS — `go -C platform test ./... -count=1` — final source with disposable PostgreSQL and pinned Java.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — all 232 files.
- PASS — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` from `platform/` — all seven scenarios passed on entry and on the fixed source. Both fixtures completed and cleaned up. Final fixture `loomspan-phase1-3dd8be111726` observed exact exit and separately retained the original receipt when exit evidence was missed.
- PASS — `git -c core.safecrlf=false diff --check aa91c66`, per-file `git diff --no-index --check` for new files, Go formatting, and Python AST parsing.

## Residual Risks and Optional Developer Checks

Observe exact-container termination on the designated Longhorn and cert-manager installation when that environment is independently authorized. This observation is separate from the local deployment scope.

## Disposition

`fixes-applied` — a fresh independent review must evaluate the final diff before commit.

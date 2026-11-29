# PR 2.2.6 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree against `ce116d3d02de5eabc69b4688adcb42f6f397509c`. The index was empty. The review included the tracked Cloud backend changes and fixtures and the untracked integration test, research, plans and implementation handoff. I traced the signed REST handlers through application access and row locking, the staged revision and digest queries, validation workers, durable receipt transitions, the engine placement gate and the multipart client. No unrelated work was present in the scoped diff.

## Findings

No actionable findings.

The explicit route handles ownership and `Deleting` before opening the pack or starting a worker. The named lookup and settings snapshot share the application lock. The operation reads and verifies the selected ZIP after releasing that lock. The worker persists only complete reports and uses the returned database timestamp in its response. A canceled caller stops waiting while the admitted worker can finish. The test gates prove that the duplicate Stage attaches before a second explicit attempt and that an older-started attempt can finish last and become the saved result.

Publish confirms against the stage observed under the admission lock. Before creating a receipt it checks that the selected digest has retained bytes. The transaction protects those bytes by a durable receipt before validation or placement work proceeds. Failed operations release that reference without replacing durable current. The retention predicate uses one namespace and digest in all three sources and requires the removal caller to hold the same application lock.

## Findings Resolved in This Context

None. The review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Recheck exact historical bytes with fresh settings, missing paths and revision-specific feedback. Preserve completed advice when a recheck is interrupted. | `platform/internal/cloudbackend/staging.go:212` persists complete feedback and its timestamp. `staging.go:274` selects and reads the named revision. `staging.go:312` separates fresh explicit attempts from cached and shared Stage work. | `TestPostgresExplicitValidationIntegration`, `TestPostgresExplicitValidationOverlap`, `TestPostgresStagingIntegration`, `TestStageOutboundDeadline` and pinned Java Stage. | Implemented |
| A/B/C selection warnings end before allocation. A matching confirmation publishes original A and leaves C staged. An unavailable historical ZIP requests re-upload. | `platform/internal/cloudbackend/publication_store.go:225` compares the expected and current stage under the admission lock. `publication.go:299` runs fresh Validate and Publish on captured bytes and inputs. | `TestReviewedPublicationIntegration` asserts exact bytes in both calls, durable receipt, unchanged staging and advisory report, and zero extra receipt or Java calls for warnings or a removed ZIP. | Implemented |
| Admission and removal use the same application lock and protect a shared digest through any qualifying reference. | `platform/internal/cloudbackend/publication_store.go:262` checks staged, durably current and outstanding receipt references. | `TestPublicationRequestIntegration/receipt_protects_ZIP_across_retention` observes filesystem presence under both operation orders and independently exercises each reference source. | Implemented |
| Resolve stale selection before returning already published, without allocation or Java work after a former input is removed. | `platform/internal/cloudbackend/publication_store.go:225` checks the warning before current publication, file admission and receipt insertion. | `TestReviewedPublicationIntegration` withdraws placement and removes the former input before repeating warning and confirmation. | Implemented |
| Withhold dispatch during termination overlap or watch interruption. Permit a sole Ready=False JVM with an empty authenticated snapshot. Preserve separate Validate and Publish deadlines. | `platform/internal/cloudbackend/publication.go:299` selects placement again after Validate and checks the dispatch target again after the durable marker. `staging.go:376` checks placement before its exchange. | `TestPublishPlacement`, `TestEngineDispatchPausesDuringWatchLoss`, `TestEngineDispatchEligibility`, `TestPodWatchRelistsOnEndOrError`, `TestReviewedPublicationIntegration` and opt-in Validate/Publish clock tests. | Implemented |

## Active Project Guardrails

The design lens records no active project-specific guardrails. Applied repository requirements for exact ZIP and diagnostic fidelity, current authorization, and in-place shared contracts. The explicit path reads configured names only. The Publish path captures required values for the Java request and retains the engine's exact rejection diagnostics. Neither new REST selection writes publication state before authorization and retention checks.

## Open Questions and Assumptions

None. The phase contract and roadmap determine selection, status, cache and retention behavior.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestValidateRoute|TestPostgresExplicitValidationIntegration|TestPostgresExplicitValidationOverlap|TestPostgresStagingIntegration|TestStagePlacement|TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPublishPlacement|TestPublishCapturedInputsIntegration|TestEngineDispatchPausesDuringWatchLoss|TestEngineDispatchEligibility|TestPodWatch.*)$' -count=1 -v` with disposable PostgreSQL. Covered signed admission, historical outcomes, report ordering, durable protection and real placement transitions.
- PASS — `go -C platform test -race ./internal/cloudbackend -run '^(TestPostgresExplicitValidationOverlap|TestReviewedPublicationIntegration)$' -count=1` with GCC, cgo and disposable PostgreSQL.
- PASS — `go -C platform test ./internal/cloudbackend -run '^Test(Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` with the real-clock flag and disposable PostgreSQL. Silent and partial Stage Validate returned unavailable at 30.008s. Publish accepted 25s headers after an independent Validate and measured the lost-reply confirmation from the actual exchange failure.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned local Java wrapper.
- PASS — `git -c core.safecrlf=false diff --check ce116d3` and `git -c core.safecrlf=false diff --no-index --check -- /dev/null <untracked-file>` for each untracked ticket file.

## Residual Risks and Optional Developer Checks

The deployed signed-ingress repeat belongs to PR 2.2.12. The ticket's required checks were exercised with native PostgreSQL, signed REST, pinned Java and authenticated loopback peers. There are no optional developer checks for this ticket.

## Disposition

Clean. This context wrote only the independent review artifact.

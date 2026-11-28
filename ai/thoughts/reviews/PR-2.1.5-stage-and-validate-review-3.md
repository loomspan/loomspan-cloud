# PR 2.1.5 Stage and Validate Code Review — Cycle 3

## Scope and Repository State

Full 5-Step Pipeline review against local baseline `5559135`. The reviewed working tree included the Stage REST route, the PostgreSQL migration and durable staging transaction, content-addressed pack storage, ZIP and authored-node inspection, the placement admission and Validate transport, the Java ZIP adapter, the sample pack, the ticket contracts and handoff, and their tests. The Git index was empty. Prior review documents were excluded.

I traced the production path from bearer verification through Manager lookup, the initial and locked lifecycle checks, ZIP inspection, file publication and SQL commit. I followed the shared validation attempt through the synchronized observer, management mTLS, full response read, and revision-scoped report save. I checked the Java adapter and Framework parsing boundaries and compared the remaining ticket requirements with the implementation and test plans after reviewing the code.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context only wrote the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Manager-only Stage, with signed bearer and authorization before ZIP reads | `staging_rest.go` and `applications.go` | `TestStageRouteRequiresBearer`, `TestStageAdmission` | Implemented |
| Deleting returns 409 and preserves files, staging and feedback with zero Validate calls | `staging_rest.go` checks initial state, `staging.go` checks it again under the row lock | `TestStageAdmission`, `TestPostgresStagingIntegration` seed `Deleting` and exercise a locked transition | Implemented |
| Exact ZIP bytes and revision-scoped report, including after supersession | `pack_store.go`, `staging.go`, migration 3 | `TestStageRealJavaIntegration` verifies the portable sample and disk digest, `TestPostgresStagingIntegration` verifies superseded replies and feedback, namespace isolation and retained-file reuse | Implemented |
| Inclusive ZIP, expanded-byte and entry limits, companion and execution layout, path safety and offline 64/65 skill names | `publicationpack` verifies entry types, local and central records, actual expansion, CRC, declarations and paths before acceptance | `TestPackLimits`, `TestPackLayout`, `TestPackZIPMetadata`, `TestStageAdmission` | Implemented |
| Shared validation for concurrent identical uploads, saved reports and shared retries after timeout | `postgresStagingStore.accept`, `stagingOperations.claim` and report recheck before dispatch | `TestPostgresStagingIntegration`, `TestStageOutboundDeadline` | Implemented |
| Offline or terminating engine, no new call during Pod overlap, and same-revision retry when placement recovers | `engine_observation.go`, `staging.go`, `validation.go` | `TestStagePlacement`, `TestPostgresStagingIntegration` | Implemented |
| Restart between committing the revision and saving validation preserves ID, actor and time | `staging.go`, migration 3 | `TestPostgresStagingIntegration` restarts the real Go listener against the same SQL database and pack root | Implemented |
| Pinned variable corpus discovery, ordered locations and successful discovery in `collision` | `variables.go`, `variable_diagnostics.go` | `TestVariableFixtureCorpus`, `TestVariableExpansionLimits`, Java `PublicationGenerationTest` | Implemented |
| `blank-name` 400 with authored location and no Java call, then a new accepted revision with a missing reference | `pack.go`, `staging_rest.go`, `validation.go` | `TestStageRealJavaIntegration` verifies repeated replay, no Java call for blank discovery, and the corrected upload | Implemented |
| Repeated missing variables coexist with independent Java validation findings and the current publication keeps serving | `validation.go` maps phase-one empty values, `PublicationService.validate` uses Framework validation without installing | `TestStageRealJavaIntegration`, `TestPostgresStagingIntegration`, Java `PublicationGenerationTest` | Implemented |
| One independent 30-second Validate deadline through EOF, with Publish transport seams | `applicationclient/publication.go` and implementation handoff | `TestValidateWireProtocol`, `TestValidateCancelsPendingTLSHandshake`, `TestStageOutboundDeadline` | Implemented |
| Inclusive 32 MiB Go diagnostic array and 16 MiB raw Validate response | `variable_diagnostics.go` budgets escaped names, sources, paths, commas and framing before Stage, `publication.go` reads through EOF and checks the extra byte | `TestVariableDiagnosticByteBudget`, `TestPackLimits`, `TestValidateWireProtocol`, `TestPostgresStagingIntegration` verify boundary and excess, unchanged prior staging on Go rejection, no partial Java feedback and same-revision retry | Implemented under the approved ticket and contract updates |
| Reusable pack, revision lookup, row-lock, settings and deadline boundaries for Publish and reference-free sample for Invoke | `publicationpack.Inspect`, `lockOwnedApplication`, `lookupStagedRevision`, `validatePack`, `effectivePublicationSettings`, `publicationRequestContext`, sample under `testdata/staging` | `TestStageRealJavaIntegration`, `TestValidateWireProtocol` and the written PR 2.1.6 and PR 2.1.7 handoff | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific rules. The root instructions require conformance with the roadmap and linked contracts. The two consequential response budgets are explicit in the approved ticket, contracts and handoff.
- Console and Framework preserve authorized authored content and diagnostic data. The Store writes the original bytes, accepted diagnostics preserve the authored locations and text, and the resource limits reject or withhold the entire respective result as specified. Review considered access, retention and logging without inspecting data for sensitivity.
- The Java and Go paths use the same supported wire contract and the exact pinned Framework version. Stage adds no legacy API or alternate publication behavior.

## Open Questions and Assumptions

- The deployment's single Go replica owns in-process attempt sharing. The restart case establishes durability across process lifetimes. No additional product decision is required for this ticket.

## Verification Results

Go commands ran from `loomspan-console/` with Go 1.26.5, Node 24.18.0 and npm 12.0.2. Java used JetBrains Runtime 21.0.2. The native fixture used PostgreSQL 17 in a disposable container bound to an ephemeral loopback port, a freshly isolated database, a temporary password file, a temporary pack root and local test certificates. The first fixture command used a database name without the required `loomspan_test_` prefix and was rejected by the fixture guard. The corrected run used the fixture's supported name.

- PASS — `go run ./internal/buildtool framework-inputs verify` — Framework pin `4046cbcf5fb00df8967381706585336221b0aefc`, 232 files verified.
- PASS — `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend -count=1` — includes the pinned authored-variable corpus, the inclusive archive and diagnostics bounds, authenticated REST and mTLS placement/transport checks.
- PASS — `go test ./internal/cloudbackend -run '^Test(Postgres(Migration|OwnerApplications|Staging)Integration|StageRealJavaIntegration)$' -count=1 -v` — all four integrations ran. The real Java engine validated `u1-sales:echo` with the recorded exact-byte digest and emitted an independently sourced executor issue alongside three ordered missing occurrences. The blank-marker rejection and completed-invalid replay sent no new Validate request.
- PASS — `go test ./internal/cloudbackend -run '^TestStageOutboundDeadline$' -count=1 -v` — with `LOOMSPAN_TEST_STAGE_DEADLINE=1`, delayed headers completed in 11.011 seconds. The partially flushed report and silent peer returned unavailable in 30.008 and 30.010 seconds respectively. Attached requests shared one call and each timeout retry shared one new attempt.
- PASS — `go run ./internal/buildtool verify` — verified the frontend build and assets, 612 frontend tests, and the full Go module with native Windows ACL support. npm used its offline cache.
- PASS — `go test ./...` — the full Go module suite passed after canonical verification.
- PASS — `go run ./internal/buildtool build-cloud` — built the Cloud executable as `1.0.0-beta.10-SNAPSHOT`.
- PASS — `go test -race ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — all four packages passed with MSYS2 GCC, cgo and the same disposable PostgreSQL and Java fixtures. The fixture container and temporary password file were removed after verification.
- PASS — `mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates '-Daether.offline.protocols=file' "-Dmaven.repo.local=$reactor/repository" -s "$reactor/settings.xml" -f "$reactor/pom.xml" '-Dtest=PublicationZipAdapterTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` — the prepared offline reactor passed all 37 wrapper tests in these two suites. Both changed Java source files matched the reactor copies by checksum. All 359 production input files matched a fresh archive of the pinned Framework Git object. The embedded starter matched the standalone starter with SHA-256 `9e11f6668922e20fb00355228126fa1ea167114746357d9e3ca2e7bd5eae231f`. The real Stage fixture used wrapper SHA-256 `b34afdef187162100148cbf3a4ec1535c98b49611ffb08cf1e946abd2b95353f`.
- NOT RUN — `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` — the standard build fetches its JSLT pin online. The offline verification and independently verified packaged pinned engine supplied the required local Java evidence.
- PASS — `git diff --check 5559135` and per-file `git diff --no-index --check -- /dev/null $file` — tracked changes and all 29 untracked implementation and planning files passed. Git emitted only its usual Windows line-ending notices.

## Residual Risks and Optional Developer Checks

The earlier designated-environment ledgers remain with PR 2.1.2 and PR 2.1.3. Stage acceptance used local fixtures. No optional developer check is required for this ticket.

## Disposition

- `clean`

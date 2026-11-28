# PR 2.1.5 Code Review — Cycle 2

## Scope and Repository State

Full 5-Step Pipeline, Step 5. Reviewed the tracked and untracked PR 2.1.5 change against the clean local PR 2.1.4 baseline `5559135`. Scope included the Manager-only listener, ZIP and authored YAML checks, the shared volume and PostgreSQL migration, worker and placement lifecycles, the authenticated wire protocol, the Java adapter, and the local fixtures. The earlier deployment verification ledgers remain open.

## Findings

No actionable findings after fixes.

## Findings Resolved in This Context

### [P1] Bound generated validation diagnostics before accepting a pack

- **Location** `loomspan-console/internal/publicationpack/variables.go:169`, `loomspan-console/internal/cloudbackend/staging.go:155`, and `loomspan-console/internal/cloudbackend/migrations/00003_staged_revisions.sql:9`.
- **Scenario** An authorized Manager stages a ZIP within every archive and per-document YAML node limit. Even with valid marker names, the ordered authored paths and names repeated across variable occurrences can greatly exceed the archive's expanded byte count.
- **Impact** Go allocates the paths and accumulates all occurrences before the database commit or the outbound engine deadline. One upload can overwhelm process memory, which affects other applications. If the process reaches the save with more than PostgreSQL's 1 GB field limit, even a completed Java result cannot become durable feedback. Retrying the same staged revision repeats the failure. [PostgreSQL 17 limits](https://www.postgresql.org/docs/17/limits.html)
- **Evidence** `expandedNodes` counts logical nodes separately in each document and excludes scalar byte lengths. The variable walker concatenates authored paths on each use and discovery retains all occurrences across the pack. Stage copies the missing occurrences and marshals all feedback into one JSON field. The ZIP byte, entry and per-document node ceilings therefore do not bound the generated output to a practical per-request size. Code-path analysis established the issue without running a resource exhaustion case.
- **Fix** The developer approved a 32 MiB inclusive diagnostic budget. Discovery now keeps incremental path segments and charges each encoded name, source, path and the JSON framing before adding a result. Stage returns 400 with `variable-diagnostics-too-large` before creating a revision on excess. Within the budget, discovery preserves every authored location. The independent Java report reader verifies actual EOF within the separately approved inclusive 16 MiB cap. An oversized report yields an unavailable response with the staged revision and without saving partial feedback.

### [P3] Tell Managers when they can retry Stage after engine termination

- **Location** `loomspan-console/internal/cloudbackend/validation.go:28` and `loomspan-console/internal/cloudbackend/staging_placement_test.go:129`.
- **Scenario and impact** An otherwise accepted Stage request sees a terminating pod. The response stated that no validation request was sent but omitted the shutdown contract's advice to submit a new request when the engine is available.
- **Evidence and fix** Added that advice to the terminating response. The authenticated Stage placement test verifies the advice and still counts zero new dispatches during the old and replacement pod overlap.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Manager auth and Deleting precede writes and dispatch, including a concurrent state transition | `staging_rest.go`, `staging.go` | `TestStageAdmission`, native `TestPostgresStagingIntegration` | Implemented |
| Exact raw ZIP, inclusive archive boundaries, regular entries, paths, layout, 64/65 and diagnostic source | `publicationpack/pack.go`, `layout.go`, `zip.go`, `zip_directory.go` | `TestPackLimits`, `TestPackLayout`, `TestPackZIPMetadata`, `TestStageAdmission` | Implemented |
| Immutable bytes, scoped filename and SQL pointer, existing publication stays independent | `pack_store.go`, `staging.go`, migration 3 | Native migration, staging and real Java suites, Java `PublicationGenerationTest` | Implemented |
| Automatic mTLS Validate with exact bytes and complete runtime settings, one 30-second deadline | `applicationclient/publication.go`, `validation.go` | Wire protocol and TLS handshake tests, native scope checks and real Java acceptance | Implemented |
| Delayed headers, silent response and incomplete body | `publicationRequestContext`, `decodeValidationReport` | `TestStageOutboundDeadline` | Implemented |
| Identical uploads share a live attempt or retry and replay completed valid or invalid feedback | `staging.go` | Native staging, real Java and deadline suites | Implemented |
| Reports stay with the originally accepted revision, with actor and time preserved across restart | `lookupStagedRevision`, `saveReport` and migration 3 | Native staging suite includes supersession, failed report save and restart | Implemented within the verified report range |
| Offline, terminating and overlapping pods stage without dispatch, with later retry on same revision | `engine_observation.go`, `validation.go` | `TestStagePlacement`, native staging suite | Implemented |
| Pinned YAML corpus compares ordered names, authored paths and failures, with collision discovery succeeding | `publicationpack/variables.go` | `TestVariableFixtureCorpus`, scalar and expansion tests | Implemented |
| Blank marker preserves revision and feedback, corrected marker stages, missing values do not suppress Java findings | `publicationpack/pack.go`, `validation.go` | `TestStageRealJavaIntegration` | Implemented |
| Bound diagnostic bytes while preserving every supported authored occurrence and durably retain complete feedback | `publicationpack/variable_diagnostics.go`, `applicationclient/publication.go`, `staging.go` | Go array encoding, exact archive and mTLS response boundaries, authorized REST and PostgreSQL persistence | Implemented |
| Shared revision, ZIP, settings and validation seams for Publish, with sample for Invoke | `staging.go`, `pack_store.go`, `validation.go`, `testdata/staging/` | Native staging, real Java and Cloud build | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The Stage path preserves exact original bytes and authored diagnostic fields and applies the existing authentication and application permission boundary. [Agent Skills format](https://agentskills.io/specification)

## Open Questions and Assumptions

- None. The approved limits are recorded in the ticket, handoff and canonical contracts.

## Verification Results

- PASS — `go run ./internal/buildtool framework-inputs verify` — Framework `4046cbcf5fb00df8967381706585336221b0aefc`, 232 files.
- PASS — `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend -count=1` — Covers the complete 11-case pinned corpus and focused Stage paths.
- PASS — `go test ./internal/publicationpack ./internal/applicationclient -run '^(TestPackLimits|TestVariableDiagnosticByteBudget|TestJSONStringContentBytes|TestValidateWireProtocol)$' -count=1 -v` — Checked each exact diagnostic ceiling and one byte over. The Go accounting matched JSON framing, escaped paths, aliases, and ordered occurrences across documents. The mTLS peer streamed complete JSON followed by whitespace so the exact raw body length through EOF determined the outcome.
- PASS — `go test ./internal/cloudbackend -run '^Test(Postgres(Migration|OwnerApplications|Staging)Integration|StageRealJavaIntegration|StageOutboundDeadline)$' -count=1 -v` — Reran with Go 1.26.5, Java 21, the packaged pinned wrapper, and disposable PostgreSQL 17.12 on loopback. The delayed response completed in 11.011 seconds. Silent and incomplete responses became unavailable in 30.007 seconds and concurrent retries shared one new attempt. The new native cases covered preflight 400 without persistence changes or dispatch, and oversized engine feedback with same-revision retry and no saved partial report.
- PASS — `go test -race ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — Ran with MSYS2 GCC, `CGO_ENABLED=1` and the same disposable database. Fixture container and password file were removed.
- PASS — `go test ./internal/cloudbackend -run '^TestStagePlacement$' -count=3 -v` — Post-fix check.
- PASS — `go run ./internal/buildtool verify` — Ran offline with Go 1.26.5, Node 24.18.0 and npm 12.0.2. All 612 frontend tests passed, along with the canonical Go checks.
- PASS — `go test ./...` — Ran after canonical verification with native Windows ACL support.
- PASS — `go run ./internal/buildtool build-cloud` — Built the Windows Cloud executable at the locked release `1.0.0-beta.10-SNAPSHOT`.
- PASS — `mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates -Daether.offline.protocols=file "-Dmaven.repo.local=$repository" -s $settings -f $reactor verify` — Ran the offline pinned reactor in `execution-engine/target/pr215-offline-pin` under Java 21. All 66 wrapper tests passed. The adapter and adapter test sources matched the working tree byte for byte. The embedded Framework starter and standalone starter both had SHA-256 `9e11f6668922e20fb00355228126fa1ea167114746357d9e3ca2e7bd5eae231f`. The wrapper SHA-256 matched the JAR used in the real Go integration.
- PASS — `git diff --check 5559135` and a trailing-whitespace scan of 30 untracked text files — Tracked files emitted Git's LF/CRLF notice.

## Residual Risks and Optional Developer Checks

- The earlier PR 2.1.2 and PR 2.1.3 designated-environment ledgers retain their prerequisites. Test exchanges used local disposable resources.

## Disposition

- `fixes-applied`

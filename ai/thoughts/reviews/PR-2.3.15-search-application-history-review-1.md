# PR 2.3.15 Search Application History Code Review — Cycle 1

## Scope and Repository State

Reviewed the worktree against pre-ticket commit `953980346536dd67a7e2164a46b58b2b9cf45e78` on `main`, including untracked Go files, migration, manifests, browser component and pipeline artifacts. Followed invocation and management producers through authorization, application identity, SQLite writes and transport reads. Reviewed browser scope and permission changes, readiness and shutdown, the installer lifecycle, and the Phase 4 contract updates.

## Findings

The findings below were resolved in this context. The re-review found no additional actionable defects.

### [P1] Bound history waiting for a management action that produces multiple events

- Location — `platform/internal/cloudbackend/application_memberships.go:97`, `platform/internal/cloudbackend/application_skill_roles.go:56`, and `platform/internal/cloudbackend/publication_recovery_store.go:37`.
- Scenario and impact — An Owner deletes a role with several grants while SQLite's writer is held. The PostgreSQL change has committed, but each primary or derived operation record starts a separate one-second retry deadline. Startup classification could likewise delay readiness once per interrupted receipt.
- Evidence and fix — Use one deadline for the set of events produced by a committed edit or classification batch. Each event retains its creation ID, and the warning reports the affected namespace, operation, and remaining event count if the deadline expires. A real SQLite writer-lock test verifies that three events share one deadline and that writing and reading the same group work after release.

### [P2] Use the identity indexes for caller searches

- Location — `platform/internal/cloudbackend/application_history.go:553`.
- Scenario and impact — A Manager searches a high-volume application for a sparse caller. SQLite chose only the application/time index for the `email = ? OR integration_id = ?` predicate, allowing a scan across the app's 30-day window for searches the ticket expects to use recorded identity indexes.
- Evidence and fix — Split candidates into two bounded index searches and merge them by event time and insertion ID. Each arm uses the same creation, cutoff, filters, and continuation. The Go SQLite fixture examines the actual query plan for both identity indexes and checks that normalized user identity and exact integration identity still match.

### [P2] Release the SQLite snapshot before decoding the selected page

- Location — `platform/internal/cloudbackend/application_history.go:533`.
- Scenario and impact — A valid invocation with a large record can consume a material share of the SQLite query deadline during JSON decoding. One overlapping local verification run reproduced an unavailable response on the large-record fixture. Decoding also holds the WAL read snapshot open for work that only uses copied rows.
- Evidence and fix — Read the bounded page's payloads under the SQLite deadline and close the transaction before converting the copied payloads to records. A decode error still makes that history read unavailable. Snapshot and byte-budget tests cover unchanged selection and paging semantics.

## Findings Resolved in This Context

- Applied the shared write deadline in the two access mutation paths and startup receipt classification. Confirmed the durable mutation still commits first and the history write result is logged independently.
- Verified the two caller-query arms limit their candidates before merging and retain the same cursor scope. Left the other filter paths on their existing indexed keyset search.
- Kept all candidate and payload reads inside the same SQLite snapshot. Record decoding and cursor serialization run after the read transaction closes.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Manager search on all three interfaces, stable filtered paging, and access checks | `application_operations.go:190`, `application_history.go:476`, REST history routes, MCP history tools, and the browser History route | `TestApplicationHistoryTransportParity`, `TestApplicationHistoryStoreSnapshotPaging`, and the workspace History tests | Implemented |
| First-page polling, older-page investigation, and failure behavior | `ApplicationHistoryPage.tsx:128` owns abort controllers, visibility and timer state. Discovery scope changes unmount old results. | Both-tab tests cover filtered polling, visibility pauses, older pages, transient errors, and denial. A deferred request test covers app switch and discovery downgrade. | Implemented |
| Scoped recording, publication links, bounded writes, and failed-read status | `application_history.go:250`, the admitted invocation path, post-commit operation producers, and durable publication receipt outcomes | `TestApplicationHistoryStoreConcurrentWrites`, `TestApplicationHistoryStoreOperationGroupDeadline`, signed endpoint parity and operations and publication fixtures | Implemented |
| Read-time expiry and Phase 4 milestones | `application_history.go:511` checks the cutoff on each read. The Phase 4 milestone specifies transactional expiry of both tables and cleanup by drained creation ID. | Both-table paging and expiry tests. The future scheduler and deletion requirements are covered in the Phase 4 contracts. | Implemented |
| Provisioning, existing-open, and recovery | `install.ps1:468` verifies the tracked binding, `install.ps1:593` selects explicit bootstrap modes, and the runtime opens only an existing SQLite database | Installer fixture, `TestApplicationHistoryStoreAvailabilityAndRecovery`, and `TestPostgresApplicationHistoryCreationIsolation` | Implemented with live reattachment optional |
| V1, Phase 3 wire contracts, browser milestone, and JSONL cutover | History contracts in both roadmaps and the Phase 2 and Phase 3 API contracts, plus installer guide and manifests | Runtime, deployment and browser source search found no previous JSONL filenames or mount. The Python cluster acceptance script compiles. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The Full Cloud contract is reflected in one Manager authorization operation for browser REST, direct REST, and MCP.
- Invocation arguments and file metadata keep their existing recorded content. Variable operation events retain the variable name and omit values. Publication receipts remain the source for publication status.

## Open Questions and Assumptions

- The Phase 4 scheduler and application deletion workflow remain future implementation work. The ticket updates their behavior contracts for both tables.

## Verification Results

- PASS — `go test -count=1 ./internal/cloudbackend` after all fixes with disposable PostgreSQL 17 and a dedicated loopback test database. An earlier fixture attempt used the default database name and was rejected by the test harness. That attempt also exposed the large-history decoding deadline failure. The corrected fixture and final code passed.
- PASS — `go test -count=1 ./internal/cloudbackend -run 'TestApplicationHistory|TestInvocationHistory|TestOperationsLog'` after the caller search and compound-write fixes.
- PASS — `go test -count=1 ./deploy/k3s` with the PowerShell and fake Kubernetes fixtures.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test`. All 645 tests passed.
- PASS — `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx`. All 15 workspace tests passed.
- PASS — `go build -o $historyBinary ./cmd/loomspan-cloud` with `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0` after all fixes.
- PASS — `git diff --check`, Go format check on the review files, and Python compilation of `platform/deploy/k3s/phase1-acceptance/verify.py`.
- FAIL — `go test ./...` in the sandbox. Workspace ACL fixtures in packages outside the ticket reported `path DACL is not protected`. The configured backend suite and related component suites ran independently.
- FAIL — `go run ./internal/buildtool verify` because the existing ignored `.framework-inputs/target` directory is outside the locked Framework input list.

## Residual Risks and Optional Developer Checks

- On an explicitly authorized disposable K3s installation, confirm encrypted Longhorn reattachment after replacing the pod on another node, and restore both tables from an encrypted volume backup paired with application metadata. This cycle used real SQLite files and fake installer API objects.

## Disposition

- `fixes-applied`. Launch a fresh independent review of the updated worktree.

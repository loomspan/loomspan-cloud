# Search application history testing plan

## Change Summary

Verify both Manager histories through the same authorization and search semantics across REST, MCP, and the browser. Use native SQLite for deterministic pagination, retention and contention tests, and exercise installer changes through its fake Kubernetes environment.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Paging and retention | A tied or backdated insert can shift pages or appear inside the original snapshot. Expiry can change the remaining result set. | Keyset tests with a fake clock, tied timestamps, late inserts, date bounds and exact expiry. |
| Access and scope | An old cursor or delayed browser response may show records after a role or application change. | Signed REST/MCP continuation tests, private creation ID checks and browser stale-response tests. |
| Recorded events | An unsuccessful append could interfere with routing or durable receipt processing. | Concurrent writes, a second SQLite connection holding the writer lock, unavailability injection and terminal receipt lookup. |
| Installation and recovery | Reconcile or runtime may accidentally create a blank database, or restore could select the wrong volume. | Exclusive initializer tests, data preserved after reopen, fake-kubectl binding validation and explicit recovery option coverage. |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/invocation_history_rest_test.go` and `operations_log_rest_test.go` use lightweight route fixtures. `invocation_history_integration_test.go`, `operations_log_integration_test.go`, access and publication integration files supply signed bearer, local MCP and engine fixtures. Their Postgres fixture requires the four explicit `LOOMSPAN_TEST_PG*` inputs and uses dedicated disposable databases on loopback. Those inputs were absent during planning. The dedicated Postgres service in `.github/workflows/console-ci.yml` provides the canonical isolated setup.
- `platform/internal/cloudbackend/invocation_log_test.go` and `operations_log_test.go` are specific to the removed file stores. Replace their still-relevant behavioral assertions with `application_history_test.go`. Retain lightweight local route and disposable SQLite evidence even when the Postgres fixture is unavailable.
- `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` mounts the real profile route with mocked authentication and fetch. Follow its fake timer and stale response patterns, and restore the clock and document visibility per test.
- `platform/deploy/k3s/installer_test.go` uses fake kubectl, fixture state and event traces. It requires PowerShell 7.4 or later. Make fake volumes and claims distinct in all fixture operations. Avoid running the configured acceptance script or touching a real cluster.
- The platform selects Go 1.26.5 and has cached SQLite v1.62.0. The host has frontend dependencies, npm 12.0.2 and Node 24.22.1. The standard build tool requires Node 24.18.0. Use the declared version if already available, or record the exact toolchain failure and run the constituent safe Go and frontend checks with available tooling.

## Failing Test First

- Name: `TestApplicationHistoryStoreSnapshotPaging`.
- Type: Real SQLite store regression with a filesystem created by `t.TempDir()`.
- Location: `platform/internal/cloudbackend/application_history_test.go`.
- Arrange/Act/Assert: For both tables write 51 entries sharing a timestamp and a filter combination, plus non-matching entries in the same and a different app. Read the first 50, append one matching entry at the same time and one backdated into the pending portion, and resume using the original cursor. Check the one original remaining match and terminal null cursor, then check both new matches become visible in a fresh search.
- Expected pre-fix failure: The SQLite store or search input is absent. An existing-boundary red assertion can first add a combined-filter request to the invocation REST fixture and show the wrong matches. Record the available intended red failure before completing implementation.

## Tests to Add or Update

### 1. `TestApplicationHistoryStore` subtests

- Type and location: Real SQLite store tests in `platform/internal/cloudbackend/application_history_test.go`.
- Proves: For invocations and operations, default order uses event time then unique insertion order, and every original eligible row appears once. Use cross-boundary runs with mixed event times and equal-time ties, sparse exact filters, concurrent backdated insertions, and cursor reuse after changing filters, creation, or table. Invalid/tampered cursor structure and explicit empty cursor fail as input. Verify filters in combination and independently, including email normalization, exact integration ID, exact skill, interface and decision, actor, action, request ID, and status.
- Cutoff: Inject a UTC clock and place rows at one nanosecond inside 30 days, exactly at 30 days, and older. First-page reads exclude expired rows even though SQL can still see them. Move the clock between pages and show expiry of the older candidate while newer candidates survive. Assert inclusive lower and exclusive upper user bounds.
- Size: Write large payloads to exceed the cumulative invocation budget, verify each permitted whole row appears across successive pages, including a single record larger than the safeguard. Verify requests with files never store file content by retaining the existing invocation parity fixture.
- Availability: An absent or invalid database fails check and page reads, leaves no fabricated database, and logs failed best-effort inserts. Create a properly initialized empty store and assert empty arrays and null cursors. The initializer cannot overwrite an existing valid or invalid file.
- Concurrency: Use multiple goroutines, different applications and both tables. Verify every successful write is present only in its scope. In a separate test hold a native SQLite writer transaction on a second handle, prove the append returns within the bounded wait plus test scheduling tolerance, and show reads and subsequent writes recover. Hold all pool slots in a targeted fixture if needed to verify connection wait is also bounded. Avoid arbitrary sleeps when coordinating goroutines.
- Persistence and recovery: Close the database, copy or move the quiesced history fixture outside the original mount path, reopen with existing-only mode, and query both tables for both app IDs. Query a new creation ID with the same public namespace and confirm old data is isolated. Test that replacing a missing mount path with an empty directory does not create either table.

### 2. Signed REST/MCP and recording parity

- Type and location: `platform/internal/cloudbackend/invocation_history_integration_test.go`, `operations_log_integration_test.go`, and the existing access, publication recovery, and MCP tool fixtures.
- Proves: Create and authorize two applications with the existing signed fixtures. Compare REST and MCP pages, including a combined-filter result and a continuation across the 50-entry boundary for each history. Exercise a cursor in the wrong application or history kind, use a mismatched filter, and deny fresh and continuation reads to a Caller and a revoked Manager. Include invalid filter input on both interfaces. Inputs are explicitly supplied as typed strings in MCP and checked from URL query in REST. Preserve the permission check preceding delayed input parsing at the shared operation boundary.
- Record cases: Reuse current invocation fixtures for REST/MCP identity, integration and end-user identity, arrival, arguments, file metadata, selected/rejected routing, and disabled/denied exclusions. Reuse existing management fixtures for Push, effective requests changes, variables, access/integration changes, and Publish/Restart acceptance and outcomes by request ID including interrupted startup classification. Update expectations to event-time order, including outcome before acceptance when outcome time is newer. Concurrency fixture uses a controlled engine and concurrent invocations or independent management writes.
- Lifecycle and failure: Use idempotent Create and safely delete/recreate a disposable Postgres fixture row with the same namespace, then prove its private history identity changes and both old cursors and rows remain isolated even when opening the prior SQLite file. For unavailable history storage, prove underlying settings, authorized invocation routing, and durable publication outcome remain meaningful while the history route returns 503 and MCP returns its unavailable tool error. Any tests using missing fixture database paths create only temporary paths and targets.
- Local coverage: Retain or add lightweight route and operation tests in `invocation_history_rest_test.go` and `operations_log_rest_test.go` using local auth/store doubles and real temporary SQLite as appropriate. They prove not-found/forbidden, valid empty and filtered responses, malformed arguments, cursor binding, and service unavailable even on hosts without Postgres. Record when integration tests are skipped and what those additional tests uniquely cover.

### 3. Manager History route and polling

- Type and location: React component tests in `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` or a focused adjacent workspace-routed `ApplicationHistoryPage.test.tsx`.
- Proves: Owner and Manager see History and can open both tabs. Caller or removed application clears content and prevents it from being restored by a stale successful response. Initial request and both filter forms produce the actual expected REST query, with no stale cursor after an application switch, filter application, or tab switch. Browser labels and controls expose the recorded fields and filters. Previous and Next use the expected cursor and display page entries.
- Poll clock: Start with auto-refresh disabled and show no history call after five seconds. Enable it, observe refreshed first-page results and current filters and no earlier poll. Move to an older page, supply new matches, and show no polls and unchanged entries. Return to page one and verify a fresh page, then polling resumes. Toggle document visibility and check timers and pending poll responses are ignored while hidden. Repeat the key first-page and failure transitions on both tabs. Advance below workspace discovery's 15-second interval when isolating poll assertions or count requests by path.
- Failure: Simulate transient JSON 503 and network failure, preserving current page data with a failure indication, then recover. Exercise 403 and 404 with old content present and a delayed response to a previous scope. Check removal of rows and cursor controls, visible access feedback, and no stale or unauthorized data. Scope and background tests should cover out-of-order responses with deferred mocks and signal assertions.

### 4. Installer storage and recovery

- Type and location: Extend `platform/deploy/k3s/installer_test.go` and its fake kubectl simulation. Test command dispatch and DB checks in `platform/cmd/loomspan-cloud/main_test.go` or the SQLite store tests.
- Proves: Initialize provisions a retained filesystem RWO Longhorn claim with encrypted non-migratable storage, immutable UID records, secret references and one explicit initialization Job. Only the Go deployment mounts the claim during normal operation. Reconcile retains exact claim, PV and Longhorn identities, issues neither a history bootstrap Job nor a replacement claim, and rejects missing history binding, UID drift, incorrect access mode, and unencrypted storage. Existing RWX trace tests still pass.
- Recovery: Validate option arity before adding resources. Restored path matches a detached, fully restored encrypted RWO resource, prebinds the PV, runs check mode and cannot fall back to initialize on failed check. Explicit empty path provisions a separate new claim and uses initialize. Assert no default when recovery input is missing, incompatible, or contradictory. Verify Kubernetes objects, arguments and sequencing via fake event traces. The SQLite reopen/restore fixture proves actual persisted content; the fake installer proves orchestration.
- `platform/deploy/k3s/phase1-acceptance/verify.py`: change fixtures to expect the paged operations shape and correct order, and verify the dedicated backend mount separately from the RWX subpaths. Compile the source without running the cluster harness.

### 5. Phase 4 contracts and cutover

- Confirm both history sections, REST/MCP responses, browser milestone and installer recovery now describe one Go-owned SQLite store, current Manager access, and separate 30-day cutoffs by event time.
- Confirm Phase 4 completion evidence covers the five-minute physical cleanup pass, both-table expiry, recent and concurrent writes, and deletion by creation ID only. The recurring job and deletion operation belong to Phase 4.
- Search runtime and fixtures for JSONL filenames, the former mount, and old operations response assumptions. Remove ticket-scoped remnants while preserving prior tickets as historical artifacts.

## Safe Verification Commands

Run from `platform`.

- Focused Go store and route checks: `go test ./internal/cloudbackend -run 'TestApplicationHistoryStore|TestInvocationHistory|TestOperationsLog'`. Check `go test -list 'History|OperationsLog' ./internal/cloudbackend` to confirm renamed tests are selected.
- Related Go suites: `go test ./internal/cloudbackend ./internal/mcpadapter ./internal/cloudconfig ./cmd/loomspan-cloud`. When disposable loopback settings are available, run `go test -count=1 -v ./internal/cloudbackend` and verify the signed and semantic suites ran. Skip the configured tests when the fixture is absent; exercise independent route and store checks.
- Installer: `go test -count=1 -v ./deploy/k3s`. Verify the harness ran rather than skipped. Validate the Python script with `python -c "compile(open('deploy/k3s/phase1-acceptance/verify.py', encoding='utf-8').read(), 'verify.py', 'exec')"`.
- Frontend: `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx` plus any adjacent History test. Run `npm --prefix web run typecheck` and `npm --prefix web run test`.
- Full Go suite: `go test ./...`. Keep Linux build overrides isolated to a child shell and direct output into a disposable build directory. For the CGO-free compile, set `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0` there, then run `go build ./cmd/loomspan-cloud` with an explicit `-o` path.
- Standard integrated verification: `go run ./internal/buildtool verify`. Report exact tooling or dependency blockers if the environment cannot complete this command, and verify the affected constituent suites independently.
- Scope and formatting: `git diff --check` and a targeted `rg -n 'application-logs|invocations\.jsonl|operations\.jsonl' internal deploy web/src`. List discovered leftovers and confirm only intentional evidence uses these names.

## Optional Developer Checks

- With explicit authorization on a disposable K3s installation, confirm encryption, pod replacement and node reattachment preserve both histories. Quiesce, back up and restore the dedicated volume alongside corresponding application metadata, then search both tables. Confirm a failed or missing attachment never starts empty, and separately confirm explicit empty recovery.

## Exit Criteria

- [ ] A pre-implementation red run was not captured.
- [x] Prove both transports, browser, storage and installer through the planned local checks and record any configured integration skips separately.
- [x] Demonstrate deterministic paging, expiry, access loss, failed writes with preserved underlying outcomes, restart, and creation isolation.
- [x] Verify Phase 4 contracts and remove ticket-scoped JSONL runtime and fixture dependencies.
- [x] Run the broadest safe available suites and record exact results, blockers, and optional observations.
- [x] Confirm routine verification used only temporary or local fixture state.


## Execution results

| Check | Result |
| --- | --- |
| `go test -count=1 ./internal/cloudbackend` | Passed against a disposable PostgreSQL 17 container from the local `postgres:17-alpine` image cache. The container published a random loopback-only port, used the four `LOOMSPAN_TEST_PG*` fixture inputs, and was removed after the run. The suite covered history writes and failure paths, published receipt outcomes, REST and MCP paging, and Postgres application recreation. |
| `go test -count=1 ./internal/cloudbackend ./internal/cloudconfig ./cmd/loomspan-cloud` | Passed with local SQLite and signed HTTP fixtures. |
| `go test -count=1 ./deploy/k3s` | Passed with the fake Kubernetes and PowerShell runner. |
| `npm --prefix web run typecheck` | Passed. |
| `npm --prefix web run test` | Passed, 645 tests. The focused workspace suite `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx` also passed after the final discovery behavior change, 15 tests. |
| `go build -o <temporary-file> ./cmd/loomspan-cloud` | Passed with `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0`. |
| `python -c "compile(open('deploy/k3s/phase1-acceptance/verify.py', encoding='utf-8').read(), 'verify.py', 'exec')"` | Passed. |
| `git diff --check` and legacy path search | Diff check passed. No matches for the former JSONL filenames or log mount in runtime source and deployment fixtures. |
| `go test ./...` | The sandboxed run hit Windows ACL fixture errors. Outside the sandbox, all packages passed except the existing Framework input verification in `internal/buildtool`. The workspace has an ignored `.framework-inputs/target` directory that the verifier rejects. |
| `go run ./internal/buildtool verify` | Stopped with `unexpected Framework input target` at the pre-existing Framework input directory. |
| Live Longhorn attachment and restore | Optional. Runtime reopen and backup tests used temporary SQLite files. Installer coverage used fake Kubernetes API objects. No configured cluster was changed. |

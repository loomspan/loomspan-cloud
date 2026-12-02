# PR 2.3.15 Search Application History Code Review — Cycle 3

## Scope and Repository State

Reviewed the application history change on `main` against the pre-ticket checkout at `953980346536dd67a7e2164a46b58b2b9cf45e78`. No staged changes were present. The scope included tracked source, dependency, deployment and contract changes, the untracked history store, tests and UUID migration, the browser screen and manifests, and the ticket and planning artifacts. The committed changes ahead of `origin/main` were pre-ticket work. The review used the current checkout and excluded earlier review documents.

## Findings

No actionable findings.

The read path admits a current Manager before parsing the query or inspecting the cursor. Both transports delegate to that path and distinguish an unavailable history store from a successful empty search. The query includes the private creation UUID, live expiry cutoff and snapshot insertion ceiling. The tuple predicate advances across tied timestamps. The caller search merges the indexed email and integration-ID ranges with the same scope and bounds. The byte budget advances from the last invocation actually returned, including the existing whole-record exception.

The invocation append occurs at routing. Management events use the admitted or transaction-locked creation UUID after the effective operation commits. Publish and Restart preserve durable receipt handling and attach history to the same request ID, including outcomes classified during startup. SQLite's local writer gate, pool acquisition and external writer retry observe the same bounded wait. Grouped events share the caller's write deadline. Failure logs identify the application and operation without including the record payload.

The browser request lifecycle keys results by application, tab, filters and cursor, aborts stale requests, and suspends automatic reads for hidden or older pages. An error from a transient poll keeps the page with a failure indication. Authoritative access loss clears it and aborts further reads for the denied scope. The installer creates or checks the database through a bootstrap mode before starting workloads. Routine Go startup opens only an existing file and routine reconciliation verifies the tracked storage binding.

## Findings Resolved in This Context

None. The review did not change code, tests, configuration, plans or ticket requirements.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Shared filtered, newest-first history and current Manager admission | `application_operations.go:195`, `invocation_history_rest.go`, `operations_log_rest.go`, `mcp_invocation_history_tool.go`, `application_history.go:485` | `TestApplicationHistoryTransportParity` compares signed REST and MCP results for both histories across a 50-row boundary and tries the cursor after creation and permission changes. `TestApplicationHistoryStoreSnapshotPaging` covers late and backdated inserts, tied timestamps, filter binding, and expiry. | Implemented |
| Manager History tabs, filtered paging, and five-second refresh | `CloudApplicationWorkspace.tsx:100`, `ApplicationHistoryPage.tsx:69`, `ApplicationHistoryPage.tsx:124` | Workspace fake-timer tests exercise both tabs, the actual query sent, navigation to older pages and back, visibility, 503 and 403, application change and downgrade with an outstanding response. | Implemented |
| Concurrent recording and failure isolation | `invocation.go:110`, `application_history.go:251`, `application_history.go:281`, `publication_store.go`, `publication_recovery_store.go` | Concurrent, writer-lock, local queue, exhausted pool and group deadline store tests. The disposable Postgres suite exercises invocation details and exclusions, settings and access events, and receipt linking and failure behavior. | Implemented |
| Thirty-day retention and scoped Phase 4 cleanup and deletion | `application_history.go:521`, Go roadmap history sections, Phase 4 completion evidence | Deterministic SQLite clock tests include the just-under boundary and its subsequent expiry on both history continuations. Phase 4 calls out preserving recent and concurrent unexpired rows, deletion by creation and preventing stale cleanup from affecting a replacement. | Implemented for this ticket |
| Encrypted dedicated claim, explicit recovery and namespace reuse isolation | `deploy/k3s/install.ps1:468`, `deploy/k3s/install.ps1:578`, history manifests, `00014_application_history_identity.sql`, `startup.go:125` | Fake Kubernetes installer tests cover both recovery modes, initializer and binding drift. The SQLite reopen and backup-copy test verifies both tables and unavailable storage without initialization. The Postgres creation test recreates the same namespace and proves neither history nor an old cursor crosses the creation boundary. | Implemented |
| Wire, browser milestone and ops docs, with old file path removed | Phase 2/3 API contracts, V1 roadmaps, Phase 3 milestone, K3s README and acceptance fixture | Source and fixture inventory for obsolete paths, installer tests, both real signed transports, and Python fixture syntax compile. | Implemented |

## Active Project Guardrails

The design lens has no active entries. The platform fidelity rule holds at the recording, payload and browser display boundaries. Invocation ordinary arguments and uploaded-file metadata retain the recorded contents. File bodies and variable values follow their explicitly excluded record contracts. All three user interfaces share the Manager read operation and permission checks.

## Open Questions and Assumptions

None. The Phase 4 physical retention scheduler and deletion workflow stay in their existing milestone. This ticket changes their contracts for both history tables.

## Verification Results

- PASS — `go test -count=1 ./internal/cloudbackend -run 'History|OperationsLog'` with native SQLite and signed loopback transports.
- PASS — `go test -count=1 ./internal/cloudbackend` with disposable PostgreSQL 17 on loopback. The fixture and temporary password file were removed when the run completed.
- PASS — `go test -count=1 ./deploy/k3s` with the fake Kubernetes command harness.
- PASS — `go test -count=1 ./internal/mcpadapter ./internal/cloudconfig ./cmd/loomspan-cloud`.
- PASS — `npm --prefix web run typecheck` and `npm --prefix web run test`. All 645 tests passed.
- PASS — `go build -o <temporary-output> ./cmd/loomspan-cloud` with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`. The output was removed.
- PASS — `python -c "compile(open('deploy/k3s/phase1-acceptance/verify.py', encoding='utf-8').read(), 'verify.py', 'exec')"` from `platform`, and `git diff --check`.
- FAIL — `go test ./...` with regular Windows ACLs. Every package passed except `internal/buildtool`, where `TestPackageModeRejectsVersionMismatchBeforeBuilding` encountered the existing Framework input directory.
- FAIL — `go run ./internal/buildtool verify` stopped at `unexpected Framework input target` in the pre-existing ignored Framework input tree. The backend, MCP, configuration, CLI, installer, browser, and Linux build checks ran independently.

## Residual Risks and Optional Developer Checks

Verify real Longhorn reattachment during a node move and recovery of both histories from a quiesced encrypted backup on an authorized disposable installation. The executable checks cover the Go persistence semantics and the installer decisions with local fixtures. Real CSI attachment and recovery were outside this review's environment.

## Disposition

`clean`. No actionable findings after independent review and verification.

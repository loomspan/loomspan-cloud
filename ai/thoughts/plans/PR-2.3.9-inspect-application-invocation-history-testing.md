# Application invocation history testing plan

## Change Summary

Verify that shared Invoke records an arrival and routing decision before engine execution. Verify that current Managers get the same rolling history pages over signed REST and Full Cloud HTTP MCP. Preserve the submitted ordinary input and keep upload bytes, application API-key credentials and the MCP client display name outside the history record. [Implementation plan](PR-2.3.9-inspect-application-invocation-history.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Admission and attribution | A disabled call is logged, a wire field can spoof the actor, or an integration key can read history | Signed REST and Full Cloud HTTP MCP tests, issued-key assertions, and operator log capture |
| Invocation outcome | Logging starts after dispatch, repeats after response loss, or blocks an otherwise runnable skill on storage error | Local engine reads the real history file on entry for success, failure and lost reply; unavailable target and contended-file cases |
| Filesystem coordination | Two independently started writers collide on creation or append, a partial tail hides later entries, or namespace A blocks namespace B | Local child process shares the exact native namespace lock; malformed and partial fixtures compare raw file bytes |
| History traversal | Ties repeat or skip records, a newly appended older arrival enters an existing snapshot, or expired records remain visible | Frozen clock and 100-plus entries across multiple pages, delayed append, time advancement and fresh reads |
| Authorization | A cursor bypasses a fresh access check or crosses an app boundary | Direct shared-operation parity, signed REST/MCP requests, revoked membership and scope checks |
| Data fidelity | Ordinary values are lost, file data is serialized, or read mutates source bytes | Exact field-level fixture assertions, raw store inspection and before/after byte comparison |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/invocation_rest_test.go` provides signed REST fixture paths and asserts the existing disabled and invalid inputs. `invocation_integration_test.go` covers confirmed publication, eligible and unavailable placement, real request dispatch and lost replies with PostgreSQL and a local TLS engine. `reviewed_packs_integration_test.go` provides an engine fixture with an Invoke callback and uses disposable pack and log roots. Both paths can be extended without a configured JVM or cluster.
- `operations_log_test.go`, `operations_log_rest_test.go` and `operations_log_integration_test.go` cover the adjacent file format, authorization/read errors and thread-safe operator log capture. Use those fixture patterns while keeping the invocation and operations files distinct.
- `database_integration_test.go` starts the Cloud backend against isolated loopback PostgreSQL. Its test gate requires `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE`. Use the established disposable fixture supplied by the orchestrator, confirm tests ran instead of skipping, and use approved execution if the sandbox blocks loopback. Give every test its own log directory and database.
- PR 2.3.3 introduces the Cloud MCP endpoint and signed companion test client. PR 2.3.4 provides issuable credentials and PR 2.3.8 provides the shared file and Invoke adapters. Reuse their committed helpers. Verify tools at the actual Full Cloud HTTP endpoint, where authentication and client metadata are present.
- Run filesystem tests on the host's native lock implementation. Applicable Linux CI verifies the deployed build path. The configured Longhorn two-node lock check is separate from this repository's local completion gate. No live companion, hosted Supabase, actual email or remote cluster is necessary.

## Failing Test First

- Name: `TestInvocationHistoryRoutes`, signed Manager success with empty history.
- Type: REST adapter integration with local signing and existing application permission fixture.
- Location: `platform/internal/cloudbackend/invocation_history_rest_test.go`.
- Arrange/Act/Assert: sign a Manager token for an existing app. Call the nominal history URL through the production route registration over the existing HTTP test fixture. Expect 200, an empty `entries` array and explicit null `nextCursor`.
- Expected pre-fix failure: the route cannot serve a successful history page because the endpoint and operation are absent. Confirm the failure is missing functionality before adding the route. The first shared behavior test checks that the real engine callback sees the one record before it begins.

## Tests to Add or Update

### 1. `TestInvocationLogStore`

- Type: package test with real temp filesystem.
- Location: `platform/internal/cloudbackend/invocation_log_test.go`.
- Open an absent namespace and verify an empty terminal result without creating a file. Use two distinct component instances and simultaneously append to a new namespace; verify every writer has a valid, complete newline-terminated record. Expand to concurrent writers with unique skill/input tags and verify uniqueness and the expected count.
- Seed valid JSONL, a malformed terminated record, a structurally invalid terminated record, further valid JSONL and an unterminated tail. Read and compare bytes unchanged. Verify valid records after corruption stay readable. Append under the normal lock and assert that every prior byte is an exact prefix, one newline separates the tail, and the next record is readable.
- Exercise a complete record larger than the default Go scanner token limit. Assert nested strings, numbers, arrays and nulls survive without alterations or content-based filtering. Reject an invalid namespace and use a directory or symlink as an unsafe file target when the platform supports the fixture. Assert the component never writes the target.

### 2. `TestInvocationLogLockCrossProcess`

- Type: package test with a subprocess running the same test binary and using the same temporary directory.
- Location: `platform/internal/cloudbackend/invocation_log_test.go`.
- Have the child open namespace A's file and take the actual native writer lock. Use pipes or another readiness signal so the parent observes acquisition before making assertions. The parent must still append to namespace B and read A's completed lines. It must fail to append to A after the one-second contention budget with its pre-attempt bytes unchanged. Use an elapsed-time tolerance for scheduler overhead. Hold and release the child through explicit synchronization and clean up the child on failure.
- Release the child before a second contention wait expires and verify that retry appends successfully. Repeat with independent parent and child writers contending for the same file and assert each complete line survives exactly once. Provide subprocess mode via explicit test-only environment and scoped `-test.run` so it cannot recurse. Verify native Linux and Windows paths using the same behavior.

### 3. `TestInvocationLogPaging`

- Type: package test with real temp filesystem and controlled arrival and read times.
- Location: `platform/internal/cloudbackend/invocation_log_test.go`.
- Use at least 103 equal-time invocations plus deliberately out-of-order appends of other arrival times. Verify a 50-entry page and non-null cursor, descending arrival and descending offsets for ties. Assertions use distinct ordinary input markers.
- After the first page, append a tied entry and a delayed record with an older arrival. Continue from the first cursor and verify every original still-eligible record occurs exactly once. No post-snapshot bytes should enter continuation pages. Restart from the first page and verify the tied append comes before its tied peers. Restart the component between pages against the same file to verify the cursor does not depend on process memory.
- Read an entry at one nanosecond before age 30 days, then at equality and after. Verify equality and later times exclude it without physical removal. Advance the clock between pages until an older entry below the cursor expires but newer entries below the cursor remain. Continuing preserves the still-eligible original records exactly once. Advance further until the cursor's boundary expires and verify a terminal empty page.
- Check malformed encoding, wrong version, oversized input, wrong namespace, negative or out-of-range offsets and an invalid cursor against a missing file. Verify read preserves all bytes. Stop at the final page with null rather than an empty continuation string.
- `TestInvocationLogPagingLargeEntries` verifies that a page stops at the encoded byte budget, that an individually oversized encoded record stays intact, and that continuation preserves exact ordinary strings and integers across each resulting page.

### 4. `TestInvocationHistoryRoutes`

- Type: signed REST adapter tests with injected application access and isolated log files.
- Location: `platform/internal/cloudbackend/invocation_history_rest_test.go`.
- Check the signed Manager's empty response shape, Manager pagination, and a correctly shaped startup 503. Check invalid bearer, Caller, missing app and credentials for another application using established error semantics. If the pruned dependency fixture can issue a target-app API key, test rejection here. Otherwise cover the credential against the real integration in the PostgreSQL test.
- Verify authentication and the shared Manager check happen before cursor parsing, by pairing unauthorized requests with an invalid cursor. A Manager's malformed, empty, duplicated or cross-app cursor returns the normal invalid-input response. A Manager with inaccessible log storage gets the existing retryable read shape. Confirm the same shared operation can be called in process and returns the same typed page.

### 5. `TestPostgresInvocationHistoryIntegration`

- Type: production HTTP REST and Full Cloud MCP using disposable PostgreSQL, signed issuer and TLS engine fixtures.
- Location: `platform/internal/cloudbackend/invocation_history_integration_test.go`.
- Create a confirmed application and a routable engine callback. Use one request each for success, a known engine failure and an unknown outcome after a deliberately lost response. In the callback read the real namespace log and require an existing matching line with `Engine selected`. Count exactly one new line for each request after completion. Test a known unsent attempt if the existing Invoke fixture can select and close its engine deterministically. The recorded decision remains the original selection.
- Put the existing observation fixture into a no-target state while retaining the confirmed publication. Send a valid request and verify `Rejected before dispatch` and zero increased engine requests. Verify malformed input, unavailable verification, invalid key or audience, wrong target, no access, disabled, deleting and unpublished calls do not add lines. For disabled calls, capture the log writer baseline after setup, issue representative signed REST and MCP calls and assert there is no per-request entry in any Go log. A PR 2.3.4 key last-use update at credential admission is separate.
- Invoke the same normalized user through REST and actual HTTP MCP. Include an MCP `clientInfo.name` and caller-controlled spoof fields where the accepted request shapes permit them. Check the two trusted source markers and the same verified email. Supply a browser-like REST `Origin` for a scenario the fixture permits, with the same REST marker. For an integration-issued credential check authenticated integration ID, exact asserted end-user subject and absence of the credential. Compare emitted ordinary fields including name/value pairs that resemble credentials, which remain ordinary submitted data.
- Exercise PR 2.3.8 REST multipart and MCP file shapes in the parity flow. Use a nested escaped pointer, odd filename, explicit media type, known payload and an empty file. Check metadata and decoded bytes count exactly. Ensure the history JSON has no file content, encoded file payload, injected engine metadata, engine result or client name. Verify genuine ordinary parameters remain the submitted values.
- Gate request parsing or authenticated admission using a fixture channel, advance the injected arrival clock and allow routing. Assert both REST and MCP preserve the timestamp taken before the delay. Do not depend on sleeps for ordering.
- Hold a native file lock past the contention budget while a genuinely runnable application invokes. Verify the operator warning identifies namespace and error, the engine is still selected and dispatched once, no new history bytes are added, and result or lost-reply behavior stays as contracted. Assert the same warning does not appear for a disabled request while the file remains blocked.

### 6. `TestPostgresInvocationHistoryPagingIntegration`

- Type: production REST and HTTP MCP read parity with signed roles and disposable PostgreSQL.
- Location: `platform/internal/cloudbackend/invocation_history_integration_test.go`.
- Seed the shared log through its owner component, then read first and continuation pages using both interfaces under an active Manager role. Confirm the actual MCP `tools/list` tool schema requires `applicationId` and accepts optional string `cursor`. Compare normalized structured output, using a REST-issued cursor on MCP and the reverse.
- With more than 50 eligible entries at the same timestamp, capture page one, append and verify the original second page excludes the appends, then refresh to see the new first entry. Check exact read expiry via a controlled clock and preserve source bytes. Verify a scoped operations log entry older than 30 days remains available.
- Send reads as Caller through both entry points. Give a Manager page one, revoke or downgrade their access and request the next page with the existing cursor on each interface. Verify the current authorization result. Verify operations-history tool and REST behavior stay unaffected.

## Safe Verification Commands

Run Go commands from `platform/`. Set the disposable PostgreSQL fixture variables for commands including integration tests. Tests must not silently skip those cases.

- First red: `go test ./internal/cloudbackend -run '^TestInvocationHistoryRoutes$' -count=1 -v`.
- File and paging: `go test ./internal/cloudbackend -run '^TestInvocationLog(Store|Paging|LockCrossProcess)$' -count=1 -v`.
- Real backend: `go test ./internal/cloudbackend -run 'TestInvocationHistoryRoutes|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestInvoke|TestApplicationOperationsLog' -count=1 -v`.
- Focused race: `go test -race ./internal/cloudbackend -run 'TestInvocationLog(Store|Paging|LockCrossProcess)|TestPostgresInvocationHistory(Integration|PagingIntegration)' -count=1 -v`. Follow `platform/AGENTS.md` for Windows GCC and cgo. The build's process-lock test still acquires the native lock under the race detector.
- Full safe Go suite: `go test -p=3 ./... -count=1`. The phase closeout owns the required profile/build matrix, and local Invoke/engine transport tests supply this ticket's engine evidence.
- Diff validation: `git diff --check` at the workspace root.

## Optional Developer Checks

- Existing installer runbook's exclusive lock check on a configured disposable two-node RWX volume. This complements the native process tests.

## Step 4 verification evidence

- The initial `go -C platform test -p=1 ./internal/cloudbackend -run '^TestInvocationHistoryRoutes$' -count=1 -v` failed with the expected HTTP 404. After registration, the same signed test passed the initial empty page and verified authorization before cursor parsing.
- With disposable PostgreSQL, `go -C platform test -p=1 ./internal/cloudbackend -run 'TestInvocationHistoryRoutes|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestInvoke|TestApplicationOperationsLog|TestCloudMCPApplicationToolSchemasIntegration' -count=1 -v` passed the new signed REST and HTTP MCP invocation-history tests. The engine fixture observed the selected line before dispatch for success, failure and lost response. Cases covered pre-dispatch rejection, zero disabled logging, append failure, integration identity and signed MCP interface attribution, exact ordinary numbers, upload metadata, role rechecks and REST/MCP cursor exchange. The earlier opted-in long-duration deadline and packaged Java tests were skipped by their own fixture gates.
- Windows `go -C platform test -race -p=1 ./internal/cloudbackend -run 'TestInvocationLog(Store|Paging|LockCrossProcess)|TestPostgresInvocationHistory(Integration|PagingIntegration)' -count=1 -v` passed with cgo and the repository's MinGW path. The same filesystem, expiry and cross-process tests passed on Linux in the existing local `postgres:17-alpine` image with networking disabled. The Linux binary used `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go -C platform test -p=1 -c -o build/pr239-cloudbackend-linux.test ./internal/cloudbackend`.

- The broad disposable PostgreSQL suite passed with `go -C platform test -p=1 ./... -count=1`. The serial package setting keeps the local verification within the available host resources.

## Exit Criteria

- [x] The initial missing-route test fails for the expected reason before implementation.
- [x] The expected REST, HTTP MCP, integration, engine and file cases execute with the local fixtures and pass.
- [x] Successful, failed and lost engine replies have exactly one pre-dispatch record. Missing target has one rejection line. The disabled operation creates no per-request log.
- [x] Cross-process locking, independent namespaces, partial-record handling, append failure, exact expiry, same-time traversal and continuing after appends pass.
- [x] Both adapters use current Manager permission for every page and agree on entries and cursors. Attribute requests using only authenticated identity and trusted source.
- [x] The broad Go and focused race suites pass, with any configured-environment gap recorded for independent review. No pass is claimed for a skipped test or optional installed-volume check.

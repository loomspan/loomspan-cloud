# Index retained runs from engine files — Testing Plan

## Change Summary

Verify a Full Cloud serving instance rebuilds retained-run history from completed shared engine files, provides immediate indexed hits during loading, and updates from one-file completion hints and periodic reconciliation. Check from actual invocation response IDs that simultaneous runs of one skill remain distinct and discoverable from the same files after replacing the proxy and engine. [Implementation plan](PR-2.4.6-index-retained-runs.md) · [Ticket](../tickets/PR-2.4.6-index-retained-runs.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Eligibility and summary | Grace, active or malformed bytes admitted, stale settings consulted, child call changes ownership, elapsed arithmetic loses precision | Producer-shaped boundary tests and a two-namespace filesystem scan, plus a real settings edit before rebuilding against unchanged bytes |
| Filesystem correctness | Traversal, special files, access errors, replacement races or interrupted enumeration can expose the wrong evidence or evict a valid summary | Confined temporary roots, controlled error/replacement points and independent successful namespaces |
| Event and worker ordering | A terminal frame outlives the active registry, bad provenance reaches the filesystem, scan-prune races erase new hits, or disk blocks SSE | Credential- and instance-checked observer mock, exact candidate probe counters, gated scans, cancellation and race verification |
| Producer and process lifecycle | File/response identity mismatch passes synthetic coverage or the new proxy still depends on the former connection | Signed real invokes with the pinned producer and a replacement listener/engine on the same local trace root |

## Existing Coverage and Environment Constraints

- `platform/internal/traceanalysis/fixture_corpus_test.go`, `parser.go` and `limits.go` establish the canonical record shape and exact timestamp parsing. Use small producer-shaped records at the edges of temporary files. Pinned corpus files can supply a middle record but have fixture IDs/paths and cover full analysis at a different boundary.
- `platform/internal/cloudbackend/engine_observation_test.go` already checks authenticated provenance and reconnect. `live_diagnostics_test.go` has a bounded-queue fixture. `pack_store.go` and `savedupload/store_test.go` provide confinement patterns. `platform/internal/cloudbackend/database_integration_test.go` uses a disposable loopback PostgreSQL instance and isolated databases. `invocation_java_integration_test.go` and `staging_java_integration_test.go` provide signed calls, temporary locations and pinned Java fixture launch.
- Set the prepared `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` through the local fixture environment. The password setting is the prepared file's path. Do not print its contents, bearer credentials, or private certificates. Use `LOOMSPAN_TEST_STAGE_ENGINE_JAR` with the absolute existing `execution-engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar` alongside `target/test-classes`. Validate `target/pinned-framework.json` against the lock’s commit, version and current JAR SHA-256 before using it. If the artifact needs rebuilding, hold the ignored Framework build output as described below before running `pwsh -NoProfile -File .\execution-engine\build-pinned.ps1 -FrameworkSource C:\opendev\code\loomspan-framework` from the repository root. No Framework source or lock change is expected.
- Use a local listener and temporary trace root, engine logs, TLS fixtures, history DBs and pack data throughout. Add small test seams for deterministic scan progress and timing. Use channel/fake-tick handshakes and explicit test deadlines. The Windows sandbox can restrict loopback setup, fixture DACL changes and confined rename. When a failure is attributable to that environment, rerun only the affected fixture command with the prepared host tools and record both outcomes.

## Failing Test First

- Name `TestRetainedRunsInitialScan`.
- Type: worker/filesystem acceptance test.
- Location `platform/internal/cloudbackend/retained_runs_test.go`.
- Arrange two eligible completed files in one canonical namespace, pause after the first entry is published and keep inspection and queued work under explicit channel control. Assert the initial snapshot/unknown lookup is loading, the first ID already hits and the second ID is still loading. Finish traversal and check both hits and a definitive unrelated miss. Confirm lookup made no disk read.
- Before wiring discovery the first indexed hit cannot appear. Before adding the index API the test cannot compile, so add the minimal API surface needed to run the semantic red, then add behavior.

## Tests to Add or Update

### 1. `TestRetainedSummaryBoundaries`

- Type: Go unit test in `platform/internal/traceanalysis/retained_summary_test.go`.
- Use exact pinned start and terminal envelope metadata. Assert explicit boolean handling for both `ONERROR` outcomes, both `ALWAYS` outcomes and `NEVER`. Cross `outcome` and `errored` intentionally. Confirm exact entry skill and decimal endpoint time/duration across a second boundary. Assert entry namespace and root ID consistency with the requested file. A middle child record naming another execution namespace and the start record’s stale writer path cannot affect the summary.
- Test missing terminal, incomplete final LF, null/missing/nonboolean `errored`, unknown policy or outcome, malformed terminal JSON, an extra record after completion, mismatched boundary IDs, incorrect entry namespace, inverted/overflowing elapsed, and over-bound first/tail lines. Include a record at the supported text boundary and a sparse or instrumented very large middle region to assert bytes sampled are bounded and no read traverses payload records. A damaged middle record with good boundaries is still indexed for selected-file analysis downstream.

### 2. `TestRetainedRunsDiscovery` and `TestRetainedRunsInitialScan`

- Type: Go filesystem/worker tests in `platform/internal/cloudbackend/retained_runs_test.go`.
- Create canonical paths for retained success and error/grace cases across two valid namespaces. Add an active file even with valid completion content, a malformed completed file, unrelated filenames or directories, and a same-ID manual upload elsewhere. Assert exact observed summaries and strict initiating namespace, safe private location and namespace-list behavior. Capture one malformed diagnostic with `namespace`, `filename`, `reason` and no raw payload. Compare the skipped file bytes after the pass. Test symlink and nonregular candidates using supported local facilities or the file-opening seam and check outside bytes never read. Exercise conflicting eligible trace files claiming the same root ID and restore the unique result once a candidate disappears.
- Model an interrupted/malformed first root pass and verify it retries with hits preserved while initial traversal remains incomplete. Complete the root with an unreadable namespace and a readable neighbor, confirm the healthy result is published and loading clears after the complete traversal. On later partial enumeration or unreadable candidate, confirm known summaries survive uncertain observations and only proven removals are evicted. Verify ordinary file/namespace disappearance is pruned and cancellation stops worker waits cleanly.

### 3. `TestRetainedRunsReconcile`

- Type: Go worker/filesystem test in `platform/internal/cloudbackend/retained_runs_test.go`.
- Gate periodic ticks. Write a completed file and submit one exact hint. Count candidate probes and assert no root/namespace listing or unrelated file access by the hint. Submit a hint while its file has only an active name, then rename it within its namespace and discover it on the next tick. Write another eligible file with no hint and repair it on the next pass. Remove an indexed file, observe the existing hit before sweeping, and verify disappearance after the sweep. Confirm a hint never bypasses terminal policy checks for a grace artifact.
- Interleave a hint after the periodic scanner passes a namespace/filename and before prune. Check the new hit survives the pass. Pause after opening an old namespace or file, remove or rename it in the fixture, create a replacement at the same relative path and resume. Ensure the old observation does not publish stale metadata and next complete pass reflects the replacement. Exercise repeated/cacheable hints and saturated admission while a reader is held and assert nonblocking offer, bounded capacity, later filesystem repair, and controlled shutdown.

### 4. `TestCloudActivityObserverRetainedCompletion`

- Type: Go loopback observer integration in `platform/internal/cloudbackend/engine_observation_test.go`.
- Reuse the authenticated activity peer and controlled watch source. Exercise a cached root that loses active detail and a fast run whose first terminal frame has an active-detail `404` but exact authenticated finalized detail. Require the correct namespace, UUID pair, and a single targeted hint. Confirm finalized-only provenance leaves the existing live relay scope intact. Confirm the hint still flows when confirmed active provenance exists but the event gives no usable availability hint.
- Return wrong session/trace, a noncanonical entry namespace, absent catalog detail, a stale instance header and a reply that outlasts a watch-epoch change. None may enqueue an unverified hint. Put a conflicting child namespace in frame details and confirm it cannot redirect an otherwise verified hint. Verify an `EXECUTION_OBSERVATION_ENDED` frame and invalid root identifiers produce no candidate probe. Retain the existing reconnect, duplicate and overflow tests. Run the observer and index suites with the race detector.

### 5. `TestPostgresRetainedRunsRealJavaIntegration`

- Type: Go integration with signed local requests, isolated PostgreSQL and the actual pinned Java engine. Location `platform/internal/cloudbackend/retained_runs_integration_test.go`.
- Reuse the TLS/issuer setup, `authoredStageSample`, `invokeCall`, and real Stage/Publish methods from the existing Java fixture. Create the application with execution views off, set trace persistence `ALWAYS` through its settings route before publication, publish `echo`, and invoke it twice with distinct input while one invocation is in progress. Use the fixture’s executor start marker for `cancel-caller` with the caller left connected to prove overlap. Assert both normal HTTP responses omit execution views and include distinct root `sessionId` values. Confirm each session maps under the same initiating namespace to its own trace ID, skill, timestamps, outcome and exact finalized location. No fixture manufactures the trace record from the response ID.
- Change persisted settings to `NEVER` and retain the already finalized `ALWAYS` files. Stop the first proxy and fixture JVM, create a fresh proxy with the same `EngineTraceRoot` and start a fresh JVM on that root. Gate its observer connection until the fresh serving worker rebuilds without any producer connection, and verify the same summaries and files. Establish a different authenticated engine instance and confirm both results persist. Use the normal `Backend.Serve` worker and assert readiness and shutdown remain independent of the index’s initial pass. No per-interface inspect/download assertions at this internal boundary. This provides concrete response-to-filename correspondence and restart evidence that a synthetic writer and fake invoke response would assume. [Retained lookup contract](../future/go-backend-roadmap.md#look-up-retained-traces)

## Safe Verification Commands

Run Go commands from `platform`. Run fixture and safe full checks serially when they share setup or generated outputs.

- Red, after the minimal compiling index API. `go test -count=1 -v ./internal/cloudbackend -run '^TestRetainedRunsInitialScan$'`
- Focused filesystem. `go test -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns)'`
- Focused observer. `go test -count=1 -v ./internal/cloudbackend -run 'Test(CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound)'`
- Required local producer and existing Java invokes, with the verified JAR and disposable PostgreSQL configured. `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresRetainedRunsRealJavaIntegration|InvokeRealJavaIntegration|InvokeMultipartRealJavaIntegration)$'`
- Related regression suite. `go test -count=1 ./internal/applicationclient ./internal/observability ./internal/traceinventory ./internal/traceresolution ./internal/browserapi ./internal/mcpadapter ./internal/console`
- Race. Set `$env:PATH = 'C:\msys64\mingw64\bin;' + $env:PATH` and `$env:CGO_ENABLED = '1'`. Run `go test -race -p 1 -count=1 -v ./internal/traceanalysis ./internal/cloudbackend -run 'Test(RetainedSummary|RetainedRuns|CloudActivityObserver|CloudLiveDiagnosticsProvenanceQueueBound|PostgresRetainedRunsRealJavaIntegration)'`. Run `go test -race -p 1 -count=1 ./internal/observability ./internal/traceinventory ./internal/traceresolution` for shared consumers.
- Full safe gates. `go run ./internal/buildtool framework-inputs verify`, `go test ./...` and `go run ./internal/buildtool verify`. Keep the prepared PostgreSQL fixture available and confirm actual execution from focused verbose output. Run the full gate with Java fixture env optional if its focused run already executed. No browser workflow changed by this ticket.

Strict Framework pin verification and related package/build tests scan the repository-root `.framework-inputs`. If the pre-existing ignored `.framework-inputs/target` exists, confirm `git check-ignore` names that exact directory and check the resolved source is a physical directory within the intended workspace. Choose a unique absent hold path as a sibling of `.framework-inputs` under the resolved repository root. In one PowerShell session and within `try`, use literal paths to move only `.framework-inputs/target` to the hold, verify source absence and hold presence, and run the strict checks. Restore the exact directory in `finally`, verifying return and hold absence before reporting success. Never overwrite an unexpected replacement at the original path. Preserve the held directory and report if a safe restore is prevented. This keeps the hash verification strict and preserves the existing ignored output. The `platform/web/debug.log` file is unrelated to verification.

If the verified wrapper starts with `NoClassDefFoundError: SkillReloader` in the Milestone beans, the precompiled fixture classes need to be refreshed. Compile the tracked `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/Milestone*.java` with Java 21 using the verified wrapper's extracted `BOOT-INF/lib/*.jar` as the classpath. In a disposable ignored directory, put the output in `test-classes` beside a byte-identical copy of the wrapper. Verify its checksum against `pinned-framework.json` and point the test JAR setting at that copy. Leave the original wrapper and compiled outputs in place.

## Optional Developer Checks

None. PR 2.4.7 verifies the scoped REST/MCP/browser transitions and stale/unreadable handling. PRs 2.4.9 and 2.4.13 prove cleanup and old-creation isolation. PR 2.4.15 records integrated phase-close evidence and owns installed cross-node locking, same-directory atomic rename and retained lookup after a pod replacement on the designated shared encrypted volume. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Step 4 Verification Notes

- The initial scan test reproduced the missing first hit with the compiling index stub. The completed worker passed the controlled scan, exact hint, reconciliation, conflict, and replacement cases.
- The Windows sandbox blocked the disposable PostgreSQL connection and existing saved-upload storage regressions. Both suites passed on the host. The original packaged wrapper matched the pin. Its existing Milestone test classes failed during Spring startup, and the three Java cases passed after refreshing those classes in a disposable stage against the same wrapper. The staged fixture is available for independent review.
- Strict Framework inputs verified all 233 files. Both full Go and build gates passed on the host with the pinned tools. The build gate ran 677 frontend tests. The ignored Framework output directory was restored after the gates.
- The focused race suite passed with the real producer, and the race checks for the shared observation and trace services passed. The serving fixture also verified shutdown while a fresh index was still loading.

## Exit Criteria

- [x] The semantic red fails on the missing incremental indexing behavior before production wiring.
- [x] Projection, filesystem, worker, observer and pinned producer integration cases pass, with no skipped required fixture test.
- [x] Strict inputs, full Go/module verification and scoped race checks pass. Report any fixture or host permission reruns and their actual results.
- [x] Each ticket criterion maps to executable local evidence, including actual invocation response IDs, stored policy surviving a real setting change, and the replacement proxy working from disk.
- [x] Temporary files, local runtimes and isolated databases are cleaned up by the fixtures. The pre-existing ignored build output is restored. Report downstream phase and installed checks as pending where applicable.

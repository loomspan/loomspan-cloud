# Persistent manual trace uploads testing plan

## Change Summary

Verify the shared Go store used by Full Cloud and Console-only. Exercise the real processor, exact raw files, namespace identity, processor diagnostics, independently checked renames, and persistence beneath each profile. The acceptance mapping is in the [implementation plan](PR-2.4.1-persist-manual-traces.md#acceptance-criteria-traceability).

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Persistence | Restart loses the collection, recorded facts, confirmation time or original bytes. | Recreate the store on the same root. Compare list metadata and downloaded bytes. Exercise workspace cleanup against a separately rooted standalone collection. |
| Admission | A malformed replacement returns a generic error or mutates the previous upload. A duplicate can change bytes or metadata before confirmation. | Compare real processor code and category, assert prior bytes, size and timestamp after failures, and check the validated length presented to the future quota callback. |
| Upgrades | A newer reader hides or locks out a previously accepted upload. | Reconstruct the store with an alternate expected version, assert both versions on inspect, and prove every non-inspection operation still works. |
| Concurrency | Writers reserve identity, recheck after admission, commit mismatched metadata, or expose a partial file. | Stop both saves in their check callbacks. Finish the writers in a prescribed order and verify each intermediate view, both save results, and the final result. |
| Filesystem scope | Traversal-like IDs, reserved names or indirect paths resolve outside the selected collection. Temporary data counts as saved bytes. | Verify exact portable identity handling and confined file access. Measure usage during staging, after replacement and after deletion, with leftover staging and unrelated files in the root. |

## Existing Coverage and Environment Constraints

`platform/internal/artifact/import_test.go` covers the transient duplicate reservation, raw bounds, target scope and one winning import. `platform/internal/traceanalysis/processor_test.go` covers malformed records, version mismatch, lossless header replay, cancellation, and chunk/index work. `platform/internal/traceanalysis/fixture_corpus_test.go` runs the materialized Framework corpus. `platform/internal/console/artifact_integration_test.go` uses a loopback fixture engine and exercises transient acquisition, shutdown, and restart. `platform/internal/cloudbackend/startup_test.go` runs startup and configuration reload in a fixture environment. `platform/internal/workspace/workspace_test.go` verifies cleanup and symlink boundaries. Reuse this coverage for surrounding behavior.

Go tests create directories with `t.TempDir` and use the production filesystem operations. The checkout has the Framework corpus under `.framework-inputs/loomspan-console-fixtures`. Ordinary package tests can run without live targets, Kubernetes, or Cloud credentials. Existing PostgreSQL and packaged Java integration tests run only with their explicit fixture settings. Use the default unconfigured fixture environment for these checks. The Windows race detector requires cgo and the MSYS2 compiler named in the [platform instructions](../../../platform/AGENTS.md). No tests in this ticket depend on an actual shared-volume installation.

## Failing Test First

- **Name** `TestSavedUploadRoundTrip`
- **Type** Go package test with actual temporary directories and real trace processing.
- **Location** `platform/internal/savedupload/store_test.go`
- **Arrange, act, assert** Use the existing Framework `single-attempt-success.ndjson` fixture at the appropriate reader version. Save the original file under a confirmed destination that differs from its recorded entry namespace. Construct a new store for the same root. Assert that destination discovery and listing show one saved identity, with the file's exact length and supplied confirmation time. Seek from byte zero and compare its entire original stream with the fixture.
- **Expected pre-fix failure** The store and persisted collection are absent. With the new symbols scaffolded and before the filesystem implementation, the fresh store cannot report or read the saved trace. Record the focused failure and verify it turns green.

## Tests to Add or Update

### 1. `TestSavedUploadRoundTrip`

- **Type and location** Go store integration, `platform/internal/savedupload/store_test.go`.
- **Proves** First save, fresh store restart, offline namespace discovery, exact `sizeBytes`, original bytes, current confirmation time, and independently stored destination and recorded namespace. Use two destinations for the same trace ID, and verify a rejected unconfirmed overwrite followed by no retry leaves the old data and time. Confirm the different-sized replacement and verify list, usage and raw return the new copy. Delete it and verify the second collection and both original source files are unchanged.
- **Inputs** Use `.framework-inputs/loomspan-console-fixtures/traces/single-attempt-success.ndjson` and a differently sized valid copy with the same recorded ID. Preserve byte differences with real NDJSON, such as CRLF instead of LF. Save the source files outside both profile roots. Use a controlled clock with timestamps separated by more than filesystem granularity. Set up a distinct directory per tested root.
- **Isolation and edge cases** No server or external state. Compare fully validated processor metadata from preview/inspection with the recorded metadata. Verify the seekable raw stream can read from zero and finish by bounded segment reads, with exact reassembly. Assert no uploader attribution on the shared saved metadata type.

### 2. `TestSavedUploadRejectionPreservesPreviousCopy` and `TestSavedUploadRejectedAdmission`

- **Type and location** Go store integration, `platform/internal/savedupload/store_test.go`.
- **Proves** Successful preview leaves the saved filesystem unchanged. A valid start followed by a malformed later record or invalid completion fails both first save and confirmed replacement with the real processor's domain code and details. A save-time callback rejection, cancellation before rename, oversized unknown-length input, and declared-length mismatch preserve existing bytes, size, confirmation time and usage.
- **Inputs** Break a later record in the valid fixture while keeping its trace ID and header intact. Independently process the invalid fixture to establish the expected rejection. Use a small injected raw limit for the oversize case, and check a valid stream exactly at its limit. Under callback rejection, assert the callback received the correct observed replacement and incoming sizes and ran once.
- **Isolation and edge cases** Use ordinary exit to assert the operation's staging file is gone after failures. During an admitted but uncommitted save, check the original list and usage. A newly rejected upload leaves no committed entry or discoverable collection.

### 3. `TestSavedUploadVersionMismatch`

- **Type and location** Go store integration, `platform/internal/savedupload/store_test.go`.
- **Proves** Save with one exact compatibility version and reopen the same root with a reader expecting another. Namespace discovery, list size and time, usage and raw reads still work. Inspect returns `CodeIncompatibleArtifact` with both `ObservedCompatibilityVersion` and `ExpectedCompatibilityVersion`. Deletion releases usage and leaves the source intact.
- **Inputs** Use the real `traceanalysis.NewServiceForCompatibilityVersion` workbench constructor with distinct version strings and the original fixture version. Open with the alternate reader after the save completes.
- **Isolation and edge cases** Check raw bytes before and after failed inspection. Reopen again after deletion and verify the store is empty. Exercise `ReadSavedIdentity` through listing with the alternate processor so the compatibility gate cannot accidentally move into restart or list.

### 4. `TestSavedUploadConcurrentSaves`

- **Type and location** Deterministic filesystem concurrency test, `platform/internal/savedupload/store_test.go`.
- **Proves** Subtests cover two first saves and two confirmed overwrites of a seeded file. The shared admission check callbacks record both snapshots, signal arrival, and block on independent channels with cancellation. Both first saves must report no observed replacement. Both overwrites must report the seed size. While paused, listing and usage show only committed data. Release the first writer, verify its complete file, then release the second, verify its complete file and its confirmation time, and assert both saves succeeded. Keep a raw handle open from the first completed save across the second rename and confirm it still reads the complete original selected copy while a new open gets the second. If a host filesystem cannot replace an already opened target, separately exercise snapshot reads wherever supported and require the two successful controlled commits with the first reader closed. Record that environment limitation explicitly. The installed-volume gate remains separate.
- **Inputs** Valid same-ID files of different byte lengths and distinct confirmation times. Use threads synchronized by channels, bounded test contexts, and explicit release order. Reverse arrival/confirmation order relative to publication in one subcase to prove the winner follows rename order.
- **Isolation and edge cases** Run two store instances over one root to exercise the filesystem boundary. Callbacks provide a deterministic place to observe snapshot values and hold in-flight writes without sleeps or artificially serializing production. Verify that each successful response describes its own installed copy, and the final authoritative read reflects the last one.

### 5. `TestSavedUploadConfinesPathsAndIgnoresStages`

- **Type and location** Go store integration, `platform/internal/savedupload/store_test.go`.
- **Proves** Valid trace IDs containing path syntax, case variants, or more bytes than a normal basename round-trip as exact identifiers in one collection. Invalid destination names fail at the boundary, and a valid Windows-reserved namespace spelling can be represented portably. Extra staging files or analysis-like files do not change namespace discovery, list or usage. Deleting a selected saved file cannot remove an outside file, a different collection, or an unrelated file in the root.
- **Inputs** Rewrite the exact trace ID consistently in all records of valid fixture copies using JSON-safe replacement. Use a sibling sentinel outside the root and orphan `.stage-` files. Exercise a symlink or junction boundary where the host supports creation with existing test privileges, following workspace test conventions.
- **Isolation and edge cases** Ignore filesystem mechanics unavailable to the current account only in the corresponding link-specific subtest. Keep path-like ID, invalid namespace and orphan staging assertions required everywhere.

### 6. `TestSavedUploadsSurviveWorkspaceRestart`, `TestSavedUploadCoexistsWithTransientEvidence`, and `TestConfigReloadPublishesOneSnapshot`

- **Type and location** Local composition regression, `platform/internal/console/artifact_integration_test.go`, and existing Cloud startup fixture, `platform/internal/cloudbackend/startup_test.go`.
- **Proves** Console-only resolves uploads under the protected profile, separate from the selected workspace and independent of the target. An overlapping work-path override fails before cleanup. After saving, close and reopen the workspace and use a fresh store to list and download the same upload. Exercise a transient import and target-backed artifact for the same ID using the current artifact fixture and prove a saved upload is still admitted, survives transient cleanup and can be deleted without affecting a sibling trace source. In Cloud, use `StartupDependencies` to select a `t.TempDir` mount, verify `RuntimeState` carries the shared store, verify a reload keeps that storage root, and test that the default constant matches the existing deployment mount.
- **Inputs and isolation** Use existing profile/workspace setup, test processor versions and loopback artifact fixture. The Cloud startup fixture uses test dependencies and temporary paths. No installed service or real profile directory is mutated.

## Safe Verification Commands

Run from `platform/`.

- Focused red and green — `go test ./internal/savedupload -run '^TestSavedUploadRoundTrip$' -count=1`.
- Store scenarios and deterministic concurrency — `go test ./internal/savedupload -count=1` and `go test ./internal/savedupload -run '^TestSavedUploadConcurrentSaves$' -count=10`.
- Related packages — `go test ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/profile ./internal/workspace ./internal/console ./internal/cloudconfig ./internal/cloudbackend`.
- Race, with the repository's Windows toolchain configuration — prepend `C:\msys64\mingw64\bin` to `PATH`, set `CGO_ENABLED=1` in the command session, and run `go test -race ./internal/savedupload ./internal/artifact ./internal/traceanalysis`.
- Full safe Go suite — `go test ./...` with no configured external integration fixtures. The broader `go run ./internal/buildtool verify` invokes a locked frontend dependency install and rebuilds frontend assets. The standard full Go suite is sufficient for these internal Go and filesystem changes, and Phase 4 close owns the complete integrated verification.

## Optional Developer Checks

- Installed-volume atomic same-directory rename under competing writers and complete-file reads remains final installation acceptance. PR 2.4.15 records any outstanding installation evidence. [Phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) · [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Implementation verification notes

- The focused red test failed at the unimplemented save path. After implementation it passed, including a fresh store reading the exact original and replacement files.
- On Windows, the sandbox rejected Go's confined rename with `ERROR_INVALID_HANDLE`. Go's own `go test os -run '^TestRootRenameFrom$/^plain_path$' -count=1` reproduced the error in the sandbox and passed outside it. The saved-upload checks therefore ran with temporary filesystem fixtures outside that sandbox. Both competing writes succeeded while a prior reader held an open snapshot.
- The first full run failed on generated Java classes under the pre-existing ignored `.framework-inputs/target` and a deadline in `TestApplicationHistoryStoreInvocationByteBudget`. With the Java output temporarily held outside the locked fixture root, `go test -p 1 ./...` and then `go test ./...` passed. The existing Java output was restored afterward.
- External PostgreSQL, packaged Java engine, and Supabase integration suites require explicit `LOOMSPAN_TEST_*` settings. Those suites were unconfigured. No installed Cloud volume was used.

## Exit Criteria

- [x] The focused red test fails for the intended missing store behavior before implementation and succeeds afterward.
- [x] The complete store scenarios pass. The repeated interleaving and focused race suite pass on the supported local cgo toolchain. Any blocked check identifies the exact reason and available evidence.
- [x] `go test ./...` passes in the unconfigured local fixture environment. Any opt-in integration suites that did not execute are identified as such.
- [x] All three ticket criteria have executable evidence, including observed file sizes, recorded and expected compatibility versions, and final bytes and confirmation time of the last rename.
- [x] Automated checks use temporary directories and loopback fixtures. Deferred installed-volume evidence is identified in the verification handoff without counting as performed.

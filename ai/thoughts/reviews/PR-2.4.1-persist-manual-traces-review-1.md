# PR 2.4.1 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against baseline `0ba4b4b`. The initial index was empty. The working tree contained the ticket checkboxes, research and plan artifacts, the new `savedupload` package, and edits to the artifact import path, trace processor, profile paths, Cloud startup and Console startup with their tests. Reviewed the staged state, tracked diff and untracked sources. The full read-only review preceded the fixes.

Traced validation and publishing through the existing processor, both profile roots, the installed mount, and the workspace cleanup boundary. Checked cancellation, concurrent publication, read snapshots, exact byte preservation, filesystem confinement, and the source of list and quota sizes. The acceptance plan assigns the scoped REST, MCP, and browser paths to PRs 2.4.2 through 2.4.4. The phase handoff owns installed-volume verification. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [PR 2.4.2](../tickets/PR-2.4.2-scope-saved-upload-operations.md) · [PR 2.4.3](../tickets/PR-2.4.3-transfer-traces-through-mcp.md) · [PR 2.4.4](../tickets/PR-2.4.4-manage-uploads-in-console.md) · [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Findings

No actionable findings remain after the internal re-review.

## Findings Resolved in This Context

### [P2] Bound reads for ordinary saved identity headers

- Location `platform/internal/traceanalysis/processor.go:109` and `platform/internal/savedupload/reads.go:80`.
- Scenario. A list opens each committed upload to obtain the recorded trace ID. With a short `TRACE_STARTED` line and a file at least 1 MiB long, the reader requested 1,048,578 bytes for the first record.
- Impact. An ordinary collection with 1,000 such traces can perform about 1 GiB of reads and buffer allocations on every list operation, including across the shared Cloud volume.
- Evidence. The new short-header regression failed before the fix and reported 1,048,578 consumed bytes. The same test now passes for that input and at the content limit with LF, CRLF, and EOF endings.
- Fix. Start with a small buffer, accumulate only the fragments needed for a larger header, and retain the existing framing limit and exact preflight replay.

### [P3] Resolve disposable fixture roots before opening the store

- Location `platform/internal/savedupload/store_test.go:421`, `platform/internal/cloudbackend/startup_test.go:111`, and `platform/internal/console/artifact_integration_test.go:142`.
- Scenario. A supported test host can place its temporary directory under an aliased path. The fixture passed that path directly to the store, which rejects unsafe root aliases by design.
- Impact. Store tests and profile composition tests can fail before exercising writes when a CI or development temp path is an alias. The production Console profile already supplies its resolved persistent root, and Full Cloud uses the installed mount.
- Evidence. `Store.openRoot` checks the absolute path against its resolved path. Test setup previously supplied raw `t.TempDir()` paths. The intentional indirect-root and indirect-entry rejection cases still pass.
- Fix. Resolve the ordinary temporary fixture roots and leave the intentional link-specific cases intact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Exact restart/list/read, cancel and confirm a differently sized replacement, isolate equal IDs, and report winning size and time. | `savedupload.Store.Save`, `List`, `OpenRaw`, and `entryFromInfo` publish and measure one raw file in each destination. | `TestSavedUploadRoundTrip`, `TestSavedUploadsSurviveWorkspaceRestart`, `TestConfigReloadPublishesOneSnapshot`, and `TestSavedUploadCoexistsWithTransientEvidence`. | Implemented |
| Reject invalid initial uploads and replacements with processor diagnostics. Keep incompatible saved traces listable, readable and deletable. | `Store.validate`, deferred staging removal, compatibility-neutral `ReadSavedIdentity`, and reader-checked `Inspect`. | `TestSavedUploadRejectionPreservesPreviousCopy`, `TestSavedUploadRejectedAdmission`, and `TestSavedUploadVersionMismatch`. | Implemented |
| Both checked first saves and both confirmed overwrites can publish. Readers see complete files. Deletion preserves original sources and other collections. | `Save` observes the duplicate once, then performs a direct same-directory rename. `OpenRaw` selects one file handle and `Delete` removes the scoped digest filename. | `TestSavedUploadConcurrentSaves` holds an open first-writer snapshot through the second rename. `TestSavedUploadRoundTrip` verifies original sources and the other destination after deletion. | Implemented |
| Keep temporary and derived data outside saved lists and usage, and keep persistent storage separate from transient data and engine evidence. | Unique temporary files, a discard component sink, filtered committed filenames, and distinct profile roots. | `TestSavedUploadConfinesPathsAndIgnoresStages`, `TestSavedUploadsSurviveWorkspaceRestart`, `TestSavedUploadCoexistsWithTransientEvidence`, and the fixture-startup mount assertion. | Implemented |
| Use the contracted save-time observation and defer credentials, quota policy, and public adapters to the named tickets. | `SaveRequest.Admit`, portable namespace-directory resolution, an integer `sizeBytes`, and the composition ownership documented in the implementation plan. | Admission callback tests cover observed replacement size and validated input length. Phase 4 will verify the scoped operations and three user-facing interfaces. | Implemented at the storage boundary |

## Active Project Guardrails

- The design lens records no active guardrails. The platform content-fidelity rule applies. Uploads retain the exact recorded stream, including original metadata, without uploader attribution or content rewriting.
- The Cloud interface contract delegates parity to the authorized common operation. The phase and adapter tickets establish delivery sequencing. The store stays below authorization and consumes the confirmed namespace and trace identity.

## Open Questions and Assumptions

- None. The [import contract](../future/roadmap.md#opening-a-trace-file) and [upload permissions and quota](../future/go-backend-roadmap.md#uploaded-trace-permissions) settle the relevant V1 lifecycle, overlap, destination, and upgrade behavior.

## Verification Results

- FAIL, expected before the fix — `go test ./internal/traceanalysis -run '^TestReadSavedIdentityReadsOnlySmallHeader$' -count=1`. A short header consumed 1,048,578 bytes.
- PASS — `go test ./internal/traceanalysis -run '^(TestReadSavedIdentityReadsOnlySmallHeader|TestImportPreflightReplaysConsumedHeaderBytesExactly)$' -count=1`.
- FAIL in the Windows sandbox — `go test ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/profile ./internal/workspace ./internal/console ./internal/cloudconfig ./internal/cloudbackend`. Confined renames reported an invalid handle and profile/workspace checks could not apply protected ACLs. The corresponding disposable tests passed outside the sandbox.
- PASS outside the Windows sandbox — `go test ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/profile ./internal/workspace ./internal/console ./internal/cloudconfig ./internal/cloudbackend -count=1`.
- PASS outside the Windows sandbox — `go test ./internal/savedupload -run '^TestSavedUploadConcurrentSaves$' -count=10`.
- PASS outside the Windows sandbox with `CGO_ENABLED=1` and MSYS2 MinGW on `PATH` — `go test -race ./internal/savedupload ./internal/artifact ./internal/traceanalysis`.
- FAIL on the initial serial run — `go test -p 1 ./...`. `TestPackageModeRejectsVersionMismatchBeforeBuilding` detected the pre-existing ignored `.framework-inputs/target` in the locked Framework inputs.
- PASS outside the Windows sandbox — `go test -p 1 ./...` with the ignored generated Java output temporarily held outside the locked fixture directory and restored after the run.
- NOT RUN — `go run ./internal/buildtool verify`. The ticket testing plan assigns the integrated frontend build to phase close. The Go suite exercises the shared store, profile startup, and processor behavior in this change.

## Residual Risks and Optional Developer Checks

- Verify same-directory atomic rename and complete-file reads across competing writers on the installed shared volume during [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). No installed services were contacted.
- PostgreSQL, packaged Java engine, and Supabase integration fixtures require configured `LOOMSPAN_TEST_*` settings. The local environment had none. The fixture-backed storage, processor and startup checks cover this ticket without those services.

## Disposition

`fixes-applied`. The internal re-review found no remaining actionable issues. A fresh Step 5 context must independently review the resulting change.

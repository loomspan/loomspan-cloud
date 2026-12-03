# PR 2.4.1 Code Review — Cycle 2

## Scope and Repository State

Independent Step 5 of the Full 5-Step Pipeline. Reviewed the working tree against clean baseline `0ba4b4b`, including the unstaged ticket, Go code, tests and configuration, and the untracked research, plans and `savedupload` package. The index was empty. The review traced saves and rejected saves through the processor and confined filesystem operations, and traced restart, reload, listing, raw reads and deletion through the profile composition and store. It also checked retention, authorization and adapter ownership against the governing contracts and Phase 4 handoff.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle changed only this review record.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Save, restart, list, and download exact original bytes. An unconfirmed replacement preserves the existing file. A confirmed replacement reports the current size, time and bytes. Identical trace IDs are independent across destinations. | `store.go:74` validates a private stage, observes the destination once, and publishes the completed file with its confirmation time. `reads.go:55` and `reads.go:127` measure the final file or open handle. | `TestSavedUploadRoundTrip` uses a fresh store, two destinations, two original files and replacements with different lengths. It compares exact raw bytes, list and usage metadata, and source files. | Implemented |
| Reject malformed imports and replacements with the processor diagnostic. An incompatible saved trace remains listed, downloadable and deletable. | `validation.go:31` shares processor preflight and full validation. `reads.go:55` and `processor.go:87` read stable list identity without the current version gate. `reads.go:143` applies that gate on inspection. | `TestSavedUploadRejectionPreservesPreviousCopy` compares real processor diagnostics. `TestSavedUploadRejectedAdmission` checks bounds, read failure, quota rejection injection and cancellation. `TestSavedUploadVersionMismatch` verifies both version values, prior bytes, usage and deletion. | Implemented |
| Both first saves and confirmed overwrites can finish after their independent checks. The last rename supplies the visible copy. Deletion preserves the source and other destinations. | `store.go:117` observes the file once before admission, and `store.go:157` renames the finished stage without rechecking duplicates. `reads.go:203` returns a regular handle to one complete file. `reads.go:166` removes the selected filename in its collection. | `TestSavedUploadConcurrentSaves` holds both writers at their checks across separate store instances, releases them in order, and keeps a raw handle open through the replacement. `TestSavedUploadRoundTrip` verifies unrelated sources survive deletion. | Implemented |
| Keep persistent files separate from transient imports, engine evidence and workspace cleanup. Select the persistent root for each profile. | `cloudbackend/startup.go:135` initializes the store on the existing Cloud mount and carries it across configuration reload. `profile/paths.go:78` prepares the protected standalone path and rejects an overlapping workspace before `console/service.go:84` can open it. | `TestConfigReloadPublishesOneSnapshot`, `TestSavedUploadsSurviveWorkspaceRestart` and `TestSavedUploadCoexistsWithTransientEvidence` exercise the profile roots and evidence lifecycles. | Implemented |
| Keep stages and derived output out of usage. Limit operations to valid destination and upload identities. | `store.go:165` and `store.go:172` map validated directories and the trace ID digest. `validation.go:49` discards derived output. `reads.go:185` restricts enumeration to committed originals. | `TestSavedUploadConfinesPathsAndIgnoresStages` passed its indirect-storage subtest on this host. `TestSavedUploadConcurrentSaves` also checks that bytes pending admission do not count toward usage. | Implemented |
| Carry shared capabilities into the authorized interfaces. | The storage workflow exposes operations for PR 2.4.2 profile authorization and REST, PR 2.4.3 MCP and PR 2.4.4 browser use. This matches the phased delivery in the [interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff). | Go storage and composition checks establish the common behavior. Adapter acceptance belongs to the named follow-up tickets. | Implemented within ticket scope |

## Active Project Guardrails

- The design lens has no active entries. Platform fidelity requirements are met by persisting and reading the original byte stream. Destination and confirmation time come from storage and uploader attribution is absent.
- The change adds the shared store without a legacy reader, migration, version bump or transient artifact fallback. The current reader still gates inspection.

## Open Questions and Assumptions

None. The save-time concurrency and deletion overlap outcomes are settled in the [import contract](../future/roadmap.md#opening-a-trace-file). Profile-specific authorization, quota policy and transport checks are assigned to the upcoming tickets.

## Verification Results

Go commands ran from `platform/`. The successful rename-dependent commands used normal Windows temporary-directory access outside the sandbox.

- FAIL — `go test ./internal/savedupload -count=1` — in the Windows sandbox, `os.Root.Rename` returned `ERROR_INVALID_HANDLE` during publication. The Go standard library command `go test os -run '^TestRootRenameFrom$/^plain_path$' -count=1` reproduced the same sandbox failure.
- PASS — `go test os -run '^TestRootRenameFrom$/^plain_path$' -count=1` — standard library rename succeeded outside the sandbox.
- PASS — `go test ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/profile ./internal/workspace ./internal/console ./internal/cloudconfig ./internal/cloudbackend -count=1` — all eight related packages, including the materialized Framework trace fixtures.
- PASS — `go test ./internal/savedupload -run '^TestSavedUploadConcurrentSaves$' -count=10` — both independently checked save paths passed each repetition.
- PASS — `go test ./internal/savedupload -run '^TestSavedUploadConfinesPathsAndIgnoresStages$' -v -count=1` — link handling ran and passed on this host.
- PASS — `$env:PATH = 'C:\msys64\mingw64\bin;' + $env:PATH; $env:CGO_ENABLED = '1'; go test -race ./internal/savedupload ./internal/artifact ./internal/traceanalysis -count=1` — Windows cgo race suite.
- PASS — `go test -p 1 ./...` — full local Go suite with opt-in external fixtures unconfigured.
- PASS — `git diff --check` — no whitespace errors in tracked changes. `gofmt -l` reported no changed Go files requiring formatting.
- NOT RUN — `go run ./internal/buildtool verify` — frontend reinstall and rebuild are outside the changed Go scope and covered by the integrated Phase 4 workflow.

## Residual Risks and Optional Developer Checks

- Local fixtures exercised rename with an open reader and independently admitted writers. Same-directory replacement on the installed shared volume remains PR 2.4.15 installation acceptance. [Phase 4 verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)
- The opt-in PostgreSQL, packaged Java engine and Supabase integration suites had no `LOOMSPAN_TEST_*` configuration. The reviewed storage paths were exercised with temporary files and loopback fixtures.

## Disposition

`clean`

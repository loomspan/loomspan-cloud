# Persistent manual trace uploads implementation plan

## Overview

- [PR 2.4.1 ticket](../tickets/PR-2.4.1-persist-manual-traces.md)
- [Research](../research/PR-2.4.1-persist-manual-traces.md)
- Both Console profiles gain the same Go store for validating, persisting, listing, inspecting, reading, and individually deleting exact trace files by confirmed destination and trace ID.

## Current State

`artifact.Service.Import` uses `artifact.ImportProcessor.PreflightImport` before reserving a process-local identity. `installStream` stages the original and the derived analysis components as one transient bundle. It applies cache size, expiry, and shutdown rules. `traceanalysis.Processor.Process` already validates the entire file and returns metadata reconstructed from the recorded records. `artifact.Service.ImportLimit` derives the import bound from the hard raw cap and any lower configured workspace limit. [Transient import](../../../platform/internal/artifact/import.go) · [Acquisition](../../../platform/internal/artifact/acquire.go) · [Processor](../../../platform/internal/traceanalysis/processor.go)

Console-only already has a protected on-disk profile and a separate, disposable workspace with a configurable location. Full Cloud already provisions and mounts `/var/lib/loomspan/manual-uploads`. Full Cloud `packStore.openNamespace` and `publishPackFile` use Go's confined `os.Root` operations for a related filesystem boundary. [Console composition](../../../platform/internal/console/service.go) · [Profile](../../../platform/internal/profile/profile.go) · [Workspace](../../../platform/internal/workspace/workspace.go) · [Cloud mount](../../../platform/deploy/k3s/manifests/backend.yaml) · [Pack store](../../../platform/internal/cloudbackend/pack_store.go)

## Desired End State

A new store over either profile root can discover previously saved destinations and list current saved files after restart. Each list entry contains the trace identity, the confirmed destination, the original size as integer `sizeBytes`, and the winning copy's confirmation time. The file carries the recorded metadata exactly as imported. A recorded entry namespace and a confirmed destination may differ.

New imports and replacements use today's full processor and return its rejection diagnostic. A canceled or rejected replacement leaves the saved file's contents and metadata intact. An incompatible saved trace remains listable, readable as exact bytes, and deletable. Inspection uses the current reader and reports the recorded and expected versions. A transient import or an engine-retained trace with the same ID can coexist with a saved file.

Concurrent saves act on their independently observed duplicate checks. Both first saves or both confirmed overwrites can succeed. A read sees a complete committed file, and the last rename determines the current raw bytes, size, and confirmation time. Individual deletion removes only the selected saved copy. [Import contract](../future/roadmap.md#opening-a-trace-file) · [Storage contract](../future/go-backend-roadmap.md#uploaded-trace-permissions)

## Scope

### In scope

- Shared Go store with bounded preview validation, save, namespace discovery, list, usage, inspection, seekable raw open, and single-file deletion. Profile root selection supplies the installed Cloud mount and a persistent path under the protected Console-only profile.
- Store-level duplicate decision and optional per-save admission callback for the validated incoming size and the previously observed replacement size. The callback gives PR 2.4.2 a place to apply the profile's save-time rules.

### Out of scope

- PR 2.4.2 owns credentials, authorization, permitted destinations, quota policy, REST and the common scoped operations. PR 2.4.3 owns MCP import, list, inspection, raw ranges and delete. PR 2.4.4 owns browser workflows and local bulk deletion. These tickets deliver the same authorized capabilities across all three Full Cloud interfaces. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)
- Application namespace removal belongs to PR 2.4.13. PR 2.4.11 verifies save and Delete admission overlap. Engine history and transient cache operations retain their existing entry points and lifecycles. [Application deletion](../tickets/PR-2.4.13-finish-application-deletion.md) · [Delete admission](../tickets/PR-2.4.11-admit-owner-deletion.md)

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). The platform instructions require exact recorded content and permit in-place internal changes during development. The ticket preapproves development breakage without compatibility shims or a version increment. The planned additions can compile and pass local verification before the adapter tickets land. [Platform instructions](../../../platform/AGENTS.md) · [Ticket pipeline notes](../tickets/PR-2.4.1-persist-manual-traces.md#pipeline-notes)

## Impact and Risk Analysis

| Risk | Design response |
| --- | --- |
| Trace IDs accepted by the parser can contain separators, reserved names, case variants and more bytes than a portable basename. Some valid standalone namespaces also match a Windows device name. | Validate namespaces with `skillidentity.ValidNamespace`, encode the directory with a fixed `ns-` prefix, and derive a fixed-length lowercase hex SHA-256 filename from the exact trace ID. The API carries identities and keeps the filesystem path private. |
| Separate metadata publication can expose two versions of the same upload after a crash or concurrent replacement. | Use one file whose raw bytes, modification time, and directory jointly represent the upload. Open and stat a single file handle when an operation needs both bytes and attributes. |
| A new reader's version gate could hide older uploads or understate usage. | Read the stable, bounded first-record identity when listing. Count the sizes of committed files directly. Apply today's processor only to preview, save and inspection. |
| Pending writes or validation output could surface in lists or usage. | Match only committed file names and regular files. Use a temporary raw stage and a streaming discard sink for derived components. A failed validation, confirmation, write or rename leaves the prior final file available. |
| A workspace override or indirect path could point at the saved root. | Anchor the local store under the protected profile, check its relationship to the workspace before workspace cleanup, and use `os.Root` for confinement beneath each selected root. |

## Implementation Approach

Use `<root>/ns-<namespace>/<sha256(traceID)>.ndjson`. This gives PR 2.4.13 one deterministic directory to remove through storage-owned path resolution. The digest permits all IDs already accepted by the processor, and the canonical first line recovers the exact ID for listing. Its digest must match the filename. Listing needs a minimal bounded JSON read of the already admitted file, with no current-version or full record validation. Preserve advanced recorded facts in the original file and expose the processor's metadata during preview, save, and inspection. Keep list metadata limited to what's available from the stable header and filesystem. One exact final NDJSON file avoids the two-file publication race of raw files plus a metadata sidecar. A format wrapping the raw stream would also make filesystem size differ from the user file length.

Share bounded raw import handling and diagnostics with the existing import path where appropriate. Use `artifact.ImportProcessor.PreflightImport` and `Process`, with the latter receiving the real stream and a discard `ComponentSink`. A preview validates and measures the stream without writing to the persistent root. A save opens a uniquely named stage in the confirmed destination, streams into it within the ordinary import limit, then runs full validation on the staged bytes. This allows duplicate and future quota checks to use a fully validated actual length with a single disk copy. Authorization will precede opening the stage in PR 2.4.2. The stage is invisible to readers and usage. Apply exactly one duplicate observation against the final filename of this validated submission. A duplicate without confirmation returns the existing `CodeArtifactAlreadyExists` domain code for the later prompt. A declined prompt makes no further store call. Pass the observed replacement size and validated incoming size to the optional admission callback. After checks pass, set the stage's modification time from the confirmation timestamp captured at save entry, and sync and close before publication. Obtain the winning writer's size and time from that completed staged file, whose inode is published by a same-directory `os.Root.Rename`. Subsequent list and usage requests independently measure the current final files. The save result belongs to that writer even if another rename wins immediately afterward.

## Phase 1 — Share validation and persist one complete file

### Changes

- [x] `platform/internal/artifact/import.go` — share the hard raw cap and existing limit diagnostic with `savedupload`. Keep `Service.ImportLimit` as the effective lower limit for Console-only composition. Bound unknown and declared lengths and distinguish byte-limit, declared-length mismatch and IO failures from genuine processor errors. Check cancellation before publication.
- [x] `platform/internal/savedupload/validation.go` — implement `Preview` and shared processor handling around byte-exact preflight replay and full processing with a streaming discard sink. Preserve the processor's original rejection diagnostic. Carry `artifact.TraceMetadata`, setting its raw size from the observed length where relevant. Never accumulate raw input or derived payloads in memory for storage.
- [x] `platform/internal/savedupload/store.go` — implement `Store` and `Save`, with `New` taking a root and `artifact.ImportProcessor`. Reuse the `packStore` confinement and unique `OpenFile` stage pattern. Lazily create a namespace on save. Reject indirect roots and indirect namespace directories, then operate on a confined namespace handle. Use the shared portable namespace/digest naming helpers and reject non-regular files at the boundaries. Finalize by direct replacement rename with no remove-before-rename, lock, reservation, version token or recheck. Clean up only this operation's stage on ordinary exit. Leave orphan stages out of persistent listings and usage.
- [x] `platform/internal/savedupload/store_test.go` — prove the restart and replacement contract with the real processor. Add deterministic interleavings and failure injection at the admission callback to exercise cancellation after checks and before rename.

### Automated verification

- [x] From `platform/`, run `go test ./internal/savedupload ./internal/artifact ./internal/traceanalysis`. The persistent and transient import paths must both pass their lifecycle and processor tests.

### Optional developer checks

- None for this phase.

## Phase 2 — Expose saved file reads and profile roots

### Changes

- [x] `platform/internal/traceanalysis/processor.go` — share bounded first-line framing with a version-neutral `ReadSavedIdentity` that reads only persisted identity facts from the canonical start record. Keep `PreflightImport` fully validating the start record and enforcing today's exact version. `ReadSavedIdentity` must return useful identity for an otherwise valid file recorded under a different version.
- [x] `platform/internal/savedupload/reads.go` — add `Namespaces`, `List`, `Usage`, `OpenRaw`, `Inspect` and `Delete`. Enumerate only valid destination directories with committed regular files. Inspect the exact selected file through the processor. Open raw bytes as a closer and seeker and obtain size and time from the same handle. An interface can use that size for ranges or streaming. Usage sums `Stat.Size` of committed originals without parsing. Reads, missing-entry results and deletion stay independent of compatibility. Handle a concurrently missing file as absent and a concurrent rename as a selection of one complete copy. Reject paths outside the root and keep single deletion scoped to one committed filename. Leave the namespace directory available for concurrent saves and rediscover namespaces by their committed entries.
- [x] `platform/internal/cloudconfig/config.go`, `platform/internal/cloudbackend/startup.go` — add `ManualUploadsRoot` for the existing mount and carry the shared store in `RuntimeState`, using a temp-root override in `StartupDependencies` tests. Initialize the store without performing a revalidation or startup scan. Preserve existing readiness behavior.
- [x] `platform/internal/profile/paths.go`, `platform/internal/console/service.go` — resolve `<protected profile>/manual-uploads` for the standalone composition. Reject a conflicting work path before `workspace.Open` can clean it, considering directory-component containment and the host's case rules. Use the profile's existing protection helpers when initializing the local root. Provide the resulting root for the shared store in PR 2.4.2's local adapter composition. Cover actual workspace restart and separate local profiles in the Console-side storage tests. Connecting to a target is an adapter concern, so store reads can work on startup without one.
- [x] `platform/internal/savedupload/store_test.go`, `platform/internal/cloudbackend/startup_test.go`, `platform/internal/console/artifact_integration_test.go` — verify version mismatch handling, persisted roots, raw ranges from a seekable handle, and the filesystem and transient boundaries.

### Automated verification

- [x] From `platform/`, run `go test ./...` and `go test -race ./internal/savedupload ./internal/artifact ./internal/traceanalysis`. The filesystem interleavings must pass under the race detector where the repository's cgo toolchain is available. See the testing plan for the Windows toolchain invocation.

### Optional developer checks

- Same-directory atomic replacement and complete-file reads on the installed shared volume belong to final installation acceptance. Track this through PR 2.4.15. [Phase verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Test Strategy

Run package tests against real temporary directories and the real processor, with a controlled clock and channel barriers for save interleavings. Exercise the existing Console and Cloud composition seams without reaching installed services. Keep transient imports and the Framework fixture corpus in the regression suite. The [testing plan](PR-2.4.1-persist-manual-traces-testing.md) specifies exact scenarios, fixtures and safe commands.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Save, restart, list and read exact bytes. Cancel and confirm a different-sized replacement. Keep equal IDs separate by destination. | `Store.Save`, `Namespaces`, `List`, `Usage` and `OpenRaw`, profile roots and confirmation time on the atomic file. | `TestSavedUploadRoundTrip`, `TestSavedUploadCoexistsWithTransientEvidence`, `TestConfigReloadPublishesOneSnapshot` and `TestSavedUploadsSurviveWorkspaceRestart`. |
| Reject invalid new uploads and replacements. Preserve incompatible saved uploads for listing, raw read and deletion. | Shared `Preview` and processor validation, invisible staging, version-neutral `ReadSavedIdentity`, and reader-checked `Inspect`. | `TestSavedUploadRejectionPreservesPreviousCopy`, `TestSavedUploadVersionMismatch`, and `TestSavedUploadRejectedAdmission`. |
| Two previously checked first saves and two confirmed overwrites can both succeed. Readers see whole files, the last rename wins, and deleting leaves originals and other destinations. | One duplicate observation and a separate save-commit step, stable opened file handles, single-identifier `Delete`. | `TestSavedUploadConcurrentSaves` and `TestSavedUploadRoundTrip`. |

## Risks and Rollback/Recovery

Before rename, errors leave the currently visible final file alone. A process stop can leave an ignored temporary file. The store performs no recovery rewrite or expiry pass. An admitted save whose namespace is removed concurrently can fail its filesystem operations. Later deletion work retains all outcomes allowed by the existing roadmaps. Verify atomic rename on the installed storage separately from local filesystem tests. A rollback of the development source can leave raw files in their distinct mount or local profile. Avoid automated data removal or migration during rollback. [Upload and deletion overlap](../future/roadmap.md#opening-a-trace-file) · [Installed volume guarantees](../future/roadmap.md#durable-execution-traces)

## Implementation handoff

- PR 2.4.2 can use `RuntimeState.SavedUploads` in Full Cloud and `Profile.PrepareManualUploadsRoot` with the active `artifact.Service.ImportLimit()` in Console-only. The profile checks path components and existing directory identities before workspace cleanup, including aliases on case-insensitive filesystems.
- `SaveRequest.Admit` receives the validated incoming size and the one observed replacement entry. It runs before the rename and carries no reservation. PR 2.4.13 can use `savedupload.NamespaceDirectory` to resolve the deterministic collection name within its configured upload root.

## References

- [PR 2.4.1](../tickets/PR-2.4.1-persist-manual-traces.md) · [Research](../research/PR-2.4.1-persist-manual-traces.md) · [PR 2.4.2](../tickets/PR-2.4.2-scope-saved-upload-operations.md) · [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md)
- [Import workflow](../future/roadmap.md#opening-a-trace-file) · [Upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Save-time usage](../future/go-backend-roadmap.md#manual-trace-upload-quota)
- [Existing processor](../../../platform/internal/traceanalysis/processor.go) · [Transient import](../../../platform/internal/artifact/import.go) · [Cloud startup](../../../platform/internal/cloudbackend/startup.go) · [Console startup](../../../platform/internal/console/service.go)

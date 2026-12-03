---
date: 2026-12-02
repository: loomspan-cloud
branch: main
commit: 0ba4b4bcf423e2a53b5f39373045cf5e9b0c33c3
ticket: ai/thoughts/tickets/PR-2.4.1-persist-manual-traces.md
tags: [saved-uploads, traceanalysis, storage]
---

# Saved manual trace storage research

## Research Question

What does the existing Console validate when opening a manual trace, where does it keep the raw and derived data, and what profile storage and downstream contracts apply to persistent saves?

## Summary

The existing manual import is a transient artifact installation. `traceanalysis` provides separate header and full validation methods that the transient wrapper uses. The installed Full Cloud manifests reserve a shared `manual-uploads` mount. The current Go tree has no persistent saved-upload collection, and Console-only opens its protected profile separately from the disposable artifact workspace.

## Repository State

The initial `main` checkout at `0ba4b4bcf423e2a53b5f39373045cf5e9b0c33c3` was clean, including the index and untracked files. Local Go is `go1.26.1 windows/amd64`, and the platform module declares Go 1.26. The local Framework fixture corpus is materialized. Research involved reads only before creating this document.

## Current Behavior and Data Flow

1. The paired browser endpoint invokes `Artifacts.Import`. It requires raw `application/x-ndjson`, rejects a declared size over the effective import limit, and bounds the request stream with `http.MaxBytesReader`. It returns a process-local artifact handle and transient lifecycle information. See `platform/internal/browserapi/router.go:207` and `platform/internal/browserapi/artifact_import.go:11`.
2. `artifact.Service.Import` calls `PreflightImport`, then holds a process-local mutex long enough to reject any existing entry under the imported owner and `TraceID` and reserve an acquisition entry. The wrapper caps a raw import at 4 GiB or the lower configured cache capacity, and it marks invalid imports as unavailable for download. The replay continues the request reader at byte zero. See `platform/internal/artifact/import.go:16`, `:44`, `:61`, and `:103`.
3. `installStream` stages the raw bytes, syncs and closes the staged file, checks observed length, runs the processor against those bytes, and moves the whole bundle into random transient storage. The publication charges raw and derived bytes to the cache. Each artifact gets a handle and idle policy, and cache entries can expire or be evicted. See `platform/internal/artifact/acquire.go:87`, `:189`, `:206`, `platform/internal/artifact/expiry.go:18`, and `platform/internal/artifact/capacity_test.go:52`.
4. `traceanalysis.Processor.PreflightImport` bounds the physical start line, decodes `TRACE_STARTED`, checks the exact configured version, and replays even the consumed line terminator. `Process` streams the entire trace, validates record identities, reconstructs chunks, builds indexes and a manifest, then returns canonical metadata including session, generation, entry skill and namespace, outcome, finalization timestamp, and persistence policy. Raw size belongs to the caller. Both validation flows return the existing incompatible-artifact error with recorded and expected versions. See `platform/internal/traceanalysis/processor.go:53`, `:95`, `:143`, `:524`, and `platform/internal/artifact/processor.go:45`.
5. Console-only opens a protected profile before opening its workspace. By default the workspace uses a platform-specific state path and a leaf derived from the profile directory. Artifact storage uses the workspace's transient directory, whose contents are cleared on opening an existing workspace and at orderly shutdown. See `platform/internal/console/service.go:63`, `:76`, `:186`, `:330`, `platform/internal/profile/paths.go:46`, `:68`, and `platform/internal/workspace/workspace.go:71`, `:104`.

## Key Components

- `platform/internal/artifact/processor.go:45` defines the processor sink. It creates logical derived component writers with `Write`, `Sync`, and `Close`. The full processor needs a sink even when the caller only needs validation facts.
- `platform/internal/traceanalysis/service.go:39` constructs the current reader. Its version-specific constructor at `:49` already supports an alternate exact compatibility version for exercises such as reopening previously saved data.
- `platform/internal/traceanalysis/parser.go:177` accepts any nonblank trace and session IDs. In contrast, `platform/internal/skillidentity/identity.go:12` provides a bounded lowercase portable namespace grammar. Accepted trace IDs have a broader grammar than filesystem basenames or namespace components.
- `platform/deploy/k3s/manifests/backend.yaml:54` mounts `/var/lib/loomspan/manual-uploads` from the `manual-uploads` subpath. `platform/deploy/k3s/manifests/storage-bootstrap.yaml:20` creates it. `platform/internal/cloudconfig/config.go:18` defines sibling roots for packs and engine traces.
- `platform/internal/mcpadapter/trace_contracts.go:19` declares the existing `LOOMSPAN_read_trace_artifact` tool. `platform/internal/mcpadapter/traces.go:72` registers it. The current tool is an analysis artifact range reader, and the source-scoped saved-file adapter belongs to PR 2.4.3.

## Affected Areas

| Area | Current behavior and contract evidence |
| --- | --- |
| Upload identity | The transient wrapper reserves one imported-owner identity per trace ID. The [saved upload contract](../future/go-backend-roadmap.md#uploaded-trace-permissions) groups saved data by confirmed namespace, with one local collection across targets that share the same namespace. Recorded entry namespace remains part of the original trace. |
| Persistence and metadata | The [opening a trace file contract](../future/roadmap.md#opening-a-trace-file) requires original bytes, the confirmation time of the current copy, and persistence until explicit deletion. The saved file's exact size supplies the list entry and future quota contribution. Upgrade compatibility is checked when opening for analysis, while listing, raw reads, and deletion remain available. |
| Concurrent replacement | Transient imports reserve identity and reject a duplicate before writes. The [accepted saved-upload outcome](../future/roadmap.md#opening-a-trace-file) allows both saves to pass their observed checks and uses the last successful same-directory rename as the winner. A cancelled overwrite leaves the current copy untouched. |
| Follow-on operations | [PR 2.4.2](../tickets/PR-2.4.2-scope-saved-upload-operations.md) needs the recorded namespace for a validated preview, observed saved sizes for quota decisions, and namespace discovery and individual deletion for local offline and bulk operations. [PR 2.4.11](../tickets/PR-2.4.11-admit-owner-deletion.md) verifies that an admitted save can overlap Delete. [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md) directly removes the app's namespace files. |
| Profile and interface scope | [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md#what-belongs-here) assigns one shared store to both profiles. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) assigns user-facing capabilities to REST, MCP, and the browser. PRs 2.4.2–2.4.4 own their profile admission and adapter delivery. |

## Existing Tests and Fixtures

- `platform/internal/artifact/import_test.go:23` verifies processor metadata. `:48` verifies the existing pre-staging duplicate rejection, `:94` and `:105` cover declared and unknown sizes, `:131` covers target changes, and `:151` enforces one winner for concurrent transient imports.
- `platform/internal/traceanalysis/processor_test.go:68` verifies the valid trace bundle. `:136`, `:152`, and `:181` verify the compatibility boundary, `:204` verifies exact header replay, and `:221` covers malformed NDJSON. The Framework fixture corpus test at `platform/internal/traceanalysis/fixture_corpus_test.go:323` compares Go analysis with the Java reference corpus. Its fixture directory is located at `:20` and is present here.
- `platform/internal/workspace/workspace_test.go:46` covers restart cleanup. `:70` verifies that cleanup rejects a symlink boundary without disturbing outside data. `platform/internal/workspace/cleanup_windows_test.go:12` covers the corresponding junction behavior.
- The current tests establish transient lifecycle and validation behavior. Persistent restart, alternate reader compatibility over the same saved files, namespace isolation, and two successful competing renames have no store-level coverage yet.

## Dependencies and Operational Constraints

The checked-out implementation has Windows-specific retry behavior around transient directory rename (`platform/internal/artifact/storage.go:208`). The deployed upload volume is a separate environment from local testing. The [phase verification handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) leaves same-directory atomic rename on that volume to final installation acceptance. No installed service was contacted.

## Historical Context

`68c6107` moved the platform and Console into the common platform directory. Existing source and tests continue to describe transient artifact behavior. The Phase 4 contract explicitly distinguishes that behavior from saved-upload persistence.

## Open Questions

Planning owns the durable representation of arbitrary validated trace IDs, how listing can expose saved metadata without applying the current compatibility check, and where the two profile roots are supplied to the shared store and later adapters. The roadmap determines the externally observable behavior for each of these choices.

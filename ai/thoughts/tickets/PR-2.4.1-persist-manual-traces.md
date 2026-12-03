# Keep a validated manual trace in its destination namespace

## Outcome

Both profiles can use one Go saved-upload workflow to preserve the exact file a user imported. This is the persistent store beneath the profile and interface tickets.

## Requirements

- Keep one collection per confirmed destination namespace on the Full Cloud shared uploads volume or in Console-only’s persistent local uploads root. Preserve the trace’s recorded metadata and original bytes, identify the destination from its collection and record the winning copy’s confirmation time. The namespace directory and final file attributes are sufficient when they supply these values. Measure the final file for `sizeBytes`. Temporary writes and derived analysis files stay out of the persistent upload list and usage calculation. Include integer `sizeBytes` equal to the original file length. Omit uploader attribution. Keep this store separate from engine run history and the transient analysis cache.
- Use the existing [Full Cloud manual-uploads mount](../../../platform/deploy/k3s/manifests/backend.yaml) and a standalone persistent uploads root outside the disposable workspace. Use the existing Console processor for every incoming file, including replacements. Return its diagnostic on rejection. Resolve entries by destination and identifier, never by client-supplied filesystem paths. Expose store operations to subsequent adapters. This ticket owns storage and validation. Profile authorization, prompts, HTTP, MCP and browser integration have their own tickets.
- Reuse the [trace processor](../../../platform/internal/traceanalysis/processor.go) beneath the [transient import wrapper](../../../platform/internal/artifact/import.go). Its process-wide duplicate rejection and idle eviction apply to the disposable cache. A transient import or an engine run with the same ID cannot block the persistent save. Check for a duplicate only in the confirmed destination’s saved collection at save time. A detected duplicate requires explicit overwrite. Cancel leaves the saved copy untouched. Write completed bytes to a temporary file and atomically rename in the same directory. The last successful rename wins, including when both checks saw an empty destination or both overwrites were confirmed. No save locks, reservations, version tokens or commit-time duplicate rechecks.
- Saved uploads persist until deletion. No per-upload expiry, cleanup pass or retention picker. Never modify the original source file. Open a saved trace with the current reader’s compatibility check. A mismatch reports recorded and expected versions on inspection. Listing, raw reads and deletion still work. No upgrade-time revalidation, rewriting or migration.

## Acceptance criteria

- [x] Save, restart, list and read an upload byte for byte. Cancel a different-sized replacement and then confirm it. The listed size, saved bytes and upload time describe the current copy. Equal trace IDs in different destinations remain independent.
- [x] A rejected new import creates no saved entry. A rejected replacement preserves the previous bytes and metadata. A previously valid file opened with an incompatible reader remains listable, downloadable and deletable.
- [x] Interleave two checked first saves and two confirmed overwrites separately. Each pair can succeed, readers see complete files, and the last rename supplies the downloaded bytes. Deleting that entry preserves its original source and other collections.

## Context

[Shared import rules](../future/roadmap.md#opening-a-trace-file) · [Storage and upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions) · [Moved Console](PR-2.1.1-console-home.md). PRs 2.4.2 through 2.4.4 deliver profile admission, MCP and browser access.

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Persistent storage and concurrent replacement change across two profiles.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

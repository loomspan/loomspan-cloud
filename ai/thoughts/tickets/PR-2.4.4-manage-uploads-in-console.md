# Manage saved uploads from the existing Console screens

## Outcome

A user can inspect a trace, decide where to save it, and later find or remove it in either Console profile.

## Requirements

- Use existing shared diagnostics and Trace Storage screens with profile-specific authorized operations. Each browser tab keeps its own selection. On browser disconnect show “Disconnected” and reload the current view on reconnect. Repeating a mutation requires a new user request. Full Cloud requires Manager access and scopes all operations to the destination application. Standalone exposes enabled local modules only. Keep navigation recognizable across profiles.
- Opening a local file in Console-only works without a target and does not create a persistent upload. To save, connect a target, select the file for import and review the recorded namespace and confirm the destination. Allow another permitted destination. Ask “Overwrite the existing uploaded trace?” on a duplicate. Show ordinary validation, quota and version diagnostics. List size in bytes and expose open, raw download and individual delete. Omit per-file retention controls and uploader attribution.
- Previously saved local files can be listed by destination, inspected, downloaded or deleted offline through a restart. Trace Storage offers “Delete all locally saved uploads” offline. Scope it to persistent saved copies across namespace directories; preserve unrelated transient-cache entries. Ask once “Delete all locally saved uploads across every namespace?” Cancel sends no removal. Continue after a failed removal, report counts, leave failures visible, and retry the same action after resolution. Originals on disk survive.

## Acceptance criteria

- [x] In both profiles import differing recorded and destination namespaces, cancel and confirm a duplicate, compare listed size and raw bytes, then open the same trace through shared navigation. Direct links enforce access and standalone omits Cloud management screens.
- [x] Open locally with no target, connect and see an empty saved list, then confirm import. Restart offline, inspect and download the saved upload. Reconnect a second target exposing the same namespace, confirm that the existing copy prompts for overwrite, then delete it individually while offline.
- [x] Across two local namespaces cancel and then confirm bulk deletion while offline. Force the second of three removals to fail, see two deleted and one failed, retry the survivor, and verify all source files remain intact. An incompatible stored upload shows both versions and still downloads and deletes.

## Context

Builds on [PR 2.4.1](PR-2.4.1-persist-manual-traces.md), [PR 2.4.2](PR-2.4.2-scope-saved-upload-operations.md). [Profile navigation](../future/roadmap.md#console-navigation-and-modules) · [Trace import](../future/roadmap.md#opening-a-trace-file) · [Existing Cloud browser entry](PR-2.3.10-discover-and-stage-applications-in-the-browser.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** The shared workflow spans offline local storage and role-scoped Cloud operations.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

## Developer decision

Use the existing MCP `uploadId` as the destination-scoped item selector in Full Cloud REST, Console-only REST, and both browser profiles. Adopt it for inspection, analysis, raw download, and deletion, and return it with saved-upload list entries and successful saves. This supersedes the item selector in [PR 2.4.2](PR-2.4.2-scope-saved-upload-operations.md). The recorded `traceId` still drives confirmation and duplicate checks and is preserved for display and diagnostics. Reuse the existing stored filename stem under the [upload identifier contract](../future/go-backend-roadmap.md#uploaded-trace-permissions). Verify that both `.` and `..` recorded identifiers can be managed without sending a request to a different route, including the [application deletion route](PR-2.4.14-delete-applications-through-cloud.md).

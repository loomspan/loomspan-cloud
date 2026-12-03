# Trim eligible pack ZIPs and physically expire application history

## Outcome

Go can perform its two storage-owner operations for one retention-pass selection without damaging a live publication or another application creation.

## Requirements

- The internal retention job calls Go once per eligible application for pack trimming with the snapshotted namespace, original creation and effective limit. Count unique eligible files by bytes, including superseded staged ZIPs never published. Protect the current staged and published ZIPs and outstanding Publish/Restart references. Walk oldest upload timestamp first. At each removal lock the original application row briefly, recheck state and references, and remove only while eligible. Stop if deleting or gone. Return remaining eligible bytes and their measurement time.
- Reuse the Phase 2 protection lookup keyed by application and digest and its existing short row-lock convention for Stage, Publish and Restart. Publication acceptance checks existence and establishes its protected reference before releasing the lock. Preserve the operations log when trimming ZIPs. Keep filesystem pack access with Go. Even zero quota preserves protected files and their download/recovery uses.
- Expire invocation and operations rows by snapshotted creation ID in one SQLite transaction, using request arrival and operation event times respectively at or before the 30-day cutoff. Use PR 2.3.15’s dedicated Go-owned database and per-creation isolation. Skip ineligible creations. Read-time expiry continues independently.

## Acceptance criteria

- [ ] Count a single application’s digest once even when multiple revisions reference it. Trim oldest eligible files, respect all three protection sources and report remaining eligible bytes/time at positive and zero quotas.
- [ ] Race Publish with trimming a superseded revision both ways: an accepted reference protects its ZIP, or a prior removal prompts re-upload with no accepted request. Lock duration excludes engine calls.
- [ ] Expire both tables at the cutoff, preserve recent and concurrent unexpired writes, and prove that an old selection for a reused namespace cannot remove the replacement’s rows or pack files.

## Context

[Pack history protections](../future/go-backend-roadmap.md#pack-history) · [Reviewed publish](PR-2.2.6-publish-reviewed-packs.md) · [Pack downloads](PR-2.2.7-download-retained-packs.md) · [SQLite histories](PR-2.3.15-search-application-history.md) · [Job contract](../future/go-backend-roadmap.md#trace-cleanup-job).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Concurrent publication and irreversible file/row deletion span two storage systems.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

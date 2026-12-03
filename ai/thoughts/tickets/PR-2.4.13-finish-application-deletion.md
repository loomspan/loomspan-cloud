# Remove a drained application and release its slug

## Outcome

Deleting an application eventually frees its namespace after its engine work, files and dependent records have been dealt with. Other applications remain intact.

## Requirements

- After PR 2.4.11 admission, continue in the background if the owner disconnects. Publish a valid zero-skill pack for this namespace through the existing internal engine publication path. Follow the [package contract](../future/publication-package-format.md#execution-inputs), including the namespace layout, companion entry point and `loomspan/execution.yaml`. This is deletion work admitted by Go: the public Stage/Publish guard continues rejecting user writes in Deleting. Keep ordinary restore excluded. Wait for PR 2.4.12’s fresh matching drain or confirmed termination of the old writing process before cleanup. Treat backend restart separately from engine termination. Log an operator warning when process exit permits cleanup before drain confirmation because in-flight work may have been interrupted.
- Go directly removes all application-owned files across the shared roots, including the pack directory/retained ZIPs, confirmed-destination manual uploads, and the entire engine-trace directory. An already absent trace directory satisfies removal. Clean dependent records and drain history-producing work before deleting both SQLite histories by creation ID in one transaction. Remove the existing Postgres application row last. Deletion runs independently of quota validity and the five-minute job.
- Isolate cleanup and in-flight retention by creation so old candidates and late measurements cannot affect the replacement. Preserve other apps, shared configuration and unrelated volume contents. Follow the accepted manual-save race. After success log completion, free the slug, and allow fresh defaults and a fresh history UUID at the same namespace. On cleanup failure log namespace and error and keep the row/slug in Deleting for operator intervention.

## Acceptance criteria

- [ ] With two populated apps, record B’s bytes and history rows. Delete A with an invocation active and hold its final trace write. Disconnect Console: A’s files and slug survive. Complete cleanup separately via fresh drain, confirmed same-pod JVM exit and confirmed pod replacement. Inspect roots and both DB tables directly: A’s files/rows are gone, B is byte-for-byte intact.
- [ ] Missing trace directory and invalid quota override allow deletion to complete. A forced cleanup failure or Go restart after admission leaves Deleting and slug reserved, with no automatic restart repair. Operator logs distinguish termination, failure and completion.
- [ ] Recreate with the same owner and slug and new history identity. Deliver a retention pass paused on the old files and its old quota report. New files at identical paths, new history and usage survive. With the old empty generation still loaded on the same JVM, the replacement is Not yet published, Invoke stops before dispatch, and the connected catalog returns empty paths without a publication version. Its first confirmed publication enables ordinary routing. See [slug reuse on the same JVM](../future/go-backend-roadmap.md#application-status). Previously admitted manual saves retain their contracted outcomes.

## Context

Builds on [PR 2.4.8](PR-2.4.8-trim-packs-and-expire-history.md), [PR 2.4.9](PR-2.4.9-run-retention-passes.md), [PR 2.4.11](PR-2.4.11-admit-owner-deletion.md), [PR 2.4.12](PR-2.4.12-verify-namespace-drain.md). [Deletion sequence](../future/go-backend-roadmap.md#application-permissions) · [Upload save-time race](../future/roadmap.md#opening-a-trace-file) · [Manager publication outcomes](PR-2.3.13-simplify-publication-outcomes.md) · [History storage](PR-2.3.15-search-application-history.md) · [Retention/reuse](../future/go-backend-roadmap.md#trace-cleanup-job) · [Durable volumes](../future/roadmap.md#durable-execution-traces).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Irreversible multi-store cleanup depends on engine identity and admission of concurrent work.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

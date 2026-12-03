# Show usage and effective limits for the three application quotas

## Outcome

Managers can determine how much space the application uses and which observations are current before deciding whether to remove uploads.

## Requirements

- Implement `GET /quotas` under the application base, `get_application_quotas(applicationId)` and the selected application’s Quota screen through one Manager-authorized read. Display three rows: manual uploads, retained engine traces and eligible pack history, each with exact bytes used and the current effective limit. Operators manage limits through existing reloadable configuration. Each independent default starts at 100,000,000 bytes. An explicit zero is valid, removing an override restores the current default, and a valid override follows its namespace on recreation. Reuse Go’s loaded settings and skip state.
- Reuse the PR 2.4.2 filesystem usage calculation for manual uploads on every read. Keep the latest successful cleanup counts and original measurement time in memory per creation for each of the two cleanup-measured rows. Startup shows effective limits and “Awaiting first measurement” until successful reports arrive. Show measurement times beside counts. A failed pass preserves previous successful values and times. Reject stale reports across recreation.
- An invalid namespace quota override skips the whole namespace: quota reads and saves/overwrites return 503 or interface equivalent, while valid namespaces continue. Correcting the override resumes ordinary reads and processing. Keep console-only disk controls local.

## Acceptance criteria

- [ ] REST, local MCP client and browser agree on all three rows before first report, after reports, after restart and after a limit reload. Manual deletes and valid replacements immediately change the next usage read.
- [ ] Verify concurrent save overshoot is visible, lowering a limit preserves existing files, growth is rejected while over quota, and a later neutral/decreasing overwrite or deletion can proceed. Bad override yields unavailable and recovery restores live values.
- [ ] Manager access is rechecked on every read. A report for the old creation cannot populate the replacement’s screen, and a failed cleanup cannot advance its last successful measurement.

## Context

Builds on [PR 2.4.2](PR-2.4.2-scope-saved-upload-operations.md), [PR 2.4.9](PR-2.4.9-run-retention-passes.md). [Quota visibility](../future/go-backend-roadmap.md#quota-visibility) · [Manual quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Operator settings](PR-2.1.2-backend-readiness.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Externally visible quota reads combine live filesystem data with creation-scoped job reports.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

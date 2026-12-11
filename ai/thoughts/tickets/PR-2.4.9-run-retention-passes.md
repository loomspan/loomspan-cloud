# Run the five-minute Full Cloud retention pass

## Outcome

Storage stays within the operator’s soft limits while failed namespaces and overlapping application lifecycles stay isolated.

## Requirements

- Deliver the scheduled internal cleanup workload and authenticated Go calls in the installation. Mount the engine trace directory read-write. Go owns pack files, SQLite and operator config. One stateless pass every five minutes. Skip a scheduled start during an active pass. When Go is unready or its complete snapshot is unavailable, skip the pass. Capture eligible creation IDs, active defaults, accepted namespace overrides and skips once per pass. Ignore mid-pass edits until the next pass.
- Skip Deleting and skipped namespaces for every cleanup step. For each eligible namespace trim engine traces oldest completion first until within quota or eligible files are exhausted. Zero removes all eligible. Exclude active writes and completion-grace files. Leave abandoned writes, age-based engine expiry, persistent manual uploads and transient-cache cleanup outside this job. Call Go once for pack trimming and request both histories’ expiry through PR 2.4.8.
- Protect deletions and measurements against namespace reuse: a paused pass may encounter files already removed, but cannot remove replacement files even at identical relative paths or attach an old report to the new creation. This guarantee applies to background retention. Manual saves still use the accepted weaker save-time rule.
- Report distinct post-cleanup engine and eligible-pack byte counts and measurement times to Go only for successful applications. For engine trims emit structured operator audit with namespace, effective quota, count and bytes removed. On step failure log namespace/error, stop remaining steps for that app, record any partial successful deletions, continue other apps. After interruption rescan on the next pass without checkpoints.

## Acceptance criteria

- [x] Verify unready/incomplete snapshots, overlapping starts, mid-pass configuration changes, invalid overrides, correction and skipped/deleting apps. Other namespaces continue. Confirm installer schedule, mounts and internal API access.
- [x] Cover oldest-first, zero quota, active and grace files, protected packs, both histories, and persistent uploads surviving the pass. Successful reports carry independent times/counts. A partial failure yields accurate audit, no success measurement and later retry from disk.
- [x] Pause after selection, replace the creation and put new files at identical paths. Resume deletions and deliver the delayed report. Files and measurements of the replacement survive. PR 2.4.13 verifies this with owner deletion; phase close can cite that evidence.

## Context

Builds on [PR 2.4.8](PR-2.4.8-trim-packs-and-expire-history.md). [Cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job) · [Storage and mounts](../future/roadmap.md#durable-execution-traces) · [Quota configuration and skip state](PR-2.1.2-backend-readiness.md). The installation handoff identifies how operators can observe available space and retained trace counts/bytes over time. A new monitoring service, public telemetry API or dashboard is outside this ticket.

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** An installed cross-process job deletes durable data and races with application recreation.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

## Execution notes

The job is an internal Go peer under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces). PR 2.4.10 consumes the creation-scoped usage through the Manager read across REST, MCP and the browser. PR 2.4.13 owns the owner-driven overlap proof and preserves the directory-before-row-release ordering in the [deletion contract](../future/go-backend-roadmap.md#application-permissions). PR 2.4.15 owns observed scheduling, mount isolation, cross-node locking and rename, and lookup after engine replacement on an operator-designated installation.

Local fixtures cover the two file-removal race windows and delivery of the old report over the authenticated peer. See the [implementation plan and evidence](https://github.com/loomspan/loomspan-cloud/blob/72b941c4cff2bf61e7bc119a0e14af14d025f97d/ai/thoughts/plans/PR-2.4.9-run-retention-passes.md#acceptance-criteria-traceability) and [verification](https://github.com/loomspan/loomspan-cloud/blob/72b941c4cff2bf61e7bc119a0e14af14d025f97d/ai/thoughts/plans/PR-2.4.9-run-retention-passes-testing.md).

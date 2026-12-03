# Rebuild retained run history from finalized engine files

## Outcome

The Console proxy can locate a retained run by its initiating application and root session ID even after its producing engine is replaced.

## Requirements

- Use the shared engine-trace directory as the source of truth. Reuse the [engine host setting](../../../execution-engine/src/main/resources/application-k3s.properties) and existing shared Go mount for `loomspan.execution-trace.directory`. Framework writes beneath the canonical entry namespace using the session ID and trace ID. Published packs cannot override that directory. Rebuild an in-memory summary index in the background on startup. Periodic scans find new files and drop missing entries. A completion event checks only the affected file. If finalization lags or the event is missed, the next scan discovers it.
- Read completed `.execution-trace.ndjson` names. Skip `.in-progress` files. From the terminal `TRACE_COMPLETED` record accept `ALWAYS` and `ONERROR` with `errored: true`. Skip `NEVER` and successful `ONERROR`, including completed names present for the completion grace period. Use the policy recorded for that run. A malformed or absent completion record that prevents establishing retention eligibility logs namespace, filename and reason, skips that file and lets the scan finish without removing it.
- Summarize entry namespace, root session ID, trace ID, root skill, start time, elapsed time, outcome and internal file location. Child calls stay under the initiating namespace. Keep manual uploads separate. Provide lookup results for the authorized adapters in PR 2.4.7: indexed hits are immediately usable, initial-scan misses are loading, subsequent misses are absent. No filesystem search on a miss.

## Acceptance criteria

- [x] Use representative completed, active, grace-period and malformed files in two namespaces. Index exactly the eligible summaries, log a malformed file, leave it on disk and complete the scan. A later settings change does not alter eligibility.
- [x] Pause the initial scan between files. Lookup serves the indexed run, reports loading for a miss and reports absence for an unknown ID once scanning completes. A completion event, late rename, missed event and later disappearance converge to the filesystem contents.
- [x] Concurrent runs of the same skill resolve to their distinct root IDs. The same shared files are discoverable through a new proxy/engine instance without the old connection.

## Context

[Retained lookup rules](../future/go-backend-roadmap.md#look-up-retained-traces) · [Engine writer](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces) · [Shared volume](../future/roadmap.md#durable-execution-traces) · [Root session ID](PR-2.3.8-invoke-skills-with-files-and-execution-views.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Asynchronous discovery, trace format semantics and lifecycle behavior require design and review.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

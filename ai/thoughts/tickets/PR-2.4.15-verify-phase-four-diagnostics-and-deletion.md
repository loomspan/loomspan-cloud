# Verify the Phase 4 V1 diagnostic and deletion workflows

## Outcome

Provide a reproducible phase-close result for the complete local ticket stack and a precise installation and live-companion handoff.

## Requirements

- Exercise the integrated Full Cloud REST, HTTP MCP and browser with signed-token fixtures and a local MCP client in this repository. Use the same namespace as applicationId across requests and engine observations, publication version for the published pack and root session ID for the invocation. Trace a real Phase 3 invocation through the diagnostic surface. Include both Console profiles and their correct navigation/access. Keep credentials out of evidence.
- Close the whole sequence, including any build or verification deferred at an intermediate commit. Cite earlier tickets’ passing component and integration checks where they establish a phase criterion. Add verification only for uncovered cross-component behavior. Exercise the cross-component scenarios through actual entry points, including owner deletion/recreation while live subscriptions and retention are pending. Document the evidence and exact remaining environment-dependent checks.
- Carry cross-node exclusive lock contention/release, same-directory atomic rename on the installed encrypted shared volume, and retained lookup after engine replacement into final installation acceptance. Confirm separate engine/uploads/packs roots, backend-only SQLite volume and correct cleanup mounts against installer/recovery docs. Use installation evidence when an operator-designated environment exists. Deferred checks must be identified as pending. Verify local producer evidence from PR 2.4.12. `loomspan-cloud-test-suite` owns live AI companion selection/setup and the live sign-in/walkthrough after all four phases.

## Acceptance criteria

- [x] Run the integrated Go/backend, browser and MCP checks for the completed stack. An owner connects a companion, creates/shares an app, stages/publishes, and multiple users invoke the same skill. A Caller can discover/read docs and invoke but receives no diagnostic access even with execution views enabled; a Manager identifies the selected retained run with views off and the local MCP client obtains the evidence for explaining it. The live companion explanation belongs in the external walkthrough.
- [x] Use the Phase 4 completion criteria to identify coverage and record outstanding installation/live checks in the existing verification handoff. A second copy of the individual tickets’ test plans is unnecessary. Demonstrate cross-profile saved uploads, bounded downloads, usage under races, engine stream gaps, slow viewers and scope checks. Validate real deletion between scheduled permission checks and stale retention report/file selections across recreation.
- [x] Use the deletion tickets’ evidence for cleanup isolation of two populated apps, durable state after interruption/failure, engine exit versus drain, and subsequent slug reuse. Report actual pass/failure/pending status for deployment checks and distinguish local MCP fixtures from the live companion demonstration.

## Context

Builds on [PR 2.4.4](PR-2.4.4-manage-uploads-in-console.md), [PR 2.4.5](PR-2.4.5-scope-live-diagnostics.md), [PR 2.4.7](PR-2.4.7-inspect-retained-runs.md), [PR 2.4.9](PR-2.4.9-run-retention-passes.md), [PR 2.4.10](PR-2.4.10-show-application-quotas.md), [PR 2.4.12](PR-2.4.12-verify-namespace-drain.md), [PR 2.4.13](PR-2.4.13-finish-application-deletion.md), [PR 2.4.14](PR-2.4.14-delete-applications-through-cloud.md). [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) · [V1 demonstration](../future/v1-prototype-brief.md#proposed-v1-demonstration) · [Verification ownership](../future/go-backend-roadmap.md#verification-across-phases) · [Installer storage contract](../future/roadmap.md#durable-execution-traces) · [Previous phase evidence](PR-2.3.11-verify-phase-three-access-and-companions.md).

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** This final assurance spans multiple installed components, concurrency boundaries and environment-specific evidence.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

# Publish reviewed packs and restart applications in the Full Cloud browser

## Outcome

An Owner or Manager can take a staged skill pack through its first successful publication in the Console, then apply saved configuration changes by restarting the confirmed publication. The user can tell what is serving and whether the operation succeeded before invoking a skill through MCP.

## Requirements

- Extend application management using the same authorized publication and restart operations as REST and MCP. Only Owners and Managers can perform them. Keep the canonical namespace visible.
- Make the reviewed revision and its validation feedback clear before publishing. If a newer staged revision exists, identify both revisions and require explicit confirmation before publishing the older one. A further change invalidates that confirmation. Preserve newer staged work.
- Enable restart only after a confirmed publication. Explain that restart uses the confirmed ZIP and version with saved variables and runtime settings. Never substitute a newer staged pack.
- Distinguish operation progress and outcome from serving status. Prevent duplicate submissions while pending. Report validation problems, missing variables and failures with a clear next step. Link missing configuration to the application's Variables view.
- On interrupted or uncertain requests, refresh authoritative state without replaying the mutation. Preserve the last confirmed publication on candidate failure. Never infer success from connectivity or readiness alone.

## Acceptance criteria

- [ ] An Owner or Manager can stage, review and publish a first pack in the browser. Restart is unavailable beforehand. A Caller cannot publish or restart.
- [ ] A missing variable can be supplied through Variables and the reviewed pack retried. A failed candidate leaves the prior working version serving.
- [ ] If another client stages newer work, the browser cannot silently publish the wrong revision. Canceling has no effect. Confirming an older revision preserves the newer staged work, and another intervening stage requires renewed confirmation.
- [ ] Restart applies saved edits to the confirmed version even when a newer pack is staged. Pending, failed and uncertain outcomes are distinguishable, and reconnecting never issues a second publish or restart.
- [ ] A small deterministic pack published through the browser can be invoked through MCP. Its result, Run History entry and retained trace can be inspected for the same application and run.

## Context

Issue #6 follows [Issue #5](05-2026-12-13-manage-application-variables.md). See [product intent](../../../docs/product-intent.md) and [publication packs](../../../docs/publication-packs.md). The goal is a full development round trip using a simple pack with no external dependencies. Browser invocation remains deferred.

This is a single development installation in beta. Reuse the existing publication lifecycle. Avoid new orchestration, automatic retries or rollback machinery. If a contract must change, update its consumers together without compatibility shims.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Publishing and restarting affect live execution. The browser must preserve revision selection, concurrent staging and uncertain outcomes across disconnections.
- **Reassessment triggers:** Reassess if the checkout already implements these lifecycle transitions in the browser and the remaining changes are only presentation.

## Pipeline notes

- Work on main in Ubuntu under WSL2. Build and test in Linux. Reconcile Issues #5 and #6 together on the existing local K3s installation, preserving the database, credentials and persistent volumes. Use an agreed test application and non-secret sample values for the installed round trip. Leave changes uncommitted unless explicitly requested.

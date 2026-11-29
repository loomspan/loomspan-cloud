# PR 2.2.4 — Select and observe the effective mission timeout per namespace

## Outcome

Managers can save or clear a namespace override and distinguish the saved effective duration from the timeout a serving generation actually uses.

## Requirements

- Put installation default and maximum in startup configuration. Both are positive durations with explicit units and default ≤ maximum. An installation with both settings absent uses 60 seconds for both. Manager edits store a namespace override in Postgres, positive and ≤ maximum. Clearing resumes inheritance. An invalid edit preserves the saved selection. Roll out installation policy through the installer.
- Resolve the effective value for Validate, Publish, Restart and restore. Framework applies it to the admitted mission's generation. Extend the authenticated namespace snapshot with missionTimeout from the same generation as generationId, publicationVersion and tracePersistencePolicy. Expose saved override/inheritance, effective saved duration and observed active duration separately. An unavailable fresh observation makes the active timeout unknown.

- Apply timeout policy through the existing startup configuration path. Invalid installation-wide values keep Go unready with the offending setting logged when identifiable. The process rereads corrected startup configuration while unready. After readiness, startup edits take effect on rollout. [Configuration lifecycle](../future/go-backend-roadmap.md#go-backend-configuration)

## Acceptance criteria

- [ ] Verify default compatibility, explicit-unit validation, inheritance, editing at the maximum, rejection above it, and clearing. A fresh same-generation snapshot supplies the active duration. A disconnected observation reports it unknown.
- [ ] Validate and Publish use the selected duration. Saving or clearing an override leaves the active generation and previously admitted missions on their captured deadlines.

- [ ] Start with an invalid installation timeout, correct the mounted file, and verify the same process becomes ready with the corrected policy.

## Context

Builds on the completed Phase 1 Go backend. [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy) · [Authenticated snapshot and drain evidence](../future/execution-engine-api.md#namespace-drain-observation) · [Runtime policy](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes persisted settings and the authenticated Java/Go snapshot contract.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

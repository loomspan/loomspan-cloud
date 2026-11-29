# PR 2.2.5 — Roll out installation timeout ceilings and matching transport budgets

## Outcome

Operators can widen or reduce the installation ceiling while preserving the response window for every eligible installation and admitted mission.

## Requirements

- Size Go-to-engine Invoke (including headers), public Go and ingress from the installation maximum, allowing upload, dispatch and delivery. At maximum 60s preserve the 75s and 90s budgets. Widen transport before exposing a larger maximum. A valid override requires no deployment change. Validate and Install retain separate 30s budgets. Planned engine shutdown drains for a fixed 60s regardless of mission policy.
- Before lowering the maximum, check the proposed default, saved overrides, any generation that can still serve or has admitted work above the new ceiling, and pending installations that could activate one. Retain policy and budgets and identify affected applications if the reduction would invalidate a selection or shorten transport for that work. Apply the reduction only once safe, including across concurrent changes. An empty visible execution list alone cannot prove drain.

## Acceptance criteria

- [ ] Exercise an installer increase and decrease with the real ingress route. Refuse unsafe reductions for saved, active, previously admitted and pending work. After conflicts clear, apply the smaller budgets. Verify the fixed shutdown drain independently.
- [ ] Provide a delayed skill usable in both private namespaces. The phase closeout exercises inherited versus maximum duration on one JVM and clears the override during an admitted call across Restart.

## Context

Depends on [select mission timeouts](PR-2.2.4-select-mission-timeouts.md), [record publication operations](PR-2.2.1-record-publication-operations.md). [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy) · [Authenticated snapshot and drain evidence](../future/execution-engine-api.md#namespace-drain-observation) · [Runtime policy](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes the engine protocol, operator rollout and deadlines across multiple transports.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

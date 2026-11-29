# PR 2.2.5 — Apply timeout settings and transport budgets on installation restart

## Outcome

Operators can change the default or maximum mission timeout by restarting the installation.

## Requirements

- Size Go-to-engine Invoke (including headers), public Go and ingress from the effective installation maximum (`120s` when omitted), allowing upload, dispatch and delivery. At maximum 60s preserve the 75s and 90s budgets. Widen transport before exposing a larger maximum. A valid override requires no deployment change. Validate and engine Publish retain separate 30s budgets. Planned engine shutdown drains for a fixed 60s regardless of mission policy.
- Use the same installation restart procedure for increases and decreases. The configured default and Framework maximum are the only inputs needed to validate the timeout policy. Stop Go and the engine using ordinary shutdown, then apply the validated settings and matching budgets before reopening traffic. Namespace overrides, pending engine Publish requests and live execution or generation drain observations are outside the installer's timeout checks. Go applies the per-namespace cap during settings resolution as specified in PR 2.2.4.

## Acceptance criteria

- [ ] Edit the default and maximum while the installation is serving. Verify the running policy stays in effect until installation restart, then exercise the new settings through ingress. Test both an increase and a decrease. For a decrease below a saved override, verify the restart succeeds with the lower maximum and matching budgets. Verify the fixed shutdown drain independently.
- [ ] Reuse the Phase 1 [echo executor](../../../execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/MilestoneExecutorConfiguration.java) and its [ingress invocation](../../../platform/deploy/k3s/phase1-acceptance/verify.py) in both private namespaces. Input `{"text":"slow"}` runs for 33 seconds. The [phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md#acceptance-criteria) owns the deployed test across Restart.

## Context

Depends on [select mission timeouts](PR-2.2.4-select-mission-timeouts.md). [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy) · [Runtime policy](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Coordinates installation startup settings with Invoke deadlines across the engine client, Go server and ingress.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

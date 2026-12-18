# Outbound network protections code review — Cycle 3

## Scope and Repository State

Reviewed main at c1d699d, its ticket and supporting research, both plans, unstaged changes and untracked implementation. The index was empty. Excluded the existing mode changes on the ticket and data-extension.md. The Full 5-Step Pipeline remains appropriate for this shared security boundary.

Traced node installation, CNI dispatch and namespace checks through engine launch. Followed the shared preflight into Initialize, Reconcile and Recover, including failure ordering, admission checks, UID-bound cleanup, routing, replica restoration and rollout. Checked management and engine policies, image and installer packaging, retention connection retries, credential boundaries, lifecycle tests, fixture exceptions and operator guidance.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Gate | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Private isolation | engineguard rules, profile exclusions, engine egress and node inventory | TestGuardRules, TestEngineEgressHasNoUnrestrictedDestination and inventory cases | Implemented, live packet matrix open |
| 2. Public access | Public TCP/UDP policy, DNS tuple, independent HTTPS probe | TestGuardRules and TestGuardProbe | Implemented, live DNS and non-web protocol exchanges open |
| 3. Platform behavior | Combined management selectors, preserved snapshot, dial-only retries | Deployment graph, EngineClientIdentityTest and TestRetentionDialRetry count and scope checks | Implemented, ingress parity, storage and real worker open |
| 4. Consistency | Sandbox output filter, translation inventory and existing effective Vertex policy | Translation conflict cases, TenantVertexPolicyTest and local planner receiver | Implemented, translated receiver, redirect, DNS and provider canaries open |
| 5. Startup | Pinned namespace handle, successful chain check before alias, digest check before Java | TestGuardSetup, TestGuardLauncher and publicationAndRestoreDeferCustomerIO | Implemented, real failure injection and controller outage open |
| 6. Operations | Verified scheduling, control and guarded pods, independent revision and both architecture bundles | TestGuardPreflight, TestGuardCandidatePromotion, TestGuardRevisionMaintenance, recovery and archive fixtures | Implemented, live install, upgrade and recovery open |

The implementation follows the first-release plan. The Linux entrypoint uses a Linux-specific filename. Existing tenant policy remains in force. No durable identity migration or alternate development path was introduced.

## Active Project Guardrails

None recorded in the design lens. Product intent preserves vetted code, customer credential isolation and authenticated local readiness.

## Open Questions and Assumptions

The operator controls admission, eligibility labels, trusted binaries, DNS and route translations. The alias records successful setup. The ticket trusts subsequent host firewall integrity.

## Verification Results

- PASS — `cd platform && go test ./internal/engineguard ./deploy/k3s ./internal/cloudbackend ./cmd/loomspan-cloud ./internal/buildtool -run 'Guard|EngineEgress|RetentionDial|InstallerBundle' -count=1`
- PASS — `cd platform && go test ./...` including cached results
- PASS — `cd platform && go test ./deploy/k3s ./internal/cloudbackend ./internal/buildtool -count=1`
- PASS — `python3 execution-engine/build-pinned.py --framework-source ../loomspan-framework` with 80 tests, zero skips and verified starter checksum
- PASS — `git diff --check`
- NOT RUN — designated six-gate qualification. No configured installation was authorized.

## Residual Risks and Optional Developer Checks

All six release gates remain open. Tool doubles and synthetic kubectl results do not establish host compatibility, receiver behavior or actual fail-closed recovery. Use the testing plan's designated topology matrix before release. No additional optional checks.

## Disposition

clean

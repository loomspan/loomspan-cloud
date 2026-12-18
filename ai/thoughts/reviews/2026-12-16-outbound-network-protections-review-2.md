# Outbound network protections Code Review — Cycle 2

## Scope and Repository State

Reviewed main at c1d699d, one ticket commit ahead of origin/main, with no staged changes. Included unstaged and untracked installer, guard, probe, packaging, engine, retention, fixture, documentation and planning changes. Preserved pre-existing mode differences in the ticket and data-extension files. The Full 5-Step Pipeline remains appropriate for this security boundary.

## Findings

### [P2] Reject a fixed node in the admitted engine Deployment

- Location: `platform/deploy/k3s/deploy.go:303`
- Scenario: Server-side apply can retain a nodeName owned by another manager or introduced during admission alongside the requested selector.
- Impact: Explicit binding skips scheduling. A rollout can replace working service with an unschedulable or incorrectly placed engine. The runtime and launcher still apply.
- Evidence: With a fixed node injected into the fake Deployment, the initial test detected the mismatch only when inspecting the running Pod, after bootstrap.
- Fix: Check for a nonempty nodeName on the admitted engine Deployment template during both server dry-run and apply.

## Findings Resolved in This Context

Applied the check and added a fixture regression at `platform/deploy/k3s/deployment_test.go:561` requiring refusal before prompts or durable writes. Running Pods still require a verified node, and candidate probes still use explicit placement. Rechecked the full change and found no further actionable issues.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Private denial | inet OUTPUT, profile exclusions, egress before share | GuardRules, EngineEgress and deployment fixtures | Implemented offline, live gate open |
| 2. Public connectivity | DNS exception, public TCP/UDP ranges, pinned address HTTPS probe | GuardRules, GuardProbe | Implemented offline, live gate open |
| 3. Authorized platform paths | Exact ingress peers, local snapshot retained, dial-only retries | DeploymentGraph, RetentionDialRetry and engine identity tests | Implemented offline, live gate open |
| 4. Input and credential boundary | Central filtering, effective Vertex checks before preparation | Existing pinned lifecycle and credential report cases | Partial evidence pending designated receiver and SDK checks |
| 5. Startup | Pinned namespace, rule digest, required alias and entrypoint | GuardSetup, GuardLauncher | Implemented offline, live gate open |
| 6. Operations | Bundled helper, node UID inventory, shared preflight, admission and rollout checks | InstallerBundle, GuardPreflight, GuardRevisionMaintenance, GuardCandidatePromotion and new placement regression | Implemented offline, live gate open |

## Active Project Guardrails

None recorded. Preserved product intent on public destinations, trusted extensions, private infrastructure and local authenticated readiness.

## Open Questions and Assumptions

Trusted administrators must maintain complete route and translation inventory and control labels, admission, host tools and node promotion.

## Verification Results

- PASS — `cd platform && go test ./internal/engineguard ./deploy/k3s ./internal/cloudbackend ./cmd/loomspan-cloud ./internal/buildtool -run "Guard|EngineEgress|RetentionDial|InstallerBundle" -count=1`
- FAIL then PASS — `cd platform && go test ./deploy/k3s -run TestGoInstallerInitializePolicyInspection/engine_pinned -count=1` reproduced late rejection before the fix.
- PASS — `cd platform && go test ./...`
- PASS — `git diff --check`
- PASS — `bash -n execution-engine/verify-image.sh && sh -n execution-engine/src/main/docker/guard-launch.sh`
- FAIL — `cd execution-engine && mvn -o test` lacked the Spring Boot parent in the default offline cache. Inspected existing Surefire reports for both added tests and verified no newer Java sources than pinned build metadata. No Java code changed in this cycle.
- NOT RUN — `python3 execution-engine/build-pinned.py --framework-source ../loomspan-framework` requires a fresh external dependency fetch. Existing pinned results and the installer-only fix allowed targeted verification.

## Residual Risks and Optional Developer Checks

No configured environment was authorized. All six release gates require designated evidence, including actual CNI setup and kernel behavior, translated destinations, SDK canaries, public protocols and callback authorization, storage, retention, controller loss, maintenance and recovery across supported topologies.

## Disposition

fixes-applied

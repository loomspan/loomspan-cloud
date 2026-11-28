# PR 2.1.3 Code Review — Cycle 1

## Scope and Repository State

Full pipeline review of the complete ticket diff against the clean starting
commit `51ecdc16a823dd5367bfa54b500ea6865ab3741d`. HEAD matched the baseline
and the staging area was empty. The review included 31 modified tracked files
and 16 untracked inputs, including the deployment manifests, Go observers and
fixtures, Java packaging and readiness tools, and the ticket handoffs.

I traced the Full Cloud entry point through its independent database and engine
workers, the namespaced Kubernetes API, authenticated instance and activity
reads, and the placement, invocation and refresh accessors. I also reviewed the
installer's storage, certificate, key and policy order, the Java mTLS filters,
the views-off invocation response, and the starter source at the Framework pin.
The standalone Console's unchanged transport boundary and updated snapshot
fixtures were part of the review.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Watch interruption gates new dispatch while admitted requests finish. A terminating relist remains ineligible. | `cloudbackend/pod_watch.go` publishes authority only after the list and its watch are accepted. `EngineTarget` retains independent request lifetimes. | `TestEngineDispatchPausesDuringWatchLoss`, `TestPodWatchRelistsOnEndOrError` and list/watch transport tests exercise independent stream lifetimes, ordered watch updates and recovery. | Implemented |
| A sole unready empty engine can Validate or Install. Invoke requires Ready and exact namespace membership. Overlap counts the terminating UID and any addressless UID. | `engineObserver.target` checks watch authority, selector-set size, termination, Pod peer identity and current JVM snapshot. | `TestEngineDispatchEligibility` and `TestEngineDispatchPausesDuringWatchLoss` cover empty namespaces, Ready and overlap. They verify that the new UID cannot reuse the old snapshot or confirm for the old identity. | Implemented |
| A new authenticated observation is needed after SSE disconnect. A same-JVM reconnect can recover a namespace, and a same-Pod new JVM may have zero Cloud publications. No install is sent. | `observeOnce`, `consumeEngineActivity` and `RefreshEngine` fence results by worker, session and JVM. Last disconnected state is inspectable. | `TestEngineObservationReconnectAndRefresh` and `TestEngineObservationRevokesOnCursorInstanceChange` use separate snapshot and stream barriers, assert immutable state, suppress stale refresh and count mutation attempts. | Implemented locally. Designated-environment reconnect checks remain open. |
| Direct Pod IP, DNS-only server identity, installation CA, management URI, Console key and exact release. | The Cloud-only mounted transport and Java identity filter enforce both TLS and Console authentication. `identity.yaml` retains the namespaced Role and RoleBinding for the installed ServiceAccount's list/watch. | `TestCloudTransportUsesInstallationMTLSAndPodIP`, `EngineClientIdentityTest`, controlled Kubernetes HTTPS list/watch, and the packaged Java smoke exercise their respective boundaries. | Implemented locally. Actual RoleBinding, CNI and issued-credential checks remain open. |
| The wrapper returns exact Framework text and root session ID with views off, with no ID before session creation. | `InvocationService` reads the pinned `SkillInvocationResult` and exception IDs, and `InvocationController` supplies the top-level field. | The pinned Java HTTP suite exercises the real Framework path and controlled exception cases, with response body assertions. | Implemented |
| Installer preserves one random Console key in two namespace-local Secrets and limits the engine's deployment boundary. | `install.ps1` reconciles immutable copies, an initialized marker and three certificates. The engine uses Recreate, the designated TLS and Console credentials, and a restricted API ingress policy. | `TestInstallerMaintainsSharedConsoleCredential`, `TestInstallerEnforcesEnginePrerequisites` and rendered contract tests exercise partial creation, mismatches, policy, projections, and a fake replacement. | Implemented locally. Equality and fresh authenticated snapshots across actual install, reconcile and replacement remain open. |
| The real engine is ready before the first application and mounts only the trace directory from shared storage. | Engine manifests mount the trace-only claim at `/var/lib/loomspan/engine-traces`. The probe runs the actual authenticated instance read while Spring accepts traffic. | Rendered contract and isolated packaged engine smoke with zero Cloud publications. | Implemented locally. Deployed readiness and cross-Pod Longhorn marker remain open. |
| Prior PR 2.1.2 readiness and deployment checks, including same-process Postgres recovery. | `Backend.Serve` joins the engine observation worker independently of the database startup loop. Required management TLS projection uses the cert-manager Certificate's Secret. | Existing Go readiness and startup tests remain green, and controlled worker tests cover engine-observer and readiness independence. | Partial verification. The authorized deployment and Postgres recovery evidence remains open. |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The Go
  roadmap and engine contracts govern placement, reconnect, and invocation.
- The Console repository's fidelity rule applies. Java preserves Framework
  result text and the existing failure details, and Go observation uses
  authentication and explicit response bounds.
- Treat the Framework and Console wire contract as one exact release. The
  shared snapshot decoder and updated standalone fixtures move together.
- No commit, sync, cluster, or remote database operation was performed.

## Open Questions and Assumptions

- The developer authorized the local review checkpoint with the designated
  environment still pending. The ticket keeps its live acceptance items
  unchecked. A locally issued certificate or simulated RoleBinding cannot
  establish the installed issuer or CNI behavior.

## Verification Results

- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s` — focused command, observer, transport and fake installer suite.
- PASS — `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud` — Go 1.26.5 and MSYS2 gcc with `CGO_ENABLED=1`.
- PASS — `go test ./... -count=1` — uncached full Go suite with native Windows ACLs.
- PASS — `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool build-cloud`, and `./build/loomspan-cloud.exe --version` — verified all 232 locked files and linked release `1.0.0-beta.10-SNAPSHOT`.
- PASS — `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` — Framework `4046cbcf5fb00df8967381706585336221b0aefc`, JSLT `cf30e6d9be247d489dac6bf53bf930322c8fd663`, 64 Java tests passed. The embedded starter matched the independently built starter hash `a3f9533d6ab4b204d387e7d4156fd94c7f2563a0c13f6ae0315d8da0d54623c6`. The local wrapper hash was `373f3550223eca68a7c4dd36c5ef03ff7b67341481957978c4d48897df1023e8`.
- PASS — `docker build --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr213-review1:verify .` and `docker run --rm --network none loomspan-cloud-pr213-review1:verify --version` — used a fresh Linux amd64 cross-build at the Dockerfile input path with the locked linker version. Image `sha256:58fc16df8aef63f4f99d140137f2d1d2e1b91cd1e8ebd0af7671494b02ddba1f` printed `1.0.0-beta.10-SNAPSHOT`.
- PASS — `docker build --build-arg FRAMEWORK_COMMIT=4046cbcf5fb00df8967381706585336221b0aefc --tag loomspan-execution-engine-pr213-review1:verify .` and `pwsh -NoProfile -File ./verify-image.ps1 -Image loomspan-execution-engine-pr213-review1:verify -FrameworkVersion 1.0.0-beta.10-SNAPSHOT` — image `sha256:5a3d8ccbbc251d40531a1ea13c08c9b1686319ff3431ed1f707133f77bb19443` carried the correct Framework label. The probe failed before startup and after SIGTERM, succeeded while accepting traffic, and rejected a wrong key. The management leaf read an authenticated DNS-only snapshot with zero installed Cloud publications over loopback.
- FAIL on first run — `go run ./internal/buildtool verify` — 611 of 612 frontend tests passed. `TraceExplorer.test.tsx:423` observed one mock frame call while expecting two. The frontend source and test match the baseline. PASS on isolated rerun — `npm exec -- vitest run src/observability/TraceExplorer.test.tsx -t 'imported evidence does not reset or refetch when the target rotates'`.
- PASS on full rerun — `go run ./internal/buildtool verify` — Node 24.18.0, npm 12.0.2, Go 1.26.5, all 612 frontend tests, asset verification and the full Go suite.
- PASS — `git -c core.autocrlf=false diff 51ecdc1 --check` and `git -c core.autocrlf=false diff --no-index --check -- /dev/null <file>` for each untracked file. PowerShell AST checks passed for the installer and both Java packaging scripts. The packaged probe source is LF-only.
- NOT RUN — designated K3s matrix and inherited remote Postgres or recovery checks. These require the developer's approved context, issuer, scoped fixtures and other prerequisites in the handoff.

## Residual Risks and Optional Developer Checks

- The designated K3s matrix remains a ticket acceptance obligation. The
  [implementation handoff](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification)
  captures the issuer, actual ServiceAccount RoleBinding and CNI, live
  credentials, approved replacement and lifecycle procedure, encrypted trace
  volume, and inherited Postgres fixture prerequisites. The
  [PR 2.1.4 Pipeline notes](../tickets/PR-2.1.4-owner-applications.md#pipeline-notes)
  retain the link for pickup. No acceptance checkbox changed during review.
- Optional disposable Postgres integration was not run. The controlled startup
  tests were run locally and prior real disposable database evidence is
  recorded in the PR 2.1.2 handoff.

## Disposition

- `clean`

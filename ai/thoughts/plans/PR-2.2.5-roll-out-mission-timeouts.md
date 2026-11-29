# Installation restart and Invoke transport budgets implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.5-roll-out-mission-timeouts.md)
- [Research](../research/PR-2.2.5-roll-out-mission-timeouts.md)
- [Phase 2 lifecycle](../phases/go-backend-phase-2-publication-lifecycle.md)

An operator can apply timeout edits by reconciling the installation. The installer stops both old processes for a policy change, installs matching transport budgets, and starts new processes from the intended policy. The live fixture verifies an increase and a decrease through ingress.

## Current State

`cloudconfig.decodeStartup` resolves the installation pair and `startupLoop.run` retains it after readiness. The existing staged validation and publication paths apply it to generation configuration. `applicationclient.Client.Invoke`, `cloudbackend.responseBudget`, and `deploy/k3s/manifests/ingress.yaml` still contain the Phase 1 transport values. `install.ps1` applies Deployments ahead of ingress, so an edit to durable YAML alone leaves the previous Go and Java processes running.

The Java K3s profile specifies a fixed 60s drain, backed by 75s termination grace. The current ingress acceptance runner uses real K3s, Java, Postgres and signed requests with prebound fixture storage. It intentionally bypasses the Longhorn and cert-manager provisioning in the production installer.

## Desired End State

| Installation maximum | Engine Invoke exchange | Public Go Invoke and Traefik Invoke read/write |
| --- | --- | --- |
| 60s | 75s | 90s |
| 120s from omitted maximum | 135s | 150s |
| Any supported configured maximum | Maximum + 15s | Maximum + 30s |

Compute both budgets once from the startup policy. An overflow error names `startup.mission-timeout-maximum` and leaves the existing runtime available during preflight. Preserve earlier request deadlines, the 20 MiB body limit, each 30s engine Validate/Publish exchange, the 210s public Publish route and ordinary streaming behavior.

Saving a valid namespace override needs no rollout. The installed policy is stable while Go serves, and a saved override above a lowered maximum remains stored. Resolve the capped value when preparing a new generation. [Installation and namespace policy](../future/go-backend-roadmap.md#mission-timeout-policy)

## Scope

### In scope

- Shared Go arithmetic, engine and public Invoke timing, installer validation and restart, and matching Traefik rendering.
- Installer command and render tests, native Go checks, pinned Java drain evidence, and local ingress evidence for both policy directions.
- Operator procedures for correcting a failed preflight or resuming a partial Reconcile.

### Out of scope

- Automatic restoration and cross-JVM publication reconciliation belong to [PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md).
- The in-flight application Restart, automatic restore under the reduced maximum, public status and final integrated walkthrough belong to [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md).
- Java shutdown policy, client API behavior, live generation inspection from the installer, and storage provisioning rules continue under their existing contracts.

## Active Project Guardrails

None recorded in the Cloud design lens. Preserve authored data and diagnostics under the platform instructions. The policy inspector returns timing values only and never reads or prints credentials, application data, or the YAML document.

## Impact and Risk Analysis

- **Time arithmetic.** Go's signed duration can represent a maximum that cannot fit the added 30s. Validate before addition. Keep fractional and compound YAML inputs and compute lossless transport values.
- **Controller convergence.** Kubernetes accepting an IngressRoute does not establish when Traefik is using it. A stale router must have no backend for the new policy. Tie the Invoke route and its backend Service to the same public budget and use a readiness check that binds Go to the preflight pair.
- **Workload lifecycle.** Allow Java to drain while the existing Go process can deliver responses. Apply policy after both old workloads have stopped. An invalid preflight stops before workload scale operations. Failure after shutdown leaves unavailable workloads safe to rerun with the same storage and credentials.
- **Config edits during installation.** The read-only preflight and later pod mount can observe different files if an operator edits at the wrong time. Pass the exact preflight policy to the new Go pod and leave it unready while the mounted startup pair differs. Keep ordinary post-readiness reload semantics.

## Implementation Approach

Use the existing Go build and installed image as the source of timeout calculation and validation. Introduce a config-only operation on `loomspan-cloud` for the temporary installer Pod. Use the mounted YAML with the same YAML parser and policy parsing as startup. Keeping parsing in Go avoids PowerShell duration differences, packaging a host binary, or sending the durable YAML over kubectl.

Keep `-Mode Reconcile` as the restart entry point. Compare the canonical pair from durable config with the intended pair in the existing Go Deployment template. A policy change drains and stops the old workloads. Reconcile with an unchanged pair retains ordinary application behavior and can resume a partially applied installation. Include the pair in the Go pod startup arguments. Carry the public budget into an Invoke-specific Service name and pod selector derived from the exact budget. A lagging Traefik Invoke router keeps targeting its old Service rather than the new Go pods. Use Traefik's native Kubernetes Service load balancing so stale endpoint addresses do not route to a replacement Pod IP. Exclude the exact Invoke POST shape from the ordinary catch-all route to preserve this gate if the Invoke router is temporarily missing.

## Phase 1 — Resolve installed transport budgets in Go

### Changes

- [x] `platform/internal/cloudconfig/config.go` and `decode.go` — put +15s and +30s calculations on `MissionTimeoutPolicy` or a small value derived from it. Reuse one timeout-only decoder from `ReadStartup` and a dedicated inspector reader. Apply independent defaults and the existing positive-unit/equality rules. Bound the maximum to the highest Go duration that still fits +30s. Check before arithmetic and report the maximum key without echoing arbitrary input. Preserve startup validation of the remaining fields.
- [x] `platform/cmd/loomspan-cloud/main.go` and `platform/internal/cloudbackend/startup.go` — expose a config-only `--print-invoke-budgets` command from the production binary. Read `cloudconfig.DefaultPath` and emit a fixed JSON record with canonical default and maximum, engine/public durations in explicit units and the decimal nanoseconds needed to name the Invoke Service. Keep this command independent of the listener, cluster client, Postgres, key and unrelated startup/reloadable fields. Parse the deployed expected startup pair from the workload startup arguments, and have startup compare it before DB initialization. Preserve the retries for invalid/corrected files. Test-friendly direct Go startup can use the mounted policy itself where no external ingress contract is present.
- [x] `platform/internal/cloudbackend/http_policy.go` and `server.go` — select the public Invoke budget from the initialized runtime as the middleware creates context and socket deadlines. Use the default-derived public budget for early signed requests that receive 503 during startup. Retain exact route classification, earlier deadlines and streaming exclusion. Reloaded state always contains the same startup pair.
- [x] `platform/internal/cloudbackend/invocation_rest.go`, `invocation.go`, and `platform/internal/applicationclient/invocation.go` — pass the installed engine budget from the already loaded runtime to `Client.Invoke`. Update every test caller to pass an explicit fixture budget. Keep the deadline around connect/upload/headers/body, keep earlier parent deadlines, and preserve single-attempt and result classification. Leave Validate and Publish transport clocks unchanged.
- [x] `platform/internal/cloudconfig/config_test.go`, `platform/cmd/loomspan-cloud/main_test.go`, `platform/internal/cloudbackend/{startup_test,http_policy_test,invocation_deadline_test}.go`, and `platform/internal/applicationclient/invocation_test.go` — exercise exact budget values, overflow, retention on reload, startup binding, and loopback timing.

### Automated verification

- [x] `go -C platform test ./internal/cloudconfig ./cmd/loomspan-cloud ./internal/applicationclient ./internal/cloudbackend -count=1` passes with default, override, range and independent clock evidence.

### Optional developer checks

None.

## Phase 2 — Apply ingress and restart the installed workloads

### Changes

- [x] `platform/deploy/k3s/manifests/mission-timeout-inspector.yaml` and `install.ps1` — render a temporary management Pod with only the retained claim's `config` subdirectory mounted read-only at the normal path. Use the requested Go image and explicit config-only command. Disable service-account token and mount no application, recovery, Secret, or trace paths. Use a bounded run and cleanup in `finally`. Wait for process completion and read only bounded policy JSON through the existing redirected kubectl path. Treat unsuccessful or invalid output as a preflight error. Return field-specific safe diagnostics from the inspector as appropriate. Validate the returned canonical numeric name/selector components before rendering.
- [x] `platform/deploy/k3s/install.ps1` — after Initialize/Recover establishes the retained config or Reconcile verifies its recorded storage and key, inspect the configured pair. Render and server-side dry-run the exact new ingress before touching workload replicas. Preserve `Prepare` as namespace-only. Validate before removing the temporary Initialize config input where practical.
- [x] `platform/deploy/k3s/manifests/backend.yaml` and `ingress.yaml` — render Go's expected pair, a public-budget pod label, a matching internal `loomspan-invoke-<nanoseconds>` ClusterIP Service, and equal Invoke read/write timeouts. Leave the normal Cloud Service for Publish and ordinary requests. Route Invoke with `nativeLB: true` to the budget-specific Service and exclude exact Invoke POSTs from the ordinary matcher. Create/apply the new service and ingress while Go is stopped. After applying the new configuration, remove only obsolete installer-owned Invoke Services identified by namespace, ownership label, and expected name. The replacement Service gets its ClusterIP before an old service can be removed.
- [x] `platform/deploy/k3s/install.ps1` — when Reconcile detects a changed canonical pair, scale the engine Deployment to zero normally. Wait for its controller to observe the scale and for its selected pods to exit. Then stop Go the same way. Apply the rendered Service and ingress before bringing either Deployment back up with one replica. Keep old policy intact until the old processes stop. Use bounded waits exceeding existing termination grace, and tolerate missing or already-stopped Pods on a retry. Observe controller generation and zero desired/actual replicas before treating an empty selected pod list as proof. If a step fails after shutdown, exit with the named step and leave retries to the normal Reconcile path. For a fresh install, apply ingress before starting the workload Deployments. For an unchanged pair preserve the existing Reconcile behavior of applying the desired resources without an explicit stop. Retain independent graceful drain and 75s Java pod grace.
- [x] `platform/deploy/k3s/installer_test.go` — extend its kubectl double and rendered document assertions to cover production command order, stop/wait, invalid config or dry-run before scale, safe reruns, pair equality, missing/partially stopped Deployments, identical budget rendering and inspector mount scope.
- [x] `platform/deploy/k3s/README.md` — document the durable config edit and Reconcile as the same procedure for either policy direction. Explain planned downtime, startup pair mismatch, storage preservation, matching route deadlines, and correction/retry after partial operations. Update fixed Invoke budget examples to state when the 90s case applies.

### Automated verification

- [x] `go -C platform test ./deploy/k3s -count=1` runs installer order and object contract tests with a local fake kubectl.
- [x] `git diff --check` and PowerShell syntax checks pass.

### Optional developer checks

Actual Longhorn/cert-manager installation observation in an operator-designated environment is supplemental. The disposable fixture and fake installer checks supply the ticket's required executable evidence.

## Phase 3 — Prove policy changes through local ingress

### Changes

- [x] `platform/deploy/k3s/phase1-acceptance/verify.py` and `verify.ps1` — parameterize durable YAML policy, rendered backend/Invoke Service and expected Traefik read/write duration. Keep the default Phase 1 walkthrough at the documented 60s maximum. Add an opt-in timeout rollout scenario sharing the same fixture node, cached images and current pinned Java/JAR provenance. Use the production manifest render inputs and scope every kubectl command to the disposable node. Exercise stopping both Deployments and applying ingress before bringing them up. Keep matching fixture workload policy independent of static test timing expectations.
- [x] `verify.py` — use two signed private namespaces and the existing `echo` slow path. Start at default 15s/maximum 60s and save a 50s override. Edit to 40s/90s while serving and prove live budget and behavior stay old until installation restart. Verify a new Go and JVM identity, new public budget 120s and successful slow Invoke from a generation prepared after restart. Decrease to 15s/25s while retaining the saved 50s override, restart again, and verify the 55s live route, preserved saved 50s, and publication capped to 25s from an authenticated Java snapshot. Prove slow Invoke times out at the lower policy. Explicitly publish newly staged revisions after restarting the empty Java process in this ticket's fixture. Preserve the durable file, Postgres and scoped prefixes throughout.
- [x] `platform/deploy/k3s/phase1-acceptance/README.md` — add the opt-in command and evidence fields for the route, startup edit, newly applied pair, fresh pod/JVM identity, caps and Invoke results. Mark automatic restore and application-generation Restart evidence for the Phase 2 closeout.
- [x] Verify Java shutdown independently with the pinned `FrameworkExecutionLifecycleTest`, `FrameworkShutdownIntegrationTest` and `LoomspanSessionPropertiesTest`. Check the actual K3s profile binds 60s with 75s grace independent of all example maximums. Keep engine source unchanged for this ticket.

### Automated verification

- [x] Run the opt-in timeout rollout using `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -MissionTimeoutRollout` from `platform/` using the verified PR 2.2.4 pinned Java fixture.
- [x] Run the broad native Go suite with disposable PostgreSQL and pinned Java. Run the targeted offline Framework shutdown tests using its verified local reactor.

### Optional developer checks

None beyond the external installation observation listed above.

## Test Strategy

Use table tests for arithmetic and explicit durations, local HTTP/TLS tests for earlier deadlines and loss handling, the production PowerShell entry point against fake kubectl for ordering and side-effect boundaries, and disposable K3s for live router and real Java timing. Record skipped or deferred checks with their receiving ticket and exact command.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Live file edits preserve installed behavior until restart | `startupLoop.run`, expected policy in Deployment | Startup retention and corrected-file test, before/after signed ingress reads and Invokes |
| Increase and decrease through ingress, including below a saved override | `InvokeBudgets`, config inspector, installer ordinary shutdown and budget-specific Service, generation resolution | Fake kubectl order, signed settings and Invoke in disposable K3s, active timeout snapshot, preserved DB override, live read/write budget assertions |
| Fixed independent 60s drain | Java K3s `application-k3s.properties`, Engine Deployment grace, ordinary scale-to-zero | Pinned lifecycle and property suites, installer assertions and real workload replacement |
| Both private namespaces use the existing 33s echo fixture | Parameterized ingress runner and milestone classes | Different outcomes under default/override and after policy changes, with same JVM during each deployment. In-flight application Restart and automatic restore transfer to PR 2.2.12. |

## Risks and Rollback/Recovery

A failed preflight leaves both running workloads in place. After shutdown, correct the configuration or deployment prerequisite and rerun Reconcile against the same storage and Secrets. Stop both workloads again if necessary to keep the normal deadline and drain behavior. Do not repair a policy mismatch by editing the generated Service, IngressRoute, or Deployment independently. To return to a previous policy, restore the earlier YAML startup pair and rerun Reconcile with the intended images.

## References

- [Go mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy)
- [Planned Java shutdown](../future/java-execution-engine-roadmap.md#planned-engine-shutdown)
- [Engine request and response clocks](../future/execution-engine-api.md#validate-and-publish-responses)
- [PR 2.2.4 pinned build handoff](../implementation/PR-2.2.4-select-mission-timeouts.md)
- [Recovery and restoration](../tickets/PR-2.2.9-recover-intended-publications.md)
- [Phase 2 deployed closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)

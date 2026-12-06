# PR 2.5.3 Full Cloud Initialize deployment plan

## Overview

Complete the Go installer’s Initialize command. Select both release images before contacting Kubernetes, reuse the validated bootstrap, deploy the existing Full Cloud manifests, and print the Console URL only after both requested Deployments reach Ready. [Ticket](../tickets/PR-2.5.3-initialize-ready-deployments.md) · [Research](../research/PR-2.5.3-initialize-ready-deployments.md)

## Current State

The branch is based on `a24da06`, with the PR 2.5.3 research document as the only working-tree input. In `platform/deploy/k3s/cli.go`, `run` discards `initializedStorage` and exits when `initialize` succeeds. `initializePreflight` freshly inspects the cluster and validates both namespaces, engine policy, input Secrets, and Certificate admission. `bootstrapRun.finish` records durable state before returning, including separate storage identities and the trace-only projection. [CLI dispatch](../../../platform/deploy/k3s/cli.go) · [Initialize](../../../platform/deploy/k3s/initialize.go) · [Bootstrap state](../../../platform/deploy/k3s/bootstrap_state.go)

The PowerShell operator procedure reads the mounted policy from an inspector Pod, validates the ingress through server dry-run, and renders identity, policies, Services, Deployments, and retention from checked-in manifests. The Go code already embeds those manifests. The backend uses `/readyz`; the engine readiness script checks its authenticated loopback Console snapshot. [PowerShell installer](../../../platform/deploy/k3s/install.ps1) · [Mounted-policy inspector](../../../platform/deploy/k3s/manifests/mission-timeout-inspector.yaml) · [Backend Deployment](../../../platform/deploy/k3s/manifests/backend.yaml) · [Engine Deployment](../../../platform/deploy/k3s/manifests/engine.yaml)

## Desired End State

An operator can run Initialize against an explicitly selected, prepared cluster. It validates both image selections up front and rechecks prerequisites on every run. Storage and credentials complete before workload deployment. Initialize returns success and prints the HTTPS Console URL once the backend and engine are both Ready at the revisions submitted during this invocation. A pending deployment produces a nonzero exit and a named diagnostic. Applied resources and the completed storage record survive the timeout.

One ingress on the supplied public hostname serves browser, REST, and MCP through Go, with shared authorization and the current route budgets. The engine's authenticated snapshot is a valid readiness signal with zero publications. The engine stays internal, uses its trace-only claim, and accepts API traffic only from the designated backend pods. Restore status and application sign-in retain their existing verification owners. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Placement and routing](../future/roadmap.md#starting-point-for-placement-and-routing) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Scope

### In scope

- Initialize default and override image selection, mounted timeout-policy inspection, runtime manifest application, and bounded requested-revision readiness.
- Reusable image selection and deployment helpers for Reconcile and Recover, with Initialize as their only new caller in this ticket.
- Fixture coverage of the operator command, existing bootstrap behavior, runtime isolation and routing, and the checkout runbook.

### Out of scope

- PR 2.5.4 owns compatible updates, stopping workloads for a changed timeout policy, removal of obsolete budget-keyed Services, and the Reconcile retry contract. PR 2.5.5 owns cluster recovery and its operator result. [Reconcile](../tickets/PR-2.5.4-reconcile-requested-revisions.md) · [Recover](../tickets/PR-2.5.5-recover-cluster.md)
- PR 2.5.7 produces image indexes, PR 2.5.8 packages the corresponding installer binaries and manifests, PR 2.5.11 owns packaged lifecycle and actual candidate deployment on disposable K3s, and PR 2.5.19 verifies published defaults. Preserve the PowerShell lifecycle until its cutover gate. [Image build](../tickets/PR-2.5.7-build-multiarch-images.md) · [Installer bundles](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Phase 5](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Active Project Guardrails

No active project-specific entries in the Design Lens. Apply the repository instructions on the Full Cloud interface contract, prompt and data fidelity, and breaking changes during pre-release development. [Design Lens](../design-lens.md) · [Platform agent instructions](../../../platform/AGENTS.md)

## Impact and Risk Analysis

- An accepted Deployment or a current Availability condition alone does not establish Ready at the requested revision. Capture UID, generation, and admitted workload spec. Require current-generation counters that exclude old Ready replicas, and confirm both requested Deployments in the success pass.
- Ingress, the budget-keyed Invoke Service, the backend selector, and the backend startup args must agree with the policy in durable storage. The initial local YAML file may differ from the mounted file after a retry. Inspect the mounted policy using the selected backend executable before applying runtime resources.
- Applying a partially validated template can expose a wrong path, engine listener, or mount. Reuse the maintained resource graph and gate dependent apply on admission results for managed fields, including engine network isolation and product Deployment templates. Reject a changed live timeout configuration on an existing backend through Initialize before changing runtime routing. PR 2.5.4 implements the coordinated timeout transition.
- Durable/bootstrap resources must survive inspector, apply, and rollout failures. Only delete the temporary policy inspector by its recorded UID. A readiness failure must never trigger rollback, scaling, or storage cleanup.
- Keep image defaults tied to the built artifact and independent from administration host architecture. An unbundled binary needs both explicit overrides. A supplied override changes only its own workload.

## Implementation Approach

Keep the initial storage transaction in `initialize.go`. The CLI resolves a backend/engine image pair before entering that transaction, uses the selected backend throughout bootstrap, and calls a shared deployment path only after successful bootstrap. Keep the two linker-provided default strings at `platform/cmd/loomspan-installer/main.go`, passed explicitly to the CLI through `k3s.Run` and the internal testable dispatcher. This gives PR 2.5.8 one build-time input for each digest and exercises the same startup path in tests. Avoid a checkout-relative file, architecture-dependent reference, or mutable tag default.

Render the existing manifests and reuse the same field manager. Use the backend's existing read-only config-inspection command in a short-lived management Pod. A single readiness helper observes both named Deployments under one fixed deadline. Tracking the admitted objects and reading structured status makes the success condition precise while keeping `kubectl` as the only cluster client. The primary Readiness gate is Kubernetes, with the existing product probes acting at the workload boundary.

## Phase 1 — Resolve release images and preserve bootstrap behavior

### Changes

- [x] `platform/cmd/loomspan-installer/main.go` — add link-time string variables `main.defaultBackendImage` and `main.defaultEngineImage`, empty for a plain checkout build. Pass them as a named pair to `k3s.Run`. PR 2.5.8 builds both packages with the identical values.
- [x] `platform/deploy/k3s/cli.go` and `platform/deploy/k3s/initialize.go` — register `--engine-image` beside `--backend-image`. Resolve each override independently, falling back to its supplied build default when the flag is absent. Treat a present empty override as invalid. Require active defaults to carry a complete `@sha256:` digest. Apply existing safe image-reference argument rules to nonempty overrides and preserve registry ports and digests. Mention the relevant flag when a checkout binary has no value. Keep help, Check, and Prepare independent of image resolution. Finish options validation before storage access or prompting.
- [x] Keep the backend selection used by `makeBootstrapInputs`, each bootstrap Job, and keepalive consistent with the backend selected for the workload. Interruption retries with the same effective inputs keep the original identities. The completed state and prerequisite checks remain the handoff to the deploy stage. Preserve the failure path when Check was skipped or has become stale.
- [x] `platform/deploy/k3s/cli_test.go` and `initialize_test.go` — update real CLI call sites and initialize fixture options. Retain bootstrap state and credential assertions. Switch successful full CLI paths to the new workload success expectation after phase 3.

### Automated verification

- [x] The related installer suite covers invalid options before cluster access, both default and override paths, and skipped or stale Check. The image test exercises the native linked binary with the default pair. [Testing results](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification)

### Optional developer checks

- [ ] PR 2.5.8 repeats this default/override exercise in both unpacked bundles, using candidate index identities from PR 2.5.7.

## Phase 2 — Apply the mounted-policy runtime graph

### Changes

- [x] `platform/deploy/k3s/deploy.go` — inspect current settings using the existing `mission-timeout-inspector.yaml` with a fresh valid name and the selected backend image. Use `kube.writeObject` for create, verify the admitted Pod's managed config-only read-only mount, command and security fields, and record its UID. Poll that UID for a terminal phase with a bounded wait, request at most 1024 bytes from the inspector container on success, and clean up only that original Pod on every reachable path. Share the UID-precondition DeleteOptions implementation with `cleanupSeed` where practical. Use a short bounded cleanup context if the caller is canceled. Surface cleanup failures explicitly.
- [x] `platform/deploy/k3s/deploy.go` — decode the single budget JSON object emitted by `printInvokeBudgets` in `platform/cmd/loomspan-cloud/main.go`. Require canonical positive durations and decimal nanoseconds, coherent engine/public budgets using `cloudconfig.MissionTimeoutPolicy`, and exact equality of the public nanoseconds and duration. Use the greater of the public budget and 210 seconds for MCP. On inspection failure, name the Pod or relevant config settings without dumping arbitrary inspector output. Runtime settings still come from the mounted volume. [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy)
- [x] Generalize `renderBootstrap` in `bootstrap_objects.go` to reflect its shared manifest ownership and update its existing callers. Render the policy-dependent resources from `ingress.yaml`, `invoke-service.yaml`, and `backend.yaml`. Render `identity.yaml`, `engine-network-policy.yaml`, `engine.yaml`, and `retention.yaml` with their precise substitutions. Preserve existing TLS/Secret references, optional CA item and password key mapping, internal retention Service and CronJob, workload readiness probes, and distinct storage mounts. Keep the bootstrap-owned egress policy pinned and confirm the maintained engine boundary as deployment begins.
- [x] If a backend already has a different installed timeout argument pair, report the need for Reconcile before changing ingress or runtime workload state. A retry of matching bootstrap and runtime inputs can finish an interrupted first installation. Share the policy/render/apply path as ordinary functions so future Reconcile can perform its existing transition sequence before using them.
- [x] Dry-run the rendered IngressRoute server-side and check its managed fields before runtime writes. Apply identity and the engine ingress policy, the backend and retention Services and budget-keyed Invoke Service, then ingress, both Deployments, and the retention CronJob using server-side apply with `loomspan-installer`. Validate the live apply response before relying on it. Compare managed fields and the semantics of sensitive defaults that absence alone would miss, including additional containers or mount paths, pod entrypoints and engine network policy ingress. Accept Kubernetes defaults that preserve the specified graph. Use Kubernetes errors identifying the resource without echoing request bodies. [IngressRoute](../../../platform/deploy/k3s/manifests/ingress.yaml) · [Engine ingress policy](../../../platform/deploy/k3s/manifests/engine-network-policy.yaml)
- [x] `platform/deploy/k3s/deployment_fixture_test.go`, `deployment_test.go` and `installer_test.go` — extend the existing fake kubectl for the inspector lifecycle, dry-run IngressRoute and distinct product resources, recording their returned identities and submitted content. Confirm mounted budgets govern routes even when the seed differs. Check boundary policy, mounts, credential references and retention from the Go path.

### Automated verification

- [x] The final targeted suite in the [testing results](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification) proves coherent applied manifests and confirms that invalid settings or resource admission failure prevents dependent writes.
- [x] The related backend and storage command in the [testing results](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification) exercises the real policy and readiness paths.

### Optional developer checks

- [ ] Observe real admission, routing and mounted config on disposable K3s in PR 2.5.11.

## Phase 3 — Gate the success URL on both requested revisions

### Changes

- [x] `platform/deploy/k3s/rollout.go` — capture named backend and engine identities from the admitted Deployments. Require a live UID, positive generation, matching managed template and expected replica count. Read both under one context-aware readiness deadline. For each, require exact UID/generation and the same admitted spec as at apply, observed generation equal to requested generation, and total, updated, ready and available replica counts each equal to the requested `spec.replicas` of one. Treat stale observation or inconsistent counts as pending. A changed identity or spec fails with a named diagnostic. Return success only once both match in the same polling pass. This rejects an old Ready replica paired with a new unready replica even if aggregate Availability is True. Keep the healthy no-op reader usable for PR 2.5.4.
- [x] `platform/deploy/k3s/cli.go` — introduce a positive Go duration `--rollout-timeout` for the readiness phase, defaulting to five minutes. Call the deployment path only after successful bootstrap. On timeout report each still-pending deployment by namespace and name. Print the installation result and configured `https://` origin only after success. Help should say Initialize deploys Full Cloud and waits for both workloads. Do not conflate a Ready engine with per-application publication status.
- [x] `platform/deploy/k3s/deployment_test.go`, `initialize_test.go`, and the fake kubectl handlers — cover each requested Deployment held independently, then released; an elapsed readiness deadline; and a mismatched UID/spec or stale revision. Preserve the recorded storage and credentials on failure. Validate the exact origin at success and withhold that origin during the failure path. Preserve the bootstrap-only assurances at their existing fixture or bootstrap function boundary.
- [x] `platform/deploy/k3s/README.md` — update the Go checkout Initialize example with both overrides, explain packaged defaults and hostname, timeout and retry behavior, and distinguish application sign-in from cluster readiness. Keep the existing live operator rehearsal paths through PR 2.5.11. Add the result and any deferred witness with its cause and receiving ticket to the testing plan.

### Automated verification

- [x] The final targeted suite in the [testing results](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification) proves the withheld/released and timeout cases. The image selection test covers linked defaults and overrides.
- [x] Ran related Go and PowerShell fixtures, Initialize help, Linux amd64 and arm64 builds, and the broad Go suite. [Testing results](PR-2.5.3-initialize-ready-deployments-testing.md#implementation-verification)

### Optional developer checks

- [ ] PR 2.5.11 owns the actual local registry image pull and identity observation, certificate and Pod admission, Linux and WSL2 lifecycle runs, and two-node storage probe. PR 2.5.19 owns the released GHCR pulls and uses both default indexes.

## Implementation Notes

Implementation keeps the mounted-policy inspector's admitted Pod identity through log retrieval and cleans it up with the UID precondition. The retention manifest leaves its writable data mount at Kubernetes' default so the API can omit the false `readOnly` field without a false mismatch. The live workload checks compare the effective mount and claim access with the maintained manifests.

The installer dry-runs the engine ingress policy, internal Services and IngressRoute before live runtime writes so a compatible retry can reject changed admission while preserving active routing. Each readiness pass tracks its own unconfirmed deployments so a read that reaches the deadline identifies the affected resource.

## Test Strategy

Use the existing subprocess kubectl fixture for real Go installer parsing, rendering, transfer and result gates. Validate policy parsing and the readiness predicate with controlled data where subprocess setup adds no evidence. Use the backend's real policy/readiness coverage and a linked binary run with the existing fake kubectl to verify the release default path. Verify synthetic override references from a reachable disposable loopback listener without requiring image pulls. The separate disposable K3s rehearsal proves runtime image retrieval and actual Pod status. [Testing plan](PR-2.5.3-initialize-ready-deployments-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Stale or skipped Check still detects a missing prerequisite | `run` enters `initializePreflight` on each Initialize before runtime or storage writes | `TestGoInstallerInitializePreflight` asserts diagnostic, no prompt and no mutation in both cases |
| Each held rollout gates success, release gives the URL, elapsed wait retains state | `rollout.go` uses both applied identities, current generations and equal requested replica counts under one deadline; `cli.go` emits only the successful URL | `TestGoInstallerInitializeRequestedReadiness` and `TestGoInstallerInitializeRolloutTimeout` hold either deployment, release before timeout, and verify named failure and unchanged durable identities |
| Normal default selection and local-registry overrides choose the intended pair | `main.go` passes linked defaults; `cli.go` resolves each override; manifest graph uses selected backend and engine images | `TestGoInstallerInitializeImageSelection` runs the fixture with both defaults and with loopback override references, confirms exact Deployment image refs and backend companion images; package test covers linker handoff |

## Risks and Rollback/Recovery

If prerequisites, mounted policy, Secret projections, admission or readiness fail, the result identifies the affected resource. Completed bootstrap identities, applied workloads and data remain in place. Retry first installation with matching inputs after fixing the cause. PR 2.5.4 supplies the compatible Reconcile path, including a changed timeout policy or image update. A conflicting storage identity remains a storage recovery decision. Because there are no supported external consumers of the interim CLI, replace the bootstrap-only command result and argument requirements directly.

## References

- [Ticket](../tickets/PR-2.5.3-initialize-ready-deployments.md)
- [Research](../research/PR-2.5.3-initialize-ready-deployments.md)
- [Testing plan](PR-2.5.3-initialize-ready-deployments-testing.md)
- [K3s runbook](../../../platform/deploy/k3s/README.md)
- [Phase 5 completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

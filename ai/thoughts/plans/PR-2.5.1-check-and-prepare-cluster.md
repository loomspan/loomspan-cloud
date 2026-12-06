# K3s cluster check and namespace preparation implementation plan

## Overview

- Ticket [PR 2.5.1](../tickets/PR-2.5.1-check-and-prepare-cluster.md)
- Research [Cluster prerequisites and namespace ownership](../research/PR-2.5.1-check-and-prepare-cluster.md)
- An operator can inspect a fresh, explicitly selected cluster and then create the two namespaces for installation.

## Current State

The PowerShell installer applies `manifests/namespaces.yaml` using server-side apply with `loomspan-installer` as its field manager. It runs `Assert-ClusterProfile` and `Assert-CertificateIssuer` inside the later lifecycle operations. Its fake kubectl captures context, arguments and stdin, and models absence and Forbidden results. It currently seeds input Secrets and the engine namespace, and the fake apply handler does not persist namespaces. [PowerShell installer](../../../platform/deploy/k3s/install.ps1) · [Installer tests](../../../platform/deploy/k3s/installer_test.go)

## Desired End State

`loomspan-installer check --context CONTEXT --cluster-issuer ISSUER` prints the selected context before inspecting resources, reports each prerequisite with its evidence or unresolved reason, and performs zero cluster writes. The result is successful when the named API checks are verified, with live validation and operator-provisioned inputs explicitly identified in the report. `loomspan-installer prepare --context CONTEXT` applies only the two namespaces and reports success after kubectl completes. Operators can supply Secrets and safely repeat Prepare. [Phase 5 installer contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Scope

### In scope

- Go command dispatch, explicit kubectl context, cluster-profile reads and namespace-only preparation.
- A source-checkout usage preview and fixture tests exercising the CLI argument and kubectl process boundaries.

### Out of scope

- Installation credentials, storage and workload changes, which [PR 2.5.2](../tickets/PR-2.5.2-initialize-storage-and-credentials.md) and [PR 2.5.3](../tickets/PR-2.5.3-initialize-ready-deployments.md) own.
- Installer packaging and release version output ([PR 2.5.8](../tickets/PR-2.5.8-bundle-linux-installers.md)), Linux and WSL2 lifecycle rehearsals, live storage probes, final runbooks, and PowerShell retirement ([PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md)).
- Provisioning the underlying cluster, ingress and PostgreSQL inputs, or the Supabase project. Phase 5 places these commands in the operator's installation lifecycle. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) governs application capabilities exposed through REST, the browser and MCP. [Phase 5 installer scope](../phases/go-backend-phase-5-console-cutover-and-distribution.md#full-cloud-installer-work-in-loomspan-cloud)

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). Apply [platform repository instructions](../../../platform/AGENTS.md) and the developer's authorization for direct source changes during the local ticket sequence. [PR 2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md) owns the staged retirement of the existing entry point.

## Impact and Risk Analysis

- A missing cluster component, a forbidden read and an inherently live verification each require different operator action. Report them independently. Checking one component still yields findings about the others when available.
- Treat context selection as mandatory on both commands and preserve the kubeconfig inherited from the operator environment. Execute kubectl directly with an argument vector and no shell. Keep command results scoped to the queried resources and publish concise diagnoses rather than resource payloads.
- Use the existing shared namespace manifest and field manager. Server-side apply can partially succeed. Report conflicts and process failures, and allow a retry after correction. Applying only this manifest keeps Secrets and unowned namespace settings outside the mutation payload.

## Implementation Approach

Add a thin `platform/cmd/loomspan-installer/main.go` entry point and place installer code in `platform/deploy/k3s`, beside the manifests and its existing kubectl fixtures. The entry point supplies a cancellation context and standard streams to `k3s.Run`. Use subcommand-local `flag.FlagSet` parsing, a shared kubectl process runner and operation-specific methods. Use Go's standard library for the command and reads. Reuse the existing kubeconfig, authentication and kubectl installation on Linux and WSL2.

## Phase 1 — Inspect the prerequisites

### Changes

- [x] `platform/cmd/loomspan-installer/main.go` and `platform/deploy/k3s/cli.go` — expose `check` and `prepare`, help, and errors for unknown commands, stray positional arguments and missing context. Require `--cluster-issuer` for `check`, validating a Kubernetes object name before spawning kubectl. Do not consult the kubeconfig's active context to supply a default. Print the selected context before the first kubectl call on valid invocations. Use a nonzero exit for invocation errors, blocking prerequisites and failed Prepare.
- [x] `platform/deploy/k3s/kubectl.go` — invoke kubectl with the explicit `--context` for every call and a bounded request timeout. Use named `get` with JSON and `--ignore-not-found` for check. Isolate namespaced resources with `-n`. Empty output on success represents an absent object. Command errors and invalid JSON represent unsuccessful inspection. Report the affected resource and diagnostic (such as Forbidden or kubectl missing) without emitting object bodies.
- [x] `platform/deploy/k3s/check.go` — build current, independent API observations that Initialize can reuse on each call in PR 2.5.2. Inspect the following named resources and express each finding with the component, reason and status.

| Prerequisite | Evidence required |
| --- | --- |
| Traefik deployment | `kube-system/traefik` has exactly one `traefik` container with stable version tag at least 3.8.0, a positive available replica count, a configured `websecure` address, an enabled Kubernetes CRD provider, and no inherited `websecure` middleware. |
| Traefik route timeouts | `ingressroutes.traefik.io` CRD serves `v1alpha1` with schema properties `spec.routes[].respondingTimeouts.readTimeout` and `writeTimeout`. |
| Longhorn CSI registration and Volume API | Named `driver.longhorn.io` CSIDriver and `volumes.longhorn.io` CRD exist. |
| Longhorn manager | `longhorn-system/longhorn-manager` has exactly one named manager container, stable version tag at least 1.13.0, and a positive ready count. |
| cert-manager Certificate API | `certificates.cert-manager.io` CRD serves `v1`. |
| cert-manager installation issuer | The designated ClusterIssuer has `Ready=True`. When supplied, the condition's observed generation matches the issuer generation. |

- [x] Compare numeric image version components using the existing version-tag contract, including the optional `v` prefix and a digest appended to a stable tag. For a missing resource or a successfully inspected object that lacks the required capability, report `missing`, including the specific failure. Use `verified` for the required API evidence and `unverified` for an inspection error. Missing requirements and inspection failures both block a clean check. Report all checks that can be attempted before returning a failure. [Existing profile and issuer checks](../../../platform/deploy/k3s/install.ps1) · [Runbook requirements](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites)
- [x] Report the cross-node RWX lock and atomic rename test as `unverified` and requiring a live two-node probe. Also disclose the limits of API inspection for end-to-end ingress, node NFS/encryption, CSI mounts, network-policy enforcement and issuance capabilities. These manual or live observations alone do not cause a failure. Identify the ingress TLS and database Secrets as operator-provisioned after Prepare, with no reads of install namespaces, Secrets or share-manager Pods in `check`.

### Automated verification

- [x] From `platform`, run `go test ./deploy/k3s -run '^TestGoInstaller(Check|Arguments)' -count=1`. Require exact context and named read-only fixture events on all executed check paths and distinct diagnostics as specified above.

### Optional developer checks

- PR 2.5.11 owns configured Linux and WSL2 checks and the two-node storage probe. [Two-node lock and visibility procedure](../../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking)

## Phase 2 — Prepare namespaces and document the handoff

### Changes

- [x] `platform/deploy/k3s/prepare.go` — embed the existing `manifests/namespaces.yaml` once and submit its bytes on stdin to `kubectl apply --server-side --field-manager=loomspan-installer -f - -o json`. Preserve the manifest's Pod Security Admission enforce level `restricted` for `loomspan-engine` and confirm that value in the apply response. Leave `--force-conflicts` out of the apply. Return an error when kubectl fails, reports a namespace being deleted, or returns an engine namespace without the required label. Keep the command free of installation input, profile, storage or workload calls. [Namespace manifest](../../../platform/deploy/k3s/manifests/namespaces.yaml)
- [x] `platform/deploy/k3s/installer_test.go` — reuse fake kubectl and extend its namespace apply behavior to model new namespaces and declared-label updates while preserving fixture Secrets and other namespace metadata. `platform/deploy/k3s/cli_test.go` exercises fresh check and failed checks, successful check after preparation, namespace-only application, repeat Prepare after operator input provisioning and a failed apply.
- [x] `platform/deploy/k3s/README.md` — add a short source-checkout usage preview for the two Go commands, with explicit context and issuer options, status meanings, read-only limitations and the point at which the operator creates the inputs. Link to existing locking and first-install instructions. PR 2.5.11 owns switching the lifecycle and packaging documentation to the new installer after rehearsal.

### Automated verification

- [x] From `platform`, run `go test ./deploy/k3s ./cmd/loomspan-installer -count=1`, `go run ./cmd/loomspan-installer --help`, and `go test ./...`. The installer checks passed. The [testing plan](PR-2.5.1-check-and-prepare-cluster-testing.md#implementation-verification) records the full suite and platform build environment blockers.

### Optional developer checks

- PR 2.5.11 owns verification that real Kubernetes admission and server-side field ownership preserve restricted Pod Security settings and operator-managed namespace metadata across repeat Prepare.

## Test Strategy

Exercise the Go command handler using the local fake kubectl executable, with a sentinel kubeconfig and a complete verb, argument and manifest event trace. Test full report output and fixture state after failures and retries. Use focused typed-data mutations to cover profile rules independently of input provisioning. Run the existing PowerShell installer suite because the two test groups reuse the fixture process. [Testing plan](PR-2.5.1-check-and-prepare-cluster-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Fresh and missing-prerequisite checks classify results with zero writes. | `check.go` plus the named JSON read boundary in `kubectl.go`. | Fixture without install namespaces or Secrets. Assert both success and failure report the explicit context, specific status rows, exclusively named reads, no manifest stdin and unchanged fixture state. |
| Prepare permits operator inputs and repeating it preserves inputs and engine security. | `prepare.go` applies the shared namespace manifest and its `restricted` label through the existing field manager. | Fixture applies only the two Namespace objects, adds TLS and PostgreSQL fixtures as an operator, then checks that repeated Prepare preserves those inputs, `restricted`, and other engine Pod Security settings. |

## Risks and Rollback/Recovery

Fix Kubernetes conflicts or access failures, then rerun Prepare against the same context. The first apply can leave a subset of the namespaces in place if a later request fails; repeatability is the recovery path. The fixture establishes the submitted server-side apply intent. Real admission, field ownership and storage behavior remain part of PR 2.5.11. No remote operations are needed for this ticket.

## References

- [Ticket](../tickets/PR-2.5.1-check-and-prepare-cluster.md) · [Research](../research/PR-2.5.1-check-and-prepare-cluster.md) · [Go configuration contract](../future/go-backend-roadmap.md#go-backend-configuration)
- [K3s prerequisite runbook](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) · [Operator input procedure](../../../docs/runbook-k3s.md#2-prepare-the-namespaces-and-inputs)
- [Initialize handoff](../tickets/PR-2.5.2-initialize-storage-and-credentials.md) · [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Public-path verification](../tickets/PR-2.5.19-verify-public-beta.md)

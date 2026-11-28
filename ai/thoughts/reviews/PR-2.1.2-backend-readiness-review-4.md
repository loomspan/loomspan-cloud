# PR 2.1.2 Code Review — Cycle 4

## Scope and Repository State

Reviewed the ticket-scoped worktree against local baseline `502af6f4511b87940bc6c3f9860b99c1a14c1476`. There were no staged changes. The tracked changes cover the Cloud command, runtime composition and dependencies, and the PR 2.1.3 handoff. The review included untracked Go production and test files, versioned SQL, installer and manifests, example configuration, and implementation and verification artifacts. The three earlier review artifacts were excluded from this review.

Traced the Cloud binary through listener binding, configuration validation, Postgres connection and Goose, ready-state publication, reload and shutdown. Traced the installer from explicit kubectl context and input validation through the retained volume, trace projection, workload scoping, and HTTPS route rendering. Checked the changed deployment assumptions against the applicable Traefik and Longhorn specifications and implementation.

## Findings

No remaining actionable findings.

## Findings Resolved in This Context

### [P2] Keep Longhorn share-manager Pod bodies out of logs and evidence

- Location: `loomspan-console/deploy/k3s/README.md:24` and `ai/thoughts/implementation/PR-2.1.2-backend-readiness.md:54`.
- Scenario: Operators initialize encrypted RWX storage on a cluster that captures Pod creation bodies in API audit, or export the share-manager Pod spec while collecting evidence for direct NFS denial.
- Impact: Longhorn 1.13 inserts the saved volume passphrase as an inline environment value in the share-manager Pod spec. A body-level audit event or a complete Pod dump can persist that value outside the Secret.
- Evidence: The Longhorn controller reads the node-publish Secret during share-manager Pod creation and inserts its value in the Pod object. Kubernetes audit at `Request` or `RequestResponse` includes the creation request body. [Longhorn Secret lookup](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go#L1229-L1254) · [Longhorn Pod construction](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go#L1466-L1476) · [Kubernetes audit policy](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/#audit-policy)
- Fix: Document trusted storage access, metadata-only audit capture where enabled, and selected-field evidence. Give the operator a JSONPath command for the share-manager Pod IP needed by the direct NFS test. Carry the prerequisite into the implementation handoff. No installer, workload, or cluster configuration was changed.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| 1. Encrypted first install and unattended preservation | `install.ps1`, retained Longhorn StorageClass and claims, immutable Secret and storage identity | Installer fixture verifies context, initialization order, closed-stdin reuse, retained identities and fail-closed drift. Actual encryption, hidden prompt and marker retention need the designated cluster. | Implemented, live evidence pending |
| 2. Credential-free example and full configuration shape | `cloud.example.yaml`, `cloudconfig.ReadStartup` | Production parser loads the exact example and checks explicit zero and inheritance. | Implemented |
| 3. Namespace and quota validation without a DB | `ValidApplicationNamespace`, `decodeOverrides`, immutable quota snapshot | Boundary and override isolation tests cover valid future namespaces, duplicate and malformed entries, zero, and the literal key. | Implemented |
| 4. Invalid issuer and offline HTTPS recovery | `decodeStartup`, `startupLoop.prepare`, no issuer client in the startup path | Same-listener test observes malformed and HTTP issuer rejection and progression with a valid offline HTTPS issuer. Native fixture also starts with an offline HTTPS issuer reference. | Implemented locally, deployed confirmation pending |
| 5. Publish and Invoke budgets and body forwarding | Production Go response policy and Traefik IngressRoute | Go tests prove context and socket deadlines and stream flushing. Installer tests inspect the exact route rules and timeouts. Actual HTTPS timing and body forwarding await the fixture. | Implemented, live evidence pending |
| 6. Cross-node file locks | One backing Longhorn volume and static NFSv4.1 trace projection, lock procedure using actual node placements | Local tests verify projection and mount options. The designated two-node contention and release sequence remains required evidence. | Implemented topology, live evidence pending |
| 7. K3s service and persistent pod replacement | One `Recreate` replica, readiness probe, ClusterIP, HTTPS ingress, scoped durable directories | Installer tests verify manifests. Cached Linux image serves readiness and the bootstrap preserves bytes locally. HTTPS reachability, actual mount and replacement-pod persistence await authorized deployment and the management Secret. | Implemented, live evidence pending |
| 8. Bad configuration and offline Postgres recovery in the same process | Startup validation polling and capped retry, followed by migration before the ready state | Loopback lifecycle tests and the real local Postgres gate prove the same listener can recover. The designated pod UID/container check remains pending. | Implemented locally, live evidence pending |
| 9. Atomic reload and restart-only startup settings | Distinct startup and reload readers, atomic runtime snapshot | Tests observe multiple settings switching together, previous global values on failure, skip and recovery, override removal, and re-reading the changed issuer via startup. | Implemented |
| 10. Locked Goose and actual persistence boundaries | Embedded baseline and Goose session locker, installer RBAC and durable mount/Secret scopes | Native PostgreSQL verifies contention, once-only SQL, restart, migration failure and TLS. Manifest and bootstrap controls verify expected scopes. Actual mounts, atomic rename and scoped access remain pending. | Implemented, live mount evidence pending |

## Active Project Guardrails

- The backend roadmap, ticket, and linked API, namespace, and storage contracts control this change. The design lens records no additional guardrails.
- Standalone Console and shared proxy behavior remain covered by the module suite. The operational instructions address known credentials in the Kubernetes storage layer without changing how Console handles recorded content.
- Install verification used synthetic input and isolated local processes. The live handoff records prerequisites without credential values or unobserved cluster conclusions.

## Open Questions and Assumptions

- The developer authorized local verification and deferred live checks until designation of a non-production K3s context, dedicated ingress hostname and interruptible Postgres fixture. The documented PR 2.1.3 handoff covers checks that need its required management client TLS Secret.

## Verification Results

Commands targeting the Go module ran from `loomspan-console/` with Go 1.26.5.

- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s`. Covers the production command/readiness path, parser, request deadlines, and installer path with a fake kubectl that cannot access a cluster.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig`. Used native MSYS2 gcc on PATH and `CGO_ENABLED=1`.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v`. Used a disposable loopback-only container from cached `postgres:17-alpine` with `--pull=never`. All four native subtests passed, including TLS verification. The fixture and temporary password file were removed. An initial setup attempt using the uncached `postgres:17` tag stopped before running a test.
- PASS — `go run ./internal/buildtool verify`, then `go test ./...` in the native Windows ACL environment. Node 24.18.0 and npm 12.0.2 ran the asset pipeline, TypeScript checks and all 612 Vitest cases. The frontend lockfile is outside this ticket's diff.
- PASS — `go run ./internal/buildtool build-cloud`, `go run ./internal/buildtool framework-inputs version` and `./build/loomspan-cloud.exe --version`. Both version commands printed `1.0.0-beta.10-SNAPSHOT`.
- PASS — `docker run --rm --pull=never --network none loomspan-cloud-pr212-local:verify --version`. Cached Linux image reported `1.0.0-beta.10-SNAPSHOT`. A separate ephemeral loopback-only run returned 503 from `/readyz` without mounted config. The exact bootstrap shell from the manifest passed a second-run byte preservation and mode/owner/group check in a network-isolated tmpfs.
- PASS — `[System.Management.Automation.Language.Parser]::ParseFile` for the installer and `::ParseInput` for the README's 15 PowerShell blocks. Python `compile()` accepted the README responder.
- PASS — `git diff --check 502af6f` and `git diff --no-index --check -- /dev/null <untracked-ticket-file>`. Checked 35 untracked code, test, configuration and pipeline files and this review artifact without staging them.
- NOT RUN — designated-context installer and post-deployment commands in the README and implementation handoff. No environment or remote database was designated. No Kubernetes API operation or remote database connection was attempted.

## Residual Risks and Optional Developer Checks

Actual encrypted provisioning, unattended retention and failed-prerequisite handling, trace-only network enforcement, atomic rename, and two-node locking still require the designated Longhorn/K3s fixture. The ingress responder and actual Go workload checks also remain pending. The operator procedure includes the credential handling needed before cluster provisioning and the outgoing PR 2.1.3 link remains in place. No optional developer checks beyond the documented handoff.

## Disposition

- `fixes-applied`. This context changed the operator guidance and implementation handoff. A fresh independent Step 5 must verify the updated scope.

# PR 2.1.2 Full Cloud backend readiness Code Review — Cycle 3

## Scope and Repository State

Reviewed the staged, unstaged, and untracked ticket work against the clean PR 2.1.1 baseline `502af6f`. Scope included the Full Cloud command and shared composition, configuration and namespace validation, pgx and Goose, route policy, image, installer and manifests, local controls, and the PR 2.1.3 deployment handoff. Compared these with the ticket, research, implementation and testing plans, Phase 1 REST contract, and roadmap deployment and configuration contracts. Prior review documents were excluded from this cycle.

## Findings

No actionable findings remain after this cycle's fix.

## Findings Resolved in This Context

### [P1] Accept the classless trace PV returned by Kubernetes

- Location — `loomspan-console/deploy/k3s/install.ps1:253`, `loomspan-console/deploy/k3s/installer_test.go:594`.
- Scenario — `Read-TraceProjection` reads the bound static engine trace PV. `PersistentVolumeSpec.StorageClassName` is a string serialized with `omitempty`. Kubernetes omits the field when the PV has no class, as intended by this manifest. The matching PVC uses a pointer field and preserves its explicit empty string. [Kubernetes core API types](https://github.com/kubernetes/api/blob/v0.35.5/core/v1/types.go#L402-L405)
- Impact — PowerShell compares the absent PV property as `$null`, so the compatibility check failed for the installer's own correctly bound trace projection. Initialize and Recover could stop before recording storage state and applying the backend. Reconcile could reject valid existing storage.
- Evidence — Removed the field from the fake API response and ran `TestInstallerContract` through the real PowerShell command. Initialize failed with `PV/loomspan-engine-traces is incompatible`. Verified the `$null` comparison separately using PowerShell's JSON parser.
- Fix — Treat omission as empty for the PV alone and keep rejecting a named class. The fixture now models the Kubernetes response and a separate drift control verifies rejection of a named trace PV class. `go test ./deploy/k3s -count=1` passed after the fix.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Encrypted installation, protected reruns, and recovery | Installer checks the actual encrypted Longhorn claim, PV and volume identities, provisions the immutable Secret before the claim, and verifies the bound trace projection. Reconcile verifies state before workload writes. | Installer tests execute Initialize and closed-stdin Reconcile with typed-API-shaped responses and exercise missing, forbidden, and drifted resources. Live hidden prompt, encryption, recovery and unchanged marker/Secret/volume verification remain pending. | Partial deployed evidence |
| 2. Credential-free production YAML example | `deploy/k3s/cloud.example.yaml` and `cloudconfig.ReadStartup` | `TestProductionExample` loads the example and checks explicit zero, inherited/default quotas and the mounted path. | Implemented |
| 3. Literal namespace keys and independent quota validation | `cloudidentity.ValidApplicationNamespace` and `Reloadable.QuotasFor` | Grammar, 61-character limit, local validation, skipped siblings and inherited quotas exercised with no database lookup. | Implemented |
| 4. Malformed and HTTP issuer, then offline HTTPS | Production listener calls `cloudconfig.ReadStartup` and validates the issuer locally. | `TestFullCloudReadinessRecoversOnSameListener` exercised corrections and readiness on the original socket. Pod-level replay awaits designated infrastructure. | Implemented locally |
| 5. Publish and Invoke budgets, stream flushing, and body forwarding | `cloudbackend/http_policy.go` and `deploy/k3s/manifests/ingress.yaml` | Go budgets and bounded reads, ordinary flushes, and rendered route policy passed. Actual Traefik timing, upstream transfer of each boundary body and end-to-end stream delivery remain pending. | Partial deployed evidence |
| 6. Two-node exclusive locking | Retained Longhorn RWX backing and engine NFSv4.1 trace projection. | Fake API tests verify static projection shape and drift detection. Two distinct node names and contention/release remain pending. | Partial deployed evidence |
| 7. Full HTTPS service and persistent pod replacement | One Go replica with `Recreate`, Service, HTTPS ingress and scoped persistent subdirectory mounts. | Installer rendering checks fields and routing. Actual HTTPS and pack-marker persistence across replacement remain pending. | Partial deployed evidence |
| 8. Original listener advances after bad config and unavailable database | Startup polls invalid config, retries connection with capped backoff and gates HTTP until migrations succeed. | Production-path loopback tests and native PostgreSQL with a closed then opened loopback gate passed. Actual K3s Pod UID/container evidence remains pending. | Implemented locally |
| 9. Atomic reload, startup edit only on restart and isolated invalid entries | `startupLoop` publishes immutable runtime snapshots. | `TestConfigReloadPublishesOneSnapshot` drives the running poller with file edits, concurrent readers, retention, correction and restart. | Implemented |
| 10. Goose locking and failure, scoped mount and Secret boundaries | Versioned `ApplyVersion` on the locked native session, separate Secret volumes, static trace-only claim, and scoped discovery Role. | Native lock contenders, one committed SQL effect and version, failure/SQLSTATE, TLS trust checks, and installer mount/Role assertions passed. Live mount I/O, direct NFS denial and effective RBAC remain pending. | Partial deployed evidence |

The local business boundaries are unchanged from the plans. Later tickets own business routes, caller authentication, engine observation, and quota consumers. The deployment handoff records the currently unknown environment prerequisites and routes management-client-TLS-dependent checks to PR 2.1.3.

## Active Project Guardrails

- The design lens records no active project-specific decisions. The Go configuration and deployment contracts governed the review.
- Config, readiness and installer logging expose operational diagnostics and resource references. No prompt or data transformation was added. The passphrase stays off command arguments and out of verification evidence. The engine and management boundaries use scoped mounts, workload access controls and pod discovery RBAC.
- The Full Cloud and Console paths retain their separate compositions. The standard suite exercises existing Console code and locked Framework inputs.

## Open Questions and Assumptions

- The developer-approved local checkpoint leaves live verification pending until the non-production K3s context, HTTPS ingress hostname and interruptible PostgreSQL fixture are designated. No cluster, remote database, mount error or node count was observed. The sole installation environment approved for this cycle consisted of disposable local controls.

## Verification Results

Commands ran from `loomspan-console/` unless otherwise indicated, with Go 1.26.5, Node 24.18.0 and npm 12.0.2.

- FAIL before fix — `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` — Reproduced the installer rejecting the omitted PV field with the API-shaped fixture.
- PASS — `go test ./deploy/k3s -count=1` — Passed after the fix, including preservation and named-class rejection.
- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s`.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — Cached PostgreSQL 17 Alpine image, published only on ephemeral loopback, with a temporary password file. The suite confirmed the closed-gate readiness transition, restart, advisory lock contention, one migration effect/version, transactional failure and native TLS trust. Fixture and password file were removed. Setup controls rejected an unavailable cached image tag and, in a separate setup attempt, a database name outside the test prefix. Both were corrected before the successful run.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig` — Used native Windows MSYS2 GCC and `CGO_ENABLED=1`.
- PASS — `go run ./internal/buildtool verify` — Typecheck, 612 Vitest cases, asset validation, and full Go verification.
- PASS — `go test ./...` — Ran sequentially after the canonical verification on native Windows.
- PASS — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version` and `go run ./internal/buildtool framework-inputs version` — Built and pinned versions both reported `1.0.0-beta.10-SNAPSHOT`.
- PASS — `docker run --pull=never --rm --network none loomspan-cloud-pr212-local:verify --version` and a separate loopback-only run of the cached Linux image — Reported the same version and served 503 from `/readyz` without mounted configuration as UID/GID `10001:10001`. This cycle rebuilt the Windows binary and tested the existing Linux image.
- PASS — PowerShell AST parser for the installer and fenced PowerShell README procedures. Python `compile()` accepted the README responder.
- PASS — `git diff --check 502af6f` and `git -c core.autocrlf=false diff --no-index --check -- NUL <path>` for each of the 35 untracked ticket files. No staging was needed.
- NOT RUN — Deployed installer modes, ingress responder timing and byte transfer, authorization and mount checks, replacement and two-node `flock` evidence. See the [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) for exact commands and prerequisite rows.

## Residual Risks and Optional Developer Checks

Live K3s and Longhorn behavior, including backup recovery, no-replacement verification, trace scoping, cross-node advisory locking, TLS-dependent startup and HTTPS response behavior, remain required deployed observations. The [PR 2.1.3 Pipeline notes](../tickets/PR-2.1.3-engine-observation.md#pipeline-notes) identify checks that depend on its required client certificate Secret. Storage and ingress responder checks can run independently after designation. There are no optional developer checks.

## Disposition

- `fixes-applied`. The installer and its fixture changed in this independent context. A fresh review must verify the revised ticket state.

# PR 2.1.2 Code Review — Cycle 2

## Scope and Repository State

Independent Step 5 review in the Full 5-Step Pipeline. The comparison baseline was the clean PR 2.1.1 checkpoint `502af6f`. The review covered tracked and untracked ticket changes across the Full Cloud command, configuration, HTTP policy, pgx and Goose integration, installer and deployment assets, tests, dependency changes, and the PR 2.1.3 handoff. The standalone entry point and its client contract were inspected where they intersect this work.

## Findings

No actionable findings remain after the fixes below and local re-verification.

## Findings Resolved in This Context

### [P2] Reread mounted configuration when a PostgreSQL file setting fails local validation

- Location `loomspan-console/internal/cloudbackend/startup.go:86` and `:114`.
- An absolute password path can parse successfully while pointing to a missing file. The same issue applies to a configured CA path or invalid CA contents. Previously, successful YAML decoding left Go retrying the same locally invalid path after the operator corrected the YAML. `/readyz` stayed at 503 until restart.
- The loop now returns locally invalid PostgreSQL settings to the configuration retry path. Valid settings still use bounded connection attempts and capped backoff while the database is offline. The diagnostic identifies the setting and the test verifies 503 then 200 on the same listener after an atomic YAML edit. An overlay restoring the old retry path failed the regression.

### [P2] Bound request-body reads on Publish and Invoke

- Location `loomspan-console/internal/cloudbackend/http_policy.go:41`.
- The request context and response write deadline alone left a socket read blocked when a client began sending a counted or chunked POST body and stalled. A bounded handler waiting for the request body could outlast its route budget.
- The policy now sets the socket read deadline from the same effective deadline. An overlay omitting it failed the incomplete-body socket test. The corrected test covers both counted and chunked requests. Separate tests verify route classification, response expiry, streaming flush and cancellation.

### [P3] Compare persisted pack bytes after replacing the Go pod

- Location `loomspan-console/deploy/k3s/README.md:174`.
- The original replacement check used `test -f`. A marker file with lost or different content would have passed. The runbook now records the value of a unique marker and checks that the new pod reads the recorded value.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Encrypted RWX bootstrap and fail-closed reruns | Installer uses the hidden prompt, immutable Secret, retained CSI claim, and storage identity state. Reconcile validates identities and projection before applying workload changes. | Fake kubectl observes ordering, Secret transport, reuse, denied and missing prerequisites, and drift. Live encryption, hidden prompt and byte/identity preservation remain pending. | Partial |
| Example schema, explicit zero and defaults | `deploy/k3s/cloud.example.yaml` and `internal/cloudconfig` use separate startup and reloadable sections with independently inherited values. | Production decoder loads the shipped example. Parser tests exercise independent defaults, invalid fields and per-entry errors. | Implemented |
| Namespace-specific validation independent of Postgres | `cloudidentity.ValidApplicationNamespace` uses the portable grammar and Cloud owner prefix plus 61-byte limit. Parser holds overrides by literal namespace and skips malformed entries. | Identity, parser and reload tests verify zero, skipped entries, removal, correction and valid overrides while the connection fixture is unavailable. | Implemented |
| Same-listener recovery from invalid issuer and local file settings | Cloud's route gate is independent of connection progress. Issuer parsing has no outbound call. Invalid password/CA settings now repeat configuration validation. | Production command listener tests use malformed, HTTP and offline HTTPS issuers. The new regression corrects an unreadable password path while the listener remains available. | Implemented locally |
| Go and ingress Publish/Invoke budgets, streaming and body transfer | Go has exact POST route matching and the route-specific operation, read and write deadlines. The CRD specifies 210s and 90s with an unbounded ordinary write budget and no buffering configuration. | Local timing, read/write expiry and streaming tests pass. Fake kubectl validates the rendered CRD, and actual ingress timing and boundary byte forwarding remain pending. [Traefik IngressRoute settings](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/) | Partial |
| Shared backing storage and cross-node flock | CSI uses the Longhorn handle. The static engine mount points at the exact NFS trace subdirectory. The engine egress policy and Pod Security settings scope workload access. | Manifest and fixture checks cover the projection, retained identity, and root projection drift. Real mount, rename, network policy and two-node contention/release remain pending. [Longhorn share-manager source](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go) | Partial |
| K3s Go mounts, public Service and pod replacement | One `Recreate` replica with scoped volume mounts, separate Secret projections, and a ClusterIP Service. | Rendered manifest checks pass. Actual ingress reachability and byte persistence across pod replacement remain pending. | Partial |
| Offline native PostgreSQL recovery | Native pgx uses explicit mounted settings. The live listener retries PostgreSQL with capped backoff before starting Goose. | Isolated PostgreSQL 17 suite uses a TCP gate to prove offline-to-online recovery without replacing the listener. Deployed pod identity and restart count remain pending. | Implemented locally |
| Atomic reload and restart-only startup edits | Each validated reload publishes one snapshot and retains the startup settings and DB. | Running reload test covers atomic state, concurrent readers, malformed/global retention, skip, correction and a parser acting as the next startup. | Implemented |
| Goose locking, failure diagnostics, and storage/Secret boundaries | Embedded SQL uses Goose `ApplyVersion` with the session locker. Protected mounts and recovery data follow the manifest boundaries. | Native PostgreSQL suite observes the lock contenders, one committed migration/version, later startup, transactional failure, unready probe, and native TLS. Actual mounted boundaries remain pending. [Longhorn encryption and node-side Secret references](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/) | Partial |

The implementation uses the explicit Traefik/Longhorn installation profile, and the installer passes a required management client TLS mount to PR 2.1.3. The routes and persistence owned by PR 2.1.4 to PR 2.1.7 stay with those tickets. The review fixes refine local startup validation and effective Go deadlines without advancing those features.

## Active Project Guardrails

- The design lens records no project-specific guardrails.
- The Full Cloud entry point preserves standalone behavior and exact Framework versioning. The startup diagnostics identify configuration fields and use SQLSTATE from the driver without logging PostgreSQL connection errors or credential bytes. The read-only Go config mount is separate from the workload data directories and the engine's trace projection.

## Open Questions and Assumptions

- The developer-designated K3s context, HTTPS hostname, and interruptible PostgreSQL fixture are still pending. There has been no observation of the actual Longhorn share, ingress, management client TLS Secret, or schedulable node count. The scope of live checks and their prerequisites is recorded in the [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification).

## Verification Results

- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s -count=1` — focused runtime, parser, namespace and isolated installer checks.
- FAIL as expected — `go test -overlay=<disposable-overlay> ./internal/cloudbackend -run '^(TestStartupRereadsInvalidPostgresFileSetting|TestBoundedRouteStopsReadingIncompleteBody)$' -count=1` — omitting each correction reproduced its defect.
- PASS — `go test ./internal/cloudbackend -run '^(TestStartupRereadsInvalidPostgresFileSetting|TestBoundedRouteStopsReadingIncompleteBody)$' -count=10 -v` — both regressions passed repeatedly with the corrections.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s -count=1` — after fixes with MSYS2 gcc and `CGO_ENABLED=1`.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — native PostgreSQL 17 fixture, cached image with `--pull=never`, loopback-only ephemeral port, temporary password projection and fixture cleanup. Repeated after fixes.
- PASS — `go run ./internal/buildtool verify` — native Windows, Node 24.18.0 and Go 1.26.5. Build assets, 612 frontend tests, Console checks and Go suite passed.
- PASS — `go test ./...` — separate run with native Windows temporary directory ACLs after the changes.
- PASS — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version`, and `go run ./internal/buildtool framework-inputs version` — the linked and pinned versions were `1.0.0-beta.10-SNAPSHOT`.
- PASS — PowerShell AST parsing of installer and 15 README snippets, and Python `compile()` of the responder example. These syntax checks performed no cluster operations.
- PASS — `git diff --check 502af6f` and `git -c core.safecrlf=false diff --no-index --check -- NUL <file>` for each of 35 ticket-related untracked files. Checked directly without staging. Git emitted a line-ending conversion warning for the tracked PR 2.1.3 handoff.
- NOT RUN — Designated environment installer, `kubectl --context $cloudTestContext` storage/identity/ingress checks, cross-node flock, readiness and pod replacement checks. Prerequisites include environment designation, authorization and healthy Longhorn/Traefik. Pod-level backend checks also require the fixed engine client TLS Secret. See the [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification).

## Residual Risks and Optional Developer Checks

Live acceptance evidence is pending by developer decision. The recorded plan covers encryption and fail-closed reuse, scoped mounts and atomic rename, lock contention across named nodes, actual ingress timing and byte forwarding, and readiness and pack persistence across deployed pod replacement. The PR 2.1.3 ticket links the checks that require its management client TLS Secret. No optional checks were added.

## Disposition

- `fixes-applied`

# Full Cloud engine observation implementation plan

## Overview

- Ticket — `ai/thoughts/tickets/PR-2.1.3-engine-observation.md`
- Research — `ai/thoughts/research/PR-2.1.3-engine-observation.md`
- Baseline — Cloud `51ecdc16a823dd5367bfa54b500ea6865ab3741d`; the untracked research artifact is part of this pipeline. Framework source and both fixture corpora are locked to `4046cbcf5fb00df8967381706585336221b0aefc`.
- Outcome — A process-owned Full Cloud Console proxy can authenticate directly to the watched engine, keep its JVM and namespace observation current, and give placement and routing a consistent dispatch decision. The maintained K3s installation supplies the Java workload, credentials, and trace mount.

## Current State

`loomspan-console/internal/cloudbackend/backend.go` composes one Console proxy with the exact linked product version. The proxy merely constructs a moved client. `Serve` in `server.go` owns the database/configuration worker and its shutdown. Go readiness is based on that worker's Postgres runtime state. `applicationclient.Client.Probe` verifies instance headers and the exact compatibility version but drops namespace rows. `Client.OpenActivity` already verifies stream identity, cursor and frames; it needs the initial active-executions high-water cursor. `Client.New` uses system trust plus optional roots without a client leaf or a DNS override.

`loomspan-console/deploy/k3s/manifests/identity.yaml` already binds the Go ServiceAccount to namespaced Pod list/watch. `backend.yaml` mounts the required management TLS Secret and the Longhorn trace subdirectory. `trace-projection.yaml` maps the trace-only NFS export into the engine namespace. `install.ps1` currently applies Go, storage and ingress. `execution-engine/src/main/resources/application-k3s.properties` already sets mandatory client TLS, the Console key and the 60-second shutdown policy. `EngineClientIdentityConfiguration` enforces the management URI at the HTTP boundary. `InvocationService` still uses the superseded string return signature, and `InvocationController` omits the canonical session ID.

## Desired End State

Discovery synchronization and Console authentication are independent. Watch loss blocks new dispatch immediately on detection, including while a healthy Console stream remains connected. Validate and Install share one decision. With an authoritative watch, one nonterminating matching pod and its current authenticated snapshot, they can target a JVM that is Kubernetes-unready and has zero namespaces. A V1 Invoke additionally needs Kubernetes Ready=True and the actual requested namespace in that same JVM snapshot. Authorization and the durable current publication remain downstream routing inputs. The target captures pod UID and JVM instance ID by value for later confirmation.

Stream loss leaves the last observation inspectable. A new authenticated snapshot reestablishes current observation, including when the same UID starts a different JVM. Real cold-start evidence shows zero Cloud publications. The pinned Framework may expose the built-in `default` row with null publication version, and Go retains that row. An empty wire array remains valid. Java returns the exact invocation text and actual root session ID, with or without an execution view.

## Scope

### In scope

- Full Cloud K3s discovery, moved client transport and snapshot decoding, process lifecycle, Console observation, refresh, and in-process dispatch selection.
- Java wrapper migration to the pinned invocation API, engine image provenance, and maintained K3s certificate/Secret, workload, readiness, network and trace wiring.
- Local executable acceptance and designated K3s verification, including PR 2.1.2 runtime checks that first require the issued management client Secret.

### Out of scope

- Stage, Publish and Invoke handlers and caller responses in PRs 2.1.5–2.1.7; durable restoration/reconciliation in Phase 2; viewer subscriptions, catalogs and trace indexing in later phases.
- Changing configuration YAML, Postgres readiness or migration semantics, storage ownership, ingress limits, Console wire version, and Framework source. Standalone Console continues to use its existing credential and network configuration.

## Active Project Guardrails

No project-specific guardrails are recorded in `ai/thoughts/design-lens.md`. Apply the root Go backend instructions and the Console rules on exact-release compatibility and fidelity. Preserve original diagnostic and invocation bytes and use explicit authentication and authorization boundaries. The pre-release re-signature moves Go, Java and directly affected tests together.

## Impact and Risk Analysis

- **Authority and asynchronous work.** Pod matching, watch health, a transport attempt's local identity, authenticated JVM identity and Ready are independent facts. Combine them under one state boundary. A request already dispatched owns its network deadline and can finish after new dispatch pauses. Close observer requests with the observer context only.
- **Wrong peer or stale result.** Never infer identity from reused IP/name. Reject stale worker and delayed refresh writes if the Pod identity, connection attempt or JVM has changed. Never use a disconnected snapshot for new dispatch or success confirmation. Refresh and stream processing can complete concurrently.
- **Operational boundaries.** Installer owns two namespace-local copies of one high-entropy Console key. cert-manager owns TLS leaf issuance and renewal. Kubernetes API trust and installation engine trust are independent. Before using storage/image or credentials in a real fixture, identify the actual installation, approved actions, and egress enforcement.
- **Starter provenance.** One SNAPSHOT coordinate names both incompatible APIs. An isolated cache, direct pinned source, and exact embedded starter JAR verification establish the image's API provenance.

## Implementation Approach

Use the same moved application client and one Console proxy. A bounded in-cluster list/watch client is sufficient for the one namespaced collection and matches the historical implementation without adding a Kubernetes SDK or a second Console implementation. Reuse the pinned client SSE decoder. Preserve the initial snapshot's immediate eligibility per the Java startup contract and independently bound subsequent activity setup. For the engine Pod readiness probe, perform a real HTTPS snapshot request from inside the Pod with a dedicated snapshot-only loopback client identity. The normal management identity continues to gate all traffic from other pods. This enables the actual Console endpoint to prove readiness without projecting the Go credential into Java or adding a parallel status endpoint.

## Phase 1 — Build and verify the pinned Java wrapper

### Changes

- [x] `execution-engine/build-pinned.ps1` and `execution-engine/pom.xml` — add one repeatable local build entry point. Read `loomspan-console/framework-inputs.lock`, export the exact Git object (with replacement objects disabled) from a supplied Framework checkout into an isolated build directory, and use the extracted root POM's direct version. Reuse the pin's `ai/scripts/install-jslt.ps1` and one fresh Maven local repository for JSLT, the starter install, and the wrapper build. Verify POM version agreement with `go run ./internal/buildtool framework-inputs version`. Prevent remote SNAPSHOT replacement during the wrapper build. Run wrapper `clean verify` with the pinned starter, check the starter bytes inside `BOOT-INF/lib` against the locally built artifact, and record pin, version and starter/wrapper digests. Pass the verified wrapper JAR to the image build and record its image ID/digest and Framework pin. Keep the normal Java package command usable with the same installed starter.
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationService.java` — return the exact `SkillInvocationResult.text()` and `sessionId()` via its result record. On exception, use `SkillException#getSessionId()` or the separately typed `SkillAccessDeniedException#getSessionId()` when present and nonblank. Preserve the original failure, Spring context restoration, documented admission rejection and observer overload selection.
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationController.java` — assemble the top-level `sessionId` for success and started failure after assembling the current result/failure fields. Omit it when absent. Keep JSON result text, failure contents, existing HTTP statuses and `executionView` mode.
- [x] `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java`, `InvocationCutoverTest.java`, `PublicationGenerationTest.java` and affected recording templates/helpers — migrate all `SkillTemplate.invoke` callers to the pinned result contract, including existing tests for direct template calls. Add views-off HTTP assertions for exact JSON-looking result text, canonical success ID, a started exception with ID, and a pre-session failure with the property absent. Exercise a real pinned Framework invocation in the Java HTTP suite, using existing fixture generation/executors, alongside deterministic exception-type cases.

### Automated verification

- [x] From `execution-engine/`, `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` with Java 21 and Maven. The script must invoke Maven `clean verify` and prove the embedded starter bytes. Report separate results for starter, wrapper and image.

### Optional developer checks

None.

## Phase 2 — Discover and observe engine Pod/JVM identity in Full Cloud

### Changes

- [x] `loomspan-console/internal/applicationclient/client.go` and `client_test.go` — add a Cloud TLS setting with explicit installation roots, DNS verification name and TLS client credential source. Require HTTPS and the complete setting when selected. Keep the actual HTTPS URL authority the discovered Pod IP and port via `net.JoinHostPort`. Restrict the full Cloud trust pool to the supplied installation CA. Preserve address, proxy, redirect and request policy of the moved client and additive CA behavior for standalone. Use this configured transport as the shared authenticated client for subsequent Cloud engine calls. Read the management pair from one projected Secret generation per connection attempt and revisit the projection so cert-manager renewal can recover on reconnect; support current trust when rebuilding the client. Keep credentials out of operational logs.
- [x] `loomspan-console/internal/applicationclient/client.go`, `address.go` and existing tests — extend `Instance` with namespace rows preserving the generation, nullable publication version and namespace trace policy. Require the pinned wire array on an exact-version snapshot. Accept empty arrays, opaque nonblank generation/publication identifiers and the three policy values; reject ambiguous duplicate namespace rows, absent required fields and invalid shapes. Update synthetic instance fixtures and use real locked corpus rows. Share the existing authenticated GET machinery to load `resumeCursor` from `active-executions?pageSize=1`, with the JVM header checked and strict canonical cursor validation reused from the stream parser where applicable.
- [x] `loomspan-console/internal/cloudbackend/pod_watch.go` — read the in-cluster Kubernetes Service URL and projected service-account CA/token. Use installation-internal Kubernetes HTTPS, fixed engine namespace and exact label selector, and reread the token per list/watch request. Validate a complete bounded PodList and its resourceVersion, then use that version for the same selector's accepted watch. Track all matching UIDs, including terminating, unready, and pending/addressless objects. Apply ordered ADDED/MODIFIED/DELETED by UID and treat bookmarks as control frames. On EOF, timeout, API ERROR, expiry or malformed data, mark discovery unavailable before retrying with capped cancellable delay. Stay unavailable through the full relist and through watch admission. Use explicit bounded reads and no redirect forwarding. The relist's new membership and synchronization become visible together.
- [x] `loomspan-console/internal/cloudbackend/backend.go`, `server.go`, `engine_observation.go` and `cmd/loomspan-cloud/main.go` — run discovery and observation as process workers; inject sources/clocks in tests. The Full Cloud command opts into mounted in-cluster discovery. Discovery or Console outage cannot change Go database readiness. Start a connection worker for a sole reachable Pod, and keep its Console connection through watch loss and overlap while the known identity remains applicable for inspection. Only an authoritative membership/identity change or process cancellation retires discovery's current worker; cancel and join its stream and refresh on exit. An observed terminating pod immediately loses dispatch eligibility even when its Console stays up.
- [x] `engine_observation.go` — pair snapshot with the watched namespace/name/UID/address and a local connection epoch. Under a single synchronization boundary publish the immutable snapshot and connected state after successful authenticated `Probe`. Continue to establish SSE using a fresh cursor on every attempt, with an initial handshake deadline independent of the accepted stream's lifetime. Reject changed JVM identity on cursor lookup, stream admission or frames. On failure mark disconnected before retrying; retain the last snapshot for inspection. Do not manufacture namespace changes from activity frames or replay an outage history. On a different JVM for the same UID replace the entire current snapshot once authenticated. Retain a bounded most-recent disconnected observation for inspection when replacing the Pod.
- [x] `engine_observation.go` — expose a read snapshot accessor and a fresh-snapshot operation taking the observed Pod UID and JVM instance ID, with caller cancellation/deadline. Serialize explicit refreshes within a connection, without blocking stream consumption. Verify current connection epoch and both identities before committing or returning each response. If a refresh observes a different JVM, retire that session and let a new connection attempt establish its own snapshot. A canceled/failed request produces no confirmation. Never let an old attempt's completion mark a new session disconnected. A transient refresh failure can leave the current live stream's older state inspectable; authentication failure or instance mismatch revokes it for dispatch.
- [x] `backend.go` and `engine_observation.go` — provide one placement accessor for both Validate and Install and a router accessor for Invoke using the sole assigned V1 engine. On synchronized discovery find exactly one selector match and require a usable address, no deletion timestamp and an authenticated snapshot for that exact Pod. Invoke adds Ready=True and namespace membership. Return the Pod/JVM and authenticated client reference as one target. Downstream callers take the decision for each new dispatch. A later watch/SSE loss gates new selection while application HTTP requests already admitted can finish. Provide transition-only Pod/instance/count/watch evidence in Go operator logs, using credential-free diagnostics and no production verification endpoint.
- [x] `loomspan-console/internal/cloudbackend/pod_watch_test.go`, `engine_observation_test.go`, `backend_test.go` and `cmd/loomspan-cloud/main_test.go` — use loopback/deterministic boundaries to prove watch/reconnect races, auth failures, getter immutability, following the new UID, readiness independence and joined shutdown.

### Automated verification

- [x] From `loomspan-console/`, `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud`.
- [x] From `loomspan-console/`, `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud` using the documented compiler environment.

### Optional developer checks

None. Actual list/watch with the installed RoleBinding is required deployment verification.

## Phase 3 — Extend the maintained K3s installation

### Changes

- [x] `loomspan-console/deploy/k3s/install.ps1` and new `manifests/engine-certificates.yaml` — keep Prepare namespace-only. Require the Java image and a Ready operator-designated cert-manager ClusterIssuer for Initialize/Reconcile/Recover. Validate support for Certificate resources before changing protected storage. Issue a management-client leaf with the established URI, an engine-server leaf with DNS SAN `execution-engine.loomspan-engine.svc`, and an engine-local readiness leaf with its own URI and client-auth usage. Mount TLS Secret directory projections with required `tls.crt`, `tls.key`, and `ca.crt`. The issuer must populate the installation trust bundle for both sides and admit these usages/SANs. Document certificate Ready/error inspection, cert-manager rotation and verifying the projected bytes across a rotation. Keep storage provisioning independently runnable from leaf issuance.
- [x] `install.ps1` and `manifests/backend.yaml` — provide one generated 256-bit random Console API key using an allowed ASCII encoding. Create immutable, namespaced `loomspan-console-api-key` Secrets with `api-key`, using kubectl stdin and no Secret payload in output. Read and equality-check present values in memory. Generate on a fresh installation or the first engine-enabled reconcile of a PR 2.1.2 installation whose Go workload has no Console key reference. If exactly one valid copy exists, create the other from that value. Fail on unequal or invalid data or when both copies are missing after applying workloads that reference the key. Document the partial-create retry and concurrent-operator behavior. The new cluster recovery path generates a fresh environment key. Java uses the matching namespace-local Secret to set `LOOMSPAN_CONSOLE_API_KEY`; Go uses its own read-only projection. Keep all distinct from ingress, Postgres, and volume secrets.
- [x] New `loomspan-console/deploy/k3s/manifests/engine.yaml` and `engine-network-policy.yaml` — deploy one nonroot restricted Pod with the current selector, Recreate, no mounted API token, read-only root and an explicit writable `/tmp` if needed. Mount only the existing trace-only PVC from the shared volume at `/var/lib/loomspan/engine-traces`, with group/write access as defined by PR 2.1.2. Mount TLS and Console key inputs separately. Preserve the existing egress/NFS exclusion. The ingress policy uses one peer with both the `loomspan-management` namespace label and `loomspan-cloud` Pod label and only TCP 8443. Apply policy before the Deployment and reject additive ingress policy drift that defeats that boundary. Engine traffic needs no public ingress or service routing. The stable certificate hostname is a TLS identity used independently of DNS resolution.
- [x] `execution-engine/src/main/resources/application-k3s.properties`, `EngineClientIdentityConfiguration.java`, `execution-engine/src/main/docker/snapshot-readiness.sh` and `execution-engine/Dockerfile` — set the Framework startup trace directory to the mounted path, retain mandatory TLS and 60-second drain, and configure a 75-second Pod grace period. Add an exec readiness probe that reaches the real snapshot on loopback over HTTPS with the stable DNS name, CA, readiness leaf and existing Console key. Package the required HTTPS client. Use bounded nonredirecting request/body handling, with credentials supplied in-process/stdin. Enable the readiness leaf only for a direct secure loopback REQUEST to the exact unqueried GET instance route while Spring is accepting traffic; reject it for other requests, alternate dispatch types, nonloopback peers and shutdown. Use application availability/context closing to stop passing readiness when the JVM begins shutdown. The existing management URI gate, Framework Console API-key check and public Go readiness remain in effect. Test the good request, remote or equivalent adverse routing, path and method restrictions, wrong API key, startup and shutdown.
- [x] `loomspan-console/deploy/k3s/installer_test.go` and `README.md` — extend fake installer and rendered-contract tests for TLS issuer gating, key creation and preservation, partial failure, explicit mode inputs, network and mount policy, ordinary replacement and storage drift. Document a read-only actual ServiceAccount list/watch observation procedure, scoped deployed acceptance, its restoration procedures, and the existing separate PR 2.1.2 readiness, storage and ingress checks. Credential comparisons record only booleans and observed snapshot identity evidence.

Successful mirrored-key provisioning is recorded in an immutable, credential-free ConfigMap before either workload is applied. This makes a later loss of both copies detectable even if both Deployment objects are absent.

### Automated verification

- [x] From `loomspan-console/`, `go test ./deploy/k3s`, `go test ./...`, `go run ./internal/buildtool verify` and `go run ./internal/buildtool build-cloud`. Compare the built Cloud version to the verified Framework version and exercise local runtime images with the documented fixture.
- [x] From `execution-engine/`, rerun the pinned build, wrapper suite and engine image build. Run the snapshot probe against a disposable local TLS JVM with generated test credentials.
- [ ] Run the authorized K3s matrix in the testing plan. Record each actual command, result and unmet prerequisite in the implementation handoff. Local results do not satisfy deployed evidence.

### Optional developer checks

None. The configured-environment matrix is part of the ticket's acceptance.

## Test Strategy

Start with the deterministic orchestration regression in `engine_observation_test.go` that drops only the watch while the Console stream stays open, pauses the relist/watch recovery, then proves a changed terminating state and resumed eligibility. Cover the client and Java wire contracts with hermetic TLS/HTTP peers and the real pinned Java web stack. Exercise fake installer drift, Go worker lifecycle, then the designated K3s fixture for identity, storage and actual pod behavior. The companion testing plan specifies each scenario and command.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Watch interruption with Console still connected; termination during gap; relist and watch recovery | Independent synchronization state and process-owned Console worker | Go controlled list/watch + SSE recovery and in-flight request test |
| Ready=False, authenticated empty JVM permits Validate/Install; Invoke ineligible | Shared placement target and router predicate | Placement truth table with literal empty array and additional Ready/namespace cases |
| Terminating old Pod and reachable replacement; old identity cannot confirm for replacement | Set of all selector UIDs and per-connection identity fencing | Overlap, reused IP/name, delayed refresh and no new dispatch during overlap |
| Deferred PR 2.1.2 readiness/deployment checks, including same-process Postgres recovery | Managed client TLS plus existing startup and installer wiring | Designated fixture, same Pod/container identity, migration history and readiness transfer; tracked PR 2.1.2 matrix |
| Java views-off exact text and canonical success/failure/absent session ID | Pinned starter; wrapper result and response types | Pinned build and JVM HTTP response assertions |
| Direct IP, DNS-only valid SAN, missing TLS client cert, wrong client URI, wrong DNS | Moved HTTPS transport, Java identity filter | Loopback certificate exchange and designated deployed direct-IP proof |
| Same key at install, reconcile and pod replacement | Immutable mirrored namespace Secrets | Fake installer plus three deployed equality checks with fresh snapshot evidence |
| Engine trace volume marker and limited mount | Trace-only claim and Framework host startup directory | Rendered contract and actual two workload marker comparison |
| Real empty engine is ready and observable through deployed Go | Snapshot probe and moved Go Console proxy | Engine Ready=True, zero Cloud publications, matched version and Go authentication evidence |
| Missing/wrong Console key and untrusted peer; authorized networking | mTLS, exact URI and NetworkPolicy | Go/Java negatives; selected/nonselected pod access on designated fixture |
| Disconnect/reconnect; same Pod JVM restart versus new UID; terminating pod ineligible | Observation lifecycle and current connection comparison | Controlled disconnect, same UID new JVM, reused address replacement, fake watch and deployed replacement |
| Same JVM can return with namespace; new JVM can be empty; zero installs | Fresh snapshot reconnect plus no installation side effects | SSE/refresh tests count all internal mutation calls and verify zero; real before-first-publish startup evidence |

## Risks and Rollback/Recovery

The developer approved the local checkpoint and independent review while the live fixture is undesignated. After a clean review, commit PR 2.1.3 locally and start PR 2.1.4. Its [Pipeline notes](../tickets/PR-2.1.4-owner-applications.md#pipeline-notes) carry forward the [live verification ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification). Keep the PR 2.1.3 rows and inherited PR 2.1.2 rows open until their individual prerequisites are available and their results are recorded.

If installation is interrupted, reconcile from recorded encrypted-volume identity with immutable matching keys; remediate issuer, key or policy drift explicitly before continuing. An earlier engine/client pair requires a coordinated rollback at the exact compatibility version. Leave durable volumes, Postgres and Console key untouched during workload rollback. An unavailable engine is a supported transient state and a disconnected observer never restores or resends a publication.

## References

- [Ticket](../tickets/PR-2.1.3-engine-observation.md) and [research](../research/PR-2.1.3-engine-observation.md)
- [PR 2.1.1 Console home handoff](../implementation/PR-2.1.1-console-home.md) and [PR 2.1.2 deployment ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
- [Dispatch rules](../future/go-backend-roadmap.md#dispatch-eligibility-for-validate-and-publish), [engine identity](../future/execution-engine-api.md#pod-and-jvm-identity), [Java startup/shutdown](../future/java-execution-engine-roadmap.md#startup-and-readiness), and [placement/deployment](../future/roadmap.md#starting-point-for-placement-and-routing)
- Current `loomspan-console/internal/applicationclient/`, `loomspan-console/internal/cloudbackend/`, `loomspan-console/deploy/k3s/`, and `execution-engine/`. Historical examples at `75358f8` in `management-backend/internal/engine/` and `deploy/k3s/`.

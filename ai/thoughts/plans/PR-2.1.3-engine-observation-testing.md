# Full Cloud engine observation testing plan

## Change Summary

Prove that the Full Cloud process watches its assigned engine with the deployed Kubernetes identity, authenticates the watched Pod over mTLS and the existing Console API key, and makes dispatch decisions using one current JVM observation. Cover the pinned Java HTTP invocation response and the maintained installation, including engine readiness, certificate/key provisioning, and trace storage.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Discovery and dispatch | List-only recovery or a usable replacement during overlap admits unexpected work | A controllable watch, overlapping UID and termination events, and a separate Console stream |
| Identity and refresh | A late response, reused IP/name, or changed JVM qualifies stale data | Explicit interleavings, immutable state, identity mismatch, and same-UID reconnects |
| Transport | DNS lookup changes destination, or an untrusted, wrong-name or wrong-URI peer becomes eligible | Loopback direct-IP mTLS suite and designated K3s network/authentication evidence |
| Java invocation | Text or canonical session identity changes at the HTTP boundary with views off | Pinned wrapper tests using the real JSON response, deterministic IDs and real Framework execution |
| Installation | API key rotates unexpectedly, workload can expose other storage, or readiness masks an authentication failure | Fake installer and rendered manifests, real engine readiness, equality-only keys and mount marker |
| Go readiness | Observer failure changes Postgres startup behavior or deployment restarts the backend during recovery | Existing same-listener process tests and an explicitly interruptible Postgres fixture on K3s |

## Existing Coverage and Environment Constraints

- `loomspan-console/internal/applicationclient/client_test.go` tests exact compatibility, locked `application-rest/instance-status.json`, direct authority, trust failure and custom roots. `activity_test.go` covers SSE frame limits, identity, handshake, EOF and cancellation. Existing standalone profile tests cover independent credentials. Preserve all of these.
- `loomspan-console/internal/cloudbackend/backend_test.go` verifies shared composition. `loomspan-console/cmd/loomspan-cloud/main_test.go` covers same-listener readiness and cancellation. `loomspan-console/internal/cloudbackend/database_integration_test.go` requires explicit `LOOMSPAN_TEST_PG*` variables for a disposable loopback database and otherwise skips.
- `execution-engine/src/test/java/ai/loomspan/cloud/engine/EngineClientIdentityTest.java` already supplies generated issuer and mTLS fixtures, wrong-URI checks, authenticated snapshots and an SSE handshake. `InvocationControllerTest.java`, `InvocationTestEngine.java`, `InvocationCutoverTest.java` and `fixture/MilestoneExecutorConfiguration.java` already exercise a real internal HTTP route and a no-model executor with deterministic success or post-admission failure. The exact starter source requires Java 21, Maven, the pinned Git object, and the pinned JSLT bootstrap. Dependency downloads, the pinned JSLT build and image base acquisition are local build prerequisites.
- `loomspan-console/deploy/k3s/installer_test.go` passes commands to a fake kubectl, verifies storage and config behavior, and avoids the operator's current context. Keep simulated Secret and issuer fixtures confined there. Use a disposable loopback issuer/peer and generated keys in tests. Native Windows verification can require MSYS2 gcc and actual Windows temporary-directory ACL permissions, as documented by the Console and prerequisite handoffs.
- No authorized cluster, ingress DNS/TLS, cert-manager issuer, disposable Postgres outage fixture, alternate namespace probe scope, second node or replacement cluster has been designated. The deployed checks below need those prerequisites. No cluster commands run during planning.

## Failing Test First

- Name — `TestEngineDispatchPausesDuringWatchLoss`
- Type — Full Cloud in-process integration with independent watch and Console peers
- Location — `loomspan-console/internal/cloudbackend/engine_observation_test.go`
- Arrange/Act/Assert — Serve an ordered fake Pod list/watch and initial compatible authenticated snapshot and stream for one Ready pod serving the test namespace. Capture a dispatch target, start an admitted fake request, then close only the Kubernetes watch while retaining the SSE session. Hold the relist and re-watch barriers independently. Assert that both callers of the shared placement rule and the router have no target while the admitted call completes. Relist the same Pod with a deletion timestamp. Verify it stays ineligible after watch resynchronizes. Remove it and add an eligible replacement, release its own snapshot, and observe appropriate dispatch.
- Expected pre-fix failure — After introducing the planned minimal test seam, the first expected target cannot be observed because the scaffold has no watch or authenticated engine state. Once initial observation works, keep the red outage assertion until watch health and current engine state are separate. Use channels and event barriers with bounded waits.

## Tests to Add or Update

### 1. `TestPodWatchUsesNamespacedListResourceVersion` and `TestPodWatchRelistsOnEndOrError`

- Type — HTTP discovery integration
- Location — `loomspan-console/internal/cloudbackend/pod_watch_test.go`
- Proves — Prefix, namespaced collection, exact selector, projected CA and bearer use, complete list, resource version handoff, Ready/deletion mapping, and UID-keyed updates. Re-establishes authority only after a valid watch starts, with relisted contents. No delegated RBAC verbs beyond list/watch.
- Inputs/fixture — TLS loopback API, temporary service-account projection, token rotation between requests, BOOKMARK, ADDED/MODIFIED/DELETED, an addressless second match, and same-name replacement.
- Doubles or boundary isolation — Deterministic HTTP handler and channels, no kubeconfig.
- Edge cases — Watch EOF/error/expiry, canceled or timed-out stream, denied list/watch, invalid event/object shape, nonempty continuation or missing resourceVersion, invalid namespace/UID, redirect and oversized input. Confirm all selector matches remain represented even if unsuitable for dispatch. Cancel and join cleanly.

### 2. `TestEngineDispatchPausesDuringWatchLoss` and `TestEngineDispatchEligibility`

- Type — Orchestration integration and table-driven selection
- Location — `loomspan-console/internal/cloudbackend/engine_observation_test.go`
- Proves — Watch interruption criterion above. Initial exact-version snapshot is usable for Validate and Install before the SSE handshake completes. With Ready=False and an empty namespace array, placement succeeds and Invoke fails. Ready=True without the namespace still prevents Invoke. Scope Invoke by exact namespace membership. A terminating Pod, zero targets or two matches have no eligible dispatch for the V1 assigned engine.
- Inputs/fixture — Fake accepted watch, actual moved client against controlled Console/SSE, zero-row and populated snapshots, Ready False/Unknown/absent, deletion timestamp, matched Pending Pod with empty address, and terminating old UID plus reachable replacement.
- Doubles or boundary isolation — Use the same public in-process accessors consumed by placement/router. Simulate pre-admitted work with an independently held HTTP request. Count any attempted mutations during observation.
- Edge cases — Resolve overlap only after original UID leaves and the replacement snapshot authenticates, including address/name reuse and pending or late old-worker results. An explicit old install target never confirms against the replacement. Hold initial handshake while asserting first placement, then induce different JVM identity or a protocol error and confirm immediate revocation on detection.

### 3. `TestEngineObservationReconnectAndRefresh`

- Type — Concurrent observer integration
- Location — `loomspan-console/internal/cloudbackend/engine_observation_test.go`, `backend_test.go`, and `loomspan-console/cmd/loomspan-cloud/main_test.go`
- Proves — Stream EOF keeps the old inspection snapshot disconnected; before fresh snapshot completion no dispatch can use cached namespaces. Same JVM can restore a still-present namespace after a fresh snapshot; a different instance ID with the same UID can authenticate with zero Cloud publications and no installs. Refresh updates generation/publication/policy without affecting stream consumption. Observation worker errors leave Go database readiness independent.
- Inputs/fixture — Controlled SSE and snapshot producer supporting phase gates, fresh current `resumeCursor` on each connect, independent refresh responses, latched timeout/cancellation and different fresh instance IDs. Track count of all `/internal/v1/publish` calls, expected zero.
- Doubles or boundary isolation — Local root/connection contexts and Go HTTP peers. Keep ordinary application context independent of worker lifetime.
- Edge cases — Run refresh while the stream breaks, reconnects, or the Pod changes. Block a refresh on stale UID/JVM and verify both state and the returned result; mutate caller-owned observation copies and verify current state is unaffected. Check a cursor or SSE instance mismatch, auth failure, canceled refresh, bounded retry, repeated process cancellation and cleanup under the race detector.

### 4. `TestCloudTransportUsesInstallationMTLSAndPodIP` and `TestInstancePreservesNamespacePublicationIdentity`

- Type — Moved-client HTTP/TLS integration and decoder regression
- Location — `loomspan-console/internal/applicationclient/client_test.go`, `activity_test.go` and `get_test.go`
- Proves — Request reaches the peer by local IP using a DNS-only server leaf and correct SNI, with the installation trust pool and required Go client cert. Only an authenticated, exact-version, current instance snapshot reaches eligibility. Namespace publication version is nullable and opaque, generation ID is opaque, and each namespace keeps the recorded trace policy.
- Inputs/fixture — Root and leaf keys generated per test, peer signed by unrelated root, wrong DNS SAN, missing management certificate, wrong URI simulated in Go and exercised at the Java filter, absent/wrong Console key, canonical locked instance fixture and synthesized empty array. Rotate the temporary projected credential generation, then reconnect.
- Doubles or boundary isolation — Direct loopback TLS HTTP peer. Deliberately use a DNS identity with no route on that host so an accidental service/DNS dial fails.
- Edge cases — Incompatible version, wrong/duplicate JVM header, missing/duplicate namespace rows, missing fields, unknown policy, malformed nulls and wrong types, UUID different between cursor response and snapshot, cursor format/overflow. Protect existing standalone trust and profile behavior.

### 5. `viewsOffReturnsFrameworkSessionIdentity` and `readinessLeafCanReadOnlyTheLocalSnapshot`

- Type — Java HTTP integration, real pinned starter
- Location — `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationControllerTest.java`, `InvocationTestEngine.java`, `InvocationCutoverTest.java`, `EngineClientIdentityTest.java` and existing generation/fixture tests
- Proves — With views off, a real framework invocation succeeds through `POST /internal/v1/invoke` and returns exact text and canonical top-level `sessionId`. A started exception carries the Framework ID. A pre-session request or documented admission failure has no `sessionId` key. The production readiness path proves the live snapshot while the JVM is accepting traffic, and the dedicated leaf gets no access to other routes or the REST route outside its local/secure boundary.
- Inputs/fixture — Exact success text including whitespace and JSON-like text in the deterministic template. Fixed known IDs from `SkillInvocationResult`, `SkillException` and `SkillAccessDeniedException` doubles. Real `echo-release` capability via `InvocationTestEngine`, including the executor's `fail` path and validation or missing caller before invocation. Use synthetic TLS leafs with independently varied issuer/URI, API keys, projection renewal and readiness identity.
- Doubles or boundary isolation — In-process Spring Web/Tomcat on loopback and a temporary trace root. Use spy/captured Framework identity or the real outcome's trace/exception ID for an equality proof if the existing harness exposes it. For all started real cases also assert nonblank field and existing status/error classification.
- Edge cases — Execution view still absent when off, preserve existing view/error details when on, non-GET or queried snapshot, nonlocal peer and unauthenticated TLS even when the Console key is correct. Exercise the projected probe command on the actual image as well as the application filter, including availability before traffic and on shutdown. Keep the real engine startup test at zero Cloud publications even when a bootstrap namespace exists.

### 6. `TestInstallerContract` and `TestInstallerMaintainsSharedConsoleCredential`

- Type — Rendered manifest and installer integration
- Location — `loomspan-console/deploy/k3s/installer_test.go`
- Proves — Issue and mount appropriate certificate names, usages/URI/SAN/issuer and CA, maintain one Recreate engine and restricted engine networking, use the existing trace-only claim, and keep the two generated immutable Console Secret values equal on initialization, reconcile and workload-only replacement. Preserve PR 2.1.2 protected resources and Prepare behavior. Verify initial and replacement cluster have independent keys.
- Inputs/fixture — Fake kubectl ingress, Longhorn identity, issuer/Certificate response, TLS and workload resources, generated Secret documents, partially completed Secret creation and drift cases.
- Doubles or boundary isolation — Test worker implements only known commands and stores inputs in its temporary test fixture. Assert required order for issuer preflight, certificate definitions, identity/policy, secret equality and workload apply before cluster verification.
- Edge cases — First engine-enabled reconcile of a PR 2.1.2 install, both keys missing after a key-consuming deployment, one missing on partial creation, name collisions, concurrent create and safe retry, invalid/mismatched key, unsupported/unready issuer, additive ingress or egress drift, read-only settings, no engine API token, and trace-only mount. Ensure Secret payloads never appear in command arguments, errors or ordinary installer output.

## Safe Verification Commands

Run Go commands from `loomspan-console/` and Java commands from `execution-engine/`, unless otherwise stated.

- Red — `go test ./internal/cloudbackend -run '^TestEngineDispatchPausesDuringWatchLoss$' -count=1 -v` after adding its test seam. Record the actual assertion observed before completing behavior.
- Focused Go — `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s -count=1`.
- Race — set `$env:PATH = "C:\msys64\mingw64\bin;" + $env:PATH` and `$env:CGO_ENABLED = "1"` for the test process, then run `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud`.
- Framework inputs and Cloud build — `go run ./internal/buildtool framework-inputs materialize --source ../../loomspan-framework`, `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool framework-inputs version`, and `go run ./internal/buildtool build-cloud`. Compare the built executable's `--version` to the direct POM version.
- Pinned Java — `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` after implementing the entry point. Confirm it runs `mvn clean verify` in the wrapper and uses the same isolated Maven repository for the pinned JSLT/starter. Verify actual embedded starter bytes and record SHA-256 with the commit and exact POM version. Exercise `EngineClientIdentityTest,InvocationControllerTest,InvocationCutoverTest,PublicationGenerationTest` through the established Maven verify suite.
- Local images — `docker build --tag loomspan-execution-engine-pr213-local:verify .` from `execution-engine/` and `docker build --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr213-local:verify .` from `loomspan-console/` with the linked Linux binary. Record local image identities. Use `docker run --rm --network none loomspan-cloud-pr213-local:verify --version`. Use isolated loopback/TLS fixture mounts for the engine startup and snapshot probe, with no registry publish or cluster access.
- Full safe suites — `go test ./...` and `go run ./internal/buildtool verify`, plus the complete pinned Java `clean verify` above and `git diff --check` from Cloud root.
- Optional local fixture execution independent of any cluster — after setting the established `LOOMSPAN_TEST_PG*` inputs to a disposable loopback-only PostgreSQL instance, run `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v`. This does not replace the installed same-process check.

## Required Verification in the Designated K3s Environment

Use an explicitly designated non-production context on every command and the approved issuer, database and ingress fixtures. Use the complete procedures in `loomspan-console/deploy/k3s/README.md`, extended by implementation. Keep credential values out of console output and artifacts. Record actual commands, observed results, remaining prerequisites and owning ticket in `ai/thoughts/implementation/PR-2.1.3-engine-observation.md`. The earlier handoff did not observe an actual missing Secret event. If a pending mount or issuance error occurs here, capture the selected noncredential fields and rerun the affected check after issuance.

| Required check | Action and evidence |
| --- | --- |
| Actual service account API use | Start Go using its installed ServiceAccount, identify authenticated list and subsequent watch against namespaced core Pods with the specified selector and returned resourceVersion. Check Go's transition evidence and, if available, audit metadata for both operations. An authorized, short-lived ServiceAccount probe can issue actual list/watch using the same identity with the named Roles. `kubectl auth can-i` is supporting permission evidence. Verify the RoleBinding's subject plus unsupported verbs using README commands. |
| Installed issuer, engine authorization and zero-publication observation | Initialize using `install.ps1 -Mode Initialize -Context $cloudTestContext` and the documented named parameters. Record cert-manager Certificate Ready for all required names and presence of the projected keys by key name only. Use `kubectl --context $cloudTestContext -n loomspan-engine wait --for=condition=available --timeout=180s deployment/execution-engine`. Record Ready=True, Pod UID, auth-confirmed JVM ID, linked compatibility version, and zero Cloud publications from the deployed Go observer before any publish. Exercise actual direct IP and the stable DNS-only certificate identity. |
| TLS and NetworkPolicy negatives | On the scoped verification fixture and from an allowed Go network identity, exercise no client cert, wrong URI with correct key, wrong/untrusted engine DNS/issuer, and missing/incorrect API key. The controlled HTTP/TLS suites establish these independently as well. Verify authorized Pod access succeeds after the negatives. Compare access attempts from a management-namespace non-Go Pod and, if designated, a Go-labeled Pod in the wrong namespace. Ensure policy inputs do not leave fixture credentials or resources exposed. |
| Key continuity and replacement | Capture the two Secret values in memory and report equality only, run closed-stdin `install.ps1 -Mode Reconcile -Context $cloudTestContext` with the same named parameters, then perform an approved ordinary engine Pod replacement. Wait for a fresh authenticated observation after each action. Record equal-to-original on both sides, instance identity and UIDs/restart count, with no key bytes, encoded form or key-derived identifiers. |
| Snapshot lifecycle | Compare a same-UID JVM restart and ordinary replacement when permitted, including fresh auth and before/after JVM IDs. If interruption injection on K3s is authorized, interrupt only the Kubernetes watch and retain the Console peer. Record paused new selection while watch is lost, and follow the resynchronization/termination scenario. The deterministic live-stream/watch-peer test supplies executable evidence for precise races, batch ordering and absence of install calls. |
| Encrypted Longhorn workload marker | Use scope-limited `kubectl --context $cloudTestContext exec` commands in the actual engine and Go Pods. Write a unique marker through the engine trace path and compare the exact bytes through the Go trace path. Inspect selected volume and mount fields for only the trace directory in Java. Clean only the fixture marker. Hand PR 2.1.7 `/var/lib/loomspan/engine-traces`. |
| Inherited readiness, deployment and Postgres recovery | After management TLS issuance, rerun every required credential-dependent item in the [PR 2.1.2 ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification). Check the installed backend mount, actual Role/RoleBinding and projection, invalid-config then issuer correction on the listener, and real public HTTPS routing and replacement-pod pack marker. For Postgres, start Go with the dedicated fixture offline, observe 503 at the existing Pod port-forward, bring the fixture back and verify readiness 200 and applied migration history with the same Pod UID, container ID and restart count. The database gate test and this deployed proof have separate records. |
| Inherited independent storage/ingress/recovery rows | Track Initialize/Reconcile preservation, restricted operator behavior, scoped storage probes, NFS denial, writable/read-only/atomic rename behaviors, two-node flock, and ingress responder wire limits/timing/flush from the existing handoff. Track replacement-cluster recovery with a separate authorized context and restored volume. Storage and ingress probes have no dependency on management TLS. Report their actual prior/deployed results or exact continued prerequisites. A single-node or otherwise incomplete fixture does not establish the two-node or restore acceptance. |

## Optional Developer Checks

None for required deployment verification. The optional disposable local PostgreSQL suite can supplement the canonical local suites and reported deployed recovery evidence.

## Exit Criteria

- [x] Record the red failure on the new observation path, then pass focused tests, all related Go and Java suites, race checks, and image/provenance verification.
- [ ] Map each ticket acceptance criterion to the implementation plan's executable evidence and record the actual environment-specific results.
- [x] Verify Kubernetes and Console disconnection, concurrent refresh, engine mTLS and API-key checks, exact JSON text and session identity, and probe isolation across the relevant boundaries.
- [ ] Report Go/Java version match, deployed actual list and watch, Ready empty engine, key continuity, workload marker, and applicable PR 2.1.2 checks with original same-process recovery.
- [x] Keep routine local suites isolated to loopback, simulated Kubernetes, temporary storage and controlled build dependencies.
- [x] The developer authorized the local checkpoint and deferred live verification. The [PR 2.1.4 Pipeline notes](../tickets/PR-2.1.4-owner-applications.md#pipeline-notes) carry the handoff forward. Live acceptance rows stay open until verified.

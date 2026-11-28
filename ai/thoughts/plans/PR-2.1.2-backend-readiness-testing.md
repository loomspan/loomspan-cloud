# Full Cloud backend readiness testing plan

## Change Summary

Exercise startup, migration, readiness, reload, Go HTTP deadlines, and the installer from their normal entry points. Verify the Longhorn storage and ingress contract on a specifically authorized K3s installation. Track which deployment checks can run before the required PR 2.1.3 client TLS Secret exists. [Implementation plan](PR-2.1.2-backend-readiness.md) · [Ticket](../tickets/PR-2.1.2-backend-readiness.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Lifecycle | Service routes accept traffic too early, or a bad prerequisite wedges an otherwise recoverable process | TCP listener, health transitions, invocation gate, same process, and cancellation checks |
| Config | Partial swap, explicit zero treated as missing, malformed application disables its peers or silently falls back | Production decoder, loopback reload and concurrent snapshot checks |
| Database | Connection options diverge, two migrations race, or failed SQL reports ready | Real disposable PostgreSQL, advisory lock and server-side history observations |
| HTTP | Global server/ingress deadline clips streams, path lookalikes inherit timeouts, or ingress owns the Invoke limit | Go deadline and stream fixtures, real ingress timing and byte forwarding with a disposable responder |
| Storage | Rerun silently substitutes storage or changes credentials; alias mounts a second disk or reveals parent paths; lock works only locally | Installer command sequencing, live UIDs/handle and Secret equality, cross-namespace marker and lock results, mount boundaries |
| Deployment | Probe and mounted credentials fail to launch Go, or mismatched RBAC and selector break next ticket | Manifest assertions, installed permission checks, container state and HTTPS through Service |

## Existing Coverage and Environment Constraints

`cmd/loomspan-cloud/main_test.go` tests cancellation. `internal/cloudbackend/backend_test.go` verifies shared proxy composition and separation from standalone routes. `internal/config/config_test.go` covers standalone configuration validation, and `internal/skillidentity/identity_test.go` covers portable names. Keep those checks. `internal/applicationclient/activity_test.go` and `artifact_test.go` establish existing Console transport behavior. The canonical Go build and verify commands and fixture input pin come from PR 2.1.1. [Research](../research/PR-2.1.2-backend-readiness.md) · [PR 2.1.1 handoff](../implementation/PR-2.1.1-console-home.md)

Run automated tests with temporary files and loopback endpoints. No designated K3s context or authorized database target is available at planning time. The installed Docker client establishes no running daemon or fixture availability. Real PostgreSQL integration needs a disposable loopback fixture with explicit credentials. Live install checks require a developer-designated non-production context, allowed changes, ingress hostname/TLS reference, Longhorn prerequisites and authorized Postgres access. Keep operator credentials out of the repo, diagnostics and test evidence. Use the installed tools only after the relevant target is supplied.

## Failing Test First

- Name: `TestFullCloudReadinessRecoversOnSameListener`
- Type: Service integration with a loopback socket and controlled connection/migration steps.
- Location: `loomspan-console/cmd/loomspan-cloud/main_test.go`.
- Arrange/Act/Assert: Drive the production command's serve path with a temporary YAML file and a single connection identity. Request `/readyz` when the configuration is malformed, with an HTTP issuer, and with a valid offline HTTPS issuer while the PostgreSQL dial seam is still failing. Expect 503. Enable successful dial and hold migrations, then release them. Expect 200 on the original listener only after success. Assert no successful readiness occurred before release.
- Expected pre-change failure: The current command waits for context cancellation without binding an HTTP listener. The first HTTP readiness probe has no server.

## Tests to Add or Update

### 1. `TestProductionExample`, `TestStartupAndReloadValidation`, and `TestApplicationOverrideIsolation`

- Type: Parser and value tests.
- Location: `loomspan-console/internal/cloudconfig/config_test.go` and `internal/cloudidentity/namespace_test.go`.
- Proves: The shipped example loads with an absolute password-file path, the named positive duration, all defaults, and the intended zero plus inherited quotas. A valid reload is decoded independently from startup values that would fail on restart.
- Inputs/fixture: Committed example plus table-driven YAML fragments. Cover valid HTTPS values with an offline host, malformed/HTTP/hostless values, port and TLS policy boundaries, absent/empty required fields, multi-document YAML, duplicate global fields, malformed file, and unknown fields.
- Doubles or boundary isolation: Production parser with files under `t.TempDir`, with no database or issuer client. Verify that a valid literal namespace override exists in the snapshot without a database row.
- Edge cases: 61 and 62 bytes, missing numeric owner or slug, reserved substrings, uppercase and non-ASCII keys, zero and overflow quotas, partial values, numeric owner spelling preserved, and duplicate keys or fields within one entry. Verify a malformed sibling marks that whole application skipped and that correction resumes it. Removing an override uses the newest default.

### 2. `TestFullCloudReadinessRecoversOnSameListener`, `TestReadyFailureAndCancellation`, and `TestConfigReloadPublishesOneSnapshot`

- Type: Lifecycle and network integration.
- Location: `loomspan-console/cmd/loomspan-cloud/main_test.go` and `internal/cloudbackend/startup_test.go`.
- Proves: Read, parse and global validation failures keep the process unready until corrected. DB attempts use bounded backoff and cancellation. The original listener flips to ready only after migration success and routes other requests only after readiness. Migration failures leave readiness false and yield an actionable log. The runtime handle, poller and listener close on shutdown.
- Inputs/fixture: Replace the mounted YAML atomically after startup, with at least two namespace names. Change all reloadable defaults and interval alongside the issuer. Inspect readers' snapshots while reloading. Assert readers get either complete old or complete new state and see the original issuer until a fresh start. Then test malformed bytes, invalid global value, unreadable path, invalid application entry, and its correction, including bad entry at startup and reload.
- Doubles or boundary isolation: Explicit dial/migration and time seams, loopback socket, test-local logger and dedicated files. Use synchronization events and short deadlines instead of arbitrary sleeps. Add PostgreSQL integration as below for the actual driver and SQL.
- Edge cases: Shutdown while waiting for config, retry timer, migration or active request; listener bind failure; unknown and standalone routes remain unavailable; retry logging uses stage names and emits no credential values; healthy database plus offline HTTPS issuer becomes ready without an issuer request. A dial/transport seam that fails the test on issuer use makes the no-network assertion observable.

### 3. `TestPostgresMigrationIntegration`

- Type: Opt-in native PostgreSQL integration.
- Location: `loomspan-console/internal/cloudbackend/database_integration_test.go` and test-only migration files under `testdata/migrations`.
- Proves: Configure the production pgx path with an explicit loopback host, port, username, test-only database and password file. Exercise the exact embedded baseline from production and verify Goose history, then restart using the same database and verify no new migration row. Use a separate uniquely owned fixture schema/database with test-only DDL to make application count observable. Hold the production Goose advisory key from a dedicated connection and show that two contenders cannot advance until release. After release the contenders complete, and exactly one committed DDL effect/version exists. Introduce a failing transactional migration in a different fixture schema/database and verify no successful version, false readiness and actionable migration-stage logging. Confirm production only embeds its intended SQL.
- Inputs/fixture: A disposable Postgres server reachable through explicitly configured loopback test references. Isolate all credentials in the test process or temporary permission-scoped files. Reference the same physical target across stop/start or an initially closed loopback gate and the actual PostgreSQL driver. Assert a waiting application instance reaches readiness when the gate opens and uses its original process/listener identity.
- Doubles or boundary isolation: Use a driver-free stub only for scheduler/controller coverage. Count PostgreSQL evidence from the real server. Keep fixture credentials and preflight errors out of shared output.
- Edge cases: Hostname mismatch or missing trust for a fixture with certificate verification, an ordinary production restart, unexpectedly empty migration inventory, and concurrent migration attempts on independent sessions.

### 4. `TestHTTPResponseBudgets` and `TestStreamFlushAndUnboundedWriteDeadline`

- Type: HTTP unit and loopback service tests.
- Location: `loomspan-console/internal/cloudbackend/http_policy_test.go`.
- Proves: Production middleware and server settings classify exactly the two specified Cloud API POST paths and apply 210s and 90s. A bounded test handler sees the production deadline, with test-scale timer seams as needed to exercise expiry. A streamed response flushes distinct chunks across the shorter test deadline. Other methods, paths, trailing slashes, extra segments and the readiness endpoint do not acquire those two route budgets.
- Inputs/fixture: Request table from the Phase 1 REST API and controlled flushing responder. Compare literal standards at both layers so a shared mistaken constant cannot make the test pass. Assert the production ingress definition does not install a smaller request body cap.
- Doubles or boundary isolation: Loopback only, no business handler required. Deployed ingress checks use a temporary controlled responder. PR 2.1.5 proves actual Stage ZIP cutoff, PR 2.1.6 proves actual Publish beyond 90s, and PR 2.1.7 proves Invoke's actual body error and dispatch behavior.
- Edge cases: Body readers with and without Content-Length, earlier cancellation, and client disconnect from a stream.

### 5. `TestInstallerContract` and `TestInstallerRejectsStorageDrift`

- Type: Manifest and installer service integration with a fake kubectl executable.
- Location: `loomspan-console/deploy/k3s/installer_test.go` with disposable fixture responses. Place the Go test in this package so `go test ./...` includes it.
- Proves: Every cluster command carries the explicit context. Namespace creation precedes namespaced writes. The Secret is created once using stdin before the claim; rerun with closed stdin preserves Secret, PVC/PV, volume handle and config. Rerun aborts on lost or incompatible storage and a forbidden/API error before reconciling workloads. Verify the management/engine bindings, one replica/Recreate, ClusterIP, required management TLS mount, paths, selectors, read-only config directory, distinct password Secret and exact ingress priorities and timeouts.
- Inputs/fixture: Fake kubectl response sequence for initial and installed states, lost Secret, changed Secret/PV/PVC identity, missing kind and drifted share endpoint, live-object incompatibility and interruption. Verify only the permitted fields are included in logging. A short fake-spawned test fixture can capture stdin temporarily to assert wire encoding with a synthetic value and immediately remove the fixture data.
- Doubles or boundary isolation: Fake process never accesses kubeconfig or a cluster. Check shell and rendering syntax on the developer host. The live installer proves the hidden terminal prompt and storage properties.
- Edge cases: Concurrent or partial first provisioning fails safely; protected resource conflict never causes force replacement; unresolved alias identity prevents apply; a hard error names the resource and intended recovery action.

## Safe Verification Commands

From `loomspan-console/`:

- Focused: `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s`.
- Related suite: `go test ./internal/config ./internal/skillidentity ./internal/applicationclient ./internal/console ./internal/browserapi ./internal/webhost`.
- Full safe suite: `go test ./...` and `go run ./internal/buildtool verify`.
- Race-sensitive suite with the documented Windows PATH and CGO setup: `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig`.
- Build: `go run ./internal/buildtool build-cloud` with the PR 2.1.1 pinned inputs. Compare the binary's `--version` to `go run ./internal/buildtool framework-inputs version`. Check the Linux container runs that linked Full Cloud binary.
- Native PostgreSQL, explicit opt-in after provisioning the test-only loopback DB: `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v`. The suite skips with a reason outside an explicitly configured local fixture. Record that as unexecuted native coverage when summarizing. Default Go tests make no live PostgreSQL or Kubernetes connection.

## Required Authorized-Environment Verification

The developer approved proceeding with implementation and locally runnable checks. Live checks remain pending until the developer designates the non-production K3s context, ingress hostname, and interruptible PostgreSQL fixture. Record each pending check and its exact prerequisites in the implementation handoff. After a target is designated, run checks independent of the required management client TLS Secret and use the ticket's PR 2.1.3 handoff for checks actually blocked by that Secret.

All commands below refer to the operator-designated non-production K3s context and dedicated disposable fixtures. The test plan requires `--context` or the installer's `-Context` explicitly in every operation. Actual variable values are nonsecret run inputs, except Secret contents supplied out of band. Run independent checks before a deployment needing the management TLS Secret. Capture exit status and selected nonsecret fields for each check. Implement the supported operational commands and fixture provisioning in `deploy/k3s/README.md`.

| Acceptance evidence | Procedure and objective observation |
| --- | --- |
| Encrypted bootstrap and hidden prompt | From the module run `pwsh -NoProfile -File ./deploy/k3s/install.ps1 -Context $cloudTestContext -Mode Initialize` with the documented host, image, Secret references and initial YAML arguments. Observe interactive input echo is disabled. From the bound management PVC read its PV/CSI handle and inspect the corresponding Longhorn Volume's encryption and RWX fields. Verify the PV's Retain and Secret references. |
| Unattended reinstall and fail-closed storage | On the same encrypted installation write unique bytes through an authorized temporary pod scoped to its intended storage subdirectory. Capture PVC/PV UIDs and Longhorn handle. Run `pwsh -NoProfile -File ./deploy/k3s/install.ps1 -Context $cloudTestContext -Mode Reconcile` with stdin closed and the documented deployment parameters. Verify identities and marker bytes and compare the volume-passphrase Secret in process, printing only equality. Force an unavailable prerequisite with a deliberately restricted test operator identity or fault fixture, leaving the real Secret and persisted storage intact. Verify the diagnostic and unchanged backing identities and resource count. |
| Shared storage scoping and atomic rename | Independently of the Go TLS mount create installer-documented temporary readers/writers against the Go and engine trace mounts. Write through one and read the same marker through the other. Verify the engine sees only traces, the root share is unavailable to workload network clients, Go config is read-only and writable directories function. Test same-directory rename and show the new path returns the identical completed bytes and the old name is absent. PR 2.1.3 later repeats the marker with the actual engine and Go pods. |
| Cross-node locking | Use the exact retained backing storage above. Schedule the trace test pods with required node placement on two distinct schedulable nodes and obtain both actual `spec.nodeName` values via `kubectl --context $cloudTestContext get pods -n $verificationNamespace -o wide` in each applicable namespace. Use the same trace file and exclusive Linux `flock`. Establish the holding process's success, then observe a bounded non-blocking contender exit specifically indicating contention. After explicit release, the contender must succeed. A mount or I/O failure and same-node placement are insufficient. If only one schedulable node exists, record that actual node count and keep the two-node criterion pending for Phase 1. |
| HTTPS path, timing, and forwarded bytes | Inspect the admitted IngressRoute and effective Traefik behavior. Under the approved dedicated hostname use a disposable responder with the same route rules, avoiding a new publicly exposed test endpoint on a shared installation. Verify delayed Publish and Invoke responses within 210s/90s and expiry at the respective budget (within measured timing tolerance), and observe an ordinary stream flush beyond the constrained route durations. Send counted 20,971,520- and 20,971,521-byte bodies both with Content-Length and streaming/chunked; the upstream responder records all bytes and controls the status. Check the regular deployed Go Service via the intended HTTPS hostname and certificate. The fixture confirms ingress transfer, while PR 2.1.7 supplies the real Invoke application's response. |
| Readiness, native DB, and replacement | Confirm the required TLS Secret prerequisite independently if the pod is stuck in container creation. If present, with other prerequisites satisfied reproduce malformed/HTTP/offline HTTPS issuer and bad-config recovery by modifying only the approved fixture's YAML. Start Go with Postgres offline, restore it, record unchanged pod UID, unchanged container ID/restart count and `/readyz` transition, and inspect nonsecret migration history. Force invalid SQL only on the separate native test fixture. Verify the mounted config and packs, seed marker bytes through the approved storage fixture, replace only the designated test Go pod, and verify the new pod UID and retained data. Test 2 observes the exact reload state through the production loop's in-process accessors, since the runtime has no public quota reader at this checkpoint. Use the approved Service and ingress for their respective observations. |
| Identity and mount boundaries | Inspect actual pod and Role/RoleBinding fields. Verify `list` and `watch pods` in engine namespace using authorized impersonation or a disposable ServiceAccount verification pod. Verify additional API verbs and out-of-scope resources are unavailable as appropriate. Compare Secrets by in-process predicate only and inspect mounted file names and read-only declarations without reading their contents into evidence. |

For an actual missing required management TLS Secret, record each affected command, observed failure, reason and PR 2.1.3 in the implementation handoff, then link it in that ticket's Pipeline notes. Store any unrelated unavailable context/database prerequisite as an unexecuted required check. Do not report an observed mount failure or one-node condition without querying the authorized installation and observing it.

## Optional Developer Checks

None. The eventual PR 2.1.6 Publish through the real business route remains its own completion evidence.

## Exit Criteria

### Local checkpoint

- [x] The new readiness test demonstrates the missing listener on the original flow and passes with the production serve path.
- [x] Parser, lifecycle, HTTP and installer tests pass with safe default boundaries and broad Go verification and linked Cloud build.
- [x] Exercise the native PostgreSQL suite if a disposable loopback fixture is available. Record unexecuted native coverage with its exact prerequisites when that fixture is unavailable.
- [x] Record actual verification evidence and each pending live check with its exact prerequisites and any applicable TLS Secret dependency. Apply the ticket's Pipeline notes to any check transferred to PR 2.1.3.

### Remaining acceptance evidence

- [x] Native PostgreSQL evidence proves readiness recovery, lock contention and exactly-once migration, subsequent startup, and failure semantics.
- [ ] Authorized deployed evidence proves encrypted provisioning, unattended preservation, failure without replacement, mounted paths and atomic rename, ingress budgets and request forwarding, pod replacement, and scoped access, subject to the ticket's documented TLS check transfer to PR 2.1.3.
- [ ] Cross-node locking includes two distinct observed node names and the contention/release sequence, or the authorized installation was observed to have only one node and the required Phase 1 check is recorded pending.

# PR 2.1.3 Full Cloud engine observation

- [Ticket](../tickets/PR-2.1.3-engine-observation.md)
- [Implementation plan](../plans/PR-2.1.3-engine-observation.md) and [testing plan](../plans/PR-2.1.3-engine-observation-testing.md)
- [K3s installer and verification procedures](../../../loomspan-console/deploy/k3s/README.md)

## Runtime handoff

`Backend.PlacementTarget()` is the common Validate and Install selection.
`Backend.InvokeTarget(namespace)` adds `Ready=True` and exact namespace
membership. Both require an authoritative Pod watch, exactly one selector
match, a usable IP, no deletion timestamp, and a current authenticated snapshot
for the same namespace, name, UID, and address. The target carries the Pod UID,
JVM ID, and authenticated client. Downstream callers take a fresh selection for
each new dispatch. Requests already admitted retain their own deadlines.

`Backend.EngineObservations()` returns detached copies of the last synchronized
Pod set, watch authority, the current observation, and at most one disconnected
observation. During watch loss it marks the retained Pod set unsynchronized and
leaves a corresponding Console connection alive. On resynchronization it
applies the accepted relist as one membership change. A terminating or pending
Pod still counts toward overlap. A retired Pod's asynchronous response cannot
qualify its replacement.

`Backend.RefreshEngine(ctx, target.Identity)` reads a fresh snapshot for the
expected Pod UID and JVM ID. It fences results to the connection on which that
refresh began, and uses a caller deadline and a per-connection serialization
gate without blocking stream consumption. A new refresh may use a freshly
authenticated connection to the same Pod and JVM. A disconnected snapshot
cannot confirm an install. A changed JVM or Pod must acquire its own
authenticated snapshot. An observation, reconnect or refresh sends no install
requests. PR 2.1.5 consumes placement for Validate, PR 2.1.6 consumes it for
Install and eventual confirmation, and PR 2.1.7 uses the Invoke decision and
the engine trace mount at `/var/lib/loomspan/engine-traces`. Phase 2 owns
continuing reconciliation and conditional restoration.

Go database and migration readiness remains process-owned and independent of
the engine workers. Kubernetes discovery uses the existing Pod ServiceAccount
projection. Engine requests dial the watched Pod IP with DNS SNI
`execution-engine.loomspan-engine.svc`, installation-only roots, and the
cert-manager-issued management key pair. The observer reads one projected
credential generation per connection attempt. The Cloud installer creates
three Certificates, two immutable copies of one random key, and one restricted
Recreate engine with a trace-only PVC mount. The credential-free
`loomspan-console-key-initialized` ConfigMap preserves the original-key
requirement if both workload objects have been removed. The engine's dedicated
readiness leaf reaches the real authenticated instance route on loopback while
Spring accepts traffic.

## Starter and wrapper provenance

From `execution-engine/`, `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework`
exported Framework `4046cbcf5fb00df8967381706585336221b0aefc` with Git replacement
objects disabled. The POM matched the input lock and the linked Go release
`1.0.0-beta.10-SNAPSHOT`. The pinned Framework JSLT installer built
`cf30e6d9be247d489dac6bf53bf930322c8fd663`, then Maven installed the starter
and ran wrapper `clean verify` in the same fresh Maven repository with
SNAPSHOT updates disabled. The 64 wrapper tests passed. The script compared
the packaged starter's bytes to the local build:

| Artifact | SHA-256 |
| --- | --- |
| Starter JAR, both resolved and in wrapper `BOOT-INF/lib` | `329aafb9308dc2de7f5fdabf871e719ed89e4c76bf4045f8399eb4a6d8ea704f` |
| Wrapper JAR | `bbc62c0a618f429d7a5b01ba6b164ea5dc08c7a5c0e64ab328bb1c11f7ac2ecf` |

The Java suite exercised the real pinned Framework over an authenticated
loopback request. It covered exact text with views off, started and pre-session
failures, root session identity, TLS filtering, readiness and renewed server
leafs. The test certificates include a `localhost` SAN and the Java clients
disable proxies. This stabilizes HTTPS tests on Windows across connections, where
the numeric loopback fixture had encountered a reverse-DNS hostname mismatch.

## Local acceptance and verification

| Acceptance evidence | Result |
| --- | --- |
| Red placement test | `go test ./internal/cloudbackend -run '^TestEngineDispatchPausesDuringWatchLoss$' -count=1 -v` failed on the first placement assertion against the seam-only scaffold, which supplied no watch or authenticated engine state. |
| Watch loss, termination, overlap, and independent admitted work | Controlled TLS Kubernetes and held SSE/Console peers verified dispatch stops on watch EOF, work already admitted completes, an accepted relist includes the terminating Pod, both UIDs count during overlap, and only the replacement's own fresh snapshot enables dispatch. |
| Placement, Invoke and reconnect | Go covered Ready=False and a literal empty namespace array, exact namespace membership, addressless selector matches, cached namespace exclusion, same-JVM renewed eligibility, same-UID JVM restart, wrong-JVM cursor and stale refresh suppression. Observers made zero install calls. |
| Authentication and publication data | Go verified direct IP against a DNS-only leaf, independent TLS client certificate and Console key checks, mismatched URI and DNS, untrusted issuer and immutable snapshot copies. The pinned wire corpus and decoder tests preserved generation, nullable opaque publication version and trace policy. Java verified the actual URI gate and readiness scope. |
| Installer key continuity and boundaries | Fake kubectl verified issuer gating, Certificate SANs and usages, combined NetworkPolicy selector, restricted Java workload, trace-only mount and Go projection. It exercised independent fresh keys, one-copy recovery, unchanged keys after reconciliation and workload replacement, and rejection of lost or mismatched keys. |
| Exact Go release | `go run ./internal/buildtool framework-inputs verify`, `framework-inputs version`, `go run ./internal/buildtool build-cloud` and `./build/loomspan-cloud.exe --version` passed. The lock covered 232 files. |
| Focused and full Go | `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s -count=1`, `go test ./...` and `go run ./internal/buildtool verify` passed with Go 1.26.5. The native buildtool suite used Node 24.18.0 and npm 12.0.2 and passed 612 frontend tests. |
| Race and static verification | `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud` passed with MSYS2 gcc and `CGO_ENABLED=1`. The PowerShell parser and `git diff --check` passed. |
| Local Cloud Linux image | `docker build --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr213-local:verify .` used the Linux amd64 binary cross-built with the same verified release linker value. Image ID `sha256:c609f755f459f06cab2455fad584678fd85366dc74b8fd38e092805795ebb8e3`. `docker run --rm --network none loomspan-cloud-pr213-local:verify --version` printed `1.0.0-beta.10-SNAPSHOT`. |
| Local engine Linux image and snapshot probe | `docker build --build-arg FRAMEWORK_COMMIT=4046cbcf5fb00df8967381706585336221b0aefc --tag loomspan-execution-engine-pr213-local:verify .` packaged the verified wrapper above and reported the matching commit label. Image ID `sha256:546716b079b13127ca2ef94574c6116e9c3d3ef17b3c8316568a926fe73ff5d0`. `pwsh -NoProfile -File ./verify-image.ps1 -Image loomspan-execution-engine-pr213-local:verify -FrameworkVersion 1.0.0-beta.10-SNAPSHOT` passed. The packaged probe failed before startup and after SIGTERM, authenticated while accepting traffic, and rejected a wrong key. The management leaf reached the fresh empty engine by loopback IP using its DNS-only leaf and received a snapshot at the exact Go release version. |

The optional disposable PostgreSQL integration command was unrun for this
ticket. The prior PR 2.1.2 run is linked below. The full Go suites used no
PostgreSQL fixture variables. The controlled tests and both local runtime image
checks used loopback or in-process fixtures with no uploaded image or deployment.

## Pending designated-environment verification

The developer authorized deferring the PR 2.1.3 live checks and proceeding to
independent review and a local commit on a clean result. Each live check stays
open until verified. The [PR 2.1.4 Pipeline notes](../tickets/PR-2.1.4-owner-applications.md#pipeline-notes)
carry this handoff forward. No K3s context, issuer, HTTPS hostname, or Postgres
fixture was designated. Live commands are pending, and no missing-Secret Pod
event was observed. Use the [testing plan's deployment matrix](../plans/PR-2.1.3-engine-observation-testing.md#required-verification-in-the-designated-k3s-environment)
and the [PR 2.1.2 ledger](PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
to run and record each observation when its prerequisites are available.

| Pending evidence | Remaining prerequisite |
| --- | --- |
| Initialize, actual list and watch under the installed ServiceAccount and RoleBinding, Certificate Ready and key-name evidence, and a ready empty engine observed over its Pod IP | Designated context, issuer and trust, operator, approved images, input Secrets and storage. The local startup may expose the Framework's built-in namespace with no Cloud publication. |
| Correct Go network identity, denied alternate peers, issued mTLS and API-key negatives | Scoped test identities, validated CNI enforcement and approved fixture credentials. |
| Key equality across Initialize, closed-stdin Reconcile and ordinary Pod replacement, plus fresh observations and JVM lifecycle | Authorized replacement procedure. Watch-only interruption and same-UID restart require explicit fixture approval. |
| Real writable trace marker open from both engine and Go, limited Java mount | Bound encrypted Longhorn volume, trace projection and approved scoped exec. |
| The inherited credential-dependent Go settings, readiness, public route and replacement checks | Issued management client TLS, actual volumes and ServiceAccount, designated ingress hostname and a dedicated Postgres fixture that can be brought offline and back without replacing the Go process. Record same UID, container ID, restart count and applied migration history. |
| Independently pending PR 2.1.2 storage preservation, egress/NFS, two-node locking, ingress responder, and replacement-cluster restore | Separate approved storage probes, two eligible Linux nodes, responder/hostname, designated replacement context and restored volume according to the inherited ledger. These checks have their own prerequisites. |

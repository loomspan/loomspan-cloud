# PR 2.1.4 Owner Applications Implementation

- [Ticket](../tickets/PR-2.1.4-owner-applications.md)
- [Implementation plan](../plans/PR-2.1.4-owner-applications.md) and [testing plan](../plans/PR-2.1.4-owner-applications-testing.md)
- [HTTPS test issuer and deployment procedure](../../../loomspan-console/deploy/k3s/testissuer/README.md)

## Runtime handoff

`RuntimeState.Verifier.VerifyBearer(ctx, authorization, audience)` establishes
the typed caller. The REST adapter uses `authenticated`. Its issuer is fixed
at startup, and the key cache survives reload. The verifier uses normal HTTPS
validation and replaces the complete key set after each successful fetch. The
ten-minute window begins at fetch completion. Issuer requests happen during
bearer verification, so readiness still depends on configuration, PostgreSQL
and Goose migrations. Verifications that need keys while one fetch is in
progress share its result. Each caller can stop waiting independently, and
the next verification can retry after a failed fetch. The signed, normalized
top-level email is available via `Caller.Email()`.

`RuntimeState.Applications.CreateApplication(ctx, caller, slug)` returns the
stored application and whether it already existed. Goose migration 2 defines
the durable owner ID and application state. Application retries preserve the
existing row. A Deleting row continues to reserve the slug. Both REST identity
fields and the database key use the same assigned namespace.
Create reads a single JSON object with a 64 KiB parsing budget for the request
envelope. The namespace rule independently enforces the 61-byte name limit
and reports the slug allowance for the assigned owner prefix.

`RuntimeState.Applications.RequireApplication(ctx, caller, namespace,
permission)` reads the current owner and application state for both
`ManagerPermission` and `CallerPermission`. The missing and inaccessible
outcomes share `ErrApplicationNotFound`. A failed required SQL read returns
`ErrApplicationAccess`. The REST writer maps these to 404 and 503,
respectively. After a successful authorization, each Stage, Publish or Invoke
handler applies its own Deleting response before any write or engine call.

[Stage](../tickets/PR-2.1.5-stage-and-validate.md) and
[Publish](../tickets/PR-2.1.6-first-publication.md) use Manager authorization.
[Invoke](../tickets/PR-2.1.7-invoke-first-skill.md) uses Caller authorization
and the same normalized email for the execution caller. Use the fixture's
`mint` command with a fresh owner token for the phase-close Create repeat.
The corresponding Phase 3 work owns MCP audience selection and membership.

## Local acceptance and verification

Run the Go and buildtool commands from `loomspan-console/` with Go 1.26.5.

| Acceptance evidence | Verified result |
| --- | --- |
| Red listener test | `go test ./cmd/loomspan-cloud -run '^TestCreateApplicationRouteRequiresBearer$' -count=1 -v` reproduced the ready mux's 404 before implementation. The focused suite afterward verified 401 and its JSON message. |
| JWT and JWKS behavior | `go test ./internal/cloudauth ./internal/cloudidentity -count=1` passed. The clock-controlled HTTPS path uses the cached key at 9:59, refreshes once and fails at 10:00, and starts a new window only after recovery. It also checks rotation, removed keys, empty sets, overlapping refreshes and cancellation, hosted and self-hosted asymmetric algorithms, normal CA and hostname verification, and invalid responses. |
| Authenticated HTTP and shared permission | `go test ./internal/cloudauth ./internal/cloudidentity ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud ./deploy/k3s/... -count=1` passed. Tests covered signed claim shapes, exact audience, identity derived from the verified token, offline startup and recovery, and zero app calls on authentication rejection. Both supported permission levels authorize the owner. Other-owned and missing applications have byte-identical 404 bodies. The unavailable lookup returns 503 before the downstream test operation. |
| Durable identity and native PostgreSQL | `go test ./internal/cloudbackend -run '^TestPostgres(Migration\|OwnerApplications)Integration$' -count=1 -v` passed both tests on a new Docker PostgreSQL 17.12 container bound to loopback. The fixture settings named a disposable `loomspan_test_*` database and a mounted password file. The tests ran real Goose history upgrade, lock contention, offline recovery, restart and native TLS cases. Concurrent same-slug and different-slug HTTP requests used real SQL transactions. One same-slug 201 and stable 200 repeats confirmed the namespace. SQL assertions checked normalization, owner isolation, prefix-specific 61/62 bounds, rollback, initial defaults, retained settings, Deleting, recreation after slug release and access outages. |
| Broad verification | `go test ./...` and `go run ./internal/buildtool verify` passed with native Windows ACL support, Node 24.18.0 and npm 12.0.2. The canonical run included type checks and 612 frontend tests. `go test -race ./internal/cloudauth ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud -count=1` passed with MSYS2 gcc and `CGO_ENABLED=1`. |
| Production builds | `go run ./internal/buildtool build-cloud` and `go build -o ./build/loomspan-testissuer.exe ./deploy/k3s/testissuer` passed. For Linux, the backend used the verified `framework-inputs version` linker value with `GOOS=linux GOARCH=amd64 CGO_ENABLED=0`, and the fixture used `go build -trimpath -o build/loomspan-testissuer ./deploy/k3s/testissuer`. The standard `deploy/k3s/Dockerfile` built `loomspan-cloud-pr214-local:verify` from a binary-only context. |
| Production image and normal HTTPS trust | A new local Docker bridge connected the production backend, fixture issuer and dedicated PostgreSQL. The nonroot backend mounted config, password and a fixture-only `SSL_CERT_FILE`. It was ready with the issuer offline. The first signed Create returned 503 and the application count remained zero. Starting only the issuer let the same token return 201, then 200 for the stable namespace. The second identity returned 201 for a distinct namespace. Backend container ID, start time and restart count stayed the same. Separate ready backends observed TLS errors for an untrusted fixture CA and an incorrect issuer DNS SAN, and each returned 503. |

The default sandbox could not reach the Docker-bound PostgreSQL service. The
explicit test passed in the native Windows environment with the same fixture
settings. The supported Linux cross-build command invokes `go build` directly
with the verified release linker value. A Windows `go run` with Linux
`GOOS` compiled a Linux buildtool executable that Windows could not run.

## Required isolated Pod acceptance

The verification used a new local Docker bridge, a disposable K3s
`v1.34.13+k3s1` node with the default overlay snapshotter, and the namespace
`pr214-fixture`. The node used its generated kubeconfig. The Kubernetes API
had no port published to the host. PR 2.1.4 used the standard production
backend image, a dedicated fixture PostgreSQL 17 Pod, and the test issuer Pod.
The backend ran as UID/GID 10001 and mounted the test issuer CA, startup YAML,
and database password file read-only. Only its Linux process selected the
fixture trust file with `SSL_CERT_FILE`. No issuer signing or leaf private key
left the issuer Pod.

The image archive was imported into that node with
`docker exec loomspan-pr214-k3s-overlay ctr -n k8s.io images import --snapshotter overlayfs /tmp/pr214-pod-images.tar`.
The fixture used
`docker exec loomspan-pr214-k3s-overlay kubectl --context default -n pr214-fixture wait --for=condition=Ready pod/test-issuer pod/fixture-postgres --timeout=180s`
and then the equivalent wait for `pod/cloud`. Inside the node,
`kubectl --context default -n pr214-fixture port-forward --address 0.0.0.0 pod/cloud 18080:8080`
served a test bridge proxy whose host port bound to loopback only.
`kubectl --context default -n pr214-fixture get pod/cloud` selected
the Pod UID, container ID and restart count before and after the REST probe.
Minting and starting the fixture listener used
`kubectl --context default -n pr214-fixture exec pod/test-issuer -- /usr/local/bin/loomspan-testissuer`
with the documented `mint` and `serve` arguments. The HTTP runner captured
the short-lived bearers in memory and sent them to
`POST /api/cloud/v1/applications`.

| Observation | Actual result |
| --- | --- |
| Ready Go and unavailable issuer | `GET /readyz` returned 200 before the fixture listener started. The signed Create returned 503. The ordinary verifier resolved `test-issuer.pr214-fixture.svc.cluster.local` and reported a refused connection at the Service IP on port 8443. PostgreSQL contained zero application rows before and after. |
| HTTPS issuer recovered | Starting only the issuer listener let the identical request and still-valid token return 201 with `u1-sales` in both identity fields and `existing:false`. The repeat returned 200 with the same namespace and `existing:true`. The other signed caller's request returned 201 for `u2-sales`. PostgreSQL contained two application rows. |
| Same Pod and process | Before and after, the Pod UID was `43c40a14-d370-43c5-b12d-ae461fcf0271`, the container ID was `containerd://8a6e904144ba84923da73cae69ced782c3165443e38a79f29181de6c5389d009`, and the restart count was 0. |

The initial isolated attempts exposed environment constraints. Docker's
internal bridge supplied no default route, K3s 1.35 refused the local cgroup v1
configuration, and the native snapshotter timed out unpacking the fixture
workloads. The successful K3s 1.34 overlay run used a new bridge with a default
route and kept the verifier and PostgreSQL traffic within the fixture.
The local bridge proxy, disposable node and storage, PostgreSQL container,
test image tags, and temporary password file were removed after recording the
observations.

## Inherited deployment checks

The [PR 2.1.2 readiness ledger](PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
and [PR 2.1.3 engine observation ledger](PR-2.1.3-engine-observation.md#pending-designated-environment-verification)
remain open with their original commands, prerequisites, and deferred status.
No designated external context, managed database, ingress hostname, or
management-client Secret was used in this run. No missing-Secret event was
observed. The disposable proof for this ticket does not record an outcome for
the inherited installer, storage, ingress, or engine checks. Their existing
ledgers remain the source for reruns and results when the developer supplies
the designated environment.

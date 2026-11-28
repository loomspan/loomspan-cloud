# PR 2.1.7 First published skill through REST

- [Ticket](../tickets/PR-2.1.7-invoke-first-skill.md)
- [Implementation plan](../plans/PR-2.1.7-invoke-first-skill.md) and [testing plan](../plans/PR-2.1.7-invoke-first-skill-testing.md)
- [Portable acceptance runner](../../../loomspan-console/deploy/k3s/phase1-acceptance/README.md) and [authored ZIP sample](../../../loomspan-console/internal/cloudbackend/testdata/staging/README.md)

## Runtime handoff

The Invoke POST authenticates the REST bearer and reads current Caller access.
It checks the authorized row's Deleting state and request switch before
consuming the body. The 20 MiB bound covers the caller's JSON bytes through EOF.
Declared and streaming lengths use the same bounded reader. The first
ingress byte-boundary run returned the accepted 20 MiB result and exposed
that rejecting a declared oversize body before reading it could close the
connection during upload. Go now reads at most the limit plus one byte
before returning the size error.
The shared operation reads the durable confirmed publication for that namespace
and selects the in-memory Ready, nonterminating, authenticated routing
observation. Java admits against the active generation. The internal request
sends the authorized namespace, the caller's local skill and raw input object,
and the verified normalized Cloud caller with empty roles.

The mTLS exchange uses a fresh HTTP/1.1 connection and a 75-second budget
through the response body. The public route has a 90-second budget. A
definitive authenticated reply preserves the result or original error message,
supplied validation issues and Framework session ID. Authenticated engine 503
establishes pre-start rejection even when its message is incomplete. Go
returns the agreed reachability 503 only when it proves failure before
connection handoff. Uncertain results after handoff return 502 and warn that
retrying can repeat side effects. Both exchanges make one attempt. Java can
finish admitted work after the caller disconnects.

Phase 2 can use the confirmed pointer, staged digest, observed Pod and JVM
identity and namespace when planning restoration. The retained trace names
the REST session ID independently of the in-memory generation. Phase 4 owns
REST trace lookup.

## Pinned wrapper and fixture

From `execution-engine/`, `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework`
materialized Framework commit `4046cbcf5fb00df8967381706585336221b0aefc` at
`1.0.0-beta.10-SNAPSHOT`, then the pinned JSLT Git fetch stopped with
`Could not resolve host: github.com`. The [PR 2.1.5 offline reactor](PR-2.1.5-stage-and-validate.md#local-verification)
was rebuilt with the current milestone sources using Java 21 and the file-only
cache. It passed 66 wrapper tests, including the InvocationController and
InvocationCutover suites.

```powershell
$root = (Resolve-Path 'execution-engine/target/pr215-offline-pin').Path
mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates '-Daether.offline.protocols=file' "-Dmaven.repo.local=$root/repository" -s "$root/settings.xml" -f "$root/pom.xml" verify
```

A byte comparison checked the embedded starter against the reactor starter,
the exported Framework POM against the input lock, and the embedded JSLT JAR
against its previously verified digest. The sibling `pinned-framework.json`
records `frameworkCommit`, `frameworkVersion`, `starterSha256`, and
`wrapperSha256`. The runner compares that record to the actual bytes.

| Artifact | SHA-256 |
| --- | --- |
| Engine wrapper | `472a03609f66d4803c2bf642fe52ddc6b09142c608288cce53342d95617b1488` |
| Standalone and embedded starter | `9e11f6668922e20fb00355228126fa1ea167114746357d9e3ca2e7bd5eae231f` |
| Embedded JSLT from `cf30e6d9be247d489dac6bf53bf930322c8fd663` | `d21ca4fa8e216d8be2f292b12d8ce50cee16a1419b9af5eeeb12025ed623f5b8` |

## Local verification

Go commands run from `loomspan-console/` with Go 1.26.5, Node 24.18.0, npm
12.0.2 and Java 21. Native PostgreSQL tests use the disposable PostgreSQL
17.12 container bound to `127.0.0.1:55438`, a `loomspan_test_invoke`
fixture database and its generated password file. Each test creates an
independent database. The Windows native environment supplies protected
directory DACLs, the local npm cache and access to the Docker loopback port.

| Check | Result |
| --- | --- |
| `go test ./internal/cloudbackend -run '^TestInvokeRouteRequiresBearer$' -count=1 -v` before route changes | Returned ready-mux 404 instead of the required JSON 401. After implementation the test verified the ready 401 and startup JSON 503. |
| Native controlled placement | A live authenticated Ready namespace with a deliberately different observed version dispatched once with zero additional snapshot, cursor or stream calls. Current Deleting, disabled, inaccessible and unpublished rows rejected before dispatch. Unready, terminating, disconnected and watch-unsynchronized observations also rejected. A fresh authenticated snapshot restored dispatch. A refused TLS handshake returned the exact proven-unsent 503 with one attempt and zero engine requests. Lost response returned unknown 502 with one attempt and one engine request. |
| Real outbound clocks | A complete reply delayed 32.010 seconds returned 200. Missing headers and a partial body each returned unknown 502 at 75.001 seconds. A shorter parent deadline returned unknown at 1.000 seconds. Each case dispatched once. |
| Native real Java | Java observed the exact caller `{"issuer":"loomspan-cloud","subject":"owner@example.com","roles":[]}` from the normally verified `Owner@Example.com` claim. Exact retained ZIP SHA-256 `062a0f8e16d9f63bceefc847e7f3deadfe3dad572188425cbc4eab7f14887c43`. Namespace `u1-sales`, revision `46N66SHVE722LKGLGZWWCNUFYR`, request `CYLDLAAJPZJLHWWZAUACW3SCPB` and version `HJUVTPRAHJQTTAFW4C3GN5FPSG` matched across the receipt, durable rows and observed namespace. The Java and REST success session was `3d8eab86-4cbd-4008-b2cc-94f7924db680` and the started-failure session was `cfb83fa2-4a34-44be-ab80-0369d9748f53`. Pre-session validation returned 400 with issues and omitted the session. Java completed admitted work once after the HTTP caller disconnected. |
| `go test ./internal/cloudbackend -run '^(TestPostgres(Migration\|OwnerApplications\|Staging)Integration\|TestPublicationRequestIntegration\|Test(Stage\|Publish\|Invoke)RealJavaIntegration\|Test(Stage\|Publish\|Invoke)OutboundDeadline\|TestInvokePlacementIntegration)$' -count=1 -v -timeout=12m` | All selected native SQL, real Java and timing tests passed in 224.328 seconds. The fixture set both timing flags and the pinned JAR path. |
| `go run ./internal/buildtool verify` | Passed all 612 frontend tests and the full Go suite using the existing Windows offline npm cache. The sandbox-only attempt lacked a cached XML test dependency and the native ACL support needed by the Go tests. |
| `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version`, `go run ./internal/buildtool framework-inputs verify` and `go run ./internal/buildtool framework-inputs version` | The executable and verified lock report `1.0.0-beta.10-SNAPSHOT`. The Framework input verifier checked 232 files. |
| `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s/... -count=1` | Passed on the final body handling. |
| `go test ./internal/cloudbackend -run '^(TestInvokePlacementIntegration\|TestInvokeOutboundDeadline)$' -count=1 -v -timeout=5m` | Passed with the disposable database and real clock enabled. Final run observed 32.008 seconds for success and 75.000/75.001 seconds for incomplete body and lost headers. A true chunked body passed at the limit and rejected one byte over, including extra trailing whitespace. |
| `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1 -timeout=12m` | Passed on the final body handling with MSYS2 GCC, `CGO_ENABLED=1`, disposable PostgreSQL and the pinned Java fixture. |
| `go test ./...` | Passed in the native Windows environment. |
| `go run ./internal/buildtool build` and `./build/loomspan-console.exe --version` | Passed and printed `1.0.0-beta.10-SNAPSHOT`. An earlier build attempt observed an existing frontend assertion during its loading state. The unchanged test passed in the canonical verify run and the build rerun. |
| `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework` | Passed after the canonical build in native Windows. Chromium verified anonymous 401, pairing, established authentication and compatibility, then opened and acquired `default / trace-single-attempt-success / session-single-attempt-success`. The record-4 `MODEL_RESPONSE_RECEIVED` panel displayed `fixture response`. The original sandbox attempt stalled in the forked JVM and was stopped, with its temporary copy removed. |

## Disposable K3s walkthrough

From `loomspan-console/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe`
used the verified offline JAR and milestone classes. K3s
`v1.34.13+k3s1` ran on fixture `loomspan-phase1-c9834e20f27a`
with the overlayfs snapshotter. Its sole published listener was
`127.0.0.1:53941`, using HTTPS with the synthetic DNS and trusted CA for
`phase1-cloud.test`. Traefik `v3.8.0` loaded the repository IngressRoute.
The active Invoke router `loomspan-management-loomspan-cloud-3915bd675790aca98a55@kubernetescrd`
reported priority 200 and 90-second read and write budgets.

The Linux Cloud binary reported `1.0.0-beta.10-SNAPSHOT` and had SHA-256
`6f77d4700a5a84c20d8c1c0ca104e9f4f899caa33efc89ceb4ab45d9acecb863`.
The pinned Traefik image digest was
`sha256:00c9734983e74ae35a1fc18eaee9e9da13f3dde95c4e45b3b8c3b60e0dbd2d17`.
The CRD and RBAC manifests had SHA-256
`bd5d1fe7fd51d2c16c03fb102b13c83f6e0286d76ab5d0d6d097445c4133a483` and
`01e592c73d42c225351fe41b40162fc77ec5239773e7d7be81d40bba08f65f27`.
The runner pins the local K3s, PostgreSQL and Java base images by digest.
Images are streamed to private containerd. The earlier archive attempt
stopped before workload setup for insufficient temporary disk space.

| Observation | Evidence |
| --- | --- |
| Fresh tenant and original ZIP | Create returned 201 and repeated 200 for `u1-sales`. Stage and Publish returned 200, and GET returned the same confirmed receipt. The original ZIP and stored pack had SHA-256 `0383bc5079d5408a90b90d70553545dc8d20bb18e1a814f51a450dc866a51254`. |
| Durable and observed publication | Revision `XQJKIGT3ZORPWD4EDUC6G4RV36`, request `F47FSBZBRKMWACIZ4AENVWVE6O` and confirmed version `CTLC6WWSZRTKNLD6NC4QKWMVCA` matched PostgreSQL and the REST receipt. The authenticated Console snapshot named the same namespace and version, generation `1a61860c-50e5-4328-8b3c-37fc12ac6534-4`, JVM `f850fd4b-378f-43ca-bf7a-4fad942f296e`, and ONERROR. |
| Pre-dispatch checks | Unpublished returned 409, inaccessible and missing shared 404, and disabled returned 503. Java received zero calls for each rejection. |
| Real Java response identity | Java and REST returned `staged/hello` with session `5b8ee284-3ef5-43e4-b43e-7e0cc3538916` and the same started-failure message and session `20f6f72d-6a48-4afc-abdf-ef14ed757b82` at HTTP 500. The pre-session input failure returned 400 with one issue and omitted the ID. |
| >30-second result | HTTP 200 and `staged/slow` in 33.110 seconds with session `27633ea2-9e11-4076-8dbe-b5887156275e`. |
| Inclusive public body limit | Fixed and chunked public bodies of exactly 20,971,520 bytes returned 200, `staged/large` and a matching Java session ID with one Java call each. Each 20,971,521-byte request returned the Go 413 with zero Java calls. Fixed elapsed 6.999/0.576 seconds, chunked elapsed 3.558/0.483 seconds. |
| Paced ingress upload | 20,971,520 bytes at 307,200 bytes per second returned `staged/large` in 69.924 seconds. Its Java and REST session ID was `73f246f4-8638-41f1-9026-cc3655febc99`. |
| Lost result after a real execution | HTTP 502 unknown at 75.079 seconds. Java independently serialized HTTP 200 with result `staged/lost-reply` and session `b01c14e3-cc48-43cc-8e39-8cd1ec98a7ec`, then the test filter held that reply past the outbound deadline. Exactly one Java call ran. |
| Retained trace across replacement | Started-failure session `20f6f72d-6a48-4afc-abdf-ef14ed757b82` finalized under ONERROR. The relative path was `u1-sales/20f6f72d-6a48-4afc-abdf-ef14ed757b82.639cab43-5e10-41b1-9c9e-3377d8273b1a.execution-trace.ndjson`. Its terminal record was `TRACE_COMPLETED`. Management, the original engine, and the ready replacement all read SHA-256 `1900afec954af511062b1adf7e3b2cd0d13ad7bc830868e1701222077e8bc8e4` from the shared mount. Engine UID changed from `6314903c-c383-4872-9f71-e3550b89a604` to `1ca19153-904a-418e-93d0-62de0408b383`. Invoke returned 503 while offline and returned 503 after replacement with zero calls to the replacement. The durable current publication stayed at the confirmed version. |
| Ingress decision | All 15 POST responses used the active priority-200 Invoke router, and Traefik's origin and downstream statuses matched for every call. The statuses were 409, 404, 200, 500, 400, 503, 200, 200, 413, 200, 413, 200, 502, 503, 503. |

The deployed runner completed and removed its fixture node, hostPath data,
bridge, image tags and generated credentials. The separate loopback
PostgreSQL container, volume and password file were also removed. The
walkthrough uses the production Go routes, watcher, RBAC, Helm-independent
IngressRoute and engine readiness, with local certificate, private Service,
runtime-base and storage fixtures described in the runner README.

## Deferred designated-environment verification

The developer deferred the original procedures to Phase 1 sign-off. They
remain open in the [PR 2.1.2 readiness ledger](PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
and [PR 2.1.3 engine observation ledger](PR-2.1.3-engine-observation.md#pending-designated-environment-verification).
Prerequisites include a designated K3s context and scoped operator, ingress
hostname and issuer trust, the encrypted Longhorn share and saved passphrase,
input Secrets, interruptible PostgreSQL, and authorized replacement and
recovery resources. The storage lock requires two schedulable nodes. The
CNI and lifecycle checks need the scoped identities and fixture approvals
listed in those ledgers. No designated procedure or missing-Secret Pod
event was observed in this local work. Record actual results in the
original ledgers when their prerequisites are available.

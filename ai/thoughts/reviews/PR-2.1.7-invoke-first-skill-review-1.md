# PR 2.1.7 Code Review — Cycle 1

## Scope and Repository State

Full pipeline Step 5 reviewed the tracked edits and untracked sources against
the clean PR 2.1.6 baseline at `bd25860`. The index had no staged changes.
The change covers the Go Invoke route and transport, the shared engine
exchange setup, the Java and signed issuer fixtures, the portable K3s
acceptance runner, and the REST contract, ticket, plans and handoffs. Review
followed the ready and startup muxes, current SQL permission and publication
reads, the authenticated in-memory observation, net/http connection handoff
and replay conditions, the Java controller and Framework admission, and the
Go response projection. The earlier tickets' implementation handoffs supplied
the prerequisites for the accumulated runs.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Authenticate using the normal REST verifier and apply current Caller access, Deleting and request enablement before consuming the body | `invocation_rest.go:20`, `invocation.go:20`, `applications.go:69` | `TestInvokeRouteRequiresBearer`, `TestInvokeREST` and native `TestInvokePlacementIntegration` check startup, bearer, missing/inaccessible parity, database failure and zero dispatch for the otherwise eligible Deleting and disabled rows. | Implemented |
| Require a current confirmed publication and select an authoritative Ready and nonterminating observation of the exact namespace | `invocation.go:34`, `publication_store.go:104`, `engine_observation.go:125` | `TestInvokePlacementIntegration` checks zero work for unready, terminating, disconnected, watch-unsynchronized and no-publication states. It proves no extra probe, cursor or stream call, deliberately uses a different observed publication version and restores dispatch after a fresh authenticated snapshot. | Implemented |
| Send the authorized namespace, unrounded JSON input and verified normalized caller on the mounted mTLS boundary | `invocation_rest.go:55`, `invocation.go:50`, `applicationclient/invocation.go:51` | `TestInvokeWire` checks exact wire fields and the management leaf, DNS SNI, HTTP/1.1 and no REST bearer or Console API key. Native and deployed Java agree on the caller object after verification of `Owner@Example.com`. | Implemented |
| Keep the 20 MiB inclusive body bound on received caller JSON | `invocation_rest.go:45` | Handler, native network, and deployed tests cover both lengths, complete JSON, trailing whitespace and true chunked transfer. Deployed tests count one dispatch on the boundary and zero at one byte over. | Implemented |
| Use a 75-second engine budget, a 90-second public budget and no invocation replay | `applicationclient/invocation.go:17`, `publication.go:30`, `http_policy.go:10`, `deploy/k3s/manifests/ingress.yaml:17` | Controlled clocks cover delayed success, no headers, incomplete body and a short parent deadline. The real Java fixture covers caller disconnect and the deployed run covers delayed success, a paced upload and lost response after Java execution. Prior Stage and Publish clocks pass. | Implemented |
| Apply the developer-approved proven-unsent response and distinguish authenticated 503 from uncertain loss | `applicationclient/invocation.go:64`, `invocation_rest.go:97` | `TestInvokeWire` and `TestInvokePlacementIntegration` verify one transport attempt, exact 503 with zero calls before TLS handoff, and 502 unknown with one call after possible dispatch. Wire tests cover an authenticated 503 with an incomplete body, unexpected responses and redirect refusal. | Implemented |
| Keep exact result and error fields with the same top-level Framework session identity and views off | `applicationclient/invocation.go:82`, `invocation_rest.go:97`, `InvocationController.java:74` | Wire tests cover empty and JSON-looking result strings, exact message and ID, optional issues and omission of detail fields. Actual Java and REST agree on success, started failure and pre-session validation. | Implemented |
| Complete fresh Create, Stage, Publish, Invoke and retained trace verification on deployed K3s | `deploy/k3s/phase1-acceptance/verify.py:543`, `verify.py:524` | The tracked walkthrough checks the stable namespace, original ZIP digest, PostgreSQL publication and authenticated Java observation, exact ingress router, response parity, completed ONERROR trace and changed engine Pod UID. | Implemented |
| Rebuild both Go profiles and rerun migrated standalone diagnostics | `internal/buildtool`, `scripts/verify-framework-target.ps1` | The profile builds and Framework lock check use the pinned release. The existing live paired Chromium test inspects the known Framework run. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The reviewed
  behavior uses the roadmap, ticket and linked REST and Java contracts,
  including the explicit developer decision on the proven-unsent status.
- The Cloud adapter forwards the authored input and selected public result
  fields without changing their content. Caller identity comes from the
  verified session. The view fields follow the Phase 1 response contract.
  The Java evidence hook uses the test-only profile and synthetic data.

## Open Questions and Assumptions

None for the local ticket. The designated Phase 1 gates remain open.

## Verification Results

Go ran from `loomspan-console/` with Go 1.26.5. The canonical builds used Node
24.18.0 and npm 12.0.2 with the native offline cache. Java 21.0.2 was selected
with `JAVA_HOME=C:/hamdev/jbrsdk21`.

- PASS — `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s/... -count=1`.
- PASS — `mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates '-Daether.offline.protocols=file' "-Dmaven.repo.local=$root/repository" -s "$root/settings.xml" -f "$root/pom.xml" verify` using `execution-engine/target/pr215-offline-pin` as `$root`. All 66 wrapper tests passed, including InvocationController and InvocationCutover. The reactor wrapper's main and test sources matched the checkout. The Framework POM matched the input lock, the embedded starter matched the reactor starter byte for byte, and the embedded JSLT matched the prior verified digest. The wrapper SHA-256 was `472a03609f66d4803c2bf642fe52ddc6b09142c608288cce53342d95617b1488`.
- PASS — `go test ./internal/cloudbackend -run '^(TestPostgres(Migration|OwnerApplications|Staging)Integration|TestPublicationRequestIntegration|Test(Stage|Publish|Invoke)RealJavaIntegration|Test(Stage|Publish|Invoke)OutboundDeadline|TestInvokePlacementIntegration)$' -count=1 -v -timeout=12m`. All selected tests passed in 228.900 seconds with a fresh local loopback PostgreSQL 17 container, the pinned Java wrapper and both timing flags. Invoke returned 200 after 32.025 seconds. Lost headers and a partial response returned 502 at 75.001 seconds each. A short parent deadline returned 502 after 1.008 seconds. Each case dispatched once. Java and REST returned the same success session, `53ebd71f-d335-42c5-8830-b44fb4b23057`, and the same started-failure session, `fef785fa-fe85-46b9-b021-9eee36eef101`. The pre-session failure omitted the ID. Java completed admitted work once after the public caller disconnected.
- PASS — `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1 -timeout=12m` with MSYS2 GCC, `CGO_ENABLED=1`, disposable PostgreSQL and the pinned Java fixture. The loopback PostgreSQL container and generated password file were removed.
- PASS — `go test ./...` and `go run ./internal/buildtool verify` in the native Windows environment. Verified frontend types and all 612 frontend tests.
- PASS — `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud`, `go run ./internal/buildtool framework-inputs verify`, `go run ./internal/buildtool framework-inputs version`, `./build/loomspan-console.exe --version` and `./build/loomspan-cloud.exe --version`. Both binaries matched the pinned version `1.0.0-beta.10-SNAPSHOT`. The lock verifier checked 232 files.
- PASS — `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework`. Chromium verified anonymous denial, pairing, an authenticated connection to the pinned JVM, and the `fixture response` model record in `default / trace-single-attempt-success / session-single-attempt-success`.
- PASS — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe` with the independently checked offline wrapper. The runner used cached pinned images and its unique local K3s v1.34.13+k3s1 node and Traefik v3.8.0. HTTPS used the fixture CA and synthetic host on `127.0.0.1:53889`. It verified 15 successful route assertions on the active priority-200 router with 90-second read and write budgets. Downstream and Go origin statuses agreed for all 15 Invoke requests. The runner removed its node, bridge, temporary data, generated credentials and fixture image tags. A separate local inventory confirmed cleanup.
- PASS — `git diff --check` and a trailing-whitespace scan of untracked text files.

| Deployed observation | Evidence from this run |
| --- | --- |
| Create, Stage and Publish | Create returned 201 then 200 for `u1-sales`. The original ZIP and durable retained ZIP matched SHA-256 `0383bc5079d5408a90b90d70553545dc8d20bb18e1a814f51a450dc866a51254`. PostgreSQL linked Stage revision `NOHABZTCXJYQAA52HLDM35DHS6` to confirmed Publish request `QZ7VRKHQ7K77JAMYFA54W3YBP4`. The Publish and GET receipts agreed. The active authenticated Console namespace reported that same version, `GZXMFFTGRYXZFIXIZKN5PGGMC5`, and JVM `42734850-eb61-4417-8907-2d06749bc67f`. |
| Authorization and application state | The unpublished app returned 409, missing and inaccessible produced identical 404 responses, and disabled returned 503. Each rejected case had zero Java dispatches. |
| Real Java result parity | The exact trusted caller was `{"issuer":"loomspan-cloud","subject":"owner@example.com","roles":[]}`. The REST 200 preserved `staged/hello` and Java session `9d75d249-65da-4e67-bcf7-df4264ab46d4`. The 500 preserved the Java message and session `86e0d160-4da7-4900-9803-70434a88b0a6`. A pre-session 400 preserved the validation issue and omitted the ID. |
| Delay and body limits | The Java delayed success took 33.121 seconds. Fixed-length requests of 20,971,520 and 20,971,521 bytes returned 200 and 413 in 4.724 and 0.629 seconds. Chunked requests returned the same statuses in 4.281 and 0.485 seconds. Each exact-limit request dispatched once and returned `staged/large` with a matching ID. Excess requests dispatched zero times. The paced 20,971,520-byte upload at 307,200 bytes per second returned 200 after 70.767 seconds. |
| Lost response | REST returned 502 unknown at 75.052 seconds while Java independently recorded one 200 execution with `staged/lost-reply` and session `753b9bbc-b860-4490-9909-ca4888d50afd`. |
| Trace persistence | The started-failure trace `u1-sales/86e0d160-4da7-4900-9803-70434a88b0a6.05dd8c81-2c60-44bd-96cb-7ded246f15b2.execution-trace.ndjson` ended in `TRACE_COMPLETED`. Management, the original engine and its ready replacement read SHA-256 `205376bfd4c5ca24cd980be860cbc050be2de2c99b38127183d068864d082506`. The Pod UID changed from `df5c150c-7c0d-40e6-9a35-1f64e2eb8a98` to `2f25e141-c3e5-44aa-9426-f4d0dc3a03de`. Both offline and replacement placement returned 503 and the replacement received zero Invokes. PostgreSQL still pointed at the confirmed version. |

## Residual Risks and Optional Developer Checks

The local runner uses single-node shared fixture storage. The approved
designated-environment deferral remains open in the original
[readiness ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
and [engine observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification).
Phase 1 sign-off requires the installed Longhorn, cross-node locking,
identity, CNI, ingress, outage and recovery observations in those ledgers.
No operator-designated resources were used. No optional checks for local
implementation acceptance.

## Disposition

`clean`. All required local checks passed. This context authored only the
review document.

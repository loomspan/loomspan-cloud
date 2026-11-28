# PR 2.1.6 Code Review — Cycle 2

## Scope and Repository State

- Full pipeline review of the working tree against local integration baseline `b5e6dd371d6972a5104fd695d0ccc0fe9040e519`. The index is empty. Reviewed tracked Go changes and untracked publication code, tests, migration, research, plans and implementation handoff. Prerequisite handoffs and the Go, Phase 1 REST and execution engine contracts established intent.
- Followed signed REST traffic through owner authorization, Stage and Publish selection, pack confinement, PostgreSQL acceptance and terminal transitions, mTLS validation and installation, queue deadlines and the Console snapshot identity fence. Verified the Linux listener and IngressRoute using disposable local services.

## Findings

No open actionable findings after the fix and re-review below.

## Findings Resolved in This Context

### [P2] Release the successor when an authenticated snapshot confirms installation

- **Location** `loomspan-console/internal/cloudbackend/publication.go:383`.
- **Scenario** A loses its Install reply and B is accepted. A fresh original Pod/JVM snapshot shows A's version before the 60-second hold deadline, while the success transaction is waiting on the application row lock or retrying a database failure.
- **Impact** The queue held B until A's database write completed or the hold expired. This could delay B past its own 90-second queue deadline even though its dispatch was eligible under the roadmap. A's POST still needs the commit before reporting success.
- **Evidence** `TestPublishConfirmationReleasesQueueBeforeDurableSuccess` blocked A's successful database write, delivered a matching snapshot at five seconds and reproduced the missing B dispatch. The existing real PostgreSQL placement test separately demonstrated a reachable timeout and retry when the application row lock was held.
- **Fix** Signal the match and preserve its timestamp before writing success. Release the next dispatch at the match or hold deadline, whichever comes first. A's POST still waits for committed success, subject to its original confirmation window. The latest-acceptance pointer comparison stays in the same transaction as the request's success. The regression passed after the fix, including A's durable progress and confirmation time assertions. The plan and handoff describe the snapshot and commit boundaries.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Manager and lifecycle precede stage selection. No stage, stale selection, already published and missing ZIP leave the operation unaccepted. | `publication_rest.go`, `postgresPublicationStore.admit` and `lockOwnedApplication` | `TestPublishREST` and `TestPublicationRequestIntegration` exercise signed denial, all Deleting selections, stale-repeat parity, missing ZIP, current/no-op order and an empty replacement JVM. | Implemented |
| Durable ID and order, exact protected pack reference, saved settings and fresh inputs. | `00004_publication_requests.sql`, `postgresPublicationStore.admit`, `publicationOperations.install` | `TestPublicationRequestIntegration` covers migration with retained prior Stage data, the shared application lock, digest, failed validation or missing variables after acceptance and the end of outstanding ZIP protection. | Implemented |
| Known rejection, unconfirmed and success receipts are available through scoped, side-effect-free GET. | `publicationRequest`, `readPublicationReceipt` and `postgresPublicationStore.record` | Native SQL and REST exercise foreign-ID parity, nonmember denial, failed diagnostic fidelity, pending and unconfirmed GETs and matching successful receipts. | Implemented |
| Current authenticated placement for each exchange and original Pod/JVM for post-dispatch confirmation. | `publicationOperations.install`, `publicationOperations.confirm`, `Backend.RefreshEngine` | `TestPublishPlacement` covers disconnected, terminating, two visible UIDs, termination between Validate and Install, and original-identity confirmation during overlap. | Implemented |
| First 90-second queue deadline across multiple predecessors, continued dispatch and exact-deadline precedence. | `publicationOperations.await`, `publicationOperations.run`, `publicationRelease` | `TestPublishQueueDeadline` covers ordinary success, pending continuation, exact eligibility, a separate ambiguous Install confirmation window and independent namespace work. Signed native GET also observes pending. | Implemented |
| Separate 30-second outbound budgets, known never-sent failure, and confirmation anchored to reply loss or outbound silence. | `Client.Validate`, `Client.Install`, `publicationOperations.hold` | `TestInstallPublicationWire`, `TestPublishOutboundDeadline`, `TestPublishConfirmation` and `TestPublishConfirmationDeadlineWithDelayedProgress` cover one Install, immediate refresh, partial and missing replies and the 30/60-second boundaries. | Implemented |
| The matching snapshot or hold cutoff releases the next dispatch. Confirming A always updates A's row, and a newer acceptance fences pointer advancement even if that request fails. | `publicationOperations.confirm`, `publicationRelease`, `postgresPublicationStore.record` | `TestPublishConfirmation`, `TestPublishConfirmationReleasesQueueBeforeDurableSuccess`, `TestPublishPlacement` and the native latest-acceptance cases jointly cover observation at 45 seconds, 60-second release, late confirmation with no newer request, and newer pending, successful and failed requests. | Implemented |
| A real Install confirms before success, makes the original ZIP and publication queryable and triggers a routing refresh. | Existing production Java wrapper and Go HTTP server, `CurrentConfirmedPublication` and `RefreshEngine` | `TestPublishRealJavaIntegration` checks the pinned JVM, authenticated real Install, exact retained ZIP, durable POST/GET version, fresh original identity and a no-op repeat. | Implemented |
| HTTPS Publish may return its ordinary outcome after 90 seconds. | Existing Go response classifier and rendered `deploy/k3s/manifests/ingress.yaml` | The isolated K3s HTTPS scenario follows signed Stage and Publish through Traefik and verifies durable GET and SQL results alongside the engine counts. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The Console instruction on data fidelity is met by authenticated access, exact ZIP bytes and byte-preserving durable engine diagnostics. The plan's existing 32 MiB authored-occurrence and 16 MiB Validate report limits retain their established boundaries.
- The migration preserves the existing supported staged state. The production listener, configured namespaces and pinned Java wrapper exercise one supported publication wire contract.

## Open Questions and Assumptions

- The ingress test uses the exact current Go Linux binary layered on the cached production Dockerfile image and the repository route rendered with the fixture hostname and TLS Secret. The peer controls timing over authenticated wire connections. The separate pinned Java run verifies the actual engine installation.
- Phase 2 owns historical selection, Restart, restoration, recovery after process or engine replacement, retention cleanup and the operations log. Both previously designated environment ledgers remain pending their original prerequisites.

## Verification Results

Go commands ran from `loomspan-console/` with `GOTOOLCHAIN=go1.26.5`. Native integration used `LOOMSPAN_TEST_PGPORT=55438`, `LOOMSPAN_TEST_PGUSER=loomspan`, `LOOMSPAN_TEST_PGDB=loomspan_test_review2` and an absolute fixture-only `LOOMSPAN_TEST_PGPASSWORD_FILE`. Real outbound timings used `LOOMSPAN_TEST_STAGE_DEADLINE=1`. Both Java paths used Java 21 from `c:/hamdev/jbrsdk21` and `LOOMSPAN_TEST_STAGE_ENGINE_JAR` set to the pinned PR 2.1.5 wrapper. Verified wrapper SHA-256 was `b34afdef187162100148cbf3a4ec1535c98b49611ffb08cf1e946abd2b95353f`.

- FAIL before fix — `go test ./internal/cloudbackend -run '^TestPublishConfirmationReleasesQueueBeforeDurableSuccess$' -count=1 -v` — B did not dispatch on the authenticated match while A's durable write was held.
- PASS — `go test ./internal/cloudbackend -run '^TestPublish(QueueDeadline|Confirmation.*)$' -count=30` — exact and earlier queue release, 90-second expiry, 30-second confirmation expiry during delayed progress and the new release regression.
- PASS — `go test ./internal/applicationclient -run '^(TestValidateWireProtocol|TestInstallPublicationWire)$' -count=1 -v` — authenticated wire, exactly one Install transmission, noncontract replies and verbatim known rejection.
- PASS before fix — `go test ./internal/cloudbackend -run '^(TestPublish.*|TestPublicationRequestIntegration|TestPostgres.*Integration|TestStageRealJavaIntegration|TestStageOutboundDeadline)$' -count=1 -v -timeout=12m` — native migration, Stage, publication and placement, opt-in timings, and both real pinned Java integrations ran.
- FAIL during concurrent post-fix verification — the same native suite and `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` each reported a fixture `DROP DATABASE` timeout while sharing the PostgreSQL container. The server recorded both cancellations. The other native cases, including real Java, passed on that repeat. Serialized reruns are recorded below.
- PASS — `go test ./internal/cloudbackend -run '^TestPublishOutboundDeadline$' -count=1 -v -timeout=12m` — all six post-fix real timing cases passed in isolation. Silent and incomplete Validate returned at 30.029 and 30.030 seconds. The slow Validate and 25-second Install case returned at 36.031 seconds. First refreshes occurred at 4.003 and 30.003 seconds from Install dispatch. Those two callers returned at 34.018 and 60.016 seconds. The unsent case recorded a durable 503 with zero installs.
- PASS — `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — isolated rerun with disposable PostgreSQL, MSYS2 GCC and `CGO_ENABLED=1`.
- PASS — `go test ./...`, `go run ./internal/buildtool verify` and `go run ./internal/buildtool build-cloud` — Windows ACL support, Node 24.18.0 and npm 12.0.2, including frontend type checking and all 612 cases. The verify command repeated the Go suite after the queue fix.
- PASS — `git diff --check` and `Select-String -LiteralPath $paths -Pattern '[\x20\t]+$'` over the cycle's new ticket files — the tracked diff and untracked publication files passed whitespace checks.

### Disposable local HTTPS ingress

The dedicated Docker node ran K3s `v1.34.13+k3s1` with overlayfs, disabled bundled Traefik and used its own kubeconfig through `docker exec loomspan-pr216-k3s kubectl --context default`. The only published port was `127.0.0.1:55437` for HTTPS. Traefik reported v3.8.0. The local cached image digest was `sha256:00c9734983e74ae35a1fc18eaee9e9da13f3dde95c4e45b3b8c3b60e0dbd2d17`. The served CRD admitted both route timeouts. Its local manifest SHA-256 was `bd5d1fe7fd51d2c16c03fb102b13c83f6e0286d76ab5d0d6d097445c4133a483`.

- PASS — `python build/pr216-fixture/make-certs.py`, `python build/pr216-fixture/setup.py prepare` and `python build/pr216-fixture/setup.py cloud` with fresh synthetic credentials. Used `GOOS=linux GOARCH=amd64 CGO_ENABLED=0` and `go build -trimpath -ldflags '-X github.com/loomspan/loomspan-cloud/loomspan-console/internal/release.productVersion=1.0.0-beta.10-SNAPSHOT' -o build/pr216-fixture/image/build/loomspan-cloud ./cmd/loomspan-cloud`. A local `docker build --network none --file - --tag loomspan-cloud-pr216-local:verify build/pr216-fixture/image` copied that binary onto cached production Dockerfile image `loomspan-cloud-pr213-review1:verify`. The resulting process printed the pinned version and became ready.
- FAIL on the runner's final log count — `python build/pr216-fixture/run-https.py` exercised both signed Publish requests and passed its timing, signed GET, single-dispatch and current-pointer assertions. Its final access-log count also included this review's unsigned readiness POST, which correctly returned 401. The separate query below selected the two signed requests and completed the router assertions.
- PASS — `docker exec loomspan-pr216-k3s kubectl --context default -n default logs deploy/pr216-traefik` and `docker exec loomspan-pr216-k3s kubectl --context default -n default exec deploy/pr216-traefik -- wget -qO- http://127.0.0.1:8080/api/http/routers` — filtered the exact Publish POST path to HTTP 200 and 202. Both origin statuses matched. Both requests traversed the same enabled Kubernetes CRD router and Cloud Service, on `websecure`, with priority 300 and `3m30s` read and write timeouts. Controller times were 53.021 and 109.586 seconds, respectively.
- The trusted HTTPS caller saw A return 202 `unconfirmed` in **53.092 seconds** and B return 200 `succeeded` in **109.655 seconds**. The peer recorded one Install per target and one event releasing B's fresh Validate at **60.007 seconds** from A's reply loss. Signed GET matched each original receipt. PostgreSQL current pointed to B request `NKPC65XCED6MA25B5SVCSBWNJY`, version `E625MHZ7KLVT76DSIJU7KJVG3L` and retained digest `d7d1e8929014a73f499513110c73f1e9696d2ec99de244af384121d30a0b724b`, matching its sole Install.
- Removed both named disposable containers and their fixture volumes, the bridge, the derived Cloud image tag and all generated fixture credentials.

## Residual Risks and Optional Developer Checks

- The separate [PR 2.1.2](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and [PR 2.1.3](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) deployment checks still require their designated installer, storage, ingress, database and management credential fixtures. Local HTTPS is sufficient for the PR 2.1.6 acceptance and the earlier ledgers remain open.

## Disposition

- `fixes-applied`. Run a fresh independent Step 5 review of the updated working tree.

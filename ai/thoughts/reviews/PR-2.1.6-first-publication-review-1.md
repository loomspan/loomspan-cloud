# PR 2.1.6 Code Review — Cycle 1

## Scope and Repository State

Full pipeline Step 5 against clean integration baseline `b5e6dd3`. I reviewed the unstaged changes and untracked production, migration, test and pipeline files. The staged diff was empty. The relevant paths are the Cloud REST mux and HTTP budget, the application-row lock and publication journal, the process-owned queue and observer, the Go mTLS client and Java publication endpoint, and the production ingress matcher. I traced the real request from Manager authorization through ZIP lookup, Validate, Install, durable confirmation and receipt lookup. I compared the result with the PR 2.1.6 ticket, research and both plans after that trace. Prior implementation handoffs supplied the toolchain and fixtures.

## Findings

No actionable findings remain after the fixes below.

## Findings Resolved in This Context

### [P1] End the caller's confirmation wait at 30 seconds

- Location — `loomspan-console/internal/cloudbackend/publication.go:216` (`awaitConfirmation`).
- Scenario — Install may have reached Java and no matching snapshot arrives in 30 seconds. PostgreSQL delays the initial unconfirmed progress write. The original waiter consumed the timer and then blocked on the durable progress channel. If a matching snapshot was recorded before the delayed progress write, the channel could deliver a successful receipt even after the deadline.
- Impact — An accepted POST can outlive the required 30-second confirmation wait, and the 210-second server deadline can expire before the caller receives its request ID.
- Evidence — `TestPublishConfirmationDeadlineWithDelayedProgress` reproduced an outstanding caller at the exact cutoff while a controlled store blocked the progress write. The existing real-time checks use responsive PostgreSQL and did not cover this condition.
- Fix — Return the original unconfirmed receipt at the cutoff unless success has already committed within the window. The process-owned progress and confirmation writes continue. The unconfirmed update only needs to lock its own request row. A success transaction still serializes with admission through the application row lock.

### [P3] Tell the Manager when shutdown prevented Install dispatch

- Location — `loomspan-console/internal/cloudbackend/publication.go:287` (`install`).
- Scenario — The watched Pod is terminating at either placement check. The prior failure reported shutdown and retry timing. After successful Validate, that message left it unclear whether Install had been sent.
- Impact — The POST and durable GET omitted the dispatch information promised by the Go and Java shutdown rules.
- Evidence — The selector rejected both terminating and overlapping placement before Install, and the failure path previously wrote only the shutdown/retry diagnostic.
- Fix — Add an explicit unsent Install statement and assert it in both signed responses for the initial shutdown and the post-Validate placement recheck.

### [P2] Verify the late-confirmation GET and definite unsent failure at the REST boundary

- Location — `loomspan-console/internal/cloudbackend/publication_deadline_test.go:18` (`TestPublishOutboundDeadline`).
- Scenario — A's caller times out, B is accepted, then A's version becomes observable. Separately, fresh Validate completes and the first Install connection is refused.
- Impact — The original tests split the assertions across fake-clock receipt state, SQL record transitions and the wire classifier. They did not exercise the same signed GET changing after a later accepted operation in the timed REST flow, or verify that a refused connection creates a failed receipt under the original ID.
- Evidence and fix — The loopback test now keeps B pending after A's real 30-second POST timeout, lets the authenticated original snapshot confirm A, then checks A's ID, version and time from the same signed GET, one Install total and the unchanged durable pointer. A separate subcase makes the second placement's client dial a closed loopback port and compares the failed POST and GET diagnostics.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| First queue entry fixes the 90-second budget across predecessors. Pending preserves the ID and work proceeds in order. | `publicationOperations.submit`, `await` and `run` preserve the enqueue timestamp and head transitions. | `TestPublishQueueDeadline` uses three requests, a separate application and canceled caller. `TestPublishPlacement` reads the same pending row through signed GET. | Implemented |
| Earlier and exact-deadline eligibility win. The original POST can succeed after 90 seconds or reach its own unconfirmed cutoff. | `publicationRelease` and `eligibleAt` account for a timer waking before the queue worker. The actual POST uses the 210-second Go and Traefik overrides. | `TestPublishQueueDeadline` includes before, equal, and equal followed by a lost reply. The signed HTTPS fixture exercises the real POST and Service after 90 seconds. | Implemented |
| Independent outbound Validate and Install deadlines, durable timeout failure and 25-second Install headers. | Both client calls create their own 30-second context. Fresh validation errors return 503 using the accepted receipt. | `TestPublishOutboundDeadline` checks silent/incomplete Validate and successful slow Validate followed by a 25-second Install acknowledgment. | Implemented |
| Definite unsent Install fails. Loss at 4 or 30 seconds starts immediate original-identity refresh, a 30-second caller wait and 60-second hold with one dispatch. | Fresh HTTP/1.1 Install with no replayable body and no redirects. `InstallResult.ObservedAt` anchors `hold`. | `TestInstallPublicationWire`, `TestPublishOutboundDeadline`, `TestPublishConfirmation` and the delayed-progress regression. | Implemented |
| The plan normally makes durable `unconfirmed` visible before returning HTTP 202. | The progress worker starts immediately. With delayed PostgreSQL, the required POST deadline takes precedence and the worker continues writing. | Native wall-clock checks GET the durable `unconfirmed` immediately. The controlled regression holds the update through the cutoff and verifies eventual durable progress. | Safe deviation during delayed storage |
| Manager authorization, Deleting precedence, no staged revision, stale versus already-published selection, and a replacement JVM without the namespace. | `publishApplication` and locked `admit` check access and lifecycle before selection. The durable request journal identifies the confirmed staged revision independent of observation. | `TestPublishREST`, `TestPublicationRequestIntegration` and `TestPublishRealJavaIntegration` check stable responses, no allocations for early returns and zero engine dispatch. | Implemented |
| Durable accepted ID and exact pack, successful pinned Java publication, matching observation and no-op repeat. | Migration 4 joins the same application, selected revision and digest. `CurrentConfirmedPublication` reads the succeeded current row. A 204 triggers refresh. | `TestPublishRealJavaIntegration` checks the real installed version, the same Pod/JVM, original ZIP bytes and SHA-256 and exactly two Validates and one Install. | Implemented |
| Disconnected, terminating, two visible Pods, changed placement after Validate, and original-identity confirmation during overlap. | Existing `publicationTarget` checks current watch and authenticated snapshot at both new calls. `RefreshEngine` fences prior Install confirmation to the original Pod/JVM. | `TestPublishPlacement` checks accepted IDs, stored failure messages, zero new calls during overlap and old-identity confirmation. | Implemented |
| Missing ZIP, authorization denial, fresh invalid pack, missing variable locations and unavailable validation. | `admit` checks file and hash before allocating IDs. Failed rows retain provenance and are outside the outstanding `pending`/`unconfirmed` protection set. | `TestPublicationRequestIntegration` checks early response counts, authored diagnostics, complete unchanged failure text, protected-status transitions, staging and current pointer. | Implemented |
| Late success on original row, durable commit before success, newest pending/succeeded/failed acceptance wins pointer decision. | `record` serializes acceptance and success, saves first confirmation time and advances only the latest request. | `TestPublicationRequestIntegration`, `TestPublishPlacement`, `TestPublishConfirmation` and signed late-confirmation GET. SQL test independently verifies P is retained when newer B fails. | Implemented |
| Durable GET shows each request after a newer acceptance and conceals foreign versus unknown IDs from their requested scope. | `publicationRequest` checks current Manager permission and queries both IDs using PostgreSQL, with no observer or engine path. | Signed REST SQL tests cover declined Manager access, scoped 404 parity, failure text, unconfirmed and late confirmed A, and pending B. | Implemented |
| Hold releases at early confirmation or 60 seconds. Later A can succeed without moving B's or earlier P's durable pointer. | The hold ends on durable completion or `ObservedAt + 60s`. The confirmer has process lifetime after either caller deadline. | Controlled 45/60-second cases, native SQL outcome orderings, and the routed HTTPS release. | Implemented |

## Active Project Guardrails

- The design lens records no project-specific guardrails. Go, REST and Java contract boundaries were checked against the route, wire, observation and PostgreSQL implementations.
- The Console prompt and data fidelity rule is met by the exact original ZIP and verbatim authenticated Java Install diagnostic. The integration test round-trips multiline UTF-8 and an embedded NUL through the durable receipt. The new lookups retain the existing owner and namespace access boundary.
- Migration 4 is the first writer and constraint for the current-publication pointer. Migration tests retain previously staged metadata, feedback and ZIP bytes. Baseline test-only values now use a valid journal row.

## Open Questions and Assumptions

- The confirmed pointer records recovery intent. An older version may be temporarily active on the engine in the documented late-result scenarios. Phase 2 owns restoration and cross-process reconciliation.
- On delayed progress storage, a timed-out POST reports that installation may still complete and GET reads the last committed state until the background write succeeds. The transaction must commit before POST reports success.

## Verification Results

Executed from `loomspan-console/` with Go 1.26.5. The SQL commands used PostgreSQL 17.12 on loopback port 55438 with `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` set for the disposable role, database and temporary password file. The real exchanges ran with `LOOMSPAN_TEST_STAGE_DEADLINE=1`. The Java checks used `c:/hamdev/jbrsdk21` and the pinned `LOOMSPAN_TEST_STAGE_ENGINE_JAR` with SHA-256 `b34afdef187162100148cbf3a4ec1535c98b49611ffb08cf1e946abd2b95353f`.

- FAIL before fix — `go test ./internal/cloudbackend -run '^TestPublishConfirmationDeadlineWithDelayedProgress$' -count=1 -v` — caller remained blocked after its confirmation window. The failing fixture initially also reported caller cancellation after its assertion exited. The final regression captures the goroutine result without calling the test reporter after failure.
- PASS — `go test ./internal/cloudbackend -run '^(TestPublishConfirmationDeadlineWithDelayedProgress|TestPublishQueueDeadline|TestPublishConfirmation|TestPublishREST)$' -count=1 -v` — all controlled timing, queue and route assertions.
- PASS — `go test ./internal/applicationclient ./internal/cloudbackend -count=1` — portable focused suites.
- PASS — `go test ./internal/cloudbackend -run '^(TestPostgres(Migration|OwnerApplications|Staging)Integration|TestPublish(REST|QueueDeadline|Confirmation|ConfirmationDeadlineWithDelayedProgress|Placement|OutboundDeadline|RealJavaIntegration)|TestPublicationRequestIntegration|TestStage(RealJavaIntegration|OutboundDeadline))$' -count=1 -v -timeout=12m` — native PostgreSQL, signed REST, pinned Java and real outbound deadlines. Silent and incomplete Validate ended at 30.035 and 30.038 seconds. The slow Validate and Install 204 case completed in 36.048 seconds. Lost Install replies requested observation after 4.003 and 30.005 seconds and returned at 34.039 and 60.027 seconds. The real Java run verified the confirmed version and exact original ZIP SHA-256 `062a0f8e16d9f63bceefc847e7f3deadfe3dad572188425cbc4eab7f14887c43`.
- PASS — `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — native PostgreSQL, MSYS2 GCC and `CGO_ENABLED=1`.
- PASS — `go test -race ./internal/cloudbackend -run '^TestPublishOutboundDeadline$/^(Install_connection_refused_before_sending|Install_loses_reply_at_four_seconds)$' -count=1 -v -timeout=3m` — connection refusal produced a durable failed receipt in 0.030 seconds. The four-second loss returned in 34.027 seconds and the same signed GET advanced to confirmed after B had been accepted.
- PASS — `go test ./...`, `go run ./internal/buildtool verify`, and `go run ./internal/buildtool build-cloud` run sequentially. Node 24.18.0 and npm 12.0.2 used the offline dependency cache. Canonical verification included 612 frontend tests.
- PASS — `git -c core.safecrlf=false diff --check b5e6dd3` and `git -c core.safecrlf=false diff --no-index --check -- /dev/null <each untracked path>` — whitespace was checked in both the tracked diff and untracked additions.
- FAIL, recovered — `docker build --pull=false --network none --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr216-local:verify build/pr216-fixture/image` — the package-install layer missed the offline build cache. An offline overlay of the fresh pinned binary over the previous image from the same production Dockerfile retained the standard runtime layer, UID/GID and entrypoint. The disposable Pod reported the new image ID `sha256:6c787d7022136ad5962f65b4dc12d4ee01002e65a5864983e608bc07a686e76d` and product version `1.0.0-beta.10-SNAPSHOT`.
- FAIL, recovered — `curl.exe --silent --show-error --cacert build/pr216-fixture/fixture-ca.pem --resolve pr216-cloud.test:55437:127.0.0.1 --retry 10 --retry-all-errors --retry-delay 1 --fail https://pr216-cloud.test:55437/readyz` — Schannel preflight encountered an unknown revocation status for the test CA. The same probe with `--ssl-revoke-best-effort` and `--noproxy '*'` reached Traefik, which intentionally excludes `/readyz`. The actual acceptance runner used OpenSSL, the fixture CA and hostname verification on the exposed application path.
- PASS — `python build/pr216-fixture/setup.py prepare`, `python build/pr216-fixture/setup.py cloud`, and `python build/pr216-fixture/run-https.py` — independent disposable K3s `v1.34.13+k3s1`, Traefik `v3.8.0`, matching served CRD and a loopback-only HTTPS port. The active router from `/spec/routes/0` used priority 300 and 210 seconds each for read and write. Two HTTPS calls to `/api/cloud/v1/applications/u1-sales/publish` reached the repository's Cloud Service on that router. A returned 202 in 53.101 seconds. B returned 200 in 109.644 seconds, with an origin duration of 109.599 seconds. B's Validate began 60.007 seconds after A's lost reply. The peer saw one Install for each version. Signed GET returned both original receipts. SQL and the peer agreed on B's current version, original request and ZIP SHA-256 `d62ea2e5a34f88427bdee20750d95ab19aaa0eccb177143f11788a25b13eb9bd`.

## Residual Risks and Optional Developer Checks

- Same-process monitoring preserves accepted IDs and original installation identity. Phase 2 still owns recovery after backend or engine replacement. During prolonged PostgreSQL outages, confirmation and terminal failure cannot become durable until writes recover. An ordinary terminal response also depends on a commit within the HTTP response budget.
- The [PR 2.1.2 readiness and storage ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and [PR 2.1.3 engine observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) remain open with their designated-environment prerequisites. This review used a disposable local node, closed its containers and bridge, and removed the generated fixture credentials.

## Disposition

- `fixes-applied`. Launch a fresh full Step 5 review of the updated working tree.

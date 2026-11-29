# Restart a published application

Implemented against Cloud `cf2cb70` and Framework `f7644166cbd4495f5ff33171f8180bfd2e109424`. [Ticket](../tickets/PR-2.2.8-restart-published-applications.md) · [Implementation plan](../plans/PR-2.2.8-restart-published-applications.md) · [Testing plan](../plans/PR-2.2.8-restart-published-applications-testing.md)

## Admission, dispatch and confirmation

`POST /restart` checks current Manager access and rejects Deleting before examining its empty body or touching storage. Without a durable current publication it returns `409 not_yet_published`. The shared acceptance queue pins the version and exact ZIP from the originating successful Publish. Restart and Publish use the same by-ID receipt and 210-second Go and Traefik budgets. The current authorization model is owner-only. An accessible application with insufficient permission becomes reachable when the shared boundary gains membership checks. [Phase 3 access and companions](../phases/go-backend-phase-3-access-and-companions.md)

Restart verifies the retained ZIP and resolves its referenced values once. Missing values show every authored occurrence. The fresh authenticated probe supplies the original JVM and either a generation ID or observed namespace absence. Placement must still admit the same observer session after the probe and again after committing the dispatch marker. The operation then sends one same-version engine Publish. A rejection preserves the exact Java diagnostic. An ambiguous result or `204` starts confirmation at the exchange's recorded time. The caller receives `202 unconfirmed` at 30 seconds if the result is still outstanding, while the accepted successor waits for a qualifying observation or hold expiry at 60 seconds. The successor's own 90-second queue deadline remains measured from its initial entry.

## Acceptance evidence

| Acceptance criterion | Executable evidence |
| --- | --- |
| Startup JSON, input, authorization, accepted receipts and route budgets | `TestRestartREST`, `TestHTTPResponseBudgets` and installer ingress tests cover prepublication 409, unavailable access and admission 503, startup parity with Publish and packs, no-body handling, and exact 210-second route matching. |
| Restart 204, 30-second response, 45-second release and 60-second expiry | `TestRestartConfirmation` returns an unchanged first snapshot and measures all windows from the recorded 204. `TestRestartPlacement` and `TestRestartPublicationIntegration` exercise real observer session replacement, same-JVM reconnect after dispatch and persisted markers. |
| Preparation rejection, edited inputs, loss with present/absent namespace and matching guards | `TestRestartPublicationIntegration/prerequisite_edited_inputs_rejection_and_lost_replies` inspects the actual outbound multipart and committed marker before releasing the Java response. It checks one Publish, zero Validate, every missing authored path and the exact terminal diagnostic. `TestRestartObservation` rejects unchanged, missing or foreign evidence. |
| Publish then Restart and Restart then Publish | Native SQL and signed REST in `TestRestartPublicationIntegration` prove R pinned durable P while B was in flight, B's success leaves its separate receipt, and a newer rejected B remains latest without displacing P. The outgoing Restart uses P's original bytes. |
| Two same-version Restarts and mixed queue boundaries | `TestRestartConfirmation` compares both lost replies against their own generation and permits both receipts to confirm. `TestRestartPublicationQueue` tests eligibility immediately before, at and after 90 seconds with two predecessors, stable 202 receipt and one eventual dispatch. It also checks the operation's own 30-second window after it wins eligibility at 90 seconds. |
| Inherited late Publish outcomes and live routing | `TestPublishConfirmation`, `TestPublicationRequestIntegration`, and `TestRetainedPackLateConfirmationIntegration` preserve acceptance ordering with successful successors. `TestRestartPublicationIntegration/late_Publish_after_rejected_successor_serves_observed_version_without_re-publish` distinguishes A's late success, B's newer failed receipt, durable P and the live invocation of A with no corrective engine exchange. |
| Admitted and in-transit Java work, namespace isolation and provenance | `TestRestartRealJavaIntegration` admits a 33-second call before changing saved settings and a variable. The old call returns the original value, new calls use the replacement, and the other namespace keeps its value and generation. Both offline selectors return the original ZIP and provenance. `InvocationCutoverTest` adds a same-ZIP, same-version variable cutover with an incomplete Invoke request and a previously admitted parent and child. `PublicationGenerationTest` verifies worked provider and executor isolation and rejected preparation. |

## Rebuilt pinned Java fixture

The adjacent compiled test classes and `pinned-framework.json` are in `execution-engine/target/pr228-pinned/engine/target/` beside `loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar`. Use this build for signed Go tests and the later deployed runner. It keeps the locked Framework pin and adds the `MILESTONE_EXECUTOR_STARTED slow` marker to the compiled milestone test fixture.

The offline reactor reused the file-only Maven settings and artifact cache in `execution-engine/target/pr215-offline-pin`. It exported `pom.xml`, `.mvn`, `src` and both corpora using `git archive` from the locked Framework commit into `execution-engine/target/pr228-pinned/framework/`, then built the current wrapper sources in the sibling `engine/` module. The exported POM hash matched `platform/framework-inputs.lock`. The embedded starter matched the newly built reactor starter. The embedded JSLT SHA-256 remains `d21ca4fa8e216d8be2f292b12d8ce50cee16a1419b9af5eeeb12025ed623f5b8`.

| Build | SHA-256 |
| --- | --- |
| Wrapper | `30f9b2030f4a8f6ae6cff484295c8fcc3f5c96a22d173668c774465a892f4898` |
| Starter and embedded starter | `dd6a3b6c6c2bba9bf72cccf20359d60e84a82a806e5d7c32fcfd3c08fd109dd6` |

## Verification

| Command | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestRestartREST$' -count=1 -v` | Baseline red. The authorized unpublished Restart gave 404 before route registration. |
| `go -C platform test ./internal/cloudbackend ./deploy/k3s -run 'Test(RestartREST\|PublishREST\|HTTPResponseBudgets\|Installer)' -count=1` | Passed signed REST, Go response budgets and the installer manifest suite. |
| `go -C platform test ./internal/cloudbackend -run 'Test(PublishQueueDeadline\|PublishConfirmation\|RestartConfirmation\|RestartPublicationQueue\|RestartObservation)' -count=10 -timeout=15s` | Passed ten repetitions, using synthetic clocks for the exact queue and confirmation times. |
| `go -C platform test ./internal/cloudbackend -run 'Test(RestartREST\|RestartPlacement\|RestartPublicationIntegration\|PublicationRequestIntegration\|PublishPlacement\|RetainedPackLateConfirmationIntegration)' -count=1 -v -timeout=4m` | Passed with disposable PostgreSQL. Includes all signed mixed-operation and same-JVM placement cases. |
| `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify` | Passed all 6 pinned Java cases and packaged the wrapper and fixture classes. |
| `go -C platform test ./internal/cloudbackend -run '^Test(RestartRealJavaIntegration\|PublishRealJavaIntegration\|InvokeRealJavaIntegration)$' -count=1 -v -timeout=5m` | Passed with the rebuilt wrapper and disposable PostgreSQL. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublishOutboundDeadline$' -count=1 -v -timeout=8m` | Passed with `LOOMSPAN_TEST_STAGE_DEADLINE=1`. The first refresh ran at 4.003 seconds on loss and 30.001 seconds on maximum outbound silence. |
| `go -C platform test -race ./internal/cloudbackend -run 'Test(PublishQueueDeadline\|PublishConfirmation\|RestartConfirmation\|RestartPublicationQueue\|RestartPublicationIntegration\|RestartPlacement)' -count=1 -timeout=3m` | Passed with disposable PostgreSQL and native race support. The first race run caught an unsynchronized observation variable in the synthetic fixture, corrected with an atomic pointer before rerunning. |
| `go -C platform run ./internal/buildtool framework-inputs verify` | Verified all 232 inputs against the unchanged Framework commit. |
| `go -C platform test ./... -count=1` | Final uncached suite passed with disposable PostgreSQL and pinned Java. |
| `git diff --check` and `git diff --no-index --check -- /dev/null <new-file>` | Tracked and untracked whitespace checks passed. |

## Handoff

For PR 2.2.9, `publicationDispatch` is the shared interpretation of the durable original identity and pre-Restart generation or absence. `matchesPublicationObservation` requires the indicated JVM, namespace and target version and applies the Restart generation rule. Pass a snapshot authenticated for the receipt's recorded Pod UID into that predicate. Go process recovery, confirmation after original-JVM exit, and automatic restore are owned by PR 2.2.9.

For PR 2.2.12, reuse `TestPublishConfirmation`, `TestPublishQueueDeadline`, `TestRestartConfirmation` and `TestRestartPublicationQueue` as the exact timing evidence. The signed Java test and `InvocationCutoverTest` prove admitted versus in-transit generation behavior. The deployed lifecycle verification remains with PR 2.2.12 and can use the rebuilt pinned fixture identified above.

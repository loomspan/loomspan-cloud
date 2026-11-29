# PR 2.2.8 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Restart ticket against `cf2cb70f6022b55956d148b726bd0c5befdf38b0` on local `main`. The index was empty. The review included the unstaged Cloud handler, controller, observer, installer, ingress and Java test changes and the untracked Restart tests and pipeline artifacts. The Framework pin remains `f7644166cbd4495f5ff33171f8180bfd2e109424`.

I traced admission from signed REST to the locked application row and durable receipt, dispatch through the eligible observer session and exact retained ZIP, and terminal writes back through the same acceptance-order check. I also traced HTTP deadlines and observer reconnection across the handler and installer. The local Java fixture used the locked wrapper and adjacent milestone test classes.

## Findings

No actionable findings.

A rejected or unsent exchange remains terminal. An acknowledged Restart and a possibly dispatched operation share the hold machinery, while a definitive new Publish acknowledgment keeps its existing success path. The engine receives one multipart Publish per dispatched Restart. The confirmation path reads the original Pod and JVM through the authenticated observer. The generation predicate preserves the distinction between explicit namespace absence and failed observation. The successor release signal can precede the durable success write. The row lock and newer-acceptance check still prevent that ordering from advancing the durable origin incorrectly.

## Findings Resolved in This Context

None. This context wrote only this review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Restart 204, unchanged snapshot, caller outcome at 30s, successor at 45s or 60s | `publication.go:300`, `publication.go:467` | `TestRestartConfirmation`, including reconnect, blocked refresh and blocked receipt success | Implemented |
| First-publication requirement, settings, preparation failure, lost replies, and same-JVM observation | `publication_rest.go:77`, `publication_store.go:169`, `publication.go:316`, `publication.go:490` | `TestRestartREST`, `TestRestartPublicationIntegration`, `TestRestartObservation`, `TestRestartPlacement` | Implemented |
| Publish followed by Restart pins exact earlier version P and leaves both receipts readable | Shared queue at `publication.go:120` and origin selection and advancement at `publication_store.go:169` and `publication_store.go:381` | `TestRestartPublicationIntegration/publish_then_restart` verifies original retained bytes and a separate B success | Implemented |
| Restart followed by Publish and same-version acceptance and confirmation | `publication.go:467`, per-attempt marker at `publication_store.go:362`, and advancement at `publication_store.go:381` | `TestRestartPublicationIntegration/restart_then_publish`, `TestRestartConfirmation`, `TestPublicationRequestIntegration` | Implemented |
| Admitted calls, application isolation and originating pack history | `publication.go:316` sends the same version and exact ZIP with the accepted settings and resolved values | `TestRestartRealJavaIntegration` verifies the admitted slow call, next call, other namespace, original history and both pack selectors | Implemented |
| Earlier ambiguous Publish can succeed late with a newer success or failure | `publication.go:512`, `publication_store.go:381` | `TestPublishConfirmation`, `TestRetainedPackLateConfirmationIntegration` and the native rejected-successor case distinguish the live A version from durable P without a corrective exchange | Implemented |
| Multiple predecessors, preserved 90s queue deadline and a new confirmation clock for a lost reply | `publication.go:171`, `publication.go:467` | `TestRestartPublicationQueue`, `TestPublishQueueDeadline` | Implemented |
| Per-attempt evidence for two same-version lost replies and Java admission cutover | `publication.go:490`, `publication.go:512` | `TestRestartConfirmation/each_lost_reply_keeps_its_own_baseline`, `InvocationCutoverTest`, `PublicationGenerationTest` | Implemented |
| Readiness, exact-path Go and ingress timeout parity | `server.go:85`, `http_policy.go:14`, `platform/deploy/k3s/manifests/ingress.yaml:10` | `TestRestartREST`, `TestHTTPResponseBudgets`, installer suite | Implemented |

## Active Project Guardrails

The design lens records none. Restart uses the shared scoped application permission and transactional owner checks. The wire diagnostic preserves Java's preparation rejection and uses authored paths for missing variable occurrences. Only the test fixture logs its synthetic admission marker. No Framework compatibility bridge or new durable schema is introduced.

## Open Questions and Assumptions

None. Phase 2 uses the existing owner-only Manager implementation. The recovery ticket owns Go process restart and automatic restore. Phase 2 closeout owns the deployed lifecycle run.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run 'Test(RestartREST|RestartPlacement|RestartPublicationIntegration|PublicationRequestIntegration|PublishPlacement|RetainedPackLateConfirmationIntegration|RestartRealJavaIntegration|RestartObservation|PublishQueueDeadline|PublishConfirmation|RestartConfirmation|RestartPublicationQueue)' -count=1 -v -timeout=5m` with disposable PostgreSQL and the locked wrapper. Includes real Java generation cutover and exact synthetic deadlines.
- PASS — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublishQueueDeadline|PublishConfirmation|RestartConfirmation|RestartPublicationQueue|RestartPublicationIntegration|RestartPlacement)' -count=1 -timeout=3m` with the disposable database and local C compiler.
- PASS — `go -C platform test ./internal/cloudbackend -run '^TestPublishOutboundDeadline$' -count=1 -v -timeout=8m` with real-clock checks enabled. The first refresh ran about 4.032s after reply loss and about 30.002s at the outbound deadline.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` using the local offline settings and pinned reactor. Both cutover cases and all four generation cases passed.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and locked Java. Includes rendered ingress and installer tests.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified 232 files. The packaged wrapper SHA-256 matched the recorded provenance.
- PASS — `git diff --check` and `git diff --no-index --check -- /dev/null <new-file>` for untracked ticket files.
- NOT RUN — Deployed K3s lifecycle. PR 2.2.12 owns the signed ingress run for full lifecycle and replacement scenarios.

## Residual Risks and Optional Developer Checks

No optional developer checks for this ticket. PR 2.2.9 owns startup recovery and PR 2.2.12 owns deployed evidence.

## Disposition

`clean`. No actionable finding or implementation-artifact change remains.

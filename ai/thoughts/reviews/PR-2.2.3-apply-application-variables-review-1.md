# PR 2.2.3 Code Review — Cycle 1

## Scope and Repository State

Compared local `main` with the clean ticket base `61b1bd3904c5d995dba479decc9f30b40090f271`. Reviewed the staged, unstaged and untracked inventory. Changes cover publication and Stage validation, the trace-policy write path, Go and Java tests, and pipeline artifacts. Traced variable reads to PostgreSQL and effective settings and diagnostics through the pinned Java wrapper and Framework. Verification used disposable local PostgreSQL and Java with synthetic fixture values.

## Findings

No actionable findings.

The effective Vertex policy uses the authored connection name because the Framework selects each connection's value subtree for substitution. Its unsupported-field path uses the authored key occurrence. An independent probe also checked an OpenAI construction error. The raw provider factory reports its input on a malformed URL, but the Framework's `NamedAiConnectionRegistry` emits a bounded, authored configuration path before the exception reaches `PublicationExceptionResolver`. A real generation preparation check confirmed the diagnostic preserved the path and omitted the resolved value. No probe source is part of the ticket diff.

## Findings Resolved in This Context

None. The reviewed implementation diff is unchanged.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Stage and fresh recheck use configured names and return combined diagnostics | `stagingOperations.validateConfiguredNames` selects names for the destination and `validatePack` produces authored missing occurrences in discovery order. Validate metadata contains only namespace and settings. | `TestPostgresApplicationVariablesIntegration` passed signed Stage and the shared fresh recheck with unreadable synthetic ciphertext, independent Java feedback and repeated missing paths. | Implemented at the shared boundary. PR 2.2.6 owns the public recheck route and report replacement. |
| Resolve each required name once and observe exact isolated values | `publicationOperations.resolveValues` passes the distinct names to `postgresVariableStore.readValues`, whose query and ciphertext authentication use the destination namespace. The worker combines Java validation with the captured map check before dispatch. | `TestPublishCapturedInputsIntegration` passed the worked corpus, namespace isolation, blank and missing values, rejected candidate retention, placement withdrawal and exact signed multipart inputs. `PublicationGenerationTest` passed real provider and executor configuration consumption with a third host value. | Implemented |
| Keep the original ZIP and captured inputs across an overlapping edit | `dispatchPublish` retains the inspected bytes and existing acceptance-time settings and passes the same captured values through its checks and the single engine Publish. A reference-free selection uses an allocated empty map. | The native test pauses after Validate receives metadata, saves new values and trace settings, and checks the original attempt plus the next attempt. The pinned Java and Go client suites exercise the reference-free shape. | Implemented |
| Apply tenant Vertex policy without leaking effective variable values | `PublicationService` checks authored settings on Validate and the effective configuration on every engine Publish before preparation. | `TenantVertexPolicyTest`, `PublicationControllerTest`, and `PublicationGenerationTest` passed literal and variable credentials, disallowed file and URI credentials, no host fallback, authored diagnostics and rejected replacement preservation. | Implemented |
| Save Manager trace edits while preserving active settings until a new generation | `setApplicationTracePolicy` requires current Manager access and calls `setTracePersistencePolicy`, which locks and rechecks the application before writing the validated enum. Engine observation reads active policy and generation together. | Signed REST checks verify unauthorized, inaccessible, Deleting and invalid results. Real Java verifies `ONERROR` remains active after saving `ALWAYS`, then a distinct publication reports `ALWAYS`. | Implemented. Public status and Restart/restore operations belong to their downstream tickets. |

## Active Project Guardrails

The design lens has no active entries. The implementation preserves original ZIP bytes, exact configured strings and authored diagnostic paths without altering prompt or trace data. The settings API retains the existing Manager authorization and lifecycle boundary.

## Open Questions and Assumptions

None affecting this ticket. The ticket sequence places public explicit revalidation, Restart, restore, and lifecycle status in later work.

## Verification Results

- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` confirmed 232 files at `4046cbcf5fb00df8967381706585336221b0aefc`.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationTracePolicyREST|TestPostgresApplicationVariablesIntegration|TestPublicationRequestIntegration|TestPublishCapturedInputsIntegration|TestPublishPlacement|TestPublishRealJavaIntegration|TestStageRealJavaIntegration)$' -count=1 -v` ran the required PostgreSQL and authenticated Java boundary cases without skips.
- PASS — `mvn -o -s "$fixture/settings.xml" "-Dmaven.repo.local=$fixture/repository" -f "$fixture/pom.xml" -pl engine -am '-Dtest=TenantVertexPolicyTest,PublicationControllerTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` passed all 20 tests in the pinned offline reactor. The updated tenant-policy test matched the checkout bytes.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned Java wrapper.
- PASS — `git diff --check`.

## Residual Risks and Optional Developer Checks

The deployed two-namespace lifecycle is scheduled for PR 2.2.12. No additional developer checks are required for this ticket.

## Disposition

`clean`

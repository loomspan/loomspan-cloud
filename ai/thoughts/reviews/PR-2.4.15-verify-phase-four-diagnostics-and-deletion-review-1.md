# PR 2.4.15 Code Review — Cycle 1

## Scope and Repository State

Full 5-Step Pipeline, compared with `2aa6097c6935faf127e9afd7cbc78ab6822cdd46`. The index was empty. Scope included the tracked ticket and phase handoff, the tracked relay test helper, and the untracked research, implementation and testing plans, invocation and deletion Go witnesses, and signed Chromium spec. The pre-existing `platform/web/debug.log` was inventoried by name and left unopened and unstaged.

The diff adds verification and handoff evidence. The review traced the tests through the production identity, routing, retained lookup, diagnostic relay, deletion, and worker paths and checked the installed storage declarations separately from runtime acceptance.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code and document evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Follow a signed companion and multiple Callers across actual invocation and retained lookup entry points | `phase_four_invocation_integration_test.go` links the local Owner consent callback to the canonical MCP audience and successful staging, compares Caller REST/MCP discovery and OpenAPI, awaits the authenticated publication, and tracks two distinct overlapping JVM roots. `cloud-phase-four-invocation.spec.ts` uses the same signed Cloud workspace and selected root. | Both signed Chromium scenarios ran. Manager REST, Chromium and MCP selected the observed trace ID for one views-off invocation. The MCP range continuations reconstructed the exact finalized trace. A separate Caller invocation included its own execution view, while the Caller received denial on live and retained entry points. | Implemented |
| Prove public deletion and recreation while original relays and authenticated worker work are pending | `phase_four_deletion_integration_test.go` interlocks the real worker after its creation recheck and before unlink, drives public Owner Delete and Create, and reloads the existing subscription interval with the original SSE responses open. | Four executions across the focused and repeat commands confirmed both scheduled permission outcomes, genuine replacement JVM activity on the original Owner response, reuse of the exact selected trace path, retention HTTP 409 for the superseded creation, unchanged replacement bytes and quota timestamps, and preserved new retained lookup. | Implemented |
| Verify both Console profiles, bounded reads, worker races, authorization and stream recovery | The [phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) links the component evidence. The Cloud and paired Console-only browser upload specs import the same pinned trace. | Twenty locked browser tests covered Cloud and paired local profile paths, including offline storage, exact bytes, diagnostic tab recovery and gaps. Configured signed Go REST/MCP tests passed for role scope, retained read failures, save quotas and pack/retention races. Prior cumulative canonical and profile build outcomes are recorded in the handoff. | Implemented |
| Reuse deletion admission, cleanup, restart and exit evidence and verify the Framework dependency | Existing deletion interface, signed Chromium, pinned Java and engine drain tests use the actual deletion flow. The pin from Cloud `880a33a` matches the checkout and sibling producer commit. | Independent runs passed for signed deletion admission, cleanup of populated fixtures, durability after interruption/failure, both local Kubernetes writer-exit cases, and the exact drain witness with the held write and invalid termination mount. The strict verifier passed all 233 inputs and the JVM tests verified wrapper/starter digests and provenance. | Implemented |
| Deliver precise installation and live-companion handoffs | The [phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#installed-and-live-acceptance) records who owns each pending observation. Installer manifests and recovery instructions match the declared distinct trace/upload/pack roots, the projected engine trace mount, worker trace mount, and separate normal backend access to SQLite. | Source declarations and procedures were checked locally. Installed behavior and hosted companion acceptance remain assigned to their designated environments. | Implemented |

## Active Project Guardrails

- [Design Lens](../design-lens.md) records no active additional guardrails.
- The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [application permissions](../future/go-backend-roadmap.md#application-permissions) govern the shared role checks and V1 REST/MCP invocation with browser discovery, documentation and diagnostics. The subscription checks and cleanup scope follow [application permissions](../future/go-backend-roadmap.md#application-permissions) and the [trace cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job).
- Signed browser inputs use a protected temporary workspace and Chromium traces are disabled. Assertions compare canonical trace contents byte for byte. No production contract, data migration, compatibility shim, or view transformation was added.

## Open Questions and Assumptions

- No unresolved product decision. The independent runs used the available locked builds, real PostgreSQL on loopback, a digest-checked Java 21 wrapper, and Chromium with fixture-issued identities. Installed runtime and hosted issuer observations have separate acceptance owners.

## Verification Results

Commands with Go and npm ran from `platform`. Signed Chromium gates for Phase 4, retained history, quota, and deletion were enabled for the focused suite.

- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresPhaseFour(SignedInvocationWorkflow|DeletionAcrossPendingWork)|NamespaceDrainRealPinnedJava|PostgresRetainedRunsRealJavaIntegration|PostgresCloudLiveDiagnostics(Isolation|Permissions)|PostgresRetentionPassReuse|ApplicationDeletion(CleanupRealPinnedJava|KubernetesWriterExit|BackendRestart)|PostgresApplication(QuotasChromium|DeletionChromium|DeletionInterfaces))'` — Both composed witnesses and the related configured cases ran. The invocation witness followed namespace/application ID `u1-signed-echo`, publication `GNJPRF4RVY2KGDM76PLGZS2ODH`, selected root `75e05ddb-a28d-4d59-96e8-a2053d863c49` and trace `e98b842f-240e-44a6-8cc8-35713fc70fe0`.
- PASS — `go test -count=3 -v ./internal/cloudbackend -run '^TestPostgresPhaseFourDeletionAcrossPendingWork$'` — Three repeated real JVM deletion witnesses passed.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PhaseThreeCallerWorkflowIntegration|PostgresSavedUploadRoutesIntegration|CloudMCPSavedUpload(Workflow|TransportLimit)|PostgresSavedUploadConcurrentQuotaAdmission|PostgresPackRetentionPublishRace|PostgresRetentionCreationIsolation|PostgresRetainedRunPublicReads)'` — Signed application and trace reads, original range/transport boundaries and creation-scoped quota races passed.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts cloud-live-diagnostics.spec.ts namespace-publications.spec.ts local-saved-uploads.spec.ts --workers=1 --trace off` — 20 Chromium tests passed.
- PASS — `go run ./internal/buildtool framework-inputs verify` — All 233 locked inputs matched Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The one ignored Framework target was moved outside the input tree for the check and restored.
- PASS — `git diff --check 2aa6097` — Tracked diff had no whitespace errors. Reviewed the ticket-scoped untracked source separately.
- NOT RUN — `go test -count=1 ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build`, and `go run ./internal/buildtool build-cloud` — The phase handoff records the cumulative Step 4 runs. The review reran the changed cross-component workflows, their signed/browser dependencies, both browser profiles and the strict pin check against the unchanged implementation and prepared builds.

## Residual Risks and Optional Developer Checks

- The deployment operator owns the installed storage and recovery layout, encrypted RWX lock contention/release and same-directory rename across named nodes, retained lookup after installed engine replacement, both installed writer-exit cases, and ingress and pod workspace checks. These remain pending without a designated installation. [Installation acceptance](../phases/go-backend-phase-4-diagnostics-and-deletion.md#installed-and-live-acceptance)
- The real companion selection, email sign-in, exchange, file transfer and retained-run explanation remain pending with `loomspan-cloud-test-suite` after all four phases. [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases)

## Disposition

- `clean`

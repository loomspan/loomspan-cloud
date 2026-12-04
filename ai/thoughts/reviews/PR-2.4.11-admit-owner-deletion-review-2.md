# PR 2.4.11 Code Review — Cycle 2

## Scope and Repository State

Full-profile independent review of the current worktree against `4459b4e`. The scoped inventory covered the tracked Go changes, untracked owner-admission implementation and SQL integration tests, Java writer fixture, ticket, research and both plans. The index had no scoped changes. The pre-existing untracked browser log was excluded and left unread.

The review traced the REST and MCP handlers, shared Go authorization, process admission and PostgreSQL transition, staging workers, publication acceptance and terminal writes, recovery reservations, skill dispatch and saved-upload commit. The supported deployment runs one backend replica with `Recreate`. [Backend deployment](../../../platform/deploy/k3s/manifests/backend.yaml)

## Findings

No actionable findings remain after the fix and re-review.

## Findings Resolved in This Context

### [P2] Release ordinary restore admission before logging its terminal warning

- Location — `platform/internal/cloudbackend/publication_recovery.go:213` in `publicationRecovery.claim`.
- Scenario — A claimed ordinary restore finishes with an engine rejection or another terminal diagnostic. The synchronous operator log blocks after the in-memory diagnostic is stored.
- Impact — Delete returns the retry-later conflict even though no restore engine work or diagnostic update remains to finish. A stalled log can keep an idle namespace busy.
- Evidence — The new `restore-exchange-warning` test pauses the actual authenticated local exchange and confirms busy first. It then returns a terminal 422 and pauses the warning handler. Before the fix the test receives the busy error again.
- Fix — Apply the terminal diagnostic under the existing reservation, then clear the restore entry, wake publication waiters and release admission before writing the warning. Preparation diagnostics already finish their SQL and process admission before logging. Publication warnings before dispatch or outcome persistence still concern a pending durable receipt, and terminal history output is already after the terminal receipt commit.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| A pending upload wins admission and completes. A committed Delete blocks new administration before input or side effects | Shared admission registry in `application_deletion.go`; management ingress in `application_operations.go`, membership, integration, role, settings and upload operations; continuation in `staging.go` | Signed Stage barrier, independent namespace, stale access snapshot, operation side-effect assertions, subordinate and destination writes, detached Stage and Validate | Implemented |
| Pending publication blocks even through a row lock, terminal outcomes release, and ordinary restore stops after Delete | `publication.go` hands occupancy to the durable receipt; recovery protects its final exchange and only considers Active rows | All three terminal outcomes and held response tail, stale and in-flight restore, diagnostic logging barriers, startup interruption | Implemented |
| Owner access precedes lifecycle disclosure and durable admission precedes success | Verified current access, history identity and Owner recheck before updating the existing row | Signed Owner/Manager/Caller/outsider cases, unverifiable authorization, two concurrent owner calls and separate durable reads | Implemented |
| Old skill work can finish while new REST and MCP calls stop before dispatch | Shared Invoke lifecycle check; deletion does not hold or wait for admitted invocations | Real packaged-engine writer breakpoint at `TRACE_COMPLETED`, same old engine generation, both signed refusal paths, one engine arrival and trace finalization after release | Implemented |
| Save and overwrite remain independent and a fresh backend preserves the reserved slug | Existing manual-save admission and shared rename, durable lifecycle and Active-only ordinary recovery | New save and overwrite blocked before rename, draft and published restart, signed REST/MCP Create conflict and independent Active restore | Implemented |
| Explicit Delete and durable owner-facing status share the same operation across interfaces | The shared admission entry returns the committed application and private creation identity; public adapters are sequenced in PR 2.4.14 | Existing browser-backed write fixtures, signed REST/MCP and the governing delivery split | Implemented for this ticket |

## Active Project Guardrails

- The design lens has no active entries. Owner access precedes disclosure, and the coordination paths preserve diagnostic data and existing credential rules. The change uses the existing lifecycle schema and introduces no compatibility shim.
- REST and MCP use the shared application operations. Current browser writes use REST. The V1 roadmap assigns Invoke to REST and MCP and browser Invoke to V2. PR 2.4.14 owns public owner Delete and positive lifecycle status across all three interfaces. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Public delivery](../tickets/PR-2.4.14-delete-applications-through-cloud.md)

## Open Questions and Assumptions

- The process registry relies on the supported single, nonoverlapping backend deployment. PostgreSQL owns the durable transition and the pending publication slot.

## Verification Results

- PASS — Recomputed wrapper and nested starter SHA-256 against the prepared manifest. Both matched Framework revision `982497f6868dc3a2b5e12346116fca16b028afc0`; Java 21 provides JDI and JDWP.
- FAIL, expected before the fix — `go test -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionPublicationAndRestore$/^restore_ordering$/^restore-exchange-warning$'` returned the owner busy conflict while only the terminal warning was held.
- PASS, after the fix — `go test -count=1 -v ./internal/cloudbackend -run '^TestApplicationDeletionPublicationAndRestore$/^restore_ordering$/^restore-exchange-warning$'`.
- The initial sandboxed race run could not reach the explicitly configured loopback PostgreSQL fixture. The rerun used the same disposable database and a host process.
- PASS — `go test -race -count=1 -v ./internal/cloudbackend ./internal/savedupload -run 'Test(ApplicationDeletion|InvokeRealJavaIntegration|.*PublicationRecovery|.*SavedUpload|PostgresApplicationIntegrations|PostgresIntegrationInvoke|.*Membership|.*SkillRoles|.*MCP.*Invoke|.*Promotion)'`. The configured tests ran with no skips. The actual Framework completion append was suspended during durable owner admission and both signed Invoke refusals. The same engine generation remained loaded, and the original call and trace completed after release.
- PASS — `go run ./internal/buildtool framework-inputs verify`. Strict verification checked 233 files.
- PASS — `go test ./...`. Verified the prepared Framework target was restored and the temporary hold was absent after strict pin and full Go verification.
- PASS — `git diff --check 4459b4e`.
- PASS — `npm --prefix web run test:e2e -- cloud-applications.spec.ts cloud-saved-uploads.spec.ts`. All seven existing browser regressions passed.
- NOT RUN — `go run ./internal/buildtool verify`. This review changed only Go recovery bookkeeping and its integration test. The full Go suite, strict Framework pin, configured race suite, and browser regressions cover the affected verification paths. The full buildtool entry point was not rerun by this context.

## Residual Risks and Optional Developer Checks

- PR 2.4.12 owns drain production and observation proof across generations. PR 2.4.13 owns cleanup, history draining, and the save/retention races across recreation. PR 2.4.14 owns public Delete and status. PR 2.4.15 owns installed-volume and live-companion verification. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Disposition

- `fixes-applied`

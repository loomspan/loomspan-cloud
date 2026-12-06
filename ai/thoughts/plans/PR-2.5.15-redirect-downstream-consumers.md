# Cloud Console downstream consumer cutover implementation plan

## Overview

Complete the approved Full 5-Step Pipeline migration of the Extensions support-triage example and independently verify the existing Console cutover in Sidecar, the Sidecar test suite, Venue, and the website. Use the actual Windows Cloud Console to inspect a trace produced by the migrated Java example. Preserve the developer's separate Extensions changes through selective staging. [Ticket](../tickets/PR-2.5.15-redirect-downstream-consumers.md) · [Research](../research/PR-2.5.15-redirect-downstream-consumers.md)

## Current State

- The first pass updated five downstream checkouts. The Sidecar suite's real clean skill add and independent frozen restore returned the same six Cloud files. The exact bases, handoff binary, starting file hashes, and approved profile change are in the ticket. Extensions remains at `a6de3966e771a27683d9f6d8f4f91ba0006c3844`, with an empty index and both pending ticket edits and 16 pre-existing developer paths. [Execution notes](../tickets/PR-2.5.15-redirect-downstream-consumers.md#execution-notes)
- The current starter failed to compile the old `SkillTemplate.invoke` call. Older starters successively exposed a rejected dash-qualified trace and a rejected published `api-key-ref` field. The current Framework public API, authoring rules, and Cloud trace reader settle the new behavior. [Research](../research/PR-2.5.15-redirect-downstream-consumers.md#current-behavior-and-data-flow)
- Use Framework `83824c22a4e3ced276299ff2421ba8f8594c6b2d` for this qualification. Its root POM, runtime and test code, and both corpora match the Cloud pin `35dadbf` byte for byte. The verified PR 2.5.14 executable reports Cloud and Framework version `1.0.0-beta.10-SNAPSHOT`. PR 2.5.16 separately changes the real Framework worktree to the release version. [Build handoff](PR-2.5.14-retire-framework-console-testing.md#cloud-canonical-builds-and-executable-handoff)

## Desired End State

The independent example compiles against the installed exact starter and Decisions pack, produces an original canonical trace, and imports and inspects it through the real standalone Console's browser and MCP paths. Exact Cloud product and Framework compatibility versions are checked independently. The four other edited downstream checkouts point to the maintained source and preserve their existing configuration and authentication guidance. A reviewed Extensions patch represents only the ticket changes, while the combined working tree retains the pending owner and consumer work.

## Scope

### In scope

- Existing Sidecar, Sidecar test suite, Extensions, Venue, and website edits recorded in the ticket.
- Direct migration of the Extensions Decisions support-triage sample and its provider, publication, and diagnostic fixtures to the current public Framework contract.
- Local evidence for the standalone Console profile, clean Sidecar skill installation and lock, and downstream link targets. Record actual final-tag items for PR 2.5.19.

### Out of scope

- New or modified Framework/Cloud runtime APIs, compatibility branches, trace rewriting, provider behavior changes, or a Decisions pack version bump.
- Staging or committing the developer's parallel shared-namespace pack code, tests, and documentation. Travel and the Cloud test suite have valid surviving references and need no edits.
- Network-hosted verification, paid runs, public tags, publication, and repository sync. Native macOS evidence remains a later gate and cannot substitute for the required local Windows Console profile.

## Active Project Guardrails

The Cloud design lens has no active entries. Framework's closed supported Java surface and content fidelity rules apply. Preserve real trace content, role enforcement, and credential access boundaries. Use local demo/test stubs and the normal Console pairing and MCP authorization. The application browser, REST, and MCP contracts remain governed by the Cloud roadmap; this consumer migration changes no service routes. The developer authorized direct source replacement, local commits after review, cleanup of task-created scratch, and no sync. [Framework guidance](../../../../loomspan-framework/AGENTS.md) · [Extensions guidance](../../../../loomspan-extensions/AGENTS.md) · [Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Impact and Risk Analysis

| Risk | Mitigation |
| --- | --- |
| A snapshot coordinate resolves to the older, incompatible starter or the in-progress release source | Build the exact Git object into an isolated Maven cache and verify the installed starter JAR against its target JAR. Validate the exact Console path, binary hash, product version and Framework compatibility before running the profile. |
| A blanket dash-to-colon replacement confuses provider and application identities | Use explicit namespace and local names at Java entry points, canonical colon-qualified identities in structured planner expectations and trace, and the observed double-hyphen encoding for provider function responses. Keep same-namespace authored skill names local. |
| A rejected credential field is replaced with a literal secret or default resolver behavior | Publish the ordinary `api-key` field with the whole-node `$var` mapping and preserve the explicit value map and local-stub credential checks. |
| Shared files accidentally stage pending user changes or get simplified until the combined tests lose coverage | Derive the ticket-only patch from clean HEAD plus the previous six-path patch, build and test that candidate independently, and compare it with a separately merged and tested combined tree. Check remaining worktree hunks and byte fingerprints before and after staging. |
| The optional Maven profile succeeds after skipping the Console integration | Read Surefire reports to confirm the specific Console test ran and passed. Preserve the selected tool metadata, original import, logical and physical diagnostic records, and content assertions. |

## Implementation Approach

Migrate the sample and fixtures at their owning paths and reuse the existing Maven profile and local Console process helper. Keep the existing deployment and publication contracts and the standalone build handoff. Historic Framework branches each lost a required behavior, so the original verification recipe must use the exact cleaned modern source. The direct runtime changes belong to the example, including its Java invocation and fixture vocabulary. The genuine Cloud executable must accept the emitted trace bytes directly.

## Phase 1 — Isolate the ticket change and migrate support-triage

### Changes

- [x] Inventory actual branch/index/diffs for the five edit repositories and the two read-only consumers. Save the post-fast-track worktree bytes or hashes and relevant developer-only hunks in task scratch. Use `platform/dist/p2515/scope.json` and `platform/dist/p2515-extensions-index.patch` as original evidence; verify the six-path patch applies to HEAD in a disposable exact Extensions Git checkout. Take a distinct snapshot of the combined Extensions worktree for the merge boundary. Keep the patch and scratch recoverable through independent review.
- [x] `extensions/decisions/examples/support-triage/src/main/java/ai/loomspan/examples/triage/TriageApplication.java` — invoke the published `default` namespace and local `triage` skill through `SkillTemplate`. Use `SkillInvocationResult.text()` for output and JSON policy, and the result's `sessionId()` for the CLI trace link. Keep caller role, fixture path, real explicit provider arguments, policy thresholds, and failure/cleanup behavior.
- [x] `ConsumerHarness.java` under the example's Java tests — retain the existing default publication and provider-stub behavior in the ticket candidate. Use `api-key: { $var: planner-key }` with the existing explicit host value map, existing timeout/retry configuration and current session policy schema. Use explicit `default` and local `decision` for the invoke helper and return the result text while preserving diagnostic observer views. In the combined working tree, apply the same credential and invocation changes to the developer's namespace/visibility-aware method without taking its separate overload or behavior into the ticket commit.
- [x] Convert all old direct invocation sites in `AccountingConsumerTest.java`, `CompositionConsumerTest.java`, `ConsoleConsumerTest.java`, `LifecycleConsumerTest.java`, `PublicationConsumerTest.java`, and `TypeSafeConsumerTest.java` to the explicit namespace and local names. Unwrap result text only for assertions or helpers consuming text. Preserve the failure path assertions and scope catalog lookup to local `decision` after selecting the `default` snapshot. Search the whole sample and active examples touched by the ticket before declaring the caller migration complete.
- [x] `AccountingConsumerTest.functionCall` and its existing callers — use `default--decision` for the provider fixture's wire name. `CompositionConsumerTest.task` and its structured planner response — use `default:<local>`. Keep the local authored references in `parent.yaml` and real child-binding contract. In the combined-only shared-namespace test, qualify authored foreign owner/skill names and structured planner identities according to Framework source, and use namespace/local arguments on both current invoke and retained `SkillInvocationHandoff.handoff` calls. Keep the added test and its existing assertions in the developer's unstaged work. Fix only the call/configuration/identity adaptations required to keep those assertions meaningful.
- [x] `ConsoleConsumerTest.actualConsoleInspectsUnmodifiedPackTracesThroughExistingBrowserAndMcpTools` — retain the first pass's named-tool and exact product-version checks. Use its existing actual trace import and browser/MCP comparisons as the regression. Assert the successful generated trace carries the current canonical entry identity and, where the view and result are both available, agree on session identity. Keep its existing normal, oversized diagnostic, authorization failure, nested execution, outcome and content evidence.

### Automated verification

- [x] Reproduce the exact clean current-starter pre-fix failure with the prior ticket patch and the full `-Pconsole` command from the testing plan, or preserve the previously recorded identical red command and compiler evidence. Run the focused actual Console test and then the complete pack and example profile in the ticket candidate. Run the combined pack and example profile separately and confirm the developer's additional publication test actually runs.

### Optional developer checks

None.

## Phase 2 — Qualify the downstream guidance and the exact commit handoff

### Changes

- [x] In the Extensions `examples/support-triage/README.md` and `docs/tested-builds.md`, replace the interim historical starter recipe with the verified clean Framework object when qualification passes. Document the supported publication marker and the relationship among Cloud Git revision, Cloud product version, tested Framework version, and exact starter Git object. Preserve the actionable Windows build, executable and Maven Console profile commands. Record observed versions, hashes and successful local commands, and keep the earlier independent developer snapshot and shared namespace notes intact.
- [x] Independently verify the existing Sidecar `docs/console-setup.md`, `docs/setup.md` and `docs/upgrades.md` links and Java instrumentation/authentication sections. The Sidecar test suite `skills-lock.json`, `.gitattributes` and managed `.agents/skills/loomspan-console` files must resolve from the actual local Cloud source in clean checkouts. Keep unrelated entries and their order/values. Verify Venue `docs/demo-walkthrough.md`, website `public/index.html`, unchanged Travel Framework Java fixtures and unchanged Cloud test suite engine credential guidance.
- [x] Export a new binary-capable HEAD-to-ticket Extensions patch at `platform/dist/p2515-extensions-index.patch` from the verified ticket-only tree. Validate against pristine exact HEAD, compare to the tested tree, then check `git apply --cached --check` against the real repository's empty index. Preserve the starting copy/hash record and record actual ticket paths, tested clean and combined variants, patch hash, and unrelated-residual evidence in the testing plan. Apply only the corresponding scoped edits to the live worktrees. The orchestrator stages after independent clean review and checks that the staged Extensions patch matches the reviewed candidate.
- [ ] Carry the exact future Cloud asset, guide, and skill URLs plus lock-refresh evidence into PR 2.5.19 through the Cloud ticket. Dispose of test-owned processes, copies and logs after preserving required evidence and patch through review. Keep the shared handoff binary and user files until downstream work no longer needs them.

### Automated verification

- [x] Run the real skill add and frozen restore in separate clean copies, the local link/unchanged-reference audit, the staged-patch check, and targeted `git diff --check` in the affected repositories. Require all six skill files and provenance, and durable observed results for both Maven variants. See the [testing plan](PR-2.5.15-redirect-downstream-consumers-testing.md).

### Optional developer checks

None. PR 2.5.19 owns published-consumer verification.

## Test Strategy

Reuse the existing profile as the end-to-end regression and its ordinary consumer tests for invocation, publication, composition, and lifecycle. Validate build provenance and data fidelity without introducing a new test runner. Use separate local clean and combined source snapshots with fresh process profiles and deterministic loopback providers. Reuse the prior scope, lock and link evidence as a starting point and verify it independently against current checkout state.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Clean Sidecar skill matches Cloud and Extensions runs with the actual Cloud executable | Actual Cloud lock/copy, direct sample and fixture migration, exact version and starter guide | Actual skill add and frozen restore over six byte-identical files, original canonical trace imported by real Console, browser/MCP diagnostics, separate ticket-only and merged Maven suites with actual test counts |
| Every active link uses its intended source, install guide or download; final tagged checks are recorded | Sidecar guidance, Extensions recipe and tested builds, Venue and Website links, Cloud execution handoff | Local Git target and anchor scan, valid Travel and Cloud-suite references and unrelated files preserved, PR 2.5.19 tracks public URL and lock checks |

## Risks and Rollback/Recovery

Keep the clean baseline and pre-migration index patch while proving the new candidate. If a three-way application conflicts, merge only identified migration hunks against the saved working state and compare the residual to the original developer diff. Never reset, stash, overwrite the working index, or stage a whole overlapping file to resolve attribution. A broader provider, pack API, or authorization change discovered by verification requires an evidence-backed escalation. Use fresh local processes and scratch paths for retries. Public evidence remains pending under PR 2.5.19.

## References

- [Ticket and prior execution](../tickets/PR-2.5.15-redirect-downstream-consumers.md#execution-notes)
- [Research](../research/PR-2.5.15-redirect-downstream-consumers.md)
- [Current Java invocation](../../../../loomspan-framework/agent-skills/loomspan-docs/references/java-api/invocation.md#supported-facade)
- [Framework publication and variables](../../../../loomspan-framework/agent-skills/loomspan-docs/references/java-api/skill-reload.md#complete-configuration-and-variables)
- [Phase 5 downstream ownership](../phases/go-backend-phase-5-console-cutover-and-distribution.md#other-repositories)
- [PR 2.5.19 public verification](../tickets/PR-2.5.19-verify-public-beta.md#acceptance-criteria)

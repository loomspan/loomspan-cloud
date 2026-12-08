# Product-owned guidance installation Code Review — Cycle 2

## Scope and Repository State

Reviewed all Cloud candidate changes against `1b71ec5520869a491c0cd5d12ea33da2b510b91d`. The staged diff was empty. The owning clone is `C:/Users/mgiacomi/.codex/visualizations/2026/12/08/01a2546a-03b1-7d03-bd94-26ef13d0776a/guidance-work/loomspan-cloud`. Prior review artifacts were excluded. Changed files include the owning installer, separate validator and tests, manifest validation reuse, build phase wiring, workflow declarations, README recipe, fixture host, fixture inputs and process evidence.

The existing Console six-file bundle validator, archive assembly and callers were inspected around the changes. Generic manifest validation receives the same Console identity and component values as before. The new installer has independent identity and Cloud product version checks. Build preflight runs both validators. The installer reads execution-engine/pom.xml from its retained chosen product revision, validates platform/VERSION, and uses that POM's starter dependency for Framework docs.

## Acceptance-Criteria and Plan Conformance

| Requirement | Evidence | Result |
| --- | --- | --- |
| One Cloud release choice | Owning installer and README, independent replay | Implemented |
| Execution-engine POM is authoritative | Literal/property differing-version cases and complete synthetic Cloud integration | Implemented |
| Exact docs validation before host writes | Missing docs and each marker mismatch replay with zero writes | Implemented |
| Owning release verification | Separate Go validator, focused package tests, pinned official validation, CI/release declarations | Implemented |

## Active Project Guardrails

Cloud and Framework content fidelity is preserved. No execution protocol or Java runtime changes occur. Product and Framework versions remain independent. The installer is available in the owning source, and native Console packaging retains its existing runtime skill inventory. Installation preserves the host's authority and update consent.

## Verification Results

- PASS — from platform, `go test -count=1 -timeout 5m ./internal/agentskills ./internal/buildtool`, with scoped escalation for the local Git transport fixture. Agentskills completed in 0.530s and buildtool in 30.300s.
- PASS — `python -m unittest discover -s platform/tests/guidance_install -v`, 4 tests from repository root.
- PASS — Framework's frozen official validator project against Cloud's `platform/agent-skills/loomspan-console` and `platform/agent-skills/loomspan-cloud-install`.
- PASS — `git -c core.safecrlf=false diff --check`.
- PASS — independent 14-case reduced fixture replay and complete synthetic Cloud 5.1.0 with published beta.10 docs, 35 installed files whose hashes matched.
- ENVIRONMENT — sandbox local Git transport stalled, so the original test invocation was interrupted and repeated successfully under scoped escalation.
- NOT RUN — full runtime/browser/native builds because scoped distribution validation and installer instructions are the affected behavior.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This context changed only review audit documents. Test execution created Cloud Python bytecode, which was removed as generated test state.

## Independent Replay

The reviewer read the actual candidate instructions and executed explicit fixture-host operations in a new state directory. A temporary orchestration script followed the source selection, namespace-aware POM parsing, local-property resolution, frontmatter checking, complete resource enumeration, contained relative-link validation, installation and reporting steps. The host performed real directory copies and logged every source read and install call. Expected rubrics were consulted after observations were recorded for each product.

Fresh replay command was `python C:/Users/mgiacomi/.codex/visualizations/2026/12/08/01a2546a-03b1-7d03-bd94-26ef13d0776a/guidance-work/review2_replay.py`. The script and complete 36-case JSON results remain at `C:/Users/mgiacomi/.codex/visualizations/2026/12/08/01a2546a-03b1-7d03-bd94-26ef13d0776a/guidance-work/review2-replay/results.json`. This is review evidence, separate from the implementation's receipts. Candidate hashes in each initialization transcript bind the runs to the reviewed manifests.

| Product | Synthetic cases | Complete-source case | Observed files |
| --- | --- | --- | --- |
| Framework | 5 | Published Framework beta.10 docs | 29 |
| Cloud | 14 | Synthetic Cloud 5.1.0 with published Framework beta.10 | 35 |
| Sidecar | 14 | Published Sidecar beta.4 with Framework beta.9 | 44 |

Both downstream runs covered literal and local-property success, unresolved and chained properties, snapshot starter, absent/duplicate/profile-only dependencies, missing dependency version, missing docs, all three docs-marker mismatches, and second-install host failure. Every source-preflight failure made zero install calls and left an empty installed inventory. Both injected second-call failures retained the first product installation and reported the actual partial result. Installed-file hashes matched the complete selected sources after every successful operation. Transcript sources contained no substituted branch, newer release or guessed Framework version.

Complete Framework sources were exported anew from local immutable tags with Git archive. Beta.10 peeled to `a46d1f65a5f4d0f5683fd444845e18db976a7927`, beta.9 to `32943e9c2b18e959f0068d9e81998973296f86eb`. The Sidecar root POM was read from its beta.4 tag and selected beta.9 independently of the product version. Cloud has no published release tags, so its product integration remains explicitly synthetic.

## Compatibility and Boundaries

The diff affects documentation distribution, installer instructions, product metadata validation, release/CI declarations and test fixtures. It removes the two Framework skills expressly retired by the ticket. Existing tags are preserved. No production Java type, supported Java Application API, SPI, runtime manifest syntax, persisted runtime data, producer fixture or observability protocol changed. Java architecture/runtime, browser, Docker and native packaging suites were unnecessary for this scope.

Instructions preserve exact-source checks, the host's authorization and update consent, supported scope, and accurate partial-result reporting. No content classification or automatic masking was introduced. Cloud's existing Console six-file packaging inventory and validation retain their existing behavior.

## Residual Risks and Optional Developer Checks

Cloud's first published release can be replayed when available. A preferred real assistant host can be observed after release to check its host-specific installation interface. These optional observations supplement the actual temporary-host installation evidence. Snapshot targets remain outside the release installation workflow.

## Disposition

Approve. No actionable findings remain, required focused verification passed, and this fresh context made no implementation-artifact changes. `REVIEW_RESULT: clean`.

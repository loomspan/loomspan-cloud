# PR 2.5.13 Code Review — Cycle 2

## Scope and Repository State

Reviewed the Framework working tree against `4d6d2e5`, including untracked Cloud release and snapshot fixture trees, the snapshot's separate Framework POM fixture, and the bundled-package fixture. The implementation is guidance and test data. It does not change Framework Java types, Console packaging code, or the host's skill-install mechanism. Cloud's PR 2.5.10 and PR 2.5.11 work was outside this review.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. No implementation files changed.

## Acceptance-Criteria and Plan Conformance

| Criterion | Source evidence | Verification | Result |
| --- | --- | --- | --- |
| Separately install the skill at the installed product's exact Cloud release, or use the bundled skill. Refuse incomplete or mismatched sources before host writes. | Framework `agent-skills/loomspan-install/SKILL.md` verifies Cloud `platform/VERSION`, exact owner and marker, and all six files during complete-set preflight. `docs/console-setup.md` sends users to the package's startup instructions and the tested Framework version stated on the Cloud release. | Recomputed checksums and compared six exact members across release and snapshot archives. The beta.11 package's skill matched Cloud source with the release marker substitution, with the independent Framework beta.10-SNAPSHOT POM selected by the lock. Blind replay R12–R13 exercised the bundled path and source failures. | Implemented. |
| Pin one Cloud snapshot commit, verify its Framework input, and remove active legacy source selection. | The installer binds the snapshot to build provenance and authenticates the exact Framework POM at the commit in the Cloud lock. Router, setup, maintainer guidance and the simulated sources all use Cloud for Console. | Verified actual Cloud source bytes and the exact Framework POM hash independently. R14 observed one resolution of the alias, unchanged immutable reads after it moved, and zero writes on missing provenance, changed POM bytes or a wrong skill marker. Legacy-path scan returned no matches. | Implemented. |

## Active Project Guardrails

- No active Cloud design-lens rules apply. Existing Framework guidance still preserves diagnostic fidelity and retains its exact Java API boundary. The reviewed work changes skill resolution rather than application interfaces.
- Framework runtime and Sidecar source rules remain governed by their existing repositories and markers. Java target enablement, Spring Security, and the distinct application and assistant credentials remain in the setup guide.
- Framework, Cloud and SDK source selection were verified with local objects or fixture directories. No sync, publication, or real host installation occurred.

## Open Questions and Assumptions

- The snapshot flow requires build-linked provenance supplied by the caller or available from its build. A version label alone does not uniquely identify a snapshot, and its absence intentionally stops the requested installation set.
- The blind replay simulates host operations. R8 respects refused replacements and an unresolved legacy-name collision while reporting separate authorized changes as partial. R9 reports actual host outcomes without claiming rollback. R11 did not have a local Sidecar specialist file, so it tested the ownership and authorization boundary documented by the actual router.

## Verification Results

- PASS — From Framework, `python -m unittest discover scripts/tests -v` passed all 20 tests, and `python scripts/loomspan_version.py check` confirmed `1.0.0-beta.10-SNAPSHOT`.
- PASS — From Framework, `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` passed for each of `loomspan`, `loomspan-docs`, and `loomspan-install`, using the retained local validator environment and cache.
- PASS — `python -B -` independently read the Cloud Git object `8599392b28c6daecdf28e0395113819fb7e50acd`, package sidecars, ZIP and TAR members, and the Framework POM at `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. SHA-256 matched the two beta.10-SNAPSHOT sidecars and the unequal beta.11 sidecar, all six payload members matched their source bytes, and the Framework POM matched lock digest `ad302a8c3186280b39419285e3f98639b7939929bfc595d2b8f57bfd7e176ea1`. For beta.11, only the recorded release marker substitution was applied to the committed source before the exact byte comparison.
- PASS — Compared every case in `platform/dist/p2513-blind-replay.md` against the current 34 scenarios and all 14 rubric groups, including source refusal ordering. Independently rehashed all 52 inputs listed in the replay, compared their content to the checkout with checkout line endings accounted for, and verified 97 relative link occurrences and section targets in the changed guidance.
- PASS — `git -C ../loomspan-framework diff --check` and `git diff --check`. The legacy-path scan over active Framework skills, documentation and replay fixtures found no old Console lookup.
- NOT RUN — Published-source acquisition and real host installation. The local tests cover the ticket's source and refusal contract, and PR 2.5.19 owns public verification.

## Residual Risks and Optional Developer Checks

An authorized consumer host can confirm project-local installed markers and refresh behavior after publication. Preserve retained package and publisher inputs while removing the completed ticket's ignored scratch checkout and replay report after handoff.

## Disposition

`clean`. Both acceptance criteria have independent local evidence. This cycle made no implementation changes.

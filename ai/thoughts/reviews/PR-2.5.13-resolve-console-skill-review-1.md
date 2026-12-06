# PR 2.5.13 Code Review — Cycle 1

## Scope and Repository State

Full-pipeline review of Framework's staged, unstaged, and untracked ticket work against the clean starting revision `4d6d2e59da70f81ece87970d838fb0d738d50178`. The index was empty. Scope included the installer and router skills, related Framework guidance, simulated sources and replay cases, and their Python tests. Cloud's current changes for PRs 2.5.10 and 2.5.11 are separate. Review used the retained native archives, local Git objects, and the captured independent blind replay.

## Findings

### [P3] Point package users to the startup instructions

- Location. `loomspan-framework/docs/console-setup.md:5`.
- Scenario. A new user selects and verifies the exact Cloud package, then reaches “Start Console” in the Framework setup guide.
- Impact. The source-ownership edit removed the direct handoff to the runtime package instructions. The Framework guide no longer tells a user where to find their platform-specific command.
- Evidence. The base guide linked directly to the runtime package README. Each verified Windows and Linux archive contains its own root README with the packaged executable and pairing startup instructions.
- Fix. Direct the reader to the bundled README after checksum verification. This keeps startup guidance with the identified package.

## Findings Resolved in This Context

Added the package README handoff to Framework's Console setup guide and verified the guide's local links and the packaged startup instructions in both retained snapshot archive formats. The candidate installer instructions and replay inputs did not change.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code and verification evidence | Result |
| --- | --- | --- |
| Independent versions, exact release skill equivalence, no writes on invalid source | The installer selects the Cloud tag from the Console version and validates product, manifest, and resources before host access. The unequal-version Windows archive matches the exact six canonical skill bytes with the recorded beta.11 marker. Replay cases R1, R2, R12, and R13 establish the exact release and packaged lookup and report no writes for incomplete or mismatched sources. | Implemented |
| Immutable Cloud snapshot and pinned Framework validation | The installer freezes the recorded build source to one object and reads VERSION, lock and skill there. Independent Git reads and SHA-256 calculation verified the pinned Framework POM. R14 records one resolve despite the alias change and zero writes with absent provenance, altered POM bytes, or marker mismatch. | Implemented |
| Preserve independent existing ownership and Java target setup | Framework and Sidecar retain their version resolution, and the router does not install skills. Replay R3–R11 matched the independent resolution, authorization, compatibility, and partial-outcome expectations. Java API enablement, HTTPS, the target API key, and the separate Console MCP key remain documented. | Implemented |
| Replace old active examples and fixture paths | Installer, router, Java references, setup and maintainer guidance use the owning Cloud source. Twenty Python checks cover fixture integrity, version ownership, and instruction-only distribution. | Implemented |

## Active Project Guardrails

The design lens records no active guardrails. The change affects skill selection and documentation, with no Java API or browser, REST, or MCP behavior change. It preserves the host's scope and consent rules and distinguishes version provenance from runtime compatibility. No remote fetch, installation, synchronization, or publication occurred.

## Open Questions and Assumptions

The replay supplies simulated host outcomes. It is independent of the actual native package byte comparisons. The unequal-version artifact uses the previously verified local Cloud beta.11 sample against the unchanged Framework beta.10-SNAPSHOT POM, with no published release claim.

## Verification Results

- PASS — In Framework, `python scripts/loomspan_version.py check`, `python -m unittest discover scripts/tests -v`, and `git diff --check`. Twenty root Python checks passed.
- PASS — In Framework, `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan`, with the same command for `loomspan-docs` and `loomspan-install` using the retained offline cache and validator environment.
- PASS — Read the independent blind report alongside the fourteen rubric groups and current candidate. All 34 scenario headings matched the scenario sequence. Independent Python SHA-256 checks reproduced all 52 receipts in the scratch inputs, including 26 exact and 26 newline-normalized comparisons to the current Framework checkout. All negative source cases barred simulated host writes.
- PASS — Independent Python archive and Git-object comparison checked each archive against its sidecar, the exact six skill files against Cloud source, and the Framework POM against its Cloud lock. Snapshot Windows SHA-256 `c20dc78feb793adb6a69d884f5424bce00bc79018ebfb8876fe465278b530a4e`, snapshot Linux `ef3c04ce78eb199409290da02fa53d47d60be3de0199a3bf01ab5b676a946f0e`, and beta.11 Windows `97cf0c12d6a9a20ecc51381f62cdd2be7666408e19c3325f31a9821c549ff9a4` matched. The comparison built expected beta.11 skill bytes from the Cloud Git object with the deployment's marker substitution.
- PASS — After the guide repair, independent local-link and fragment checks on Framework's Console setup guide found no broken paths. The retained Windows ZIP and Linux tarball each contain a root README with the startup command. `git -C ../loomspan-framework diff --check` and `git diff --check` passed.

## Residual Risks and Optional Developer Checks

Live host installation and hosted exact-source acquisition were outside local verification. PR 2.5.19 owns the published path. A host that can install and read back independently may check project-local markers during that rehearsal.

## Disposition

`fixes-applied`. Both acceptance criteria have local evidence. The setup guide changed in this context and requires a fresh review.

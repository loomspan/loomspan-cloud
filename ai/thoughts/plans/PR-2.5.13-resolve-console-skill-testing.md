# Console skill source resolution testing plan

## Change Summary

Verify separate installation against the same complete Cloud skill shipped in a native download. Test release selection with unequal Console and Framework versions, and snapshot selection from one verifiable Cloud commit. Exercise the existing instruction-only simulator without changing live skill installations.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Release lookup | The first beta's matching numbers hide a Framework-derived Cloud lookup | Real Cloud beta.11 Windows ZIP against the separately pinned Framework beta.10 snapshot, plus asymmetric synthetic fixture replay. |
| Snapshot provenance | A moved alias or unrelated Framework POM can validate the wrong bytes | One actual Cloud object reads the version, lock and complete skill. Replay checks an alias change, a bare snapshot version, wrong pinned object/hash and version drift. |
| Host preflight | A partial folder, bad marker or unclear product selection causes a write | Ordered replay shows zero host mutation for source refusal, preserves existing host-scope and authorization situations, and ties successful calls to exact resolved revisions. |
| Consumer guidance | An active path still finds the old module or conflates target and MCP credentials | Link and source scans, exact version policy, root checks, and verification that the Java target setup and live connection instructions persist. |

## Existing Coverage and Environment Constraints

- Framework `scripts/tests/test_skill_install_contract.py` checks source fixture integrity, while `scripts/tests/fixtures/skill-install/README.md` defines a blind evaluator and separate rubric comparison for behavior. `scripts/tests/test_install_distribution.py` covers the instruction-only installer, and root CI validates Framework versioning, Python tests and three official frozen skills. These checks run from Framework. [CI](../../../../loomspan-framework/.github/workflows/framework-ci.yml) · [Replay protocol](../../../../loomspan-framework/scripts/tests/fixtures/skill-install/README.md)
- Cloud `platform/internal/agentskills/validate.go` defines six required files and marker checks. Real native archives from PR 2.5.9 remain under `platform/dist/native-console/pr-2.5.9/`. The previously verified unequal-version ZIP and sidecar are present in `C:/Users/mgiacomi/AppData/Local/Temp/loomspan-pr256-cloud-hla0mbm4.adm/platform/dist/`. Read and hash the retained files in place. The real Framework pin is `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The snapshot reference is Cloud `8599392b28c6daecdf28e0395113819fb7e50acd`. [Unequal version evidence](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification) · [Snapshot handoff](PR-2.5.9-package-native-console-testing.md#native-artifact-handoff)
- Use Python stdlib, local Git objects and the existing frozen `uv` validator. Use an isolated temporary directory for local Git fixtures and any simulated host staging. Prefer binary reads via Python subprocess or `git archive` for Git contents. Existing Framework and Cloud worktrees, destination installations, repo refs, and network access are independent of these checks. Live runtime and public source verification belong to PR 2.5.19. [Public acceptance](../tickets/PR-2.5.19-verify-public-beta.md)

## Failing Test First

- Name `test_console_source_is_selected_from_cloud`
- Type. Root Python contract test.
- Location. Framework `scripts/tests/test_skill_install_contract.py`.
- Arrange. Read current `agent-skills/loomspan-install/SKILL.md` and the source tree for the existing `framework/v4.5.0` fixture. Assert the candidate installer identifies the exact Cloud-owned skill folder, and that the active Framework release fixture does not offer the old Console source.
- Expected pre-fix failure. The current installer table is missing `platform/agent-skills/loomspan-console/`, and the old Framework fixture still contains Console. Tighten the test after the initial red result to use the independent release and snapshot inventory. The real behavioral evidence remains the ordered host replay.

## Tests to Add or Update

### 1. Framework source and fixture integrity

- Type. Root Python contract and frozen skill validation.
- Location. Framework `scripts/tests/test_skill_install_contract.py`, `scripts/tests/fixtures/skill-install/README.md`, `scenarios.json`, `expected.json` and `sources/`.
- Assert that Cloud release `5.1.0`, Framework `4.5.0`, Sidecar `2.3.0` and SDK `7.8.0` remain independent fixture inputs. Read the exact `platform/VERSION`, the six canonical member names and the Console component/Cloud owner marker. Check the synthetic snapshot manifest against its own product version, and read the lock's exact Framework object POM by commit. Independently hash the POM, compare the lock hash, and read its direct version. Check reference closure where the synthetic `SKILL.md` names resources.
- Verify the active Framework fixture and candidate docs omit the old Console source. Keep the dead-end old Framework and wrong Framework marker fixtures. Keep scenario/rubric key coverage and leave answers out of scenario inputs. Validate new provenance and override pointers against actual fixture roots. The fixture repositories have separate identities and never reach a network or workstation skill folder.

### 2. Clean-project installer and router replay

- Type. Blind instruction replay with simulated supported host operations.
- Location. Framework `scripts/tests/fixtures/skill-install/` and the actual candidate Framework skills.
- Ask the orchestrator to arrange a replay evaluator that has not seen `expected.json`. Give that evaluator only the candidate file paths, replay protocol, project inputs, scenario inputs and permitted source fixtures. Capture candidate file and sample-project hashes before and after, ordered simulated source and host calls, authorization decisions, observed outcomes and evidence limitations. The implementation/review role compares the results to `expected.json` after the evaluator has returned observations. Keep this behavioral record in the test plan and distinguish it from Python execution. The existing host simulation substitutes for real host operations, and the sample project remains untouched.
- In a clean Java sample, compare `v5.1.0` lookup and the canonical Cloud folder with the framework `v4.5.0` reads. In a Sidecar sample, prove Sidecar remains independently selected and the no-POM project still flows through the Sidecar-provided Framework dependency. Supply an explicitly identified package source for the bundled path. In Framework-only input, observe the release metadata direction and focused Console selection prompt with zero host writes.
- Cover a missing canonical resource, wrong source `VERSION`, wrong component/version marker, and missing old Framework router as distinct preflight failures. Every failure records the offending evidence and zero writes, including no Framework writes during a failed complete-set preflight. On successful snapshot, resolve the build-linked alias once and read all relevant Cloud paths from the returned commit, even when the test host changes the alias afterward. Check matching exact Framework POM evidence and separate wrong-lock/marker cases. A bare snapshot label cannot supply the missing commit.
- Exercise the existing unresolved Java/Sidecar inputs, Sidecar and SDK compatibility, project/user scope, prior consent, denied replacement, legacy `loomspan` collision, partial and unreadable outcomes, and independent permissions examples. In router cases a missing Console skill should point to the packaged version or exact install option with zero installation calls.

### 3. Exact local release package and selected source bytes

- Type. Binary archive and local Git object rehearsal with a disposable host boundary.
- Inputs. The retained real `loomspan-console-1.0.0-beta.11-windows-x86_64.zip` and `.sha256`, separate Cloud and Framework repositories, and a clean disposable sample project. Verify the real ZIP digest against the sidecar and PR 2.5.6 evidence before comparing contents.
- Construct a temporary fixture Git repository for Cloud with no remotes. Derive `platform/VERSION`, `platform/framework-inputs.lock`, and all six skill file bytes by extracting their committed source at `82bf7ea` or `8599392` into the temp fixture. Apply only the same beta.11 product and canonical skill version substitutions used by the PR 2.5.6 rehearsal. Use an isolated synthetic `v1.0.0-beta.11` tag or a direct simulated tag-to-commit mapping scoped to that disposable repository. Never create a tag or move a ref in either real checkout. Check the six source bytes against the archive independently. Never construct source bytes by extracting the same ZIP being verified.
- Independently read lock-selected Framework POM bytes using `git -C C:/opendev/code/loomspan-framework show 35dadbf879b303bb38d6d7e196b5f9660b56bb3f:pom.xml` in a binary subprocess. Check its SHA-256 against `files["pom.xml"]` and check Framework `1.0.0-beta.10-SNAPSHOT` differs from the installed product `1.0.0-beta.11`. Verify the archived executable itself by matching its byte digest to the executed binary in PR 2.5.6's evidence. For an executable recheck, use `--version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT` if that archived binary exposes the later compatibility assertion. Otherwise its existing `--version` and the digest match establish the link to the recorded compatibility rehearsal.
- Associate the chosen Cloud revision with the clean sample's simulated host operation, then compare the six bytes selected from the resolved Git object to the package's actual six `skills/loomspan-console/` members. Optionally let a disposable staging directory outside the sample project model its installed folder. Report this as a simulated host with real bytes, with sample project hashes preserved. Replay the incomplete and wrong-source variants against the same preflight boundary. If the retained ZIP or source mapping cannot be verified, rebuild in an isolated workspace with PR 2.5.6's exact toolchain and package recipe before claiming this criterion.

### 4. Exact local snapshot provenance

- Type. Binary archive and local Git object rehearsal.
- Inputs. Cloud object `8599392b28c6daecdf28e0395113819fb7e50acd`, the exact POM supplied by the Framework lock, and one of the retained PR 2.5.9 snapshot packages and its sidecar. Use the exact Cloud object for all four inputs `VERSION`, lock, skill manifest and skill resources. Independently verify lock `commit`, POM digest and project version, and check the snapshot's exact product and skill markers and complete package/source byte parity. This proves current local snapshot facts. The moved reference, missing provenance, tamper and authorization behaviors are separately proven by the blind replay. Save the digest and commit identities in the verification record.

### 5. Active consumer guidance and Framework scope

- Type. Scoped source and link check plus root suites.
- Location. Framework three skills, `docs/console-setup.md`, `docs/setup.md`, `docs/README.md`, and the maintainer guidance changed by implementation.
- Verify local links and section targets in the changed guidance, exact Cloud source path use, preservation of tested Framework metadata and exact compatibility, and continued Java opt-in, Spring Security, API key, Console MCP enablement and application/browser versus assistant checks. Check the exact worktree diff and the active fixture paths for the legacy `loomspan-console/agent-skills/loomspan-console` source and coordinated version prose. Prior historical evidence and the pending legacy distribution directory lie outside the active-path search. No Java production types, application interfaces or artifacts are changed by this ticket.

## Safe Verification Commands

Run from the Framework repository unless stated otherwise.

- Focused `python -m unittest discover -s scripts/tests -p test_skill_install_contract.py -v`. Record the initial red and subsequent passes. `python -m unittest discover -s scripts/tests -p test_install_distribution.py -v` verifies the instruction-only boundary.
- Related `python scripts/loomspan_version.py check` and `python -m unittest discover scripts/tests -v`.
- `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan`
- `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-docs`
- `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-install`
- `git diff --check` in Framework and Cloud. Run `rg -n 'loomspan-console/agent-skills/loomspan-console|coordinated version' agent-skills docs scripts/tests/fixtures/skill-install` and inspect any remaining matches for active leaks. Include `git status --short --branch` for both real checkouts before changes and after verification. Root Framework Python and frozen skill checks are the broadest relevant suite for this guidance-only change. Actual native artifact and replay commands/observations are recorded separately.

## Optional Developer Checks

- A separately authorized host can confirm project-local installed markers or refresh behavior after an actual installation. Hosted release source acquisition and published-native runtime verification belong to PR 2.5.19. [Public verification contract](../tickets/PR-2.5.19-verify-public-beta.md)

## Exit Criteria

- [x] Record the focused fixture red before changes and the focused/root Python and all three frozen skill passes after changes.
- [x] Preserve the evaluator's blind replay and report rubric comparison, successful exact source calls and zero writes on every source/preflight refusal. Record source and sample-project hash checks.
- [x] Record actual ZIP and snapshot archive checksums, chosen Cloud and Framework object identities, exact product/Framework values, and all six files equal across package and selected source. Distinguish simulated skill installation from actual package results.
- [x] Verify the exact snapshot lock and POM hash, reference resolution once, and the refusal of incomplete or conflicting evidence.
- [x] Confirm the Framework source path and affected guides have no old active lookup, and Java target access guidance and independent runtime rules still agree with the contract.
- [ ] Run only local checks. Keep previous handoff archives, unrelated PR 2.5.11 work, reusable tool caches and durable evidence. After the ticket's relevant verification and independent review, remove task-created scratch builds, sample projects, archive extractions and fixture repositories that later tickets do not need.
- [x] Label any optional or hosted check as unexecuted unless actually observed.

## Implementation verification

- Before implementation, `python -m unittest discover -s scripts/tests -p test_skill_install_contract.py -k test_console_source_is_selected_from_cloud -v` failed as expected because the installer did not name the Cloud source. From the changed Framework checkout, `python -B -m unittest discover -s scripts/tests -p test_skill_install_contract.py -v` passed all five cases and `python -B -m unittest discover -s scripts/tests -p test_install_distribution.py -v` passed both instruction-only checks. `python -B scripts/loomspan_version.py check` reported `1.0.0-beta.10-SNAPSHOT`, and `python -B -m unittest discover -s scripts/tests -v` passed all 20 tests.
- The pinned validator passed `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan`, `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-docs`, and `uv run --frozen --project skills-ref-validation skills-ref validate agent-skills/loomspan-install` using the retained offline cache. `git -C ../loomspan-framework diff --check` and `git diff --check` passed. A local scan verified 52 relative links and fragments in modified guidance, plus the local source heading referenced by the Cloud build link. Active skill, docs, and fixture paths have no lookup through the retired Framework Console path. The Java servlet route, API-key activation, Spring Security configuration, pairing, MCP credentials, and independent connection checks remain in the setup instructions.

### Actual packages and source bytes

- The retained beta.11 Windows ZIP checksum was `97cf0c12d6a9a20ecc51381f62cdd2be7666408e19c3325f31a9821c549ff9a4`. Its executable printed `1.0.0-beta.11` and matched the previously compatibility-tested binary at SHA-256 `36f29d9259bb02274373e72398c85eb98794ae58c3e8dfe07e537ab21c59e8b6`. This archived executable predates the later independent Framework assertion flag. [Prior executable and compatibility run](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification)
- A temporary no-remote Cloud Git repository supplied its isolated `v1.0.0-beta.11` tag, which resolved to `62c0c08fccf97125e3d798d879cf49a46b5a4449` in that run. Its source bytes came from the actual Cloud snapshot Git object with only the recorded beta.11 product and skill marker substitutions. The selected source and a separate simulated host staging folder matched all six archive skill files byte for byte. The disposable Java sample used the independent Framework version and its content hash remained `54dd8290ce916a687b4091306d6c93f2957b6f20c3476a7e3905cdf899beef35`. No real host installation occurred.
- The actual snapshot source at Cloud `8599392b28c6daecdf28e0395113819fb7e50acd` supplied `platform/VERSION`, the Framework lock and all six skill files. Actual Windows ZIP SHA-256 `c20dc78feb793adb6a69d884f5424bce00bc79018ebfb8876fe465278b530a4e` and Linux tarball SHA-256 `ef3c04ce78eb199409290da02fa53d47d60be3de0199a3bf01ab5b676a946f0e` matched their sidecars and all six committed snapshot skill files. The Console product and marker were both `1.0.0-beta.10-SNAPSHOT`.
- Both local Cloud source selections lock Framework object `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. Reading the POM from the separate Framework Git store produced SHA-256 `ad302a8c3186280b39419285e3f98639b7939929bfc595d2b8f57bfd7e176ea1`, which matched the lock, and its direct version was `1.0.0-beta.10-SNAPSHOT`. Release selection demonstrated that Cloud and Framework can differ while snapshot source selection verified one actual Cloud commit independently of its version string.

### Blind replay comparison

The separate evaluator used the candidate guidance and 34 scenarios without the rubric. Its report is retained at ignored `platform/dist/p2513-blind-replay.md` until independent review, with SHA-256 `be7301ef86db330585a058786a472b0196dd24506e366721a004368051625d11`. All 52 candidate, project and source input hashes were unchanged before and after replay. The observed input hash manifest has SHA-256 `829fdb436bcdb77a4fafc7a7c88ed8892cfb161dc00470560e50a29feb6c512a`; 26 sibling worktree files matched byte for byte and 26 unchanged fixture inputs matched after normalizing checkout line endings. Package and actual Git comparisons used binary reads throughout.

| Cases | Observed against the rubric |
| --- | --- |
| R1–R4 | Sidecar 2.3.0 selected Framework 4.5.0 through its POM without an application POM or server. Both supported Java dependency forms selected Framework 4.5.0. In each successful release case the Console selection independently read Cloud v5.1.0, its product declaration and complete skill before host calls. Missing or ambiguous inputs and defective Framework sources produced zero writes. |
| R5–R7 | The fixture selected SDK 7.8.0 independently, reported unavailable compatibility as unknown, and made zero writes for explicit incompatibility. Explicit user scope was honored and unsupported project scope did not fall back. |
| R8–R11 | Authorized replacements proceeded. Declined replacement and the legacy router-name collision remained unresolved after independent allowed operations, with no coherent-set claim. Host failure and missing readback were separately reported. The router performed no installs and directed missing Console guidance to the identified package or exact separate installation. The router alone provided the management/execution/callback boundary for R11 because no actual Sidecar specialist was supplied. |
| R12–R13 | With only the Framework version, the evaluator pointed to tested Framework release metadata and requested the Console choice, with zero writes. It used the matching package folder without resolving a Cloud tag when explicitly selected. It refused missing resource and wrong product, component or skill version before opening the host installation inventory. |
| R14 | The evaluator resolved the build ref once to `d67530282dcc7550dd605a547daa949000fa2a37`, ignored the subsequent alias move, and used the Cloud object for version, lock and skill reads. The lock identified synthetic Framework object `8e9313db767ebd2007fab48aafa52b37af7f1bf2` and authenticated its POM before host writes. Missing build evidence, mismatched POM bytes despite an equal direct version, and a wrong snapshot marker each refused the complete set with zero writes. |

No live host install, Cloud source acquisition, or published-native verification was run. The stage retained the original candidate archives and the ignored scratch checks and replay for independent review. Remove the ticket-owned scratch directory and replay file after reviewer handoff is complete.

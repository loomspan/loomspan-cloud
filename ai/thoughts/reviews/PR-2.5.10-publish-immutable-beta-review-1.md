# PR 2.5.10 Code Review — Cycle 1

## Scope and Repository State

Reviewed the staged, unstaged, and untracked publisher work against `8599392`, including the candidate verifier, GitHub and registry adapters, workflow, exact Framework fetch script, tests, and release docs. The later PR 2.5.13 commit and concurrent PR 2.5.11 files are outside this review. Verification used an isolated copy of the baseline with only PR 2.5.10 files overlaid for the full Windows suite and retained archives. The Linux shell checks used the shared checkout and touched only fixture state.

## Findings

### [P1] Use the verified annotated tag for the existing prerelease target

- Location: `platform/internal/buildtool/release_publisher.go:305`
- Scenario: A partial release already has the correct version tag, receipt-marked draft, and approved bytes. The Releases API reports a default-branch `target_commitish` hint while the Git refs API confirms the exact approved tag object and commit.
- Impact: The publisher refuses the draft before any writes, so a retry cannot fill missing uploads. GitHub defines the Releases API field as a tag-creation hint and ignores it for an existing tag. [GitHub Releases API](https://docs.github.com/en/rest/releases/releases#create-a-release)
- Evidence: `TestReleasePublisherUsesAnnotatedTargetForAnExistingTag` failed with `existing release v1.0.0-beta.11 disagrees with the approved immutable prerelease` before the fix.
- Fix: Use the protected annotation and direct commit as the authority for the existing version tag. Keep the staging draft's exact commit requirement because its placeholder tag has no approved version ref. Continue checking the actual release ID, tag, title, full receipt-marked body, prerelease status, asset identity, and immutable publication.

### [P2] Reject an unrelated executable in an otherwise matching native archive

- Location: `platform/internal/buildtool/release_candidate.go:450`
- Scenario: A directory has exact archive names, matching sidecars and canonical skill files. Its Linux archive carries a different Go program built for Linux amd64.
- Impact: Candidate preparation accepts the package and can bind unusable executable bytes to the protected release. GOOS and GOARCH establish the target architecture but cannot identify the Console command.
- Evidence: `TestReleaseCandidateRejectsUnrelatedConsoleExecutable` supplied complete archives and passed candidate approval before the fix, giving the regression a `wrong executable result: <nil>` failure.
- Fix: Require the Go build information's command path to identify `cmd/loomspan-console`. Keep native runtime verification as the proof of startup, exact linked product and compatibility versions, and the Mac package checks.

## Findings Resolved in This Context

Both findings were fixed and covered by the full buildtool suite. The exact retry fixture resumes the existing draft and confirms a read-only retry after publication. The archive fixture now uses the canonical command path for its synthetic binaries and rejects an unrelated executable before writing a candidate receipt. Review after the fixes found no remaining actionable issue in the approved local scope.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Independent Cloud and Framework versions and both installer references | `readCandidateSource`, `inspectCandidateFiles`, `verifyCandidateInstaller`, and generated release notes | Full synthetic unequal-version candidate, exact lock, and checksums and references from retained real installer archives | Implemented |
| Partial retry preserves exact assets and workload identities | `cloudPublisher.promote`, immutable tag confirmation, whole-inventory preflight, exact digest checks, and protected-ref workflow concurrency | Interrupted, ambiguous, concurrent, conflicting, and read-only retry fixtures, including the new metadata regression | Implemented locally |
| Exact Framework acquisition | `.github/scripts/materialize-framework-inputs.sh` fetches the full lock SHA with shallow local transport and validates POM and corpora | Ubuntu fixture requested the untagged ancestor rather than the branch tip and checked failed fetch preservation | Implemented |
| Anonymous workload distribution | OCI transport preserves digests, the adapter probes exact version and digest references and both platform manifests without credentials, and the workflow gates public release on those probes | Local adapter tests and verification of both retained OCI streams. Step 4 records the exact-byte loopback Skopeo promotion. | Implemented locally |
| Genuine six-archive rehearsal | Candidate receipt authenticates all staged archives, two OCI streams, and combined checksums | Actual Windows and Linux Console archives and both installer bundles matched the retained inputs. Genuine Mac bytes and native evidence remain future work. | Developer-approved deferral before PR 2.5.17 receipt approval |

## Active Project Guardrails

- The design lens records no additional guardrails. This work affects release distribution. Existing application browser, REST, and MCP authorization remains outside the publisher boundary.
- Scoped publication checks used local fixtures and real retained files. No repository sync, hosted job, public tag, registry write, or public release was performed by this review.

## Open Questions and Assumptions

- The authorized release window provides protected version tags, immutable releases, the confirmed staging draft and package permissions and visibility. The local review verified the workflow and called only local adapters. [Public verification contract](../tickets/PR-2.5.19-verify-public-beta.md)

## Verification Results

- FAIL before fix — `go -C platform test ./internal/buildtool -run '^TestReleasePublisherUsesAnnotatedTargetForAnExistingTag$' -count=1 -timeout=10m` — reproduced refusal of a matching draft based on the tag-creation hint.
- FAIL before fix — `go -C platform test ./internal/buildtool -run '^TestReleaseCandidateRejectsUnrelatedConsoleExecutable$' -count=1 -timeout=10m` — reproduced approval of a same-platform unrelated binary.
- PASS after fixes — `go -C $module run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` and `go -C $module test ./internal/buildtool -count=1 -timeout=20m` in the isolated baseline-plus-ticket checkout. Verified the exact Framework object `35dadbf879b303bb38d6d7e196b5f9660b56bb3f` and its 233 files. Set the three `LOOMSPAN_TEST_RELEASE_*_DIR` inputs to the retained PR 2.5.9 native archives, PR 2.5.8 review-1 installers and PR 2.5.7 OCI handoff. The suite included both regressions, real retained file inspection, loopback adapter tests, and workflow declarations.
- PASS — Ubuntu WSL2 with the pinned local Linux toolchain, `go -C /mnt/c/opendev/code/loomspan-cloud/platform test ./internal/buildtool -run '^(TestHostedFrameworkFetchUsesExactUnpublishedObject|TestConsoleWorkflowsRequireCompleteNativeVerification)$' -count=1 -timeout=10m -v` with `GOPROXY=off`. The shell fetched `3cd2fa81b941bf1cc652febe99025f80ce48daa2` while the fixture branch tip was `f3057e731539a8b6731bc053af12bda81e9fc04e`. The checksum step accepted all exact files and rejected missing, duplicate, modified, and misnamed inputs.
- PASS — `git diff --check` and `gofmt -l` on the four edited Go files.
- NOT RUN — Genuine six-archive rehearsal and hosted public checks. The developer deferred the genuine rehearsal until native macOS artifacts exist and before final candidate approval. PR 2.5.19 owns authorized public verification.

## Residual Risks and Optional Developer Checks

Keep the native smoke results and genuine bytes from one candidate, including the actual Mac signing observations, for the required final rehearsal. [Developer-approved deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)

The current reviewed registry behavior was verified through local HTTP fixtures and retained OCI stream inspection. Step 4 also completed the real local Skopeo promotion. Actual GitHub and GHCR behavior belongs to the authorized release checks. [Local promotion evidence](../plans/PR-2.5.10-publish-immutable-beta-testing.md#observed-local-rehearsal)

## Disposition

`fixes-applied`. Run a fresh independent review of the corrected scope before committing.

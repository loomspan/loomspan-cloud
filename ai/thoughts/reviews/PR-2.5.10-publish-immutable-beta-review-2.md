# PR 2.5.10 Code Review — Cycle 2

## Scope and Repository State

Reviewed the publisher against Cloud `8599392` with `HEAD` at `a0c74db`. Scope included the unstaged Cloud workflow, local Framework acquisition script, buildtool entry points, publisher and candidate code, untracked adapters and fixtures, release guidance and ticket evidence. The index had no staged changes. Unrelated PR 2.5.11 changes to the engine, K3s runbook, manifests and runtime tests stayed outside the verification snapshot and were preserved. No external publication or source synchronization ran.

## Findings

### [P2] Reject an unrelated executable in an otherwise valid installer archive

- Location. `platform/internal/buildtool/installer_bundles.go:269`, reached from `platform/internal/buildtool/release_candidate.go:414`.
- Scenario. A complete installer archive contains the expected runbooks and image-reference JSON, while its executable is an unrelated Linux amd64 Go program containing the two approved reference strings.
- Impact. Candidate verification accepted an archive that could not operate a cluster. The approved receipt could permanently bind that file to the version.
- Evidence. `TestReleaseCandidateRejectsUnrelatedInstallerExecutable` built a normal baseline amd64 Go program that prints the two actual fixture references and put it under `loomspan-installer` in the complete fixture archive. The pre-fix verifier returned `nil` because it checked the ELF target, Go build settings and string presence only.
- Fix. The shared installer executable check now also requires the `loomspan-installer` Go command path, using the same BuildInfo already read for platform checks. Both the normal installer packager and candidate preparation share it.

## Findings Resolved in This Context

The replacement-executable fixture now fails candidate validation at the command path check and the genuine retained installer archives still pass. The candidate fixture also writes the synthetic skill into its final scratch path directly. That removed an unnecessary cross-directory rename which failed under the Windows sandbox. Re-review found no other actionable defect from the change.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Unequal Cloud and Framework versions, mismatched metadata refusal and common image references | `release_candidate.go` checks exact Cloud source and locked Framework independently, builds one receipt and compares both bundle payloads to the canonical indexes | Full candidate fixture suite, both retained installer builds and both retained native archives | Implemented for local scope |
| Exact retry under partial failure, changed bytes and overlapping approval | `release_publisher.go` preflights both destinations, checks live annotated approval, and reconciles the bound draft and remote byte identities | Publisher, GitHub and workflow fixtures passed, including lost responses, preflight conflict, overlap and complete matching retry | Implemented for local scope |
| Exact unsynced Framework acquisition | `.github/scripts/materialize-framework-inputs.sh` uses the full lock SHA and the same shallow no-tags fetch for the local rehearsal | Actual Bash invocation in WSL2 chose untagged fixture commit `0f6d4490e4cb2a451f1fd6978af83c2eb2504853` instead of branch tip `765a2db846865b7f0640aa8d8a18568236c61291` | Implemented |
| Canonical workload references and anonymous publication gating | Registry adapter probes fixed image tags and index digests, and publisher requires anonymous reads before final publication | Retained OCI closure and exact default comparisons passed. Loopback registry adapter and anonymous-denial fixture tests passed in the package. Step 4 records the separate real loopback OCI promotion | Implemented for local scope |
| Complete six real archives for one candidate | Manual workflow retains verified native files and the release candidate verifies the staged exact bytes | Actual local checks cover the Windows, Linux and two installer archives. Native Mac archive inputs and complete real rehearsal remain pending | Developer-approved deferral before PR 2.5.17 receipt approval |

## Active Project Guardrails

- The design lens records no active guards. The release administration flow makes no application browser, REST or MCP scope changes. The existing exact Framework pin and compatibility checks remain in place.
- Reviewed token access in the guarded publish job, canonical registry audience, Skopeo auth-file lifetime, and credential-free release-asset redirects. Test data and runbook checks stay in local or fixture boundaries. No compatibility shims were added.

## Open Questions and Assumptions

- PR 2.5.19 must authorize and observe the provider-side tag restrictions, protected release environment, immutable release setting, and GHCR package visibility. The OCI tag-write API has no portable conditional-create operation. The production design relies on serializing the designated publisher and reserving version-tag writes to it.

## Verification Results

- FAIL as expected before correction, then PASS — `go -C platform test ./internal/buildtool -run '^TestReleaseCandidateRejectsUnrelatedInstallerExecutable$' -count=1` and the corrected isolated-source regression. The old verifier accepted the fixture archive. The corrected verifier rejected its command path.
- PASS — `go -C ISOLATED_PLATFORM run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` materialized all 233 inputs from the exact `35dadbf879b303bb38d6d7e196b5f9660b56bb3f` object.
- PASS — `go -C ISOLATED_PLATFORM test ./internal/buildtool -run '^(TestReleaseCandidateRejectsUnrelatedInstallerExecutable|TestReleaseCandidateRetainedFiles)$' -count=1 -timeout=10m -v` and `go -C ISOLATED_PLATFORM test ./internal/buildtool -count=1 -timeout=20m`. The retained-file environment pointed to `platform/dist/native-console/pr-2.5.9`, `platform/dist/installer-bundles/pr-2.5.8-review-1` and `platform/dist/workload-images/pr-2.5.7`. The first default-sandbox suite failed on a fixture directory rename. The final suite used ordinary Windows filesystem access and passed.
- PASS — `go -C /mnt/c/opendev/code/loomspan-cloud/platform test ./internal/buildtool -run '^(TestHostedFrameworkFetchUsesExactUnpublishedObject|TestConsoleWorkflowsRequireCompleteNativeVerification|TestConsoleWorkflowsPublishOnlyApprovedTags)$' -count=1 -timeout=15m -v` in Ubuntu WSL2 from the Git checkout. The tar-only source snapshot lacked Git metadata for the nested fixture and was replaced by the actual checkout for this check.
- PASS — `gofmt -d platform/internal/buildtool/installer_bundles.go platform/internal/buildtool/release_candidate_test.go` and scoped `git diff --check`.
- NOT RUN — A second real Skopeo promotion in this cycle. The local adapter tests, retained OCI archive checks and existing Step 4 real loopback rehearsal cover the unchanged OCI path. No genuine macOS archive build or full real six-archive rehearsal ran under the documented deferral.

## Residual Risks and Optional Developer Checks

- Carry both genuine native Mac archives into the full same-candidate rehearsal required before PR 2.5.17 receipt approval. PR 2.5.19 owns public writes, hosted Framework acquisition and anonymous consumer pulls.
- Removed the review-owned isolated Windows source after verification. Retained package, installer and OCI handoffs stayed in place.

## Disposition

`fixes-applied`. The corrected candidate and publisher scope passed local verification. Run a fresh independent review of the current changes before committing.

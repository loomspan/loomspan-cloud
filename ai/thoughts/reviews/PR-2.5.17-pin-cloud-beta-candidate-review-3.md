# PR 2.5.17 Code Review — Cycle 3

## Scope and Repository State

Reviewed the local release handoff, the exact Cloud source at `980a1593f9f763367f57fd16318ad20de40d6404`, and evidence for Framework pin `a46d1f65a5f4d0f5683fd444845e18db976a7927`. The source branch and isolated verification checkout resolve to the same commit. The verification checkout was clean. The shared working tree has ticket, plan and review updates outside the source commit, including the separate PR 2.5.18 handoff.

The flat release input directory has exactly twelve files. They are hard links to the four local downloads and their checksum sidecars, the two OCI archives and the two receipts. The testing plan names the final input directory and identifies the older rehearsal by its separate Git revision and evidence paths. The candidate command requires a clean checkout and complete input set before writing approval output. The manual workflow runs both macOS smoke checks and uploads the resulting files and sidecars. The testing plan requires separate signing and stapling observations on those same bytes on native macOS arm64.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Implementation evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Exact Cloud source and Framework input lock | Clean checkout at the Cloud source commit and tracked lock | Recomputed all 233 locked hashes from raw Framework Git objects and checked the receipt pin | Implemented |
| Local archive and OCI handoff | Four release downloads and sidecars, two OCI archives, workload and wrapper receipts | Verified all twelve hard-link identities, four checksum sidecars, clean Go revision and architecture for four installed binaries, and both OCI archive, index, child manifest and config digests | Implemented |
| Pinned target and signed application diagnostics | Existing standalone browser scenarios and signed Full Cloud integration | Matched the Windows archive executable to the recorded browser-tested binary. Retained evidence records the known run, incompatible target rejection, and scoped Manager and Caller outcomes. | Implemented locally |
| Native macOS and complete candidate | Manual workflow with native smoke, separate signing observations, and existing candidate verifier | Confirmed the current workflow runs both package smokes and that `release-candidate prepare` stops at the missing macOS files without issuing a receipt. | Deferred release gate |
| PR 2.5.18 handoff | Installer checksum, OCI identities and documented acceptance boundary | The local files and index identities match the exact-source handoff. Final acceptance awaits the six-archive receipt. | Partial |

## Active Project Guardrails

No active design-lens guardrails are recorded. The handoff preserves the independent Cloud and Framework identities and the requirement to bind the receipt to the clean release-source commit.

## Open Questions and Assumptions

The Windows and WSL environment does not provide native macOS arm64 signing tools or a native Arm64 test host. After sync, the manual verification run must use the recorded Cloud revision and a reachable Framework pin.

## Verification Results

- PASS — `git diff --check` and clean `git status --porcelain=v1 --untracked-files=all` in the exact verification checkout.
- PASS — `git --no-replace-objects cat-file --batch` with independent SHA-256 comparison checked all 233 Framework input blobs.
- PASS — Inline `python -` read-only checks verified hard-link identity and four archive sidecars, Windows browser payload identity, four installed binary revisions and architectures, both OCI archive/index/manifest/config sets, and matching Framework proof metadata.
- PASS — `go test ./internal/buildtool -run '^TestReleaseCandidateRetainedFiles$' -count=1 -v` in the exact verification checkout, with the three retained-input directory variables pointing at `platform/dist/p2517-final/release-input` in the handoff workspace.
- PASS — `go run ./internal/buildtool release-candidate prepare --input-dir <flat-input> --output <absent-output> --expected-tag v1.0.0-beta.10` returned the missing macOS input error and left the output absent.
- NOT RUN — Hosted Framework acquisition, macOS smoke and signing inspection, and final six-archive `prepare` and `verify`. These remain deferred under the ticket decision.

## Residual Risks and Optional Developer Checks

The final release handoff still depends on the macOS package bytes and observations, the complete verified candidate receipt, and the PR 2.5.18 comparison. No additional optional local check is required for the local handoff.

## Disposition

`clean` for the locally verifiable scope. The deferred acceptance gates remain open.

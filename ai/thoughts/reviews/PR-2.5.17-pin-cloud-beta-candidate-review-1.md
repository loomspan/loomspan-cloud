# PR 2.5.17 Code Review — Cycle 1

## Scope and Repository State

Reviewed the candidate source and test changes over `5b09cab`, including the untracked test helper and the separately recorded ticket, research and plans. The index was empty. Independently compared the 24 source and test files with the clean rehearsal tree `defd8f894f006b63d78b72961a5873404d855124` from scratch revision `ae25d8f9f1deed2e0df7beb23bf886153b3b26fe`. The Framework pin is local commit `a46d1f65a5f4d0f5683fd444845e18db976a7927`.

The production changes set the Cloud, Framework dependency and skill versions and pin the Framework inputs. The fixture changes keep verbatim producer traces separate from traces adapted for test-only compatibility markers. The helper requires an intact first record with exactly one marker and preserves subsequent records byte for byte. The saved-upload mismatch assertions still check the distinct expected and observed versions. Archived replay inputs remain pinned to their original evidence. The release and fixture changes introduce no new route, authorization policy, persistence mechanism, or external operation.

## Findings

No actionable findings in the locally committable scope.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Exact Framework release source and consistent Cloud version | Cloud `VERSION`, wrapper property, skill metadata, Framework lock and current fixture hashes | Recomputed all 233 SHA-256 hashes from raw Git blobs and matched the current evaluation references. Verified the lock against an isolated materialization. | Implemented |
| Exact wrapper and workload identity | Existing image and wrapper proof formats | Read both real OCI archives and their platform descriptors, checked index, manifest and configuration hashes, and recovered the wrapper and nested pinned starter from both engine platform layers. Verified all four retained installer and native archive sidecars. | Rehearsal verified. Actual Cloud commit and native macOS evidence pending. |
| Separate product and compatibility versions and a known run with correct diagnostics access | Existing linker inputs and runtime compatibility paths with the updated pin | Read the retained known-run and mismatch output, and matched the browser-tested Windows executable SHA-256 to the archived executable. Reviewed the successful signed Full Cloud Chromium, Go and Java output. The independent-version rehearsal still covers the unchanged behavior when the two linker values differ. | Implemented and supported by rehearsal evidence |
| Native smoke and signing evidence, exact-commit artifact verification and Arm64 handoff | Existing package builders and release-candidate verification | Retained artifacts and OCI receipts identify rehearsal source. The developer approved moving native macOS verification to the manual GitHub Actions run. The final six-archive receipt and actual-commit identities remain required for PR 2.5.18 final acceptance and public tagging. | Approved deferral |

## Active Project Guardrails

- No active project-specific design lens guardrails. Shared Cloud interface contracts continue to apply to the existing routes and MCP tools exercised by the fixture tests.

## Open Questions and Assumptions

- Linux and Windows rehearsal artifacts with Go VCS provenance identify the scratch commit. The actual Cloud commit needs fresh packaging and verification where that provenance is embedded. Backend digest changes also affect the installer bundle defaults.

## Verification Results

- PASS — `git diff --check` and `git bundle verify platform/dist/p2517/cloud-v2.bundle`.
- PASS — `git ls-tree -rz` and `git cat-file --batch` with independent SHA-256 comparison of the 233 Framework inputs, current evaluation references and retained artifacts. All 24 source and test files matched the scratch tree after Git line-ending normalization.
- PASS — `go -C platform/dist/p2517-review-1/platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework`, followed by the same command's `framework-inputs verify` mode.
- PASS — `go -C platform/dist/p2517-review-1/platform run ./internal/buildtool cloud-version --expected-tag v1.0.0-beta.10` and `go -C platform/dist/p2517-review-1/platform run ./internal/buildtool agent-eval verify-replay --results agent-evals/results/2026-09-05`.
- PASS — Python archive and ZIP byte checks on both OCI archives, all four archive sidecars, the nested starter in each engine platform layer and the Windows browser-tested executable.
- PASS — `go -C platform/dist/p2517-review-1/platform run ./internal/buildtool smoke --expected-version 1.0.0-beta.10 --archive <retained Windows ZIP>` started the extracted Console and exited successfully.
- PASS — `go -C platform/dist/p2517-review-1/platform test -count=1 -timeout=5m ./internal/agenteval ./internal/browserapi ./internal/cloudbackend ./internal/console ./internal/mcpadapter ./internal/savedupload` passed all six affected packages.
- PASS — The dependency, frontend typecheck, 691 frontend tests and asset generation phases of `go -C platform/dist/p2517-review-1/platform run ./internal/buildtool verify --expected-version 1.0.0-beta.10` completed using the pinned toolchain and an offline cache. The first offline cache lacked a package and the host offline cache recovered that run. Stopped the duplicate full Go phase in the unchanged Windows K3s suite. The retained canonical rehearsal already ran that suite successfully in 640.5 seconds on the matching tree.
- PASS — `go -C platform/dist/p2517-review-1/platform test -timeout=10m @packages` with `@packages` set from `go list ./...` excluding the already rehearsed `platform/deploy/k3s` package. The buildtool and trace analysis suites passed with the freshly generated beta.10 assets.
- NOT RUN — Native macOS packaging, archive smoke and signing inspection, exact-commit artifact checks and genuine six-archive `release-candidate prepare` and `verify`. These remain covered by the developer-approved release deferral.

## Residual Risks and Optional Developer Checks

The final release and PR 2.5.18 acceptance depend on the retained gates above. No optional developer check is needed for the source commit. [Developer decision](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md#developer-approved-verification-deferral)

## Disposition

- `clean` for the locally committable source scope, with final candidate acceptance pending.

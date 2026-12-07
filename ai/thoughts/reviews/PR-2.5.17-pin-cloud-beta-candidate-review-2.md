# PR 2.5.17 Code Review — Cycle 2

## Scope and Repository State

Reviewed the exact-commit local release inputs, their provenance and the remaining macOS handoff. Cloud `HEAD` was `980a1593f9f763367f57fd16318ad20de40d6404` with tree `defd8f894f006b63d78b72961a5873404d855124`. No candidate source, workflow, execution-engine or staged changes were present. The proof records remain outside the commit they identify.

## Findings

No actionable findings remain after the documentation fixes below.

## Findings Resolved in This Context

### [P3] Update the active handoff to point to the exact-commit artifacts

The implementation handoff still identified the baseline, marked exact-commit verification and Skopeo promotion as pending, and described the scratch assets as the current comparison set. That could direct a release operator to binaries with the rehearsal revision. The plan now identifies the exact candidate and the completed local checks. The testing plan preserves scratch provenance as historical evidence and identifies the promoted local input paths.

### [P3] Record the separate macOS signing inspection

The handoff combined the manual workflow's artifact collection with observations that it does not emit. The workflow runs the native smoke, which verifies the app signature, and its summary labels the downloads unnotarized. It does not separately display signing identity or the DMG signature and stapling results. The handoff now directs the operator to run the documented inspection on the same archived bytes on macOS arm64 before accepting those observations.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Evidence | Result |
| --- | --- | --- |
| Exact local Cloud and Framework identities | Cloud tree, all 233 Framework Git blob hashes, version proof, and `go version -m` from all six Go executables extracted from the release inputs | Implemented locally |
| Both image indexes, both installer bundles and available native checksums | Both OCI archive and index digests, both child manifest and config digests per image, extracted image payload hashes, nested starter bytes, installer defaults and four archive sidecars | Implemented locally |
| Known standalone run, mismatch refusal and signed Full Cloud diagnostics | Retained browser and signed integration logs. The independently hashed Windows executable matches the recorded browser-tested payload. | Implemented locally |
| Complete final receipt, hosted pin acquisition and observed Mac signing | Clean exact checkout refused candidate preparation on the missing native macOS inputs and issued no receipt. Developer-approved deferral remains in effect. | Safe deferral |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The scope introduced no interface changes. The retained signed Cloud verification confirms Manager diagnostics and Caller denial through the application scope.

## Open Questions and Assumptions

- The native macOS verification must run against a GitHub-reachable candidate ref at the exact Cloud commit. The complete candidate still needs the observed signing report and all six genuine archives.

## Verification Results

- PASS — `git rev-parse HEAD`, `git rev-parse 'HEAD^{tree}'`, and `git diff --check` confirmed the candidate identity and clean source diff.
- PASS — An inline `python -` verifier independently checked the 233 Framework Git blobs, all 12 hard-linked input files, both packaged copies of the runtime skill, four sidecars, six Go binary identities, OCI payloads and nested Framework starter bytes.
- PASS — `go -C <exact-checkout>/platform test ./internal/buildtool -run '^TestReleaseCandidateRetainedFiles$' -count=1 -v` passed for all four real local archives.
- PASS — `go -C <exact-checkout>/platform run ./internal/buildtool release-candidate prepare --input-dir <release-input> --output <absent-review-output> --expected-tag v1.0.0-beta.10` refused the missing macOS sidecar with exit 1 and issued no output.
- NOT RUN — Hosted pin acquisition, native macOS smoke and signature inspection, and final six-archive preparation and verification are deferred per the ticket.

## Residual Risks and Optional Developer Checks

The four local archives and two OCI archives are ready for the final assembly. Native Mac observations and final release receipt checks remain required before PR 2.5.18 final acceptance and the later public release.

## Disposition

- `fixes-applied`. Only the two plan documents changed. The exact candidate source and retained files are unchanged.

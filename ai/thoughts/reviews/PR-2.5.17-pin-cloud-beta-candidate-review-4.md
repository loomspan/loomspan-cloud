# PR 2.5.17 Code Review — Cycle 4

## Scope and Repository State

Reviewed the hosted verification and final six-archive handoff. The independent verification checkout was clean at Cloud `980a1593f9f763367f57fd16318ad20de40d6404`, tree `defd8f894f006b63d78b72961a5873404d855124`. The release receipt names Framework `a46d1f65a5f4d0f5683fd444845e18db976a7927`. The hosted Windows and macOS retry commits differ from the candidate only at `.github/workflows/console-release.yml`. Both retry logs identify the exact candidate and Framework commits. The root index was clean, and the uncommitted changes were ticket, plan, research and review records. PR 2.5.18's independent review is separate.

The original hosted Windows and Mac jobs failed before their native package artifacts were available. The retry workflows adjusted temporary storage for the relevant tests and used read-only repository permissions and explicit candidate checkouts. The Mac retry used a case-sensitive volume for the Cloud backend tests and ordinary temporary storage for DMG creation and mounting. The durable results document both the failed matrix and the successful platform-specific retries. [Hosted verification and receipt](../plans/PR-2.5.17-pin-cloud-beta-candidate-testing.md#hosted-verification-and-final-receipt)

## Findings

### [P3] Keep the implementation checklist in sync with candidate acceptance

- Location. `ai/thoughts/plans/PR-2.5.17-pin-cloud-beta-candidate.md:88`
- Scenario. A reviewer preparing release inputs finds the Mac verification and six-archive approval unchecked above a handoff that says both passed.
- Impact. The conflicting stages obscure whether the candidate is ready to hand to PR 2.5.18 or needs another hosted verification run.
- Evidence. The hosted Mac log records both package smoke commands, the observed signing results and both archive sidecar checks. The local verifier accepted all six genuine archives against the exact checkout.
- Fix. Mark the three completed work items and describe the no-sync constraint and missing Mac evidence as initial conditions.

## Findings Resolved in This Context

Updated the implementation plan's checklist and historical context. The candidate source, runner definitions in the repository and retained release payloads were untouched.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code or artifact evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Exact Cloud and Framework identities | Clean detached Cloud checkout and materialized pin, candidate and workload receipts | Canonical candidate verifier resolved both versions and commits, and the retained hosted Framework log records all 233 inputs materialized | Implemented |
| Genuine six-archive input set | `platform/dist/p2517-final/approved-candidate` | Independently hashed all 11 receipt-listed files and verified the six archive inputs, copied files and sidecars | Implemented |
| macOS native smoke and signing state | Two native downloads uploaded by the successful Mac job | The hosted run logged native Arm64, both smoke invocations, ad hoc app signatures, an unsigned DMG, missing stapled tickets and both retained archive digests | Implemented |
| Workload identity and Arm64 handoff | Both OCI archives and candidate image descriptors | Independently read both indexes and four platform manifests directly from the OCI archives and checked digests and config references | Implemented |
| Preserve prior desktop and Full Cloud coverage | Verified local Windows and Linux archives and local signed diagnostic evidence | The final candidate uses the locally verified desktop bytes. The hosted Windows retry and original Linux job are verification runs for the same source | Implemented |

## Active Project Guardrails

- None recorded in the design lens. The verification preserved the candidate source and left the public release actions to PR 2.5.19.

## Open Questions and Assumptions

- None for candidate acceptance. PR 2.5.19 owns public tagging, promotion and distribution verification.

## Verification Results

- PASS — `git -C platform/dist/p2517-hosted-verification status --porcelain`, `git -C platform/dist/p2517-hosted-verification rev-parse HEAD` and `git -C platform/dist/p2517-hosted-verification log -1 --format=%T` — exact clean candidate.
- PASS — `go -C platform/dist/p2517-hosted-verification/platform run ./internal/buildtool release-candidate verify --candidate-dir (Resolve-Path platform/dist/p2517-final/approved-candidate) --expected-tag v1.0.0-beta.10` — receipt SHA-256 `eb9a9ec09830ba8bc73aef7ba1dd1b6f3ab6889e3ea98054245e6c8d785e11b9`.
- PASS — `python -` with read-only receipt, archive, raw OCI index and manifest, and hosted-log assertions — both source identities, exact inventory, all 11 hashes and sizes, six archive sidecars, both Mac artifact hashes and signing outcomes, both indexes and four platform manifests matched.
- PASS — `git diff --check` and Git diffs from the candidate to the two successful retry workflow commits — no whitespace errors and only the temporary workflow changed.
- NOT RUN — A new hosted execution or publication. Review inspected existing hosted logs and verified the exact retained files locally.

## Residual Risks and Optional Developer Checks

The normal hosted workflow retains the runner conditions that failed the initial matrix. Its retry workflows verified this candidate without changing that workflow on the candidate branch. The release handoff uses the retained files and receipt to preserve identity if another build is run.

## Disposition

- `fixes-applied`

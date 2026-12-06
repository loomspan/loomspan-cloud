# PR 2.5.10 publisher review — cycle 3

## Scope and Repository State

Reviewed the workflow, exact Framework fetch, candidate preparation and verification, GitHub and registry adapters, retry state machine, operator instructions, and ticket-scoped tests. The comparison starts at `8599392`. Cloud HEAD `a0c74db` contains unrelated PR 2.5.13 records. The index was empty. Pending PR 2.5.11 work in the engine, deployment manifests, K3s runbook, and adjacent tests stayed outside the review and the isolated verification snapshot.

## Findings

No actionable findings.

The publisher confirms the remote annotated tag and receipt before inspecting the release and both image tags. It checks existing asset bytes and both image indexes before creating the release draft. On an interrupted write, it reads the affected state again and keeps exact uploads. GitHub documents draft visibility for callers with push access, binary downloads through direct or redirected responses, and the empty `starter` state after an interrupted upload. The adapter keeps GitHub authorization off redirected storage requests. [GitHub releases API](https://docs.github.com/en/rest/releases/releases#list-releases) · [GitHub release assets API](https://docs.github.com/en/rest/releases/assets)

## Findings Resolved in This Context

None. This review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Unequal Cloud and Framework versions, source checks, and matching installer and release references | `readCandidateSource`, `inspectCandidateFiles`, `verifyCandidateInstaller`, and `releaseCandidate.notes` in `release_candidate.go` | Candidate tests used distinct local source identities, refused malformed or mismatched inputs, and checked both installer bundle references and release notes. | Implemented |
| Partial publication, exact reuse, and refusal of changed assets or images | `cloudPublisher.promote` and `ensureAsset`, with the scoped GitHub and registry adapters | Retry and concurrent-approval fixtures exercised missing and existing assets, conflict refusal, ambiguous write responses, and full synthetic archive files. Retained real Windows, Linux, installer, and OCI files passed local candidate checks. | Implemented for approved local scope. Genuine six-archive rehearsal deferred. |
| Exact Framework commit acquisition while repositories remain unsynced | `.github/scripts/materialize-framework-inputs.sh` and `release_framework_fetch_test.go` | The actual Bash script fetched the pinned untagged ancestor by full SHA from a disposable local Git repository. It refused unavailable or mismatched objects and preserved already verified inputs. | Implemented |
| Public default references and anonymous distribution contract rehearsed locally | `verifyInstallerReceipt`, `verifyPublicImages`, and registry adapter manifest checks | Both retained archives and their exact public refs passed. Loopback adapter tests covered anonymous access and denial. Implementation recorded actual isolated OCI promotion. | Implemented for local scope. Hosted visibility and full public pulls belong to PR 2.5.19. |

## Active Project Guardrails

- The design lens records no additional guardrails. The review applied the repository's direct pre-release change policy and protected the release credential boundaries.
- This ticket changes release administration. Application operations through browser, REST, and MCP retain their governing interface contract. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- Verification used isolated local inputs and no hosted writes. The Windows and WSL2 source fixtures were removed after the checks. Retained archives and OCI streams stayed intact.

## Open Questions and Assumptions

Operational approval still requires protected tag creation, immutable-release repository settings, and the scoped GitHub environment and package access described in the runbook. Actual staging and publication remain in the authorized PR 2.5.19 release window. [Maintainer release procedure](../../../platform/README.md#cloud-prerelease-promotion)

## Verification Results

- PASS — `go -C <review-snapshot>/platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` materialized 233 files at `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`.
- PASS — `go -C <review-snapshot>/platform test ./internal/buildtool -count=1 -timeout=20m` passed in 106.831 seconds. `LOOMSPAN_TEST_RELEASE_NATIVE_DIR`, `LOOMSPAN_TEST_RELEASE_INSTALLER_DIR`, and `LOOMSPAN_TEST_RELEASE_OCI_DIR` pointed to the retained PR 2.5.9, PR 2.5.8 review-1, and PR 2.5.7 handoffs. This covered all scoped candidate, release, OCI, workflow declaration, and retained archive tests supported on Windows.
- PASS — In a disposable Linux Git-backed WSL2 source fixture, `go -C <fixture>/platform test ./internal/buildtool -run '^(TestHostedFrameworkFetchUsesExactUnpublishedObject|TestConsoleWorkflowsRequireCompleteNativeVerification)$' -count=1 -v -timeout=10m` passed. The exact-fetch test requested `bfb01914fbc4775d1f3776a230dcf4618b8f145f`, while the fixture branch had advanced to `c6b8a33b20715af4dac28f1caa1e5ebf05a791e3`. The first run from a Git archive with no repository metadata stopped when the fixture called `git archive HEAD`. The Git-backed rerun exercised the actual fetch and aggregation without changes to product code.
- PASS — `git diff --check` and `git diff --cached --check`.
- NOT RUN — Genuine macOS native archive production and the full real six-archive rehearsal. The developer explicitly deferred that gate until genuine macOS artifacts are available.
- NOT RUN — Hosted promotion and public pulls. PR 2.5.19 owns those operations. This review did not repeat the implementation stage's separate Skopeo copy rehearsal.

## Residual Risks and Optional Developer Checks

- Run the genuine six-archive rehearsal with both exact OCI indexes before approving the PR 2.5.17 receipt. The earlier retained snapshots are suitable for independent byte checks. The final rehearsal must use one coherent candidate after the installer and engine fixes. [Approved deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)

## Disposition

`clean`. The approved local scope passed independent checks and can be committed. The deferred six-archive rehearsal remains an acceptance gate for candidate approval.

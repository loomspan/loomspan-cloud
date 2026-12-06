# Immutable Cloud prerelease publisher testing plan

## Change Summary

Verify the publication input as one immutable Cloud candidate, including the complete native and installer package bytes and both multi-platform workload indexes. Rehearse the exact tag and Framework source guards along with partial failure, resume, concurrency and anonymous-read requirements. Use only disposable or read-only local inputs during implementation and review. [Implementation plan](PR-2.5.10-publish-immutable-beta.md) · [PR 2.5.10 ticket](../tickets/PR-2.5.10-publish-immutable-beta.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Source and versions | Tag matches the tested Framework value by coincidence but differs from Cloud, or receipt points at a different commit | Unequal-version fixture, strict tagging and source checks, exact unsynced Git fetch exercised through the actual script |
| Artifact integrity | Changed archive with unchanged sidecar, regenerated checksum under the old candidate, or a platform digest substituted for an index | Rehash complete candidate bytes, recompute checksum and receipt identities, require both installer and OCI mappings |
| Remote lifecycle | Retry overwrites a released asset or image tag, or a partial version admits a different candidate | Simulate cancellation, overlap and read-after-write uncertainty with a shared remote state and ordered write journal |
| Access | Manual workflow inherits publisher rights or an authenticated probe implies public access | Workflow declaration assertions, loopback HTTP authorization and redirect fixtures, credential-free anonymous probes |
| Environment and disk | Synthetic Mac packages substitute for native evidence or scratch cleanup destroys retained inputs | Mark physical and synthetic observations separately, keep fixed input paths and clean only test-owned scratch |

## Existing Coverage and Environment Constraints

- `platform/internal/buildtool/projectdeclarations_test.go` checks workflow permissions and the manual aggregate shell. Retain all current archive rehash/missing-input/changed-archive cases while updating the expected authorized trigger and job rights.
- `frameworkinputs_test.go` and `productversion_test.go` cover exact local Git input, tamper detection and expected tag semantics. `workload_images_test.go` and `installer_bundles_test.go` cover raw OCI closure checks, pinned sources and both embedded installer defaults. Native smoke already checks target names, actual startup, skill content and sidecars on the supported operating systems.
- Previous handoffs provide exact Windows and Linux native snapshot archives plus their sidecars in `platform/dist/native-console/pr-2.5.9`; both OCI tars and receipt in `platform/dist/workload-images/pr-2.5.7`; both current PR 2.5.8 bundles in `platform/dist/installer-bundles/pr-2.5.8-review-1`. Read the recorded checkout and digest evidence before using any file and use later verified replacements only if the corresponding handoff identifies them. The earlier beta.11 Windows artifact supplies a real unequal-version example for its own approved Framework snapshot. The fixture rehearses all six equal-release-name assets. It cannot establish native macOS archive bytes or obtain the final release candidate. [Prior archive evidence](PR-2.5.9-package-native-console-testing.md#native-artifact-handoff) · [OCI handoff](PR-2.5.7-build-multiarch-images-testing.md#implementation-verification)
- Git and Git Bash are local. Docker and an independently owned loopback registry are needed for actual image-copy rehearsal. Skopeo is required for that check and may run in a pinned disposable Linux environment with access only to the test registry. No new privileged Docker setup, global credentials, real release endpoints, public registries or remote Git sync are required for routine tests. Before allocating copies of OCI archives, check actual host free space and use retained inputs in place read-only. For cleanup retain any independently used readiness fixture, active PR 2.5.11 inputs and the unmodified approved candidate files.

## Failing Test First

- Name. `TestConsoleWorkflowsPublishOnlyApprovedTags`.
- Type and location. Workflow declaration regression in `platform/internal/buildtool/projectdeclarations_test.go`.
- Arrange/act/assert. Parse the workflow and assert it has a version-tag push trigger, a read-only manual verification path and a distinct guarded publication job with candidate staging, exact source validation and serialized write attempts. Existing manual build/smoke/aggregation checks must continue to pass.
- Expected pre-fix result. The test fails at the missing version-tag push and publisher declaration after the previous manual-only tests are still accounted for.

## Tests to Add or Update

### 1. Verify candidate source and exact package identities

- Type and location. Local file and Git fixtures in `platform/internal/buildtool/release_candidate_test.go`.
- Use a disposable Cloud source declaring `1.0.0-beta.11`, a distinct Framework source declaring `1.0.0-beta.10-SNAPSHOT`, and a fixture Cloud Git commit with verified Framework input lock. Generate versions and receipt with production helpers. Build four complete fixture native files with exact names, including the macOS tarball and DMG-named byte fixture, and two complete installer archives. Retain full archive contents so size and checksum checks read real bytes. Use OCI fixture writer and existing install bundle builders where practical. Mark synthetic files and results clearly and keep them away from the actual candidate output directory.
- Produce the candidate and verify it from a fresh read-only working directory. Re-run to independently compare canonical receipt bytes, both workload defaults, both OCI indexes and their amd64/arm64 manifest and config identity, complete inventory, and every combined checksum entry. Notes must contain both independent versions and commits, both public digest references, both unnotarized download names, and the beta data warning.
- Refuse wrong or snapshot tags, dirty approve-mode source, changed Cloud commit, wrong Framework POM/lock/commit/starter, unknown or duplicate receipt fields, linked and escaped filenames, missing or extra files, wrong architecture, isolated platform digest, mismatched installed defaults, modified archive bytes with unchanged sidecars, and changed archive plus recomputed sidecar against an already approved receipt. Assert no production adapter is initialized on local input failure.

### 2. Rehearse publication and exact retry

- Type and location. State-machine and loopback GitHub API tests in `platform/internal/buildtool/release_publisher_test.go` and `release_github_test.go`.
- Arrange one immutable approved annotated tag at the verified Cloud commit and its exact staging draft/receipt, an empty actual release and absent image tags. Add a fake GitHub service and registry with call and write sequencing. Confirm remote reads validate every existing destination before any write. Require the prerelease draft with receipt digest, exact OCI promotion, anonymous verification and upload of all six files plus `SHA256SUMS` before publication.
- Interrupt once after the backend index becomes available and after a subset of release asset uploads. Retry from the same approval and fixture bytes. Compare image index/child bytes, asset bytes, their IDs and operation counts across attempts. Retry reuses uploaded assets and the original draft. Confirm a completed matching attempt returns with no remote mutation.
- Repeat with a different input archive, index, tag object, commit, Framework metadata, existing asset digest/size, draft receipt marker and a conflicting published release. Assert the fake mutation journal is empty for a new rejected attempt, including when a different item was still missing. Include foreign expected-name collision, unexpected remote asset, stale staging ID, duplicate draft and malformed pagination. Assert a discovered conflict preserves the exact recorded prior state.
- Freeze two contenders at initial preflight. Release them with different receipts or different Cloud commits under the same canonical version. The one whose identity agrees with the protected tag can proceed. Declared workflow concurrency prevents production jobs from passing the first mutation simultaneously, and the result even with both inputs observed concurrently retains only the approved state. Re-read the tag after the synthetic race boundary and before final publish. Test write response lost after creation or upload, racing asset-name rejection followed by matching read, HTTP 502 with an owned zero-byte starter, conflicting uploaded asset and a foreign or nonzero starter. Only the confirmed owned empty starter is eligible for cleanup. Confirm a final update failure leaves the exact draft recoverable. Cover repeated and transient HTTP failures plus API 401/403 outcomes.
- Fake tokens in loopback tests prove asset downloads use credentials only at the intended API endpoints. Redirect simulations verify storage hosts receive no GitHub token and uploads never use repository-provided asset filenames or API URLs unchecked. Fake services sit behind injected boundaries in tests, with no production URL or credentials passed.

### 3. Verify real retained OCI layout and anonymous access contract

- Type and location. Adapter and real loopback tests in `platform/internal/buildtool/release_registry_test.go` plus an isolated real copied-image rehearsal.
- Test canonical public repository names and version tags. Fake registry confirms that an authenticated match is insufficient for anonymous promotion, auth challenges cannot send credentials to an unrelated audience, absent versus unauthorized versus transport failure produces distinct outcomes, and raw manifest bytes and media types match exact expected digests. The first write happens only after whole-candidate preflight. Confirm an existing mismatched tag never invokes copy.
- Create a dedicated loopback-only disposable registry on an unused or daemon-assigned host port. Choose uniquely named fixture resources distinct from PR 2.5.11. Copy each retained OCI archive into its own fixture repository with the implemented Skopeo adapter. Inspect tags, digest references and both child manifests with credential-free probes. Independently compare raw bytes to the retained OCI blobs. Test private-read denial with the HTTP fake so no actual production package needs modification. No production tags are written. PR 2.5.19 owns anonymous GHCR pulls and public visibility after authorized execution.
- Prefer retained archives in place, clean owned Docker/registry resources and temporary auth files after observations, and avoid re-exporting duplicate large OCI streams. If the named loopback registry or exact copy tool is unavailable, report the actual failure and keep that adapter gate pending.

### 4. Verify actual exact-commit acquisition and workflow gating

- Type and location. Bash workflow integration and declaration tests in `platform/internal/buildtool/projectdeclarations_test.go` and `release_framework_fetch_test.go`.
- Create a local Git repository with an untagged locked commit under a branch that subsequently advances. Exercise the actual `.github/scripts/materialize-framework-inputs.sh` in a disposable Cloud source with a lock for that old commit, a fresh `RUNNER_TEMP` and no workflow token. Use a thin Git argv recorder that delegates to real Git. Verify fetch uses the full lock SHA with `--depth=1 --no-tags` via local file URL, never substitutes branch HEAD, and materializes the locked POM and both fixture corpora. Supply unavailable and different commit cases, and a tampered fixture to confirm failures and preservation of existing materialized input.
- Verify the workflow links tag object to exact staged files and uses no fresh build for its publication job. The manual branch or tag invocation can verify native packaging but must never write GitHub Releases or packages. Check canonical repository gate, correct event/action gating, concurrency group, protected environment, no cancellation, least privilege and use of pinned actions. Keep all actual shell aggregation checks, including full-file absence, extra input and changed file cases.

### 5. Reconcile real retained artifact evidence and final gap

- Type and location. Actual retained-file inspection and release handoff, recorded in this artifact.
- Independently verify actual ZIP and Linux tarball with the existing checksum and canonical skill evidence, actual installer bundles with matching embedded workload refs, and both real OCI archives with the retained receipt and two platform digests. For these snapshot files use their genuine versions and never promote them with the fixture beta.11 identity. Verify once that the earlier beta.11 native Windows artifact ties to the expected distinct Framework compatibility value where the original verified input snapshot is available.
- PR 2.5.9's follow-up must produce both real Mac files with native smoke, exact checksums and observed signing. The full real six-archive publisher rehearsal remains pending until an authorized run can verify the exact set. PR 2.5.17 records the clean commit and final receipt, and PR 2.5.19 owns all production writes, package visibility and anonymous consumer pulls. Do not label fixture results as native or hosted results.

## Safe Verification Commands

From the Cloud repository root, execute in an isolated source copy if the original checkout has extra generated Framework material.

```text
go -C platform test ./internal/buildtool -run '^TestConsoleWorkflowsPublishOnlyApprovedTags$' -count=1
go -C platform test ./internal/buildtool -run '^(TestReleaseCandidate|TestReleasePublisher|TestHostedFrameworkFetch|TestConsoleWorkflows)' -count=1 -timeout=20m
go -C platform test ./internal/buildtool -count=1 -timeout=20m
git diff --check
```

- Use the first command before implementing the publisher. Verify the reported missing workflow route is the intended red result.
- For package-image copy rehearsal on local Linux, use the isolated registry address `127.0.0.1:<mapped-port>` and an empty, temporary auth file. A representative command boundary is `skopeo copy --all --preserve-digests --dest-tls-verify=false --authfile "$fixture_auth" "oci-archive:$verified_oci" "docker://$fixture_registry/$fixture_repository:$fixture_tag"`. Disable TLS only for the private loopback fixture. Inspect the raw index by both the fixture tag and the receipt digest using the adapter's unauthenticated path. Check both child manifest raw hashes against the candidate. Record the exact observed commands and digests. Retain no temporary registry image copies after verification. [Skopeo copy syntax](https://github.com/podman-container-tools/skopeo/blob/main/docs/skopeo-copy.1.md)
- Execute the actual local-target Bash script with `RUNNER_TEMP` set to a fresh scratch directory and without `FRAMEWORK_READ_TOKEN`. Reuse the workflow's exact full-object fetch and materializer. Capture requested object and authoritative POM and corpus verification. Candidate prepare/verify commands run only in a synthetic or clean exact local candidate checkout, and the publish adapter runs only with fixture destinations in this ticket.
- Broadest safe relevant suite is the full `buildtool` package. Native building for all current hosts and hosted publication are outside these commands. Reuse prior host-native outputs and the exact Mac follow-up when available.

## Optional Developer Checks

None. Actual public tag, package visibility, checksum and anonymous download observations are required in PR 2.5.19. The missing macOS native acceptance belongs to the post-phase evidence and remains required for a real complete publisher rehearsal.

## Exit Criteria

- [x] Record red workflow regression and green package suite with focused candidate, concurrency, retry and permissions coverage.
- [x] Confirm all six complete fixture archive files and both OCI indexes tie to the same approved fixture receipt and both installer references. Prove unequal source acceptance and rejection of incompatible metadata cases.
- [x] Record successful local simulated promotion after interruption, exact asset and tag preservation, and absence of writes from a changed input or unauthorized route. Verify both nominal and anonymous-read denial paths.
- [x] Run the actual hosted-fetch script against the isolated local Git source and capture the exact requested object. Prove selection of that object rather than advancing to the branch tip.
- [x] Independently verify retained real Windows and Linux archives, installers and OCI streams. Complete an exact-byte OCI copy of both real Buildx layouts into the disposable anonymous registry.
- [x] Identify actual Mac tarball/DMG and full real receipt verification as pending. Record the receiving ticket and keep the synthetic evidence distinct.
- [x] Remove unused scratch copies, credentials and fixture-owned resources after observed checks. Preserve exact prior handoffs, unrelated work, and durable evidence.

## Observed local rehearsal

- The initial `go -C platform test ./internal/buildtool -run '^TestConsoleWorkflowsPublishOnlyApprovedTags$' -count=1` run failed with `release workflow lacks a version-tag-only publication route`. After implementation, `go -C platform test ./internal/buildtool -run '^(TestReleasePublisher|TestReleaseGitHub|TestReleaseRegistry|TestConsoleWorkflows)' -count=1` passed. It checked the publisher job's canonical repository, tag, environment, concurrency and write scopes, and the read-only manual matrix.
- `go -C platform test ./internal/buildtool -run '^TestReleaseCandidate' -count=1` passed with complete synthetic native archive files, Linux installer binaries and two OCI layout fixtures. The Cloud and Framework source repositories were separate local Git fixtures with unequal versions. Candidate preparation emitted both public workload references, exact archive checksums, and deterministic notes and receipt. Tests rejected changed complete archive bytes even when `SHA256SUMS` was regenerated, and refused dirty source, wrong tag, tampered Framework inputs, duplicate or unknown receipt fields and unsafe names. The synthetic DMG has a UDIF-shaped trailer. Native macOS layout, startup and signing remain unverified.
- The state fixture interrupted the first attempt after the backend index and the second after the first archive. An exact retry reused both existing IDs, filled missing entries and finalized once. One further identical retry made no writes. Changed archive or image identity, conflicting existing bytes, an unrelated or nonempty starter and a moved approval tag all refused writes. Overlapping approvals preserved the attempt bound by the protected tag. The fixture covered lost create, upload and publish responses, a repairable owned empty starter, a failed final update and anonymous-read denial. Local HTTP exercised pagination, exact staged downloads and redirect behavior. The original GitHub bearer token never went to redirected storage.
- The final verbose fixture run reported synthetic receipt SHA-256 `ae9618870d7913de9f40e27fa897fc8ea9b3e80d5476453cf5c213b43bca90d4`, Cloud `1.0.0-beta.11` at `66688dffeddf0059be5e4e5ce437c3cd690908af`, and Framework `1.2.3` at `a5fad2c3c6e1323c5b7656b42cb68285be7887b7`. The separate retry fixture preserved draft `25` and first asset `41`. Its complete write sequence was one draft, two image copies, six download uploads, one `SHA256SUMS` upload, and one final publish. The test fixtures and IDs have no reusable release bytes.
- In Ubuntu WSL2, `go -C platform test ./internal/buildtool -run '^(TestHostedFrameworkFetchUsesExactUnpublishedObject|TestConsoleWorkflowsRequireCompleteNativeVerification)$' -count=1 -timeout=20m -v` passed. In the final exact-fetch rerun, the actual script requested `d060fdecfe3f12b0639e129657562df5a00e644e` using `file://`, `--depth=1` and `--no-tags`, even though the untagged local source branch pointed to `cce0182aa6852724cfe42f109e1b1c5d62825fb6`. The local-only fixed `upload-pack` command allowed a reachable ancestor without changing repository configuration. The fixture verified the POM and both producer corpora and preserved the earlier materialization when exact acquisition failed. The native checksum aggregation fixture rejected missing, duplicate, modified, and misnamed input files.

### Retained real inputs

The `TestReleaseCandidateRetainedFiles` check used the existing PR 2.5.9 Windows and Linux snapshot archives, the PR 2.5.8 review-1 installer archives, and the PR 2.5.7 OCI receipt and archives. A clean source copy verified the pin `35dadbf879b303bb38d6d7e196b5f9660b56bb3f` and all 233 locked files. Both native archives had the exact checked-in skill bytes and expected executable architecture. Both installer archives matched their source payloads and the embedded canonical index references. The Cloud snapshot was `1.0.0-beta.10-SNAPSHOT` and the Framework snapshot from the pin had the same version string. These bytes are snapshot inputs for independent checks.

| Retained archive | SHA-256 |
| --- | --- |
| Windows x86-64 Console ZIP | `c20dc78feb793adb6a69d884f5424bce00bc79018ebfb8876fe465278b530a4e` |
| Linux x86-64 Console tarball | `ef3c04ce78eb199409290da02fa53d47d60be3de0199a3bf01ab5b676a946f0e` |
| Linux amd64 installer bundle | `dc66c3cad4a731930b0a95025de481e6e8d936aec8c4878026ee0c12a7a1d9a2` |
| Linux arm64 installer bundle | `575c37a222d90abf4d38e564bb2970a198c43a8ed1f54289e9fac85b4e948cac` |

Built a Linux buildtool test binary with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0` and `go -C platform test -c -o BINARY ./internal/buildtool`. Ran `/fixture/buildtool-test -test.run '^TestReleaseRegistryRetainedLoopbackCopy$' -test.count=1 -test.v` with `LOOMSPAN_TEST_RELEASE_REGISTRY=127.0.0.1:5000` and the retained OCI directory mounted read-only. The fresh `registry:3` container had no network interface apart from loopback. The tested Skopeo `1.21.0` image shared that network namespace. The production copy adapter used `copy --all --preserve-digests` and its temporary isolated auth file. Both attempts verified anonymous loopback tag and digest reads plus both child manifests for each original index. The pinned tool image was `quay.io/skopeo/stable@sha256:a585e4a3b8a045baa87c7f1b2f940d6d299ebede85ab3f2419d52d2264eefc93`.

- Backend index `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120`.
- Engine index `sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a`.

The Windows clean-source `go -C ISOLATED_PLATFORM test ./internal/buildtool -count=1 -timeout=20m` suite passed. Runbook instructions reserve the authentic staged transfer, exact protected tag, immutable-release setting and production authorization for PR 2.5.19. GitHub documents that the immutable-release settings query requires repository Administration read. The publisher retains Contents and Packages write and expects the protected-environment operator to confirm the setting first. It accepts a published result only after GitHub reports `immutable`. [GitHub immutable release configuration endpoint](https://docs.github.com/en/rest/repos/repos#check-if-immutable-releases-are-enabled-for-a-repository)

### Remaining acceptance evidence

The local environment supplied no native macOS arm64 tarball, DMG, corresponding native signatures, startup, or checksums. PR 2.5.9 assigned their native verification to post-phase workflow execution. The developer approved independent review and a local PR 2.5.10 commit with the genuine six-archive rehearsal deferred. Run it with all six real archives and both workload indexes for the same candidate before approval of the PR 2.5.17 receipt. PR 2.5.19 owns hosted Framework fetch, authorized writes, package visibility and anonymous public pulls. No project source sync, hosted workflow dispatch, GitHub publication, public tags or GHCR writes occurred. [Approved deferral](../tickets/PR-2.5.10-publish-immutable-beta.md#developer-approved-rehearsal-deferral)

The clean-source scratch tree, temporary binaries, private loopback registry instances, and the task-installed Skopeo fixture image tag were removed after verification. Go test and Bash temporary directories were removed by their fixture cleanup. The real Windows/Linux archives, installer bundles, OCI streams, and their existing records remain available for downstream use.

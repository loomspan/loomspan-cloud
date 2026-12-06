# PR 2.5.19 — Release and verify the immutable public beta

## Outcome

Once release operations are authorized, a tester can download beta.10, use its skill and run Full Cloud from anonymously pullable images.

## Requirements

Prepare the unsynced handoff from the locally pinned Framework commit. Framework publication is required before the public Cloud tag and can be performed within this ticket. At the later authorized release window, release Framework first: tag the verified PR 2.5.16 Framework commit `v1.0.0-beta.10`, publish its starter through the Maven release workflow, and verify the tag, coordinate and hosted fetch of that exact commit. If the operator has already published it, verify those identities before continuing. Check the pre-release Linux/WSL2 checks and PR 2.5.18’s local Arm results against the candidate. Public promotion uses the exact artifacts approved in PRs 2.5.17–18; a subsequent build from the same source is insufficient evidence of byte identity. Tag Cloud v1.0.0-beta.10 on the tested Cloud commit and publish its verified bytes as a public prerelease. The shared version number is specific to this initial release.

Separate anonymous distribution from authenticated product use. Test GHCR access with no registry credentials, then use a prepared cluster, configured Supabase sign-in and authorized application access for browser diagnostics. Public downloadability does not grant application access. Verify the installation from published defaults, without local image overrides.

Complete any downstream locks and public URLs deferred from PR 2.5.15. Keep stable-release promotion outside this beta milestone.

## Acceptance criteria

- [ ] Compare both GHCR indexes with the candidate indexes recorded in PR 2.5.18, verify amd64 and arm64 entries in each, perform fresh anonymous pulls and match the running platform manifests to the published indexes. Verify both installer bundles name those same indexes.
- [ ] Verify the released native Console and bundled skill against the manifest/checksums, repeat separate skill installation from the installed Console's tag, and inspect a known run. Verify signed-in Full Cloud browser diagnostics and finish the release-dependent downstream lock/link checks.
- [ ] Verify actual public metadata and assets, including both product versions, Framework commit, true macOS notarization status, prerelease label and disposable-data policy. Track unexecuted external checks as pending until observed; the local handoff alone cannot close this ticket's public acceptance.
- [ ] Record Framework publication and hosted pin-fetch evidence before the Cloud tag, and complete a released-binary consumer path in Sidecar or support-triage. A retry uses the original verified bytes and digests.

## Context

At public execution verify the actual fresh hosted fetch of the Framework pin, checksum manifest against every released archive, matching native Console skill from the public Cloud tag, and the exact images pulled anonymously by digest. Keep installation sign-in and target credentials out of receipts.

Depends on [PR 2.5.17](PR-2.5.17-pin-cloud-beta-candidate.md), [PR 2.5.18](PR-2.5.18-verify-native-arm-beta.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Coordinating immutable, externally visible artifacts and actual consumer verification spans repositories and release systems.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. Public release execution and its verification require the later, explicitly authorized sync/release window. Keep that acceptance pending until observed.

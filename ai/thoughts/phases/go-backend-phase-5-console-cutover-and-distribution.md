# Go backend phase 5 — Console cutover and distribution

**Ticketed for implementation.** A developer downloads standalone Console from Cloud and inspects a run on the matching Framework target. A cluster operator installs Full Cloud from the same release using prebuilt images. This phase distributes the software delivered through [Phase 4](go-backend-phase-4-diagnostics-and-deletion.md).

## What belongs here

- Deliver the first public release as a **public beta**. Use `v1.0.0-beta.10` as the target Git tag in both Framework and Cloud. The Framework POM release version is `1.0.0-beta.10`. Mark the Cloud GitHub Release as a prerelease. Ship the full set of release artifacts and complete the Linux and WSL2 deployment checks and the locally available Arm checks. Decide when to declare a stable release after gaining installation experience with the beta.
- Treat every pre-v1 release, including public betas, as a potentially destructive change. Tell testers in the release notes and installation runbook to use disposable data and expect that a new version may require a fresh installation. Compatibility, migrations and data preservation across beta releases are outside the release commitment. Within a compatible installation, Reconcile and Recover retain their documented storage and credential protections.
- Make Cloud the sole source for the Console executable, runtime agent skill, packages and publisher. Retire Framework's duplicate Console tree and switch active consumers directly. Framework owns the Java target, its producer tests and the two fixture corpora.
- Publish one Cloud GitHub Release per version. Attach native Windows, Linux and macOS Console packages, the linux/amd64 and linux/arm64 Full Cloud installer bundles and their checksums. Publish both the Go backend and Java engine release images as public packages under the `loomspan` organization on GitHub Container Registry (`ghcr.io/loomspan/`). Operators can pull both images anonymously. Include both image references with immutable digests on the release page and in both installer bundles.
- Framework and Cloud version independently. The two beta.10 tags coincide for the first release. Each later Cloud tag identifies its own product release and records the exact Framework commit used to build and test it. List both product versions and the Framework commit on the Cloud release page. A Cloud-only change can reuse that pin without a Framework tag or Maven publication. Each standalone Console download includes its matching runtime skill. For a separate skill installation, use the installed Console version to select the Cloud tag and its `platform/agent-skills/loomspan-console/` directory. Beta users choose their Console download using the tested Framework version shown on each release page. For snapshots, resolve an immutable Cloud commit and verify its Framework pin, version and skill marker. Preserve exact target compatibility. [Build and version contract](../../../platform/README.md#materialize-framework-inputs) · [Console profiles](../future/roadmap.md#console-deployment-profiles)
- Build the Go installer CLI for `linux/amd64` and `linux/arm64`. Each bundle includes the executable for its administration host and the same manifests, example configuration, runbooks and image references. The operator supplies a prepared K3s cluster, kubectl context and installation inputs. Windows operators run the CLI in WSL2. Standalone Console users on Windows get the native package. [Existing image build procedure](../../../platform/deploy/k3s/README.md#build-the-images)

Publish both the Go backend and Java engine images for `linux/amd64` and `linux/arm64`. For each image, pin the digest of the multi-platform image index in both installer bundles and on the release page so the same references work on either node architecture.

The installer defaults to the two GHCR image references pinned in its bundle. Operators can override the backend and engine image references to deploy locally built candidates from a registry reachable by the cluster. Both paths use the same installer executable and manifests.

## Repository responsibilities

Starting with the first public beta, each published Cloud version identifies exactly one set of artifact bytes. Keep its Git tag on the released commit and each versioned GHCR image tag on its published index digest. To resume an interrupted upload, reuse the original verified files and image digests. If a binary, image or installer bundle changes, publish a new Cloud version. The new version can retain the same Framework pin.

Defer Apple Developer ID signing and notarization until closer to v1. Verify the beta macOS archives and their checksums using the existing ad-hoc packaging path. Label both macOS downloads **unnotarized**.

The original import used Framework commit `4046cbcf`. At inventory time the Cloud lock pointed to `35dadbf` (`1.0.0-beta.10-SNAPSHOT`). Of 542 tracked files under Framework's old module, 541 have corresponding paths under Cloud's `platform/`. The three tests from the remaining file, `web/src/app/App.test.tsx`, are in Cloud's `web/src/app/routes.test.tsx`. Framework has no later edits to the Console subtree since the import. Start from the evolved Cloud implementation. [Migration scope](../tickets/PR-2.1.1-console-home.md) · [Cloud input lock](../../../platform/framework-inputs.lock) · [Route tests](../../../platform/web/src/app/routes.test.tsx)

### loomspan-framework

| Action | Paths and work |
| --- | --- |
| Remove | Delete the entire tracked `loomspan-console/` directory, including the duplicate Go and browser sources, runtime skill, browser fixtures, agent evaluations, package assets and build tools. Remove obsolete ignore rules and build instructions for that directory. |
| Replace mixed CI | Extract Java/JSLT setup, the Maven producer tests, validation of the three root skills and the Framework-specific authoring and skill checks from the old Console workflow and Go build-tool tests. Give the skill validator a Framework-owned tooling location. Then retire `.github/workflows/console-ci.yml` and `.github/workflows/console-release.yml`. The latter currently publishes the old app on a Framework `v*` tag. |
| Fix Maven release and version tooling | Keep `.github/workflows/publish.yml`. Update `scripts/loomspan_version.py` and its tests so checking, bumping and tagging a version work after the directory is gone. Drop Console skill-marker edits and evaluation hash refreshes. Preserve POM and Framework skill version checks and byte-derived metadata for the Framework artifact fixture. |
| Switch the installer and docs | Update `agent-skills/loomspan-install/SKILL.md`, the `loomspan` router, affected `loomspan-docs` references, install-contract scenarios and simulated source trees. Point users to the skill in their Console package. For a separate installation, resolve it from the Cloud tag matching their Console version. Resolve Framework guidance from Framework. Update `docs/console-setup.md` and setup, index and maintainer release links. Keep instructions for enabling and authenticating the Java target. |
| Retain | Keep root `loomspan-console-fixtures/` and `loomspan-variable-fixtures/`, Java observability endpoints, fixture writers and byte-comparison tests, and root skills `loomspan`, `loomspan-docs`, `loomspan-install`. Framework generates the expected bytes. Cloud materializes and verifies them from its pinned commit. |

The deletion is safe to merge once Framework CI and the Maven release preflight work in a checkout with the old directory absent. [Fixture ownership and cutover contract](../tickets/PR-2.1.1-console-home.md)

### loomspan-cloud

- Keep the shared Go module, standalone entry point, Cloud UI, browser fixtures, MCP conformance, evaluations, native packaging and runtime skill under `platform/`. The standalone binary and Full Cloud backend continue to use their respective startup profiles.
- Extend `.github/workflows/console-release.yml` from manual package verification to a tag-triggered publisher. Keep manual verification available. Derive the Cloud product and package version from Cloud release metadata and check it against the Cloud tag. Verify the Framework dependency version against the POM at the locked commit. Keep the exact `consoleCompatibilityVersion` check against the target independent of the Cloud product version. Verify Console skill metadata against the Cloud release. Publish Windows x86-64 ZIP, Linux x86-64 tarball, macOS arm64 tarball and DMG, and their verified checksums. Test publication inputs on a non-publishing run, including the actual archives and combined checksum manifest. Verify hosted CI can fetch the Framework pin.
- Update the Console skill version and product-version tests when the Cloud version changes. Refresh evaluation fixture hashes when the Framework inputs change. Verify the skill in the native package matches the tagged source. Update the workflow assertions, module and release READMEs, and replace the dead migration-handoff link in `platform/README.md`.
- Continue locking the Framework POM and both producer corpora together. The engine build uses that same commit to build the starter. Use the existing image builds in the release workflow, record their immutable digests in both installer bundles, and publish a checksum for each bundle alongside the Console packages. [Package workflow](../../../.github/workflows/console-release.yml) · [Pinned engine build](../../../execution-engine/build-pinned.ps1)

### Full Cloud installer work in loomspan-cloud

Port the existing PowerShell installer to a compiled Go CLI. Its scope is the lifecycle of a Loomspan installation on an existing cluster. Application users continue to use the browser, REST or MCP. Package the manifests with the CLI so operators can inspect what it applies.

| Operation | Operator-facing behavior |
| --- | --- |
| `check` | Optionally inspect the cluster before Prepare. Show the selected kubectl context and report which prerequisites can be verified, including Traefik, Longhorn and cert-manager. Identify missing prerequisites and checks that require a live probe. Use read-only requests throughout. |
| Prepare | Create the installation namespaces so the operator can supply the database and ingress Secrets. |
| Initialize | Validate prerequisites and inputs, initialize encrypted storage and credentials, and deploy the selected release. Wait for the backend and engine pods from the requested deployments to both be Ready before reporting success and printing the Console URL. |
| Reconcile | Apply updates while preserving existing volumes, keys and configuration. Report success once the backend and engine are both Ready at their requested revisions. If both already match and are Ready, return success immediately. |
| Recover | Validate the recovered storage and credentials and wait for both the backend and engine to be Ready at the requested revisions. Once the recovery checks pass and both deployments are Ready, report “Cluster recovery complete”, then print the Console URL and direct the operator to verify application serving status there. |

Initialize runs its required validations on every invocation, including when the operator skips `check` or cluster state changes after a check. Verify `check` and all four lifecycle operations on Linux and a first installation from WSL2. Once those checks pass, retire the PowerShell installer entry point and update the K3s runbook with the released CLI commands. Document the live cross-node storage locking probe alongside the read-only checks. [Existing installer](../../../platform/deploy/k3s/install.ps1) · [K3s runbook](../../../docs/runbook-k3s.md)

### Other repositories

| Repository | Change or verification |
| --- | --- |
| `loomspan-sidecar` | Update `docs/console-setup.md` and related setup/upgrade guidance. Send users to Cloud for the binary and runtime skill. Show users where to compare the tested Framework version on the release page with the Framework version bundled in Sidecar and where to find the skill in their Console download. Keep target instrumentation and observability API references in Framework. |
| `loomspan-sidecar-test-suite` | Reinstall the Console skill from `../loomspan-cloud/platform/agent-skills/loomspan-console` using the suite's skill manager. Regenerate `skills-lock.json` and any managed copy/hash. Verify the installed skill resolves in a fresh checkout. |
| `loomspan-extensions` | Update `extensions/decisions/examples/support-triage/README.md`, including its Windows executable path. Run the example's Maven Console profile with the Cloud-built binary and check its tested-builds note for version alignment. |
| `loomspan-venue-demo` | Replace the pinned Framework Console README link in `docs/demo-walkthrough.md` with the build or release guide for the matching Cloud revision. |
| `loomspan-website` | Update the public Console link in `public/index.html`, which currently points at the Framework subtree. Use Cloud's release page for a download link or its platform directory for a source link, according to the link text. |
| `loomspan-cloud-test-suite` and `loomspan-travel-demo` | The scan found no direct dependency on the deleted module. Keep valid engine Console credential names and Framework fixture references. Use the Cloud suite for its existing integration checks when applicable. |

## Completion evidence

**Publication retries.** Interrupt a release rehearsal after some artifacts have been uploaded. Resume with the original verified artifacts and confirm their checksums and image digests stay the same. Attempt a retry with a changed artifact under that version and verify the publisher reports the mismatch and preserves the published artifacts.

**Recover readiness.** Verify that a failed recovery check or an unready deployment withholds the completion message and URL. With valid recovery inputs and both requested deployments Ready, hold one application's publication restore pending. Verify Recover reports “Cluster recovery complete” and prints the Console URL while that application's serving status can still be checked in Console. [Per-application restoration](../future/go-backend-roadmap.md#observe-live-engines)

Run `check` against a prepared cluster and a fixture missing a prerequisite. Verify that it names the selected context, reports the missing component, and makes no writes in either case. Skip `check` and confirm Initialize still detects the missing prerequisite.

**Initialize readiness.** Hold the backend unready while the engine is Ready, then repeat with the engine held unready. In each case verify that Initialize waits and withholds the Console URL. Release the hold before timeout and verify it exits successfully and prints the URL when both are Ready. In a separate run, let the wait time out. Verify a nonzero exit, the name of the pending workload, and no success URL. Preserve the applied resources so the operator can correct the issue and resume with Reconcile. A fresh engine can become Ready with zero published applications. [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

**Reconcile readiness.** Start from a healthy installation and apply an update. While an old pod is still Ready, verify Reconcile waits for the requested revision of each deployment. Hold one rollout unready through the timeout and verify a nonzero exit that identifies the stalled deployment and leaves the update in place. Correct the fault, rerun Reconcile, and verify success once both requested revisions are Ready. Rerun against that healthy installation and verify success without restarting either workload.

Start with local builds, packaging checks and installer rehearsals against a disposable local K3s cluster. Use available local Arm hardware for native checks. Defer Oracle testing, including topology and resource limits, to a later phase.

For the local rehearsal, supply both candidate image references from the local registry and verify the backend and engine pods run those builds. For published-release verification, omit the overrides and verify the installer uses both bundled GHCR digests.

**Framework cutover.** From a clean checkout with the old module removed, run the Java suite, fixture byte comparisons, root skill validation, version and skill-install tests, and Maven release preflight. Verify the Framework release tag resolves to the intended commit and publishes the starter. Check active workflows, installer mappings and downstream guides for references to the removed subtree.

**Independent versioning.** Rehearse a Cloud-only version bump locally with the Framework lock unchanged. Verify that packages and the CLI report the Cloud version, the engine still embeds the pinned starter, and Console accepts the matching target and rejects a mismatched compatibility value.

**Standalone Console.** Rehearse native packaging and checksum verification on all supported targets. From the published release, download a package, verify its checksum and version, verify the included skill, then exercise a separate skill install using the installed Console version and confirm both copies match. Pair Console with the released Framework target, inspect a known run, and exercise the Sidecar or support-triage consumer path.

**Full Cloud installer.** On a disposable K3s cluster, exercise Prepare, Initialize, Reconcile and Recover from Linux. Confirm that reconciliation preserves the installation's volumes, credentials and configuration and that recovery restores a usable installation. From WSL2, verify kubectl can reach the cluster and complete a first installation using the bundle matching the WSL2 architecture.

**Local Arm verification.** Verify the candidate Arm64 installer checksum and executable architecture, and resolve the Arm64 manifest in each pinned workload index. Run the installer on a local native Arm64 administration host and exercise the workloads on local Arm64 K3s nodes wherever available. For an end-to-end run, record both Ready revisions, the authenticated engine connection and a known pack’s publish and invocation result. Record any checks deferred for lack of local hardware. Those deferrals do not block the beta.

**Published Full Cloud release.** Starting with the documented cluster and Supabase prerequisites, verify a fresh pull of each published digest from GHCR without registry credentials, then deploy both images using the released bundle. Verify that both published indexes contain amd64 and arm64 manifests, match each deployed platform manifest to its published index and exercise the Full Cloud browser diagnostics. Record rehearsal results separately from checks completed against the published release. [K3s runbook](../../../docs/runbook-k3s.md) · [Supabase runbook](../../../docs/runbook-supabase.md)

## Ticketing handoff

Use the tickets below as local, independently committed checkpoints. Cross-repository references may resolve from unsynced Git objects. Carry a known intermediate failure to its named receiving ticket and verify it there. Local rehearsal, native hardware verification and public release execution each have distinct completion evidence.

| Phase outcome | Owning tickets | Evidence to carry forward |
| --- | --- | --- |
| Cluster preflight and first install | [2.5.1](../tickets/PR-2.5.1-check-and-prepare-cluster.md), [2.5.2](../tickets/PR-2.5.2-initialize-storage-and-credentials.md), [2.5.3](../tickets/PR-2.5.3-initialize-ready-deployments.md) | Read-only check, safe namespace preparation, both encrypted filesystems and their credentials, both requested deployments Ready before the URL. |
| Compatible updates and cluster recovery | [2.5.4](../tickets/PR-2.5.4-reconcile-requested-revisions.md), [2.5.5](../tickets/PR-2.5.5-recover-cluster.md) | A stale Ready pod cannot complete an update. Recovery validates durable inputs and reports cluster completion independently of per-application restoration. |
| Independent product versions and skill selection | [2.5.6](../tickets/PR-2.5.6-version-cloud-independently.md), [2.5.13](../tickets/PR-2.5.13-resolve-console-skill.md) | Cloud-only bump against an unchanged Framework pin; exact target compatibility; packaged skill or separate installation from the installed Console version. |
| Portable builds and installer inputs | [2.5.7](../tickets/PR-2.5.7-build-multiarch-images.md), [2.5.8](../tickets/PR-2.5.8-bundle-linux-installers.md), [2.5.9](../tickets/PR-2.5.9-package-native-console.md) | Two multi-platform workload indexes, two Linux installer bundles, four native Console assets, unnotarized macOS downloads, local-registry overrides and release defaults. |
| Immutable prerelease publication | [2.5.10](../tickets/PR-2.5.10-publish-immutable-beta.md), [2.5.19](../tickets/PR-2.5.19-verify-public-beta.md) | Rehearse partial upload and conflicting retry. Check the actual public tag, verified bytes, GHCR indexes, metadata and anonymous pulls during release execution. |
| Installer replacement | [2.5.11](../tickets/PR-2.5.11-verify-installer-cutover.md) | Prove Linux lifecycle, WSL2 first install and real shared-storage behavior; retire the PowerShell installer and update bundled runbooks. |
| Framework ownership and active consumers | [2.5.12](../tickets/PR-2.5.12-preserve-framework-checks.md), [2.5.14](../tickets/PR-2.5.14-retire-framework-console.md), [2.5.15](../tickets/PR-2.5.15-redirect-downstream-consumers.md) | Preserve producer verification and Maven release, delete the duplicate Console and old publisher, switch active consumer paths and locks. |
| Initial beta source and candidate | [2.5.16](../tickets/PR-2.5.16-prepare-framework-beta.md), [2.5.17](../tickets/PR-2.5.17-pin-cloud-beta-candidate.md) | Prepare the exact local Framework release commit and capture the corresponding Cloud candidate, native packages, image indexes and installer bundle identities. |
| Local Arm checks and released consumer paths | [2.5.18](../tickets/PR-2.5.18-verify-native-arm-beta.md), [2.5.19](../tickets/PR-2.5.19-verify-public-beta.md) | Check Arm64 artifacts and exercise the installer and workloads as local hardware permits, then verify the same images and both public installation paths in the authorized release window. |

### Release order

1. **Prepare Cloud against the current Framework pin.** Rehearse exact-commit acquisition from local Git objects, port the installer, and exercise both candidate bundles, images, skill installation and native packaging without syncing. Hosted CI verifies the same pin after sync.
2. **Cut over Framework and active consumers.** Preserve the producer and release checks, then remove the legacy Console tree and retire its publisher before creating the next Framework release tag. Prepare downstream changes together. Finalize any locks or links that need the released Cloud tag after it exists.
3. **Prepare and verify both release candidates locally.** Set the Framework release version, refresh the producer fixtures and verify the cleaned checkout. Pin Cloud to that local Framework commit and verify the POM, both corpora, skill and evaluation metadata. Build both profiles and the engine. Complete the local Arm checks with the exact candidate installer and images and retain the verified artifact bytes.
4. **Publish in dependency order during the authorized release window.** Publish the Framework tag and Maven starter first and verify the hosted fetch of its commit. Tag the tested Cloud commit, publish the verified images, then publish both installer bundles, standalone packages and checksums. Preserve the candidate digests and archive bytes during promotion.
5. **Verify as consumers.** Exercise both published installation paths, complete downstream locks and links, and record the completion evidence above.

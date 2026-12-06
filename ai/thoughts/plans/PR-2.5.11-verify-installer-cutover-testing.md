# PR 2.5.11 installer cutover testing plan

## Change Summary

Check the new bundled operator instructions and rerun the actual package locally. Prove the five command outcomes and storage behavior separately on eligible disposable infrastructure before retiring the legacy entry point. [Implementation plan](PR-2.5.11-verify-installer-cutover.md) · [Ticket](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Bundled instructions | The unpacked operator follows checkout-only commands, PowerShell state fields or a broken link | Existing extracted-runbook test, fresh archives and command calls from outside the checkout |
| K3s deployment | Success reflects an old Ready revision or a tag, and retry changes the installation identity | Controlled rollout timeout and same-reference retry, requested and observed revisions, exact OCI index and node-platform proof, identity comparison |
| Storage | Incompatible settings reach a write, restored backups or keys do not match, or a local PV substitutes for encrypted Longhorn | Isolated, reversible storage drift, expected refusal and zero installer writes, real restored bindings, retained files and original key comparison |
| WSL2 and node behavior | Host-local registry, fixture kubectl, fake CSI or two pods on one node are treated as real evidence | Native WSL2 `kubectl` against a real context and clean first install, exact registry pull identities, explicitly different assigned nodes, lock and rename outcomes |
| Retirement | Live coverage is unavailable or shared fake kubectl is removed along with the PowerShell tests | Gate the deletion on documented live results, then search active references and rerun shared Go fixtures and exact bundle checks |

## Existing Coverage and Environment Constraints

The Go K3s tests cover read-only Check, repeatable Prepare, admitted storage, requested readiness, timeout, drift, retry, and recovery. `TestGoInstallerPackagedImageSelection` uses the extracted binary with a fixture kubectl that cannot contact a target. `TestInstallerBundleRunbookLinks` verifies Markdown paths after extraction. The existing Phase 1 real API fixture uses a single node, local PVs and separately provisioned credentials. It cannot pass the Longhorn, cert-manager or multi-node retirement gates. [Research coverage](../research/PR-2.5.11-verify-installer-cutover.md#existing-tests-and-fixtures)

Use the PR 2.5.8 verified bundle revision at `platform/dist/installer-bundles/pr-2.5.8-review-1/` and the PR 2.5.7 receipt plus OCI archives under `platform/dist/workload-images/pr-2.5.7/` as inputs. Linux Go 1.26.5 is available in Ubuntu WSL2 at `/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin`. A Linux-owned temporary extraction or source snapshot avoids mounted-Windows file semantics and excludes the original checkout's unrelated build residue and PR 2.5.9 edits. Materialize exact Framework inputs from the local sibling checkout. [Bundle handoff](PR-2.5.8-bundle-linux-installers-testing.md#artifact-handoff)

The available Docker/Ubuntu host kernel omits iSCSI TCP, no eligible cluster context is configured, and guest access has yet to be established. Treat a separately booted, explicitly disposable guest as a possible route only after confirming current permission to use an available hypervisor, its guest storage and network isolation, and the actual guest kernel, node tools and K3s prerequisites. Do not change the WSL kernel or host hypervisor configuration for this ticket. Check guest `/proc/config.gz` or `/boot/config-$(uname -r)`, `modinfo iscsi_tcp` where modular, `systemctl is-active iscsid`, `command -v cryptsetup`, and `command -v mount.nfs`. A usable node must demonstrate the iSCSI transport and the documented NFS/client capabilities even if the kernel config is not available through those paths. Before installation, prove two distinct schedulable node names, the fixture K3s context and authorization, a ready compatible issuer and Longhorn/Traefik profile, and exact image reachability from the fixture nodes. Keep production, unknown, and personal credentials outside all commands. [Concrete host observations](../research/PR-2.5.11-verify-installer-cutover.md#dependencies-and-operational-constraints) · [Cluster contract](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites)

## Failing Test First

- Name and location — Extend `TestInstallerBundleRunbookLinks` in `platform/internal/buildtool/installer_bundles_test.go`.
- Arrange/Act/Assert — Package the real instructions with the existing `installerPayload` and strict extraction helpers. Require the unpacked K3s entry guide to communicate use of disposable beta test data and a possible fresh installation, preserve its Supabase SQL/config links, and link to the Linux/WSL2 evidence path for the actual Go storage fields and two-node probe. Run the augmented test before changing the Markdown.
- Expected pre-fix result — The entry guide lacks the pre-v1 policy and its linked detailed storage examples rely on retired-format PowerShell state shape. Write no production change until the expected new regression reproduces. Deleting the legacy entry point itself has no red behavioral test, because public lifecycle behavior is reused and acceptance of the retirement is gated by live evidence.

## Tests to Add or Update

### 1. Exact packages and fixture lifecycle

- Use `TestInstallerBundleRunbookLinks`, `TestInstallerBundleReceipt`, `TestInstallerBundleArchives`, and `TestGoInstallerPackagedImageSelection` to cover source and extracted guides, input/digest validation and archive checks. Independently extract both real target archives and verify sidecars, modes, version and architecture, source manifest bytes, image references and common files. Check the unpacked `docs/runbook-supabase.md` points to `cloud.example.yaml` and `supabase-cloud-auth.sql`, the project operator applies the SQL and supplies the issuer, publishable key and database credentials, and the backend applies the application schema.
- Run the existing Check, Prepare, Initialize, Reconcile and Recover Go fixture tests, with fixture kubectl. Verify the package test proves default and both override invocations without exercising GHCR. Preserve the old PowerShell-specific test coverage until the live gate, and preserve shared fake kubectl after removal.

### 2. Required Linux lifecycle on disposable K3s

Use the actual verified bundle from outside the checkout and explicit fixture context `"$context"`, issuer `"$issuer"`, public hostname, input paths and ingress/Postgres Secret names from the unpacked guide. Set `backend_image` and `engine_image` to the two node-reachable digest overrides; validate they address the exact retained indexes with the correct node-platform mappings before relying on the workload observations. Never retain raw Secret payloads, Share Manager Pod specs, generated fixture credential files or raw kubeconfig. Use actual resource names/UIDs, scoped status and equality booleans.

1. Run `./loomspan-installer check --context "$context" --cluster-issuer "$issuer"` before Prepare. Capture context and verified/missing/unverified results, and prove the fixture installer actor made no mutations via existing metadata-only audit if available or a scoped read-only test actor and before/after checks on installer-owned resources. Keep physical storage conclusions unverified until the live probe.
2. Run `./loomspan-installer prepare --context "$context"` twice, provisioning generated ingress TLS and Postgres inputs between runs. Compare namespace and input Secret UIDs and preserved engine restricted admission. Follow the packaged Supabase/Postgres input steps for the selected disposable auth/database system. Do not substitute the application's migrations for the auth SQL.
3. Run `initialize` with the config, fixture Secret selectors and both image overrides from the unpacked guide. Use a real hidden terminal for the passphrase. Require actual Ready/current backend and engine and the exact Console URL. Record the management shared/history PVC/PV/Longhorn names and UIDs, encrypted flags, trace projection, and retained scope of the relevant resources. Confirm `Engine Console connected` after actual authenticated connection. Compare both exact runtime image manifests to the retained pointer chain. If runtime `imageID` represents an image config digest, map it through the preserved manifest/config digest descriptors rather than reporting it as the platform manifest digest. Observe existing public HTTPS browser/REST/MCP routes and the internal engine boundary.
4. Run `./loomspan-installer reconcile --context "$context" --backend-image "$backend_image" --engine-image "$engine_image" </dev/null`. Record stable no-op deployment/pod, storage, and credential identities, preserving saved content. Inject a reversible mismatch in a fixture storage object already checked by `matchesStorageClass` or `readLonghornBinding`. Prefer a temporary nonempty `mountOptions` on the dedicated RWX StorageClass if its API accepts the patch, with original value recorded, no PVC provisioning during the mismatch, and an explicit restoration. When unavailable, use another reversible fixture mismatch with the same asserted invariant, never delete claims or modify encryption keys for this test. Reconcile must refuse before workload or persistent writes. Require matching live Deployment generation/UID and storage relationships after refusal and after the fixture field is restored.
5. Request an actual new rollout revision with an alternate fixture registry path for known verified bytes. Before apply, establish a temporary pull hold for the alternate engine reference and confirm it prevents readiness even with the fixture's caching behavior. Run Reconcile with `--rollout-timeout` suited to observing the deterministic hold. Require nonzero result with the stalled deployment and no success URL. Restore registry access, retry the exact same desired references, and require the requested UID, generation, desired template, controller observed generation, and Ready updated replica state. Compare durable IDs and contents to the pre-hold snapshot. If a controlled hold does not affect the new revision, do not count the run as timeout evidence.
6. Seed a known fixture application and save matching PostgreSQL, shared RWX and history RWO backups. Prepare a replacement fixture installation, restore the two detached encrypted copies and matching database, and run the documented `recover` with original passphrase and both image overrides. Check that the original protected variable key matches the key Recover restores, that history and known data remain accessible, and that replacement-cluster TLS and Console credentials are fresh. Where testing the deliberately empty history path, use separate disposable restored input and `--empty-history`, leaving the original history backup available. Exercise a fixture-only restore hold that leaves both Kubernetes readiness probes functional, for example a reversible transport delay limited to backend engine Console dial in the disposable fixture network. Use the signed-in scoped application view to observe actual restoring/non-serving status when the CLI prints `Cluster recovery complete`, the Console URL, and the instruction to check Serving status. Then release the hold and confirm the expected application revision becomes serving. If no hold can be placed independently of kubelet readiness, or the serving state is not independently observed, record this check as pending.

### 3. Required independent WSL2 first installation

Run the correct Linux archive from an unpacked directory in Ubuntu WSL2 and use the actual native `kubectl` on PATH. Prove `kubectl config get-contexts "$context"` and `kubectl --context "$context" get nodes` refer to the designated disposable cluster with an unused installation. Use separate clean fixture inputs and the verified image overrides. Execute Check, Prepare, Secret provisioning and Initialize with the native binary. Record WSL kernel/architecture, binary SHA-256, context, node identities, live rollout readiness and actual running image identities. An earlier fixture-backed WSL test provides package evidence only.

### 4. Required shared volume probe on two actual nodes

Follow the detailed trace probe guide using the restricted pod identity and the shared subdirectory and engine claim. Capture both Ready pod UIDs and distinct `.spec.nodeName` values and the bound encrypted Longhorn source. Write a unique fixture marker through a temporary path, rename it on the management node, and verify expected committed contents and absence of the temporary name on the engine node. Hold a real exclusive lock on management, wait for `held`, and require the engine's nonblocking `flock -E 91` to return exactly 91. Release in the first terminal, wait for the holder to exit and require a second engine lock to return 0. Confirm I/O errors and same-node scheduling cannot satisfy the assertions. Clean up the unique fixture probes and files. Keep the direct NFS Service and endpoint refusal checks scoped to their documented network boundary.

### 5. Retirement reference and final package check

After tests 2–4 pass, remove the old installer and tests exclusively dependent on it. `rg -n 'install\.ps1' .github docs platform` must show no active usage, workflow invocation or shipped installer documentation referring to the script. If the search is empty, its exit 1 is expected. Review remaining historical references separately and verify the shared Go fixture still runs. Build fresh final archives and repeat extraction, links, modes, checksums and exact image mapping. Record the bundle and interface evidence for PR 2.5.17. Repeat live affected stages if any executable, manifest, or command behavior changed since the rehearsal.

## Safe Verification Commands

- Focused red, then green — `go -C platform test ./internal/buildtool -run '^TestInstallerBundleRunbookLinks$' -count=1`.
- Related packaging — `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m` in the exact-pin snapshot.
- Related lifecycle in WSL2 — `go -C platform test ./deploy/k3s -run '^TestGoInstaller' -count=1 -timeout=15m`; the opt-in package smoke additionally requires the extracted CLI and its real receipt paths below. Use the Windows `./deploy/k3s -count=1 -timeout=20m` path with PowerShell available if the shared/legacy harness changes, and record actual ACL or execution constraints. The earlier Windows combined suite passed, but only a rerun is current evidence for a changed harness.
- In the isolated snapshot set `local_framework`, `receipt`, and `output` to absolute paths to the local sibling checkout, original PR 2.5.7 receipt and a new stable output directory under the ignored bundle output tree. The release value at this ticket is `1.0.0-beta.10-SNAPSHOT`.

```sh
go -C platform run ./internal/buildtool framework-inputs materialize --source "$local_framework"
go -C platform run ./internal/buildtool installer-bundles --workload-receipt "$receipt" \
  --output "$output" --expected-version 1.0.0-beta.10-SNAPSHOT
```

- From the WSL2 shell, set `snapshot`, `output` and `receipt` to their absolute WSL paths and use the temporary native toolchain. Validate both checksums, extract to a Linux-owned temporary directory and exercise the actual unpacked CLI. SHA-256 checks do not contact public registries.

```sh
export PATH="/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin:$PATH"
extract=$(mktemp -d)
for arch in amd64 arm64; do
  archive="loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-$arch.tar.gz"
  ( cd "$output" && sha256sum -c "$archive.sha256" ) || exit 1
  tar -xzf "$output/$archive" -C "$extract" || exit 1
  go version -m "$extract/${archive%.tar.gz}/loomspan-installer"
done
amd64="$extract/loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-amd64"
arm64="$extract/loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64"
diff -r -x loomspan-installer "$amd64" "$arm64"
outside=$(mktemp -d)
( cd "$outside" && "$amd64/loomspan-installer" --version && "$amd64/loomspan-installer" --help )
LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd64" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt" \
  go -C "$snapshot/platform" test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m
```

- Run `git diff --check` and `git diff --cached --check`. Preserve unrelated pending PR 2.5.9 changes. Keep the local tests separate from configured-cluster operations until an eligible target is established. No GHCR pull, publish, remote sync or production operation is part of this ticket.

## Optional Developer Checks

None. Native Arm and public distribution checks belong to their later tickets. The actual Linux lifecycle, WSL2 first install, post-retirement runbook exercise and two-node test are required here.

## Exit Criteria

- [x] The red documentation regression fails for the expected missing policy and then passes, with real bundled guides and both checksum pairs verified.
- [x] Both verified indexes and actual installed workload, volume, claim and credential identities are recorded with credentials excluded.
- [x] Linux dry refusal, real rollout timeout/retry and cluster-ready versus application-restoring observations pass, and separate WSL2 first install and distinct-node lock/rename checks pass.
- [x] Verified live evidence predates retirement. The final package and fixture checks pass, and artifact receipts and scoped evidence are available to PR 2.5.17.

## Implementation Verification

- Expected red — `go -C platform test ./internal/buildtool -run '^TestInstallerBundleRunbookLinks$' -count=1` failed for the missing beta policy, Go storage identity path and POSIX probe. An intermediate run found the literal `bootstrap.json` field absent from prose. The corrected extracted-runbook test passed in the related WSL2 package run.
- PASS — WSL2 source snapshot `/tmp/loomspan-pr2511.yrrz0NVr/source` used `git archive c239c25` and overlaid only `docs/runbook-k3s.md`, `platform/deploy/k3s/README.md` and `platform/internal/buildtool/installer_bundles_test.go`. `go -C platform run ./internal/buildtool framework-inputs materialize --source /mnt/c/opendev/code/loomspan-framework` verified all 233 files at Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The original checkout and pending PR 2.5.9 edits were preserved.
- PASS — `go -C platform run ./internal/buildtool installer-bundles --workload-receipt "$receipt" --output "$output" --expected-version 1.0.0-beta.10-SNAPSHOT`, with the paths below. Verified both sidecars using `sha256sum -c`. `file`, `go version -m` and `test -x` confirmed Linux ELF targets, amd64 v1 and arm64 v8.0 tuning, static builds and executable permission. `diff -r -x loomspan-installer "$amd64" "$arm64"` found identical shared payloads. `cmp` and `diff -r` matched the runbooks, SQL, sample YAML and manifest inventory to the clean source snapshot. Both executable payloads were byte-identical to the retained PR 2.5.8 review-1 executables. `sh -n` parsed two Go storage and six trace-probe snippets from the extracted guide.
- PASS — From an empty WSL2 directory, extracted amd64 `loomspan-installer --version` and `--help`. `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd64" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt" go -C platform test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m` passed bundled defaults and both loopback overrides with fixture kubectl.
- PASS — `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m` and `go -C platform test ./deploy/k3s -run '^TestGoInstaller' -count=1 -timeout=15m` on the clean WSL2 snapshot. The complete Go installer fixture selection passed in 65.291 seconds.
- PASS — The first cached-image lookup did not find the raw manifest digest as a Docker image name. Repulled the exact backend arm64 manifest from the existing disposable loopback registry using `docker --context desktop-linux pull --platform linux/arm64 "$child"`. `docker --context desktop-linux image inspect --format '{{.Id}} {{.Os}} {{.Architecture}}' "$child"` matched config digest `sha256:9cf982d964ab2467c29cde194a4890f827fd0f9034f94d10af923e6d86393e20` and `linux arm64`. `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount "type=bind,src=$bundle,dst=/installer.tar.gz,readonly" -w /tmp --entrypoint /bin/sh "$child" -ec 'tar -xzf /installer.tar.gz; mkdir -p /tmp/outside; cd /tmp/outside; /tmp/loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64/loomspan-installer --version; /tmp/loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64/loomspan-installer --help'` passed the extracted arm64 version and help in emulation.
- PASS — `git diff --check`, `git diff --cached --check`, and `git diff --exit-code -- platform/deploy/k3s/install.ps1 platform/deploy/k3s/installer_test.go`. The PowerShell script and its test harness remain in place. Their Windows fixture suite was not repeated because neither changed.

### Pre-retirement artifact handoff

The exact retained `receipt` is `platform/dist/workload-images/pr-2.5.7/workload-images.json`. The verified `output` is `platform/dist/installer-bundles/pr-2.5.11-pending-verified/`. Both bundles carry backend index `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` and engine index `sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a`. The amd64 fixture validated the actual defaults and override references. Current archives are suitable for resuming the rehearsal. PR 2.5.17 needs post-retirement bundles after the live gates pass.

| Archive | SHA-256 |
| --- | --- |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-amd64.tar.gz` | `59eba4ededfc4d9b4821b02d288457566c567673649ac6bc10d7e8f1d61fb63e` |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64.tar.gz` | `9474c3f020a3775f7038fe70e1041949d6a6d353388db24c2f3822372293e4c6` |

### Initial fixture constraints and host recovery

The first qualification found no WSL2 kubeconfig, no QEMU executable, no usable `/dev/kvm` as the default Ubuntu user, and insufficient permission for `Get-VM`. The stock WSL2 node kernel reports `CONFIG_ISCSI_TCP` and `CONFIG_SCSI_ISCSI_ATTRS` unset. A subsequent scoped Docker runner made it possible to boot guests on a separate Linux kernel. The rehearsal paused when the Windows host volume ran critically low on space while checkpointing the still-unused guests.

### Disposable guest qualification

- Built QEMU 7.2 userspace in disposable Docker image `loomspan-pr2511-qemu:8aa3f6` from Debian Bookworm. The scoped offline device test passed `KVM_GET_API_VERSION` and `KVM_CREATE_VM` with `--device /dev/kvm:/dev/kvm:rw` and `--network none`. No QEMU packages were installed on the host.
- Verified the Ubuntu Noble cloud image with its official SHA-256 `04e8f2461a16a44e78a370284471f29616cdd9baf1893df25807b71f985b6c94`. Booted two guests with separate private disks and named nodes `loomspan-k3s-node-11` and `loomspan-k3s-node-12`. Both reported Ubuntu 24.04.5 LTS, kernel `6.8.0-147-generic` with `iscsi_tcp` loaded, active `iscsid`, `/usr/sbin/mount.nfs` and `/usr/sbin/cryptsetup`. Private connectivity from `192.168.240.11` to `192.168.240.12` and both guests' access to the existing loopback fixture registry passed.
- Verified the K3s release binary SHA-256 `267d18da7b3c837d82283f0588fb9031a8a6ff3c0dac772c260c40852ce515f6`. Both nodes became Ready on `v1.35.5+k3s1`. Longhorn 1.13.0 reported both managers and CSI plugins Ready, cert-manager 1.21.3 webhook and the private `fixture-pr2511-ca` ClusterIssuer reported Ready, Traefik 3.8.0 reported one Ready replica, and the private PostgreSQL test Pod reported Ready. Enabled metadata-only K3s audit and installed the verified amd64 bundle outside a source checkout on the Linux guest.
- Native Ubuntu WSL2 reached this specific forwarded API at `127.0.0.1:60279` and got HTTP 401 for the unauthenticated `/version` request. This verifies TCP/TLS transport. Authenticated native kubectl and a first installation remain unverified.
- Before either Loomspan namespace existed, the checkpoint step attempted to stop the two disposable guests gracefully to isolate the Linux and WSL2 first-install checks. Late systemd shutdown stalled. Stopping the identified QEMU processes and checking the private virtual disks completed the node 11 checkpoint. During the pending checkpoint, Docker and WSL commands became unresponsive. `Get-PSDrive C` reported 102,383,616 bytes free on Windows, even though the guest virtual drive had reported ample space. Removed only the 621,284,352-byte Windows temporary cloud image downloaded for this rehearsal; its verified copy is already inside the isolated Docker volume. A scoped `docker --context desktop-linux stop --time 8 loomspan-pr2511-qemu-8aa3f6 loomspan-pr2511-s3-8aa3f6` request also stalled.
- After the orchestrator recovered about 3.8 GB free, the read-only `docker --context desktop-linux ps -a --filter name=loomspan-pr2511 --format '{{.Names}} {{.Status}}'` still timed out at eight seconds. Stopped only that probe process. No host service or kernel settings were changed. The second guest checkpoint, restart and scoped stop remain unconfirmed. Recover Docker/WSL access before making further fixture changes.

| Procedure pending at the host stall | Missing evidence at that stage |
| --- | --- |
| Real Linux `./loomspan-installer check`, `prepare`, `initialize`, `reconcile` and `recover` with `fixture-pr2511` | An eligible cluster was qualified before the host disk-space stall. The packaged commands, audit count, mounted encrypted volumes, live requested revisions, node image identities, matched backups and serving status remain unobserved. Storage refusal and rollout timeout/retry remain required against actual resources. |
| WSL2 `kubectl --context "$context" get nodes` and first-install `check`, `prepare` and `initialize` | Native kubectl and loopback API transport are available. The guest checkpoint and authenticated WSL2 first installation were interrupted by the host stall. |
| Two-node restricted `kubectl exec` probe and `flock -E 91 -n` checks | The two nodes existed and qualified. The encrypted Longhorn export was not provisioned by Initialize, so actual cross-node contention, release and rename are unobserved. |
| Removal and references followed by final package exercise | The ticket gates retirement on the preceding live checks. Keep PowerShell and its exclusive tests until those checks pass. |

### Live Linux rehearsal after host recovery

- After the authorized WSL and Docker restart, the original guest disks passed read-only `qemu-img check`. Booting separate lightweight copy-on-write overlays restored both Ready nodes and fixture prerequisites with about 24 GB of actual Windows host headroom. The runner started only the PR 2.5.7 loopback registry and PR 2.5.11 guests. Two unused full/partial checkpoint copies were removed after confirming the active overlays use the verified original disks as their backing files. Removed the superseded `pr-2.5.11-pending` archive pairs. The verified pre-retirement bundles, original guest disks, active overlays, and exact PR 2.5.7 artifacts were retained.
- **Check passed live.** From the unpacked Linux guest bundle, `./loomspan-installer check --context fixture-pr2511 --cluster-issuer fixture-pr2511-ca` verified seven API prerequisites and identified the physical checks as unverified. Metadata-only API audit recorded seven reads and zero writes for the installer actor. Both Loomspan namespaces were absent before and after Check.
- **Prepare passed live, including repeat.** Both namespace UIDs survived the second apply, the engine label stayed `restricted`, and both operator-created input Secret UIDs were unchanged. Namespace UIDs were `da705fff-9bee-4a81-a60e-c17d7251f5f4` and `4c39d09b-bc2e-4503-acf6-1eeff4b47f1b`. Input Secret UIDs were `fbee1bfa-bb87-4b08-9cd4-6f06ae4da82c` and `7ca76cfc-476a-4413-9316-ac20e6096b8f`.
- **Initialize reached durable storage and backend readiness.** The packaged command used the fixture context and two digest overrides, a PTY for the passphrase, and `2Gi` for each filesystem. Both bootstrap Jobs completed. Both retained PV/Longhorn volumes reported encrypted, with modes RWX and RWO. The engine trace PV projected only `/pvc-4aec45c0-a1cb-4f54-b690-d84e4694b759/engine-traces` through the verified NFS Service. The live backend mounted traces with NFSv4.1 and `local_lock=none`, its configuration read-only over NFSv4.1, and its separate application history ext4 read/write.

| Object | UID | Identity |
| --- | --- | --- |
| `loomspan-data` PVC | `4aec45c0-a1cb-4f54-b690-d84e4694b759` | `pvc-4aec45c0-a1cb-4f54-b690-d84e4694b759` |
| Shared PV and Longhorn volume | `f53906e6-46b6-457b-9939-9b0430d5da3b` / `5b293655-6c3f-4f9a-9e32-c5868ab08206` | Retain, encrypted RWX |
| `loomspan-history` PVC | `256c1281-b91b-48bc-9cdf-7a84d3129064` | `pvc-256c1281-b91b-48bc-9cdf-7a84d3129064` |
| History PV and Longhorn volume | `66eb72f3-be1e-4fb0-a85a-cab8ba1e80c4` / `fd1b893a-4c20-4c1f-b474-f8e858bce763` | Retain, encrypted RWO |
| NFS Service | `b64119d8-dd14-43a5-8ec0-7c2008207da0` | `10.43.197.100` |
| Engine trace PVC and PV | `6bcdf013-4190-4610-abb4-6b8320f8e424` / `1f7d314f-d179-45b6-a9d1-5e626f0fdbc7` | `loomspan-engine-traces` scoped projection |
| Backend Deployment and Pod | `d1ce0f6b-2d8a-4d42-9ef3-af899ee4a151` / `7dc79f23-902f-42b6-a576-b1147eee25c3` | Generation 1 observed and Ready on node 12 |
| Engine Deployment and Pod | `2b20d5e4-98df-49cc-a287-1c2af672ca36` / `a9d08484-b7ba-4198-baf3-89b021d9780c` | Generation 1 observed, crashloop on node 11 |

The live runtime image IDs reported the two selected index digests. On each actual Pod's node, `k3s crictl inspecti` proved the amd64 config ID and `k3s ctr content get` rehashed the selected amd64 child manifest. The backend child was `sha256:c6e8148dfbbca58758cb36e6587dfcf1e500e078777a06dc0f4f8983cb3cdf9b` and its config `sha256:704504328a20748e8dc36a98e416912f3d33a29416482d192778ef43aaef8c6e`. The engine child was `sha256:2dd0025295b1d9f67e643e6a074ae47b369891406e77523ce4134903fd15cb9a` and its config `sha256:006e2134d1c65e497dc0378bc5df760440f00ba13c6c270bfebc5945b57f7b5e`. Both mappings matched the retained OCI receipt.

- **Two-node storage probe passed live.** The exact POSIX blocks extracted from the installed runbook mounted the encrypted shared volume. Management Pod `1bdd7bd3-3f1c-46b4-8e00-529ad16f8bdd` was on `loomspan-k3s-node-11` and engine Pod `c6eb3497-6998-4566-8772-ec9b21ebe510` was on `loomspan-k3s-node-12`. Rename contents matched across nodes and the temporary name disappeared. The management holder emitted `held`, engine contention returned exactly 91, and engine acquisition returned 0 after release. The engine probe's direct NFS TCP attempts to both the Service and share-manager Pod were refused with exit 1. The temporary files and both Pods were removed.
- **Engine startup blocker reproduced.** With both engine certificates Ready and the exact candidate image pulled, Spring rejected the manifest argument `--loomspan.cloud.engine.termination-message-path=/dev/termination-log` when binding the strict Framework `LoomspanProperties` prefix. The Java configuration logs reported the property left unbound. Initialize exited 1 with `timed out waiting for requested deployments: loomspan-engine/deployment/execution-engine`. It printed no Console URL and the PTY verified the passphrase never appeared in output. The prior image smoke ran its own arguments without this manifest flag.

### Corrected engine and replacement bundles

- The approved fix gives all Cloud wrapper settings the prefix `loomspan-cloud.engine`. The image smoke reads the exact argument from the shipped manifest, mounts a test termination log writable by the container UID, and compares its UUID to the authenticated Console snapshot. The red run against the original image and original argument reproduced strict Spring binding failure. The rebuilt-image smoke passed mTLS Console authentication, termination UUID equality, wrong-key rejection and SIGTERM.
- The pinned build verified all 233 Framework inputs at `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. All 78 wrapper Maven tests passed. The rebuilt starter JAR SHA-256 was `74cb0ad9f1623777127ef13eb3ab7f43a8c6ae042060cfb645aece02b0e33c00`. The wrapper JAR SHA-256 was `8b560ccd17f4d93f3202e6a010904d703b7fe0e5eda3356847a3585a96cd1b2e`. `TestNamespaceDrainRealPinnedJava` and `TestApplicationDeletionBackendRestart` both passed using that JAR and private disposable PostgreSQL.
- The full verified receipt and OCI archives are in `platform/dist/workload-images/pr-2.5.11-engine-fix/`. The original backend index `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` and its OCI archive bytes remained identical. The rebuilt engine index is `sha256:39fa93cdd5208e8529ebc6948299a0771f9e0e2e789e077692507e44c2eab030`. The exact engine archive SHA-256 is `55fe2deae80ea6c7ac9759b2c974c3970429d8f88a008f8998e9078ba5ebd037`. Both platform manifests were pulled by digest and their wrapped JAR payload matched the pinned build.

| Engine platform | Manifest digest | Config digest |
| --- | --- | --- |
| linux/amd64 | `sha256:84dd2e3374e933be25002734eaaf6a5ad540da9d81c81512e5d69cdcf664582b` | `sha256:64fb63e44299f10b2bf14fabc4fe718e2e0a7b477b37fad7c9a95d62d91780f0` |
| linux/arm64 | `sha256:8a5143737735dcc97e79279d89f7d7d8d4be23a926967baeaff370773457c5a4` | `sha256:0462f27ad724ff5635607bf6723aefcc00d97229a5e1c1fd54d9b6489c61dbd2` |

| Pre-retirement corrected artifact in `platform/dist/installer-bundles/pr-2.5.11-engine-fix/` | SHA-256 |
| --- | --- |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-amd64.tar.gz` | `567c52983744ac6d8fe517a95d27dfa6aaeb495629e7524b1666614a02e51563` |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64.tar.gz` | `8642eef05c44195385b6d265b020a80c0282727f828f964cca2a49f694728ac4` |

Both corrected sidecars passed `sha256sum -c`. WSL2 independently extracted both archives, verified that the amd64 and arm64 executables were static Linux ELF binaries with mode `0755`, and found identical common files across the archives. Both extracted manifests contain the corrected Java argument. The installer executable embeds the engine manifest and changed with that manifest from the original pre-fix archive.

### Live Linux rehearsal with the corrected engine

- **Initialize passed live on retry.** The corrected exact bundle and digest overrides reused the original completed storage record and both original claim UIDs. The same engine Deployment reached observed generation 2 with Ready Pod `d81a9cb9-ac19-451a-aa11-32f0e3f9c2f2` on node 11. Go authenticated Console instance `27b011dc-5278-4d78-a33c-3a0e0aa76931`. The installer printed the Console URL. The public HTTPS Console entry and the MCP protected-resource metadata each returned 200.
- **Reconcile passed live.** The closed-stdin no-op preserved both Pod/Deployment identities, every storage and credential identity tested, and the shared marker bytes. A reversible mismatch in the dedicated RWX StorageClass produced the expected refusal. Metadata-only API audit showed 37 requests, five dry runs, and zero persistent writes. Both workload resource identities and durable state matched before and after refusal.
- **Reconcile timeout and retry passed live.** The alternate private registry endpoint served the same content digest and initially held the real engine Pod in `ImagePullBackOff`. The 45-second Reconcile named only `loomspan-engine/deployment/execution-engine` and withheld the URL. After the fixture relay became available, the exact same request succeeded. Engine Deployment `2b20d5e4-98df-49cc-a287-1c2af672ca36` remained at observed generation 3 and Pod `073656d6-521b-4160-93fd-ea394a84cffa` on node 11 became Ready. The backend Deployment and Pod remained at generation 1 on node 12. The claims, PVs, Longhorn volumes, Secrets and marker bytes again matched. The Pod runtime IDs reported index digests. Containerd in each actual running node rehashed its selected amd64 manifest content against the retained engine and backend child digests above.
- The authorized fixture account created `u1-cutover`, staged and published `AN4KX7OL7L2GJZYMCH56IFOTZJ`, and invoked its prompt-only skill against a deterministic local model. Invocation `7b127967-f19e-4b2d-b831-814fb373ca4e` returned the known fixture result. Both histories recorded the corresponding actions. Pack download and signed saved-upload download each reproduced exact original bytes. A fixture-only trusted issuer CA was mounted in the source backend after the rollout and no-op checks to make these signed requests.
- Both Cloud writers were stopped and the retention CronJob suspended before backup. A matching PostgreSQL custom-format dump and genuine Longhorn backups of the two encrypted volumes completed on the private S3 fixture. Longhorn reported backup sizes 138,412,032 bytes for the shared volume and 142,606,336 bytes for history. The detached history filesystem was mounted read-only during backup and contained the expected SQLite database. Private fixture credentials and backup contents remained inside the disposable environment.

### Independent native WSL2 first installation

Ubuntu WSL2 ran the unpacked amd64 installer from its own Linux filesystem with kernel `5.15.146.1-microsoft-standard-WSL2`, x86_64 and native `/usr/local/bin/kubectl`. The verified executable SHA-256 was `b99151f65f740ac3b1110d55455267948de457bc7d8085a43bc7ba5cac4dbcd1`. Context `fixture-pr2511-wsl` selected the same two separately booted nodes on independent, unused overlays backed by the original pre-install disks. Both installer-managed namespaces were absent before and after Check. Check verified the seven prerequisites. Prepare created fresh namespaces, and separate WSL ingress and database input Secrets were provisioned before Initialize. The first invocation read the newly generated passphrase at a PTY without echo and printed `Full Cloud is ready. Console URL: https://cloud-wsl.fixture.test`. The auxiliary PTY runner used an unavailable Python exit-code API after the installer finished. Repeating the same packaged Initialize with stdin closed exited 0 and confirmed the same ready installation.

| WSL2 fixture object | UID | Live result |
| --- | --- | --- |
| Backend Deployment / Pod | `79ee8f20-7597-4a77-9586-0a99454da118` / `09d746cd-82c6-4fd7-b791-41834e015e3b` | Generation 1 observed and Ready on node 12 |
| Engine Deployment / Pod | `9a3c3eb9-63ae-4d61-94f5-1ae621395b68` / `a39fc016-7aec-4270-9d2b-9ee10975dda4` | Generation 1 observed and Ready on node 11 |
| Shared PVC / Longhorn volume | `d7d2191a-49a0-49e3-9384-3714daf3fa3a` / `54954b6a-6e17-49f6-9c3a-6a251c4e0b03` | Bound to its own encrypted RWX volume |
| History PVC / Longhorn volume | `9fcb1832-0156-4344-b7dc-51e2c4521b1e` / `dcd6423f-58d1-4d25-99cd-40f595875025` | Bound to its own encrypted RWO volume |
| Engine trace PVC | `23ab93c5-84fd-4fc2-8b82-af4e0006960c` | Bound to the trace-only projection |

Both actual Pod image IDs matched the requested indexes. The running nodes' local containerd content matched both exact amd64 manifest and config descriptors above. Go authenticated engine Console instance `a037dd7c-ac56-4a74-a637-3a47b6eb3b8c` over the installed cluster transport.

### Live Linux recovery into a replacement cluster

- The replacement guest overlay booted from the original pre-install disks. It used the private backup target to restore both encrypted volumes and used `pg_restore --exit-on-error` to restore the matching PostgreSQL database. Both new Longhorn handles reported `detached` and `restoreRequired=false` before Recover. The replacement PostgreSQL role got a fresh credential and a separate private CA signed the new cluster TLS credentials.
- From the corrected unpacked Linux bundle, Recover used both digest overrides, original passphrase in a hidden PTY, fresh fixture input Secrets, and both restored Longhorn handles. It printed `Cluster recovery complete`, the Console URL, and the instruction to check Serving status. Both requested Deployments were observed and Ready at generation 1. The original protected key matched the recovered key. The two replacement Console key copies matched each other and differed from the source, and all five workload TLS leaves were fresh.
- A labeled fixture-only hold prevented backend-to-engine Console traffic during Recover while both workload readiness probes remained functional. After Recover succeeded, the backend adopted the synthetic authentication issuer CA for signed browser and REST observation. After ingress caught up to this fixture-only Deployment replacement, the authorized signed-in Chromium view showed `Serving status` as `Temporarily unavailable`. The live scoped REST route reported `temporarily_unavailable`, the expected confirmed publication and no restore failure.
- Removed the hold from both guests and verified the rules were absent. The application automatically returned to `serving` at the original publication, and the signed-in Chromium view showed `Serving`. The live recovery downloaded the byte-identical pack and saved trace. Invocation and operations history responses and the shared marker matched their source bytes. The public Console and MCP discovery returned 200 and public `/readyz` returned 404.

| Replacement cluster object | UID | Identity |
| --- | --- | --- |
| Shared Longhorn volume | `6b5315d2-b704-4d3c-ab52-a701ce5d5839` | `pr2511-restored-shared`, encrypted RWX |
| History Longhorn volume | `f4deb29d-5098-44b4-b767-86d4241e5b21` | `pr2511-restored-history`, encrypted RWO |
| Shared PVC / PV | `086b7f7b-bbaa-42d9-b056-7a362585e17f` / `8e5d6e2a-4897-4db2-8d84-7112088fe3ee` | `loomspan-recovered-data`, Retain |
| History PVC / PV | `51f3fb7a-9aaa-4557-b16a-3fd93a4ac09a` / `eb10bad5-5143-407c-9a54-85ee4f787230` | `loomspan-recovered-history`, Retain |
| Engine trace PVC / PV | `4d8eb34d-5051-400d-8f84-264c8e5ca914` / `6ea91cd0-3bba-4fc8-b46b-3bd41b734a89` | `loomspan-engine-traces`, scoped projection |
| Backend Deployment / Pod | `d7c4906a-dec1-4824-bc72-d6d7553711e3` / `f28d41cb-c68d-4a4e-bfd4-912b5cbe4e7a` | Node 12 after fixture-only issuer trust rollout |
| Engine Deployment / Pod | `93259ea1-871a-4238-adac-0378fe4f8587` / `1ff42fa7-2eab-422c-971a-94489a80cb4d` | Node 11 at observed generation 1 |
| Original variable key in the replacement Secret | `40180434-e88c-4819-b7d8-7b0b2b66e306` | Contents equal |
| Replacement Console Secrets | `1383ec66-1fc0-4094-abd5-c85ec650d13b` / `128f5f4e-71a5-466d-b15a-bd46f5f9b66a` | Same newly generated key |
| Replacement operator ingress and database Secrets | `9d53517d-9b1e-4384-86dc-6d411e0b5073` / `271b28b5-a584-4b60-958c-abf290eb2a45` | Fresh fixture inputs |

The replacement Pods used both exact workload indexes and their expected amd64 manifests and config IDs. Public requests to the exact engine snapshot path returned the Console SPA HTML. The engine uses an internal per-Pod endpoint without an engine Service.

### Final post-retirement bundles for PR 2.5.17

Rebuilt both archives with the standard `installer-bundles` command and the receipt at `platform/dist/workload-images/pr-2.5.11-engine-fix/workload-images.json`. The isolated source used Git object `5a3ec003164bd03628a6698cc23cde8cd3b86144` with this ticket's explicitly overlaid changes and 233 verified Framework inputs. The first build under the checkout carried Go VCS metadata from its parent repository. The final isolated build set `GOFLAGS=-buildvcs=false` for this command to reproduce the live package's build metadata. No repository build flag changed.

| Final artifact in `platform/dist/installer-bundles/pr-2.5.11-final-docs/` | SHA-256 |
| --- | --- |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-amd64.tar.gz` | `093f7fe98c39d3f6c7717ae5155b82ff9a9648a9b9689da876b258eefecffc11` |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64.tar.gz` | `de26e7201fe07bb7b469f4fa06f54801d5b7ac1ca4776f610d8769ba34363492` |

Both sidecars verified from native Ubuntu WSL2. `cmp` and `diff` confirmed that each installer executable, image reference file and Kubernetes manifest was byte-identical to its corrected pre-retirement package. Both archives extract with executable mode `0755` and the expected static Linux architecture. The executable SHA-256 is `b99151f65f740ac3b1110d55455267948de457bc7d8085a43bc7ba5cac4dbcd1` for amd64 and `c4dfc602f621a29d824593d5076c01934eea309304ec333642be6fc38c587eac` for arm64. The preserved backend index is `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120`. The corrected engine index is `sha256:39fa93cdd5208e8529ebc6948299a0771f9e0e2e789e077692507e44c2eab030`.

Both extracted guides named the Go command and WSL2 shell path, disclosed the beta fresh-install policy, and referenced operator-provided Supabase SQL, configuration and credential inputs. The final amd64 command ran `--version` and `--help` outside the unpacked tree. `TestGoInstallerPackagedImageSelection` passed final bundle defaults and both overrides using fixture kubectl in WSL2. The final extracted arm64 command ran its version and help using the verified cached arm64 image under emulation and with network disabled. Native Arm remains PR 2.5.18's acceptance.

The first post-retirement suite found that the documentation rewrite had changed the tested bundled Recover link text. Restoring its existing label passed `TestInstallerBundleRunbookLinks`, and both bundles were rebuilt and rechecked. The linked URL and installer executable bytes matched across those builds.

With pinned Linux Go in the final source snapshot, the complete K3s package passed in 102.236 seconds as part of `go -C platform test ./deploy/k3s ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m`. The hosted Framework fixture in that combined run failed at `git archive` because the source snapshot was inside the original checkout and lacked its own Git tree. The buildtool, release and installer command verification passed from the real checkout under WSL2 and on Windows using `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m`. The WSL2 run included the hosted Framework local Git fixture. The same complete K3s package passed in 778.496 seconds in the first combined Windows invocation. The K3s harness was identical across the link-label correction, and both focused Windows shared-dispatch tests passed afterward with `go -C platform test ./deploy/k3s -run '^TestGoInstaller(CheckBeforePrepare|PrepareRepeat)$' -count=1 -v -timeout=3m`.

The final amd64 bundle was unpacked on the replacement Linux guest. The bundled SQL and YAML paths and beta disclosure checked out. Following its actual `./loomspan-installer check --context fixture-pr2511 --cluster-issuer fixture-pr2511-replacement-ca` procedure passed with seven audited reads and zero writes. It reported the remaining physical observations as unverified by Check itself.

The retired entry point and its exclusive harness were removed after the live confirmations. The active search `rg -n 'install\.ps1' .github docs platform ai/thoughts/phases` was empty. The extracted final bundles omit the script and its active documentation. The isolated fixture, OCI receipt and archives, earlier and final checksum-verified bundle pairs, and nonsecret evidence are available for independent review. The superseded VCS-metadata build, preview, completed build snapshots, temporary WSL credential copies, and obsolete checkpoints were cleaned after their evidence was recorded.

# PR 2.5.11 Code Review — Cycle 2

## Scope and Repository State

Reviewed the complete ticket-scoped worktree against Cloud `5a3ec00` on local `main`, including the installer removal, active runbooks, the Cloud wrapper and all configuration callers, shared Go tests, untracked research and plans, and the retained final archives and OCI receipt. The staging area was empty. Framework inputs remained pinned to `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. No Framework source changes or public operations were part of the review.

## Findings

### [P2] Keep the deployed retention and engine security contracts covered in Go

- Location — [Go deployment graph](../../../platform/deploy/k3s/deployment_test.go#L30) and [fresh bootstrap state test](../../../platform/deploy/k3s/initialize_test.go#L441).
- Trigger and impact — Retiring the PowerShell test removed independent checks on the CronJob cadence, overlap prevention and worker access, engine workload guards and engine discovery permissions. The Go fixture checked that retention objects existed, and the installer compared admitted values against its own templates. A bad template could therefore enter a shipped archive while the Go test stayed green.
- Evidence — In an isolated copy, changing `retention.yaml` from `*/5` to `*/50` passed the original surviving deployment graph test. After correcting the fixture, the same mutation failed at the UTC five-minute contract assertion. The unchanged manifest passed.
- Fix — Assert the stable retention schedule, private Service, worker image, mount and credential boundaries, and workload apply ordering. Preserve the engine drain and restricted workload settings, private ingress peer and port, exact discovery role and subject, and all five independent certificate identities. Exercise fresh Initialize against an existing retention CronJob and require zero provisioning writes. Preserve the Go fixture dispatch and leave old PowerShell-only invocation and staging details retired.

## Findings Resolved in This Context

Restored the lost assertions in two existing fixture tests. The runtime source, bundle payloads, and cluster state remained unchanged. The rest of the retired assertions map to surviving tests for passphrase provisioning and recorded bindings, ConfigMap immutability, scoped key copy and cleanup, refusal before writes, history recovery, timeout rollout, repeated Prepare and Reconcile, and retained packaged default and override selection. The legacy-only assertion on preflighting a retention CronJob before cert-manager, and the old standalone MCP audience field, describe obsolete implementation details. Current routing, origin, and browser and MCP behavior retain independent coverage.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code or artifact | Verification | Result |
| --- | --- | --- | --- |
| Five real Linux CLI outcomes, unsafe storage refusal, timed-out revision and retry, and application restoration separate from cluster readiness | Retained live-tested manifests and installer binary, Go generation waiter and persisted storage identities | Implementation records real commands and red/green results. Review independently observed the recovered Ready Deployments on nodes 12 and 11, expected index digests, recovered PVC/PV/Secret UIDs through metadata, successful Console connection, Console/MCP discovery HTTP 200 and public readiness HTTP 404. | Implemented |
| Native WSL2 first install from the packaged CLI on unused storage | AMD64 executable and independent installation evidence | Recorded separate WSL2 context, overlay and storage IDs. Review checked exact retained executable identity, then executed the extracted installer and both image-selection paths on WSL2 with fixture kubectl. | Implemented |
| Two-node encrypted RWX lock and rename verification | Scoped POSIX probes with explicit node placement and trace-only mounts | Live records identify both probe Pods and two distinct node names, atomic rename and cross-node visibility, contention exit 91, successful lock after explicit release, and refusal of direct NFS connections. | Implemented |
| Retired installer, current unpacked runbooks and stable release handoff | Removed `platform/deploy/k3s/install.ps1`, retained unrelated PowerShell tooling, final archives | No active installer reference. Both actual archives matched checksum, architecture, executable build, manifest and runbook bytes, exact linked workload indexes and shared payload. | Implemented |
| Developer-approved Cloud wrapper fix with unchanged Framework pin and original backend image | `loomspan-cloud.engine` configuration, updated shipped argument and image smoke, corrected two-platform OCI receipt | Real Docker smoke started the retained image with the shipped argument, authenticated over mTLS and matched the termination UUID to the response. Independently rehashed both OCI archives, both indexes and the four manifest/config pairs. The backend archive digest equals the PR 2.5.7 original. | Implemented |

## Active Project Guardrails

No active design-lens entries. The Cloud-owned prefix changes directly without backward compatibility aliases. The wrapper preserves Framework's strict binding and authentication requirements. Browser, REST, and MCP remain on the public Cloud origin, and the engine remains internal. Live corroboration used the designated isolated recovery fixture, bounded to metadata and documented read checks.

## Open Questions and Assumptions

No unresolved design decisions in the reviewed scope. The historical end-to-end fixture execution is required evidence and is corroborated by artifact byte identity and read-only observations. A second mutation of the disposable backup and recovery environment would duplicate that exercise and was not run.

## Verification Results

- PASS — Pinned Ubuntu WSL2 `go -C platform test ./deploy/k3s ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=12m` after both fixture edits. Installer, buildtool, and release passed, and the installer command compiled.
- PASS — Windows `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitialize(DeploymentGraph|StateFault)$' -count=1 -timeout=5m` after both edits.
- PASS — Focused pinned Linux `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeDeploymentGraph$' -count=1 -v -timeout=4m`. The positive fixture passed and the isolated schedule mutation failed on the restored assertion as expected. Both scratch mutation copies were removed.
- PASS — WSL2 `sha256sum -c -- *.sha256` in the final archive directory, followed by extraction, actual amd64 `--version` and `--help`, and `go -C platform test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m` using the retained receipt. Bundled defaults and dual overrides both passed. The scratch extraction was removed.
- PASS — `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64` using the cached backend arm64 child with a read-only mount of the final arm64 bundle. The unpacked binary returned `1.0.0-beta.10-SNAPSHOT` and its help exited successfully. Docker reported the selected config digest `sha256:9cf982d964ab2467c29cde194a4890f827fd0f9034f94d10af923e6d86393e20`.
- PASS — `python -` read-only archive inspection. Both archive SHA-256 sidecars, 29 file entries per archive, common-file parity, exact checkout manifest/runbook bytes with checkout line endings accounted for, ELF64 machines, mode 0755, both exact executable digests, the corrected embedded engine argument, and workload references matched. Both OCI archive hashes and byte-addressed index, manifest, and config descriptors matched the receipt.
- PASS — `pwsh -NoProfile -File execution-engine/verify-image.ps1 -Image REF -FrameworkVersion 1.0.0-beta.10-SNAPSHOT`, where REF was read from the retained engine receipt. Startup, authenticated snapshot and termination marker, wrong key refusal and SIGTERM completed.
- PASS — `docker --context desktop-linux exec loomspan-pr2511-qemu-8aa3f6 /bin/bash /guest/run-guest.sh live-recovery-metadata.sh`. Actual engine generation 1 and backend generation 2 both reported Ready and observed generations matched. The replacement claims, PVs, Pod identities and exact image indexes matched the retained handoff. Public browser and MCP discovery returned 200 and public `/readyz` returned 404.
- PASS — `git -c core.safecrlf=false diff --check`, the corresponding cached check, `gofmt -l platform/deploy/k3s/deployment_test.go platform/deploy/k3s/initialize_test.go`, and the active reference search for both the retired entry point and obsolete properties.

## Residual Risks and Optional Developer Checks

None required from the developer for this scope. Physical Arm and public distribution remain governed by PRs 2.5.18 and 2.5.19. Review did not modify or remove the authorized disposable cluster and left the final handoff files available.

## Disposition

- `fixes-applied`. A fresh independent cycle must review the restored Go coverage before commit.

# PR 2.5.11 Code Review — Cycle 3

## Scope and Repository State

Reviewed the ticket-scoped working tree from local `main` at `5a3ec003164bd03628a6698cc23cde8cd3b86144`. The index was empty. The scope included the Cloud engine property and shipped startup probe, the packaged runbooks, the retired PowerShell entry point and its exclusive tests, the retained Go deployment and bootstrap checks, and the live rehearsal and artifact handoff. The prior Cloud publisher commit and Framework sources are outside this diff. [Ticket](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Implementation plan](../plans/PR-2.5.11-verify-installer-cutover.md)

## Findings

No actionable findings.

The engine argument and all wrapper consumers use the Cloud-owned property namespace. No application transport, credential, or Framework binder behavior changes alongside it. The network-disabled image test reads the deployment argument and compares the termination marker against the actual authenticated instance. The shared Go fake kubectl remains in use for the lifecycle suite. Its deployment graph checks runtime mounts, retention, service and workload isolation, TLS scopes, and discovery RBAC. Existing Go cases continue to exercise initial and interrupted bootstrap, storage and key reuse, reconciliation, refused drift, rollout and restoration. [Shipped argument](../../../platform/deploy/k3s/manifests/engine.yaml#L29) · [Engine smoke](../../../execution-engine/verify-image.ps1) · [Go deployment graph](../../../platform/deploy/k3s/deployment_test.go#L30)

## Findings Resolved in This Context

None. No implementation files or artifact bytes changed in this review.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code and runbook evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Linux Check, Prepare, Initialize, Reconcile and Recover with refusal, retry and application recovery observation | The entry guide uses the packaged CLI. The corrected engine manifest supplies a wrapper-owned argument compatible with the strict Framework binding. The Go fixture checks the deployed graph and scoped startup gates. | Step 4 recorded read-only Check, repeat Prepare, real storage preservation, refusal, requested-revision timeout and successful retry, and a signed Console recovery transition. I checked the corrected image against the actual manifest argument, reviewed the negative-path evidence, and independently matched the replacement Deployments, image indexes and claims to the documented identities. Public Console and MCP discovery returned 200, and public `/readyz` returned 404. | Implemented |
| Independent native WSL2 first installation | The entry guide names the WSL2 shell, matching Linux bundle, and explicit context. | The retained evidence records the first install on unused overlays, generation-1 Ready workloads with distinct encrypted claim identities, and actual node-local image manifests and authenticated engine discovery. I ran packaged amd64 help, version and both image-selection paths inside native Ubuntu WSL2. | Implemented |
| Encrypted two-node storage proof | The detailed guide verifies the encrypted Longhorn resources and requires distinct nodes, held-lock exit 91, successful retry and rename visibility. It separately checks direct NFS refusal using a remote completion line. | The observed probe used two named nodes and recorded both probe pod UIDs, atomic rename visibility, contention 91 and released acquisition 0. I checked those outcomes and the bounded probe commands against the guide. The replacement's independently read trace, shared and history claims were all Bound. | Implemented |
| Post-retirement bundled instructions and identity continuity | The bundle names the Go CLI, operator-supplied Supabase inputs, matched Postgres/Longhorn recovery, the explicit empty-history choice and the beta fresh-install policy. The old installer is gone without removing unrelated PowerShell build and smoke tooling. | Both retained final archives passed sidecars, mode, ELF and common-content checks. Their executables, image-reference files and Kubernetes manifest bytes match the corrected pre-retirement pair. Both engine payloads carry the pinned starter. Packaged fixture defaults/overrides and offline emulated arm64 help/version passed. The final packaged Check ran against the replacement fixture in Step 4. | Implemented |

The original backend OCI archive and index remain byte-identical. The verified replacement engine index is `sha256:39fa93cdd5208e8529ebc6948299a0771f9e0e2e789e077692507e44c2eab030`. The final amd64 and arm64 bundle hashes are `093f7fe98c39d3f6c7717ae5155b82ff9a9648a9b9689da876b258eefecffc11` and `de26e7201fe07bb7b469f4fa06f54801d5b7ac1ca4776f610d8769ba34363492`. [Live and final-artifact evidence](../plans/PR-2.5.11-verify-installer-cutover-testing.md#final-post-retirement-bundles-for-pr-2517) · [Packaged runbook](../../../docs/runbook-k3s.md) · [Shared-volume procedure](../../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking)

## Active Project Guardrails

- No additional Design Lens constraints are active. The Cloud property is replaced directly and Framework remains on the verified commit. The installed HTTPS boundary continues to serve browser, REST and MCP over the shared public host. The engine peer and readiness endpoints remain within their established scopes. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)
- Verification compares credentials only within the existing operator boundary. No data fidelity rule, authentication or authorization behavior changed. My read-only cluster queries selected only nonsecret deployment, claim and routing metadata. [Repository guidance](../../../platform/AGENTS.md)

## Open Questions and Assumptions

- None affecting this ticket. Both completed live installations and the restored cluster are explicitly disposable. Artifact and fixture paths were taken from the scoped handoff.

## Verification Results

- PASS — `go -C platform test ./deploy/k3s ./internal/buildtool ./internal/release ./cmd/loomspan-installer -count=1 -timeout=20m` from the checkout under pinned native Ubuntu WSL2. The installer package passed in 76.307 seconds and buildtool in 42.177 seconds.
- PASS — `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt" go -C platform test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m` on the exact final extracted amd64 CLI. Both bundled defaults and dual local overrides passed. Both archives passed `sha256sum -c`, `file`, `go version -m`, `stat`, `cmp` and recursive payload comparison. The unchanged `ingress.yaml` was compared against Git object bytes, which account for three Windows checkout CRLF conversions.
- PASS — `./execution-engine/verify-image.ps1 -Image $image -FrameworkVersion $receipt.frameworkVersion` against exact local amd64 child `sha256:84dd2e3374e933be25002734eaaf6a5ad540da9d81c81512e5d69cdcf664582b`. The digest-only cache lookup first missed, then a verified private loopback pull supplied the exact child. Runtime verification covered startup, an authenticated matching termination marker, management mTLS, the wrong-key refusal and SIGTERM. The test container network was disabled.
- PASS — Independent Python tar, digest and JAR inspection of both retained OCI archives and both final installer archives. Each OCI index, platform, config, layer and extracted workload payload matched its receipt. Both engine JARs matched the pinned starter. The final archive pair has identical 28 common files, verified source manifests and runbooks, canonical GHCR digest strings, and the exact two binaries and manifests used live. An initial raw Windows working-tree comparison stopped at the checkout-only CRLF conversions in `ingress.yaml`. The independent recheck using the Git blob passed.
- PASS — `docker run --rm --pull never --network none --platform linux/arm64 --mount ...` with the exact local arm64 backend child and the final installer archive mounted read-only. The archived arm64 executable returned the expected version and help outside its extracted directory under emulation.
- PASS — Read-only `sudo -n k3s kubectl --context default --request-timeout=10s ... get` through the retained scoped runner and guest SSH identity. The two named K3s nodes were present. Both replacement Deployments had the documented UIDs and image digests, observed generations 2 and 1, and one Ready replica each. All three PVCs were Bound at their documented UIDs. The first unprivileged guest lookup was denied by the default K3s kubeconfig mode. The scoped existing guest administrator query passed without displaying kubeconfig contents.
- PASS — `curl.exe --noproxy '*' --connect-to 'cloud.fixture.test:443:127.0.0.1:60725' --max-time 10 -ksS -o NUL -w '%{http_code}' ...` returned 200 for Console and MCP discovery and 404 for internal readiness. This check observed loopback routing against the existing private fixture.
- PASS — `git -c core.safecrlf=false diff --check`, `git diff --cached --check`, and the active-path `rg` for the retired installer and old wrapper setting. No references remained in the searched active directories. The WSL extraction and engine smoke removed their temporary inputs.
- NOT RUN — A second mutating cluster lifecycle. The captured rehearsal, exact live-to-final runtime payload equality, independently exercised shipped argument and packaged selection, and fresh read-only observation establish the required cutover evidence.

## Residual Risks and Optional Developer Checks

- No optional developer check was added. Native Arm deployment belongs to PR 2.5.18 and public release verification belongs to PR 2.5.19. [Release phase](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

## Disposition

- `clean`. The current scope passed independent review and relevant verification without implementation changes.

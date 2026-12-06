# PR 2.5.5 Recover a cluster code review — cycle 1

## Scope and Repository State

Reviewed the working tree against `7225fb8`, the local PR 2.5.4 commit. The index was empty. The ticket changes Go Recover dispatch, durable checkpoint provenance, static PV and shared bootstrap manifests, temporary recovery Pods, the backend's existing-only key authentication, fixture coverage, and the operator runbook. The review traced restored storage and credentials through requested-revision readiness and subsequent Reconcile. No live Kubernetes cluster or external database was used.

## Findings

### [P1] Accept decimal quantities returned for restored capacity

- Location `platform/deploy/k3s/bootstrap_storage.go:156`, used by `matchesRecoveryPV`, `matchesClaim`, and the trace projection checks.
- Scenario. Longhorn reports a restored 125 GiB volume as `134217728000` bytes. Kubernetes serializes the exact submitted quantity as `134217728k`.
- Impact. The installer rejects a correctly created static PV as incompatible and cannot continue the same recovery. The previous fixture echoed the submitted quantity instead of modeling the API response.
- Evidence. Offline `kubectl set resources --local` canonicalized this byte count. The Recover bindings fixture reproduced the false refusal with a `pv/loomspan-recovered-data` error before the fix.
- Fix. Parse whole-byte Kubernetes DecimalSI and BinarySI quantities with overflow checks. Exercise the canonicalized PV and claim responses in the existing bindings test.

### [P2] Clean up an owned recovery Pod after an uncertain create

- Location `platform/deploy/k3s/recovery_credentials.go:70`.
- Scenario. The API creates a temporary Pod with the protected key copy mounted and the create response times out. The original cleanup registration was after a successful response.
- Impact. The installer returns with the temporary Pod present and capable of running until its deadline. The same gap applies to the temporary Pod with the restored database credential projections.
- Evidence. The lost-response fixture persisted the Pod, returned a timeout, and failed because cleanup never attempted a UID-guarded delete.
- Fix. Mark each temporary Pod with its unique attempt identifier and register bounded cleanup before create. If the response supplies no UID, recover it only from a Pod with the expected identity and attempt marker. Keep the UID precondition and confirm the identified Pod disappears.

## Findings Resolved in This Context

The canonical-capacity and uncertain-create regressions both passed after their respective fixes. Both corrected paths retain the recovery failure boundary, and cleanup after a lost response preserves the original create error. The retry check also retains its existing protection against deleting a replacement UID.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Preserve recovered volumes, data and credentials. Exercise explicit empty history and reject unsupported storage, unusable history or a failed original-key check. | `recover.go` requires compatible, unused or exactly recorded sources. `bootstrap_storage.go` validates static PVs, bound claims and both Longhorn identities. `initialize.go` selects the history operation and records the separate shared and trace mounts. `recovery_credentials.go` and `cloudbackend/variables.go` restore the protected key and gate deployment on existing-only authentication. | Recover bindings, refusal, retry, history, credentials and database-check fixtures. Real SQLite retained and empty history, retained-pack routes and saved-upload restart tests. The controlled PostgreSQL integrations require a separate fixture. | Implemented locally. Live restored contents and database evidence carry to PR 2.5.11. |
| Withhold completion and URL until both requested Deployment revisions are Ready. Direct operators to application serving status once the cluster is Ready. | `recoverCluster` waits through the existing `deployInitialized` and requested-revision observation. `cli.go:160` prints the exact ticket-required completion line, URL and the Console Serving status instruction. The application serving read stays in Console and the existing authorized REST and MCP routes. | `TestGoInstallerRecoverReadiness` holds each role while its peer is Ready. `TestGoInstallerRecoverReconcile` checks timeout output, retained identity and Reconcile retry. | Implemented locally. PR 2.5.11 observes actual pending application restore. |
| Keep incomplete and complete recorded recovery compatible with safe retries. | `bootstrap_state.go`, `recover.go` and `reconcile.go` use the recorded recovery source and unchanged resource-version checkpoint protocol. The temporary Pod can be removed after an uncertain create without deleting a different UID. | Recover binding/credential lost-response scenarios, database correction, and post-recovery Reconcile after both static and explicit-empty history cases. | Implemented. |

## Active Project Guardrails

- `design-lens.md` has no active project-specific entries. The protected variable key stays outside normal workload mounts. Recovery reads it through the restricted temporary Pod and submits the Secret via stdin. The read-only database check preserves the original ciphertext and cannot initialize a missing singleton. Application serving diagnostics retain the existing authorized browser, REST and MCP paths. [Variable key contract](../future/go-backend-roadmap.md#encryption-at-rest) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Open Questions and Assumptions

- The recovery command relies on the operator's matching database and compatible restored filesystems. Kubectl fixtures model binding, admission, check-Pod outcomes and requested Deployment status. PR 2.5.11 provides the real cluster, restored content and application serving evidence.

## Verification Results

- PASS — A local Deployment fixture piped to `kubectl --kubeconfig=NUL set resources --local -f - --limits=memory=134217728000 -o json` produced `134217728k` without contacting a cluster.
- FAIL before fix, PASS after fix — `go -C platform test ./deploy/k3s -run '^TestGoInstallerRecoverBindings$' -count=1 -timeout=5m`.
- FAIL before fix, PASS after fix — `go -C platform test ./deploy/k3s -run '^TestGoInstallerRecoverCredentials$/^lost-recovery-pod$' -count=1 -timeout=5m`.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./cmd/loomspan-cloud ./internal/credentialprompt ./internal/cloudconfig -count=1 -timeout=20m`, including the PowerShell fixtures and both review regressions. K3s completed in 649.729 seconds.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationHistoryStoreAvailabilityAndRecovery|TestSavedUploadAnalysisWorkspaceRecoversAfterRestart|TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic)$' -count=1 -v` with local filesystem ACL access.
- PASS with two skips — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationHistoryStoreAvailabilityAndRecovery|TestRestoredVariableKeyVerificationIntegration|TestApplicationVariableKeyIntegration)' -count=1 -v` passed real SQLite. Both PostgreSQL tests reported no explicit disposable loopback fixture and skipped without connecting.
- PASS — `go -C platform run ./cmd/loomspan-installer recover --help`.
- PASS — For each of `amd64` and `arm64`, set `GOOS=linux`, `CGO_ENABLED=0`, and `GOARCH` to the selected architecture. Ran `go -C platform build -o (Join-Path $targetDir "$binary-$architecture") "./cmd/$binary"` for `loomspan-installer` and `loomspan-cloud` with a unique temporary output directory.
- PASS — `git diff --check`, `git diff --cached --check`, and `git ls-files -m -o --exclude-standard -- '*.go' | ForEach-Object { gofmt -l $_ }`.
- NOT RUN — Repository-wide Go suite and buildtool verification in this review. Step 4 recorded broad verification and isolated reruns for the unrelated test failures. Combined-platform verification with clean Framework inputs and Node.js 24.18.0 belongs to PRs 2.5.6 and 2.5.17.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns the disposable K3s rehearsal, including static bindings, actual Longhorn mounts, original Postgres check authentication, retained data and explicitly empty history, and Ready workloads while application restoration remains pending. Use the authorized Console Serving status and applicable REST/MCP application status reads. [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Phase 5 completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md#completion-evidence)

## Disposition

`fixes-applied`. A fresh review must verify the resulting implementation before commit.

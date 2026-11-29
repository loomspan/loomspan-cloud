# PR 2.2.2 implementation and verification

The [Phase 2 REST contract](../future/phase-2-rest-api.md#settings-status-and-history) governs names-only GET, exact nonblank PUT, and idempotent DELETE. The [encryption contract](../future/go-backend-roadmap.md#encryption-at-rest) governs startup and recovery.

## Storage and readiness

- Migration 6 stores exact UTF-8 name bytes and authenticated ciphertext under each application. Both write operations use the application row lock to recheck ownership and lifecycle. AES-256-GCM binds a new random-nonce ciphertext to its namespace and exact name. The distinct sentinel context authenticates the environment key before readiness.
- The initializer accepts one canonical base64 string encoding 32 random bytes. A wrong key leaves the original sentinel and ciphertext intact. The process retries the mounted file while unready. It refuses to create a new sentinel if variable rows already exist.
- Exact byte names preserve the case, interior whitespace, and embedded NULs allowed by the existing pack grammar. REST and pack discovery share the same 256-byte limit. Variable PUT rejects malformed UTF-8 and unpaired surrogate escapes before an edit. Stage's existing diagnostic-size boundary now uses long authored paths and legal names.

## Installer and recovery

- Initialize creates the immutable management Secret and the bootstrap Job makes an atomic root-only recovery copy. Reconcile validates the preserved Secret before applying workload updates. Recover verifies protected mode and ownership, reads only the dedicated file through a short-lived read-only Pod, provisions the original Secret through redirected stdin, and removes the Pod before deployment.
- The [deployment instructions](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery) cover the matching PostgreSQL backup, encrypted volume backup, Secret loss, and operator permissions. The deployed ingress fixture now supplies a synthetic key through its management Secret.

## Acceptance evidence

| Criterion | Executable evidence |
| --- | --- |
| Concurrent set, replace and remove with names-only output, encrypted rows, rerun and recovery | `TestApplicationVariablesREST`, `TestPostgresApplicationVariablesIntegration`, `TestApplicationVariableKeyIntegration`, and `TestInstallerApplicationVariableKey` exercise the HTTP, committed SQL, and installer command boundaries. |
| Name and request limits, exact whitespace and removal of a referenced name | `TestVariableNameByteLimit`, `TestPackLimits`, `TestApplicationVariablesREST`, and the native integration tests cover ASCII and multibyte names, fixed and streamed request bodies, preserved values and Stage references. |
| Missing, malformed or wrong key prevents readiness and preserves data | `TestApplicationVariableKeyIntegration` checks 503 on each invalid key, byte equality for original rows, recovery on the same listener, and competing initializers. |
| Protected backup and cross-application settings access | `TestInstallerApplicationVariableKey` checks rendered mounts, permission commands, recovery Secret transport and cleanup. The native signed-REST test checks all three methods with another owner and verifies ciphertext cannot be moved to a different name or namespace. |

## Verification

| Command | Result |
| --- | --- |
| `go test ./internal/cloudbackend -run '^TestApplicationVariablesREST$' -count=1` before implementation | The signed-owner GET reached the baseline mux and returned the expected 404. |
| `go -C platform test ./internal/publicationpack -count=1` | Passed the pinned corpus, shared UTF-8 name limit and exact diagnostics budget. |
| `go -C platform test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration\|TestApplicationVariablesREST\|TestPostgresApplicationVariablesIntegration\|TestApplicationVariableKeyIntegration\|TestPostgresStagingIntegration)$' -count=1 -v` | Passed with disposable PostgreSQL. The upgraded inherited Stage fixture reached its intended diagnostic budget using legal names. |
| `go -C platform test ./deploy/k3s -run '^TestInstaller' -count=1` | Passed fresh install, closed-stdin rerun, original-key restore, rejected missing or invalid recovery copies and inherited storage and credential checks. |
| `go -C platform test ./... -count=1` | Passed with disposable PostgreSQL and the pinned Java fixture, including the competing key initialization and configured-name-only Stage regression. |
| `git diff --check` and PowerShell and Python syntax parsing | Passed for the installer and ingress harness. |

## Handoff

PR 2.2.3 can call `RuntimeState.variables.readValues` with the selected pack's distinct `Discovery.Names`. The reader returns an allocated empty map for a reference-free selection and omits absent names. Its caller supplies the application scope and a bounded context. `validatePack` accepts a predicate over configured names. Stage uses the name-only SQL reader, and the explicit Validate route in PR 2.2.6 can reuse it.

The full ingress walkthrough remains with [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md). A replacement-cluster Longhorn restore is an optional operator observation. This ticket exercises the production installer with a local kubectl fixture, PostgreSQL with the original key, and rendered workload boundaries.

# PR 2.2.2 Code Review — Cycle 2

## Scope and Repository State

Reviewed the variable settings, startup and deployment changes against commit `b95517c`. The ticket diff was in the working tree. Scope included the new Go files and migration, the installer and Kubernetes manifests, the touched ingress fixture, the tests, and the implementation handoff.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Implementation evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Managers list names only, set or replace the exact value, and remove a name | `backend.go` routes all three methods through the ready service. `variables_rest.go` requires current Manager access and `variables.go` rechecks ownership and lifecycle under the application row lock for writes. The name query projects only `name`. | `TestApplicationVariablesREST` covers route readiness, signed authorization and response shapes. `TestPostgresApplicationVariablesIntegration` covers namespace isolation, concurrent edits, the locked transition to Deleting and names-only retrieval even with corrupt ciphertext. | Implemented |
| Preserve exact text and enforce name and body limits | `publicationpack.VariableNameError` governs REST edits and archive discovery. The exact bytea key preserves legal internal characters. The handler bounds the full request and verifies UTF-8 and Unicode escapes before mutation. | REST and pack suites cover 256/257-byte names, both body modes, 65,536/65,537-byte boundaries, exact Unicode and whitespace, rejection without mutation, and the independent archive diagnostics budget. | Implemented |
| Encrypt before storing and verify the environment key before readiness | Migration 6 keeps the name and ciphertext under the application namespace. The GCM context binds the ciphertext to the namespace and name. A separate authenticated check gates runtime publication, and an existing check uses an insert-if-absent conflict rule. | Native integration tests cover ciphertext identity binding and fresh random nonces. Startup tests exercise missing, malformed and wrong keys, unchanged SQL bytes and recovery with the original key. Competing initializations select one key. | Implemented |
| Stage looks up configured names without decrypting values | `staging.go` sends the authored pack to ordinary Java Validate and supplies a predicate over the configured names for missing occurrence diagnostics. `readValues` separately limits its query to the requested names for later publication work. | Stage integration asserts the exact ZIP and keys in Validate metadata, completed report reuse and authored missing occurrences. The native test proves row presence remains sufficient even when decryption would fail. | Implemented |
| Preserve and restore the original installation key | The bootstrap Job writes an exclusive root-only copy. Reconcile validates the existing immutable Secret. Recover reads the protected file through a short-lived Pod with one read-only subpath and creates the Secret before deploying the backend. The backup instructions tie the encrypted volume to its matching Postgres backup. | `TestInstallerApplicationVariableKey` exercises the production installer through a stateful kubectl fixture for initialization, closed-stdin Reconcile, replacement recovery, error handling, key identity, mounted scope and cleanup. The PostgreSQL test independently verifies the recovered key opens existing values. | Implemented |

## Active Project Guardrails

None recorded in the design lens. The implementation preserves accepted variable strings exactly and enforces the contract's names-only read and namespace access boundaries. Logs and command failure paths use bounded diagnostics without key, plaintext value or ciphertext bytes.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestApplicationVariablesREST|TestPostgresApplicationVariablesIntegration|TestApplicationVariableKeyIntegration|TestPostgresStagingIntegration)$' -count=1 -v` with disposable loopback PostgreSQL. All five suites ran and passed.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned Java wrapper. The suite included the installer, real Java regressions, and publication pack corpus.
- PASS — `git diff --check`.
- PASS — `python -I -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"`.
- PASS — Parsed `platform/deploy/k3s/install.ps1` with `System.Management.Automation.Language.Parser.ParseFile` and received no parse errors.

## Residual Risks and Optional Developer Checks

The operator-designated replacement-cluster Longhorn backup and restore observation remains optional. Local verification used the production installer against a stateful kubectl fixture and exercised readiness and decryption in native PostgreSQL. PR 2.2.12 owns the deployed ingress walkthrough.

## Disposition

`clean`. This context wrote the review artifact only.

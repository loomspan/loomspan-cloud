# Write-only application variables testing plan

## Change Summary

Prove exact private variable edits, configured-name-only reads, ciphertext persistence and key recovery across real PostgreSQL startup. Verify the production installer uses the same protected key through initial setup, rerun and replacement-cluster recovery.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| REST and permissions | Value disclosure, body boundary errors, cross-namespace edits or lifecycle races | Signed owner routes, exact JSON response, namespace predicates, serialized write side effects |
| Discovery and validation | Divergent variable-name checks or loss of diagnostic-size coverage | Shared validator, ASCII and UTF-8 boundaries through real ZIPs, revised alias test at the 32 MiB threshold |
| PostgreSQL and startup | Plaintext storage, wrong key overwriting the check, or readiness without a verified key | Native migration, raw row checks, concurrent writes, original-key recovery, ciphertext context checks |
| Installer and recovery | Key regeneration, unprotected copy or key passed through a printable channel | Production PowerShell command sequence, synthetic restored file, rendered mount and permission checks |

## Existing Coverage and Environment Constraints

- `publicationpack/variables_test.go` verifies the pinned Framework corpus and its existing name grammar. `pack_test.go` verifies real ZIP limits. Its diagnostics-limit case needs a legal variable name and a long authored alias path so it continues to exercise the intended threshold.
- `cloudbackend/applications_rest_test.go` supplies signed owner requests. `staging_integration_test.go` supplies a real database and local TLS Validate peer. `database_integration_test.go` creates isolated `loomspan_test_*` databases when explicitly pointed at the disposable loopback server.
- `deploy/k3s/installer_test.go` runs the production PowerShell installer through a stateful fake kubectl. Extend it to model the protected volume file and verify actual recovery command ordering. The deployed ingress fixture uses static test volumes and creates its own Secrets. The real Longhorn backup procedure requires a designated non-production storage installation.

## Failing Test First

- Name. `TestApplicationVariablesREST`.
- Location. `platform/internal/cloudbackend/variables_rest_test.go`.
- Boundary. Full Cloud REST mux with the existing signed token issuer and an authorized application fixture.
- Evidence. GET the application variables as its owner and require HTTP 200 with `{"variables":[]}`. Before route registration the mux returns 404. A compact second red test can feed a 257-byte name to actual ZIP discovery and expect a preflight failure naming the source and path. The baseline accepts it.

## Tests to Add or Update

### 1. `TestApplicationVariablesREST`

- Location. `platform/internal/cloudbackend/variables_rest_test.go`.
- Cover empty and populated names-only GET, integer or null values, malformed JSON, negative media type, trailing second JSON documents and blank or padded names. Check 204 with empty bodies for PUT/DELETE and 400 for absent, repeated, blank, malformed percent escapes or extra query parameters on DELETE. Exercise an encoded `+` and an encoded name with a space in the middle.
- Use valid JSON bodies of exactly 65,536 and 65,537 bytes with both Content-Length and unknown length. Exercise an oversized malformed body so size is determined from the whole bounded read. Assert no variable mutation at 413 or 400, and exact untrimmed value on accepted input.
- For all methods check missing or invalid bearer, inaccessible application, and permission lookup failure. Phase 1 currently represents a nonowner as inaccessible. Reuse existing permission handling rather than synthesize Phase 3 membership. For PUT and DELETE, cover Deleting and confirm no write call or row change. Exercise JSON service-unavailable on known paths before readiness.

### 2. Variable name parity and diagnostics budget

- Location. `platform/internal/publicationpack/variables_test.go` and `platform/internal/publicationpack/pack_test.go`, with shared matching cases in the REST suite.
- Accept exact 256-byte ASCII and multibyte names, such as 128 two-byte characters. Reject 257 bytes with the authored source and path before staging. Confirm case sensitivity, accepted interior whitespace and preservation of legal interior Unicode characters, including an escaped U+0000 if exercised through both adapters. Keep existing typed-scalar, blank and surrounding-whitespace expectations intact.
- Preserve the end-to-end diagnostics-budget test by using aliases that repeat an authored key/path component rather than overlong names. Use explicit YAML key syntax if the parser's simple key length limit would otherwise apply. Compute the exact JSON encoded occurrence-array length, then append one byte to a single generated path for the rejection. Keep both under the existing original ZIP, expanded byte and logical-node limits.
- Run the original pinned variable corpus against the shared validator.

### 3. `TestPostgresApplicationVariablesIntegration`

- Location. `platform/internal/cloudbackend/variables_integration_test.go`.
- Run the live signed-REST Full Cloud listener, native Goose/Postgres and a local HTTPS Validate peer. Create applications belonging to different signed owners. Verify a same-name variable in two namespaces has different isolated values, identity checks on foreign GET/PUT/DELETE, and exact internal round trips including tabs and leading/trailing whitespace. Confirm case differences are distinct and `readValues` returns only requested names and omits absences.
- Inspect ciphertext rows through fixture SQL. Confirm the plaintext value is absent from stored bytes, identical edits get fresh ciphertext, and a fixture ciphertext copied between names or namespaces fails authenticated decryption. Verify names remain queryable even for a deliberately corrupted ciphertext fixture, then delete it. Inspect the names SQL and validate that it projects the name column alone.
- Exercise overlapping PUTs while a known writer holds the application row lock, and order commits so the last write deterministically wins. Exercise DELETE while a separate transaction marks the application Deleting and verify the integrity of the prior value. Keep both real REST and store transaction evidence without duration-only assertions.
- Set one of two authored names. Upload a pack that references each several times, send the original ZIP and settings to the test Java Validate peer, and assert the response lists only the missing occurrences in authored order with Java feedback. Assert metadata has no value map. Delete the configured name while the revision remains staged and check it drops from the settings list. Identical upload reuses completed feedback. Force a fresh validation using distinct bytes and observe the removed name in each authored occurrence.

### 4. `TestApplicationVariableKeyIntegration`

- Location. `platform/internal/cloudbackend/variables_integration_test.go` and migration inventory in `database_integration_test.go`.
- Start with a temporary valid key and fresh real PostgreSQL. Verify the migrations complete, readiness is 200, one encrypted check is present and a saved variable is readable. Capture exact check and row bytes internally.
- Stop the listener and reopen the same isolated database with, in turn, an absent key file, malformed encoding and a different valid 32-byte key. Wait for each bounded key-stage observation, require /readyz 503 and verify SQL bytes are unchanged. Ensure logs and responses contain no key, ciphertext or variable value. Confirm shutdown works while waiting.
- Restore the original key from a separate temporary operator recovery copy and verify the same unready listener can become ready when the file is corrected. Confirm the original value decrypts, and restarting again preserves the check and ciphertext. Also exercise a database with variable rows but a removed check row and verify startup leaves it unready without regenerating the check.
- Where practical run two initializers with different keys concurrently against an otherwise empty database and require one winner and one unchanged check.

### 5. `TestInstallerApplicationVariableKey`

- Location. `platform/deploy/k3s/installer_test.go` and the existing fixture helpers.
- Verify the rendered management key Secret is immutable and arrives through kubectl stdin as one canonical base64-encoded 32-byte key. Model the bootstrap Job write as root-only on the retained volume. Reconcile with closed stdin and assert the original Secret remains and no bootstrap rewrite or recovery exec runs.
- Seed a new simulated cluster with the retained encrypted volume and the same synthetic backup, then run Recover. Verify the original key bytes reach the Go Secret and the Secret is created before backend `apply`. Inspect the restore Pod’s PVC subPath, read-only mount, lifetime and cleanup. Fail recovery with the copy absent or malformed and test that no backend deployment or newly generated key appears.
- Inspect the bootstrap's filesystem commands for atomic no-overwrite creation and explicit directory/file ownership, permission and symlink handling. Assert the backend mounts only the separate key Secret and excludes the recovery directory. Assert engine and keepalive manifests exclude both the backup path and Go's key Secret. Retain the existing exact mount assertions. Compare booleans or digests without printing any key or variable value. Keep synthetic Secret bodies out of fixture event logs.
- Verify missing/invalid Secret on Reconcile stops before workload changes. Document the matching backup and database restoration procedure and the scoped privileges for operator-only read. Confirm the ingress harness renders with its synthetic key Secret and passes Python parsing.

## Safe Verification Commands

Run from `platform/` unless noted. Use only the orchestrator's explicit disposable PostgreSQL fixture and keep transient connection values out of the artifacts.

- Red. `go test ./internal/cloudbackend -run '^TestApplicationVariablesREST$' -count=1` before route registration or `go test ./internal/publicationpack -run '^TestVariableNameByteLimit$' -count=1` before applying the name cap.
- Focused. `go test ./internal/publicationpack -count=1`.
- Native and REST. `go test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestApplicationVariablesREST|TestPostgresApplicationVariablesIntegration|TestApplicationVariableKeyIntegration|TestPostgresStagingIntegration)$' -count=1 -v` with the documented `LOOMSPAN_TEST_PG*` fixture environment.
- Installer. `go test ./deploy/k3s -run '^TestInstaller' -count=1`.
- Full. `go test ./... -count=1`. Set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the current pinned wrapper to exercise the already available Java regression and disposable PostgreSQL to prevent skips in required suites.
- Syntax and patch. From the repository root, `python -I -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` and `git diff --check`.

## Optional Developer Checks

Run the documented off-cluster Longhorn backup and replacement-cluster restoration on an operator-designated non-production installation. Preserve only permission, Secret-equality and readiness evidence. PR 2.2.12 owns the complete deployed ingress walkthrough.

## Exit Criteria

- [x] The planned red test fails for the expected missing route or missing limit before implementation.
- [x] Pack, signed REST, native Postgres startup and storage, and installer suites pass without skips in the ticket-required subtests.
- [x] The broad safe Go suite passes and the ingress runner still parses.
- [x] Tests cover both edit and discovery name limits, both body transport modes, cross-namespace access, rejection without data loss, and full original-key recovery.
- [x] No check needs a live shared cluster. The report identifies any pending designated Longhorn observation and records only executed tests as passed.

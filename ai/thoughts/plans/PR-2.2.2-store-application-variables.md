# Write-only application variables implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.2-store-application-variables.md)
- [Research](../research/PR-2.2.2-store-application-variables.md)
- Outcome. A Manager can list, set, replace, and remove destination-scoped variables. Go validates packs using configured names and uses the original installation key when recovering saved values.

## Current State

`platform/internal/cloudbackend/backend.go` registers the Full Cloud API. The Manager check lives in `authorizePublication` and `ApplicationOperations.RequireApplication`. `lockOwnedApplication` protects writes from a concurrent transition to Deleting. The staging worker currently passes a nil variable map to `validatePack`, so all references report missing. `platform/internal/publicationpack/variables.go` checks the Framework name grammar and constructs occurrence diagnostics without a 256-byte cap. The startup loop publishes the runtime after migrations and service creation. The K3s installer already creates `/data/operator-recovery` with mode 0700 and excludes it from persistent workloads.

## Desired End State

- The three `/api/cloud/v1/applications/{applicationId}/variables` methods check current Manager access. GET returns a names-only array, PUT commits one exact nonblank value, and DELETE removes one encoded query name and is idempotent.
- Postgres keeps ciphertext scoped to the application and exact variable name. Separate SQL paths list names and retrieve only the distinct values requested by a runtime operation. Fresh Stage validation keeps its existing Java Validate and completed-report flow and uses the destination's configured names.
- The original encryption key is required before Go becomes ready. Initialize writes one key to the Go Secret and the protected backup location. Reconcile reuses the Secret. Recover reads the original key from the restored volume and recreates the Secret before applying the Go workload.

## Scope

### In scope

Embedded schema, encrypted storage, startup readiness, variable-name and REST validation, Stage name lookup, mounted Go Secret, installer recovery, and its operator backup procedure.

### Later tickets

[PR 2.2.3](../tickets/PR-2.2.3-apply-application-variables.md) calls the restricted value reader for Publish and captures the map with runtime settings. [PR 2.2.6](../tickets/PR-2.2.6-publish-reviewed-packs.md) adds explicit Validate using the same name reader. Restart and restore wiring belong to [PR 2.2.8](../tickets/PR-2.2.8-restart-published-applications.md) and [PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md). [PR 2.2.11](../tickets/PR-2.2.11-read-application-operations-log.md) owns variable-action entries. Key rotation is outside V1.

## Active Project Guardrails

The design lens records no active guardrails. Follow `AGENTS.md` and `platform/AGENTS.md`. Preserve every accepted variable value exactly. The variable API's names-only response is an explicit access boundary in the [settings contract](../future/go-backend-roadmap.md#application-variables).

## Impact and Risk Analysis

- A wrong key or missing check must never replace ciphertext or allow a new environment key to claim initialized rows. Retain one transactional source of truth for the key check.
- Distinct namespaces may use the same name. Bind ciphertext to both keys and include both when querying or mutating the variable row.
- The 256-byte change can invalidate the existing diagnostics-size fixture before it reaches the intended limit. Keep the published archive and diagnostics budgets independently covered.
- Installer reruns currently bypass the bootstrap Job. A missing Secret on Reconcile must stop workload application with recovery instructions. Recover can provision the original key only after the operator restores the intended volume and its original passphrase.

## Implementation Approach

Use AES-256-GCM with Go's random-nonce AEAD and explicit, separate authentication contexts for the sentinel and for every namespace/name row. Keep a single install-scoped check row. Store the UTF-8 name bytes as `bytea`, using exact byte equality and length. The existing case-sensitive, unpadded name grammar does not forbid an internal U+0000, which PostgreSQL text cannot store. This representation preserves the pack grammar through both settings and validation.

Keep provisioning within the existing installer. The storage bootstrap Job deposits the mount-projected key during Initialize. Recover uses a temporary operator-created Pod with a read-only mount of the recovery subdirectory. The installer captures the exact key through redirected kubectl exec and recreates the immutable Secret through stdin. This keeps key material out of Job logs, kubectl arguments, manifests stored on disk and recovery command output. Reconcile checks the preserved Secret without creating a new key.

## Phase 1 — Define name parity and encrypted storage

### Changes

- [x] In `platform/internal/publicationpack/variables.go`, factor the string portion of `readVariableName` into a shared name validator with the existing blank/padded rules, valid UTF-8, and inclusive 256-byte cap. Preserve `name-must-be-string` for non-string YAML. Return a stable overlong-name reason and preserve source and authored path through `variable_diagnostics.go`. Use `BlankValue` for nonblank values with the Framework whitespace predicate.
- [x] Add `platform/internal/cloudbackend/migrations/00006_application_variables.sql`. Create `cloud_application_variables` with an application namespace FK, exact name bytes, ciphertext and composite primary key. Constrain the name byte length in SQL. Add `cloud_variable_key_check` as a constrained singleton with an authenticated encrypted check value. Embed through the existing Goose path. Update `TestPostgresMigrationIntegration`'s migration inventory.
- [x] Add `platform/internal/cloudbackend/variables.go`. Provide explicit `configuredNames(ctx, namespace)` and `readValues(ctx, namespace, names)` methods. The former selects only `name` in deterministic byte order. The latter selects `name, ciphertext` scoped to the namespace and requested names, preferably in one `ANY` query, then decrypts in Go. Return an allocated empty map for an empty selection and leave absent names out. Bind AEAD data to a stable domain, the validated namespace and exact name bytes. Never include values, ciphertext, or key material in errors.
- [x] Use the existing application row lock in a transaction for upsert and delete. Check current lifecycle/ownership under that lock before the variable write. PostgreSQL's committed update order determines the final value. Propagate stable unavailable errors through the existing status conventions. No value history is needed.
- [x] Load a canonical standard-base64 encoding of exactly 32 random bytes from a fixed mounted file. Implement the sentinel initializer and verifier using an insert-if-absent with `ON CONFLICT DO NOTHING`, followed by authenticated decryption and check-text verification. Run the insertion only when no stored variables exist and leave an existing check untouched, even when decryption fails. Use a separate sentinel AEAD context and a bounded DB operation.
- [x] In `platform/internal/cloudbackend/startup.go`, complete migrations and key verification before storing the runtime. Use the production mounted file path and a fixture-only dependency override for tests. Poll the mounted file while unready so a corrected projection can take effect in the same process. Keep the process unready on missing, invalid or wrong keys and use stable key-stage log reasons without bytes. Keep startup unit tests with fake databases independent of production SQL through an explicit fixture dependency. When the listener shuts down during a failed key check, close the unpublished SQL handle.

### Automated verification

- [x] `go test ./internal/publicationpack -count=1` checks the name grammar and corpus, plus the independent diagnostic budget.
- [x] `go test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestApplicationVariableKeyIntegration)$' -count=1` passes with disposable PostgreSQL, including missing, malformed and wrong key readiness and original-key recovery.

## Phase 2 — Add Manager operations and Stage name lookup

### Changes

- [x] In `platform/internal/cloudbackend/variables_rest.go`, add GET, PUT and DELETE handlers, registering supported methods in `backend.go` and adding their pre-ready JSON paths in `server.go`. Reuse the existing Manager authorization helper, renaming it and its callers to reflect shared application scope if useful. Keep variable storage and validated mutating operations callable apart from REST while retaining the current access check in shared operations.
- [x] For GET, return `{"variables":[]}` with zero configured rows and `{name, configured:true}` objects otherwise. For PUT, accept one JSON object containing two string fields. Bound the entire read with `http.MaxBytesReader`, return 413 for declared or streamed excess and 400 for invalid JSON or fields. Preserve valid strings without trimming. Return 204 for successful upsert. For DELETE require exactly one decoded query item called `name`, validate the same grammar and return 204 for a missing entry. Authorized Deleting writes return 409 before any edit. Use existing response envelopes and bounded SQL contexts.
- [x] In `staging.go` use the configured-name reader on fresh eligible validation. Keep completed report reuse and duplicate upload sharing. If the name query fails, return the existing unavailable result and preserve any prior report. In `validation.go`, pass a configured-name predicate into `validatePack` so ordered missing occurrences are computed without values for Stage. Keep the existing Publish value behavior until PR 2.2.3 passes a predicate over its captured map. Leave the Java Validate payload unchanged and continue to send it when some references are missing.
- [x] Update Stage constructor fixtures and use the same name-only interface for future explicit Validate. Replace the overlong names used by the diagnostics-boundary regression in `publicationpack/pack_test.go` with legal names and a shared alias containing a long authored path. Preserve exact-limit and one-byte-over assertions.

### Automated verification

- [x] `go test ./internal/cloudbackend -run '^(TestApplicationVariablesREST|TestPostgresApplicationVariablesIntegration|TestPostgresStagingIntegration)$' -count=1` passes with disposable PostgreSQL and local signed tokens.
- [x] Confirm unchanged Java Validate metadata, configured-name-only Stage queries and the independent pack byte limits.

## Phase 3 — Provision, preserve, and recover the key

### Changes

- [x] In `platform/deploy/k3s/install.ps1`, own an immutable `loomspan-variable-encryption-key` Secret in `loomspan-management`, with data key `key`. Reject the dedicated Secret name as an ingress or database Secret. On Initialize, create the random key only after verifying fresh storage preconditions and before creating the bootstrap Job. Use stdin through `Create-Manifest`. Include the Secret in partial-install detection. Reconcile requires a valid preserved Secret before any workload writes and reports the original-key restore procedure if it is missing or malformed.
- [x] Extend `platform/deploy/k3s/manifests/storage-bootstrap.yaml` to copy the initial projected key atomically to `/data/operator-recovery/variable-encryption-key`, root-owned with mode 0400 under the root-owned mode-0700 directory. Prevent overwrite of an existing copy or sourcing a symlink. The retry path accepts an existing regular copy only after an exact match. During Recover the Job requires the existing protected file and skips creation.
- [x] Add a small recovery Pod manifest under `platform/deploy/k3s/manifests/` for the Recover path only. Scope it to the `operator-recovery` subdirectory, read-only, with no service account token, no privilege escalation, read-only rootfs and a short deadline. Use a unique temporary name and remove the created Pod on success or failure. The installer uses captured stdout from a bounded file read through exec, verifies canonical encoding and creates the original Secret through stdin before applying any Go deployment. Suppress stdout and metadata containing values. A missing, malformed or wrongly protected file fails without moving the key or starting Go.
- [x] In `manifests/backend.yaml`, project the dedicated Secret read-only at `/etc/loomspan/variable-encryption/key`. Keep the backup directory outside Go, engine and keepalive mounts. In `README.md`, document backup of the complete protected directory, Secret projection, operator permissions for the temporary restore Pod, equality-only verification, recovery of a lost Secret using the original key, and the Recover order for the matching database and mounted volume.
- [x] In `platform/deploy/k3s/phase1-acceptance/verify.py`, provision a synthetic canonical key in a management-only Secret when constructing the existing disposable ingress fixture. Keep the same key across Go Pod replacement. Add installer fixture coverage for fresh initialization, rerun and Recover before deployment, plus real PostgreSQL recovery from the recovered key in the startup integration suite.

### Automated verification

- [x] `go test ./deploy/k3s -run '^TestInstaller' -count=1` proves independent Initialize, Reconcile and Recover sequences through the production installer. Compare synthetic key identity and ensure protected mounts, permissions, and cleanup.
- [x] `go test ./... -count=1` from `platform/` passes with the verified local PostgreSQL fixture. Exercise the local pinned Java regression when the current JAR is available.

### Optional developer checks

Exercise the actual replacement-cluster Longhorn off-cluster restore procedure on a designated non-production environment. Routine verification uses the production installer with an isolated kubectl fixture, a real PostgreSQL restart against the original key and the rendered recovery and workload manifests. Record the designated Longhorn observation separately from that executable evidence.

## Test Strategy

The companion testing plan separates pack grammar, REST boundaries, native PostgreSQL functions and startup, and the local installer command protocol. Use the signed owner fixtures and synthetic values. Assert write-only results and equality comparisons without recording keys. Exercise report reuse and selection of only distinct referenced values.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Concurrent set/replace/remove, names-only responses, encrypted rows and recovered existing data | Variable transactions, ciphertext reader, Go Secret and original recovery copy | Signed REST with real Postgres, concurrent upsert/removal, installer fixture Initialize/Reconcile/Recover and restart with the recovered file bytes |
| UTF-8 and body limits, rejected blank edit, exact whitespace, deletion despite references | Shared name validator, bounded full body read, exact AEAD plaintext, idempotent namespace delete | ASCII and multibyte discovery + REST boundaries, streamed and fixed-length bodies, exact value equality, staged reference stays after removal |
| Missing, malformed and wrong keys hold readiness, original key restores values | Mounted file parser and immutable encrypted sentinel before runtime publication | Native startup tests assert 503, unchanged sentinel and ciphertext, then successful read with original key |
| Operator-only backup and namespace isolation | Scoped workload mounts, private volume backup and Recover procedure, explicit namespace predicates | Installer mount/permission and transport checks, authenticated second-owner requests and ciphertext AAD isolation |

## Risks and Rollback/Recovery

Back up PostgreSQL data and the protected volume before operator-directed recovery. Restore matching original key and data together. If the key is absent, provision the original recovery file before restarting. The ticket supplies a forward Goose migration and the application key lifecycle has no rotation or fallback. Keep recovery evidence free of values and key bytes.

## References

- [Encryption at rest](../future/go-backend-roadmap.md#encryption-at-rest)
- [Pack variable grammar](../future/publication-package-format.md#application-variables)
- [Settings REST contract](../future/phase-2-rest-api.md#settings-status-and-history)
- [Phase 2 scope](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Installer](../../../platform/deploy/k3s/install.ps1) and [backup procedure](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

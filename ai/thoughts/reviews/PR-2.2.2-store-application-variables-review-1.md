# PR 2.2.2 Code Review — Cycle 1

## Scope and Repository State

Reviewed the tracked and untracked ticket changes against clean local baseline `b95517c398d81c5ebcc131c202539faab4f223ac`. The index was empty. Scope included the Full Cloud routes, PostgreSQL migration and queries, startup gate, pack grammar and Stage validation, installer and manifests, ingress fixture, contract documentation and tests. No unrelated work was present.

## Findings

### [P2] Reject unpaired surrogate escapes before saving variables

- Location at `platform/internal/cloudbackend/variables_rest.go:74`.
- A Manager sends a PUT for an existing name with a value containing an unpaired surrogate escape. The request has valid UTF-8 bytes, so the raw-byte check passes. Go's JSON decoder turns the escape into U+FFFD and the handler returns 204.
- The previous value is lost and the saved value differs from what was supplied. The equivalent name escape can select the literal replacement-character name.
- A signed REST regression reproduced HTTP 204 where HTTP 400 was expected before the fix.
- Validate surrogate pairing after JSON syntax validation and before using the decoded fields.

## Findings Resolved in This Context

The PUT route now rejects lone high and low surrogates and invalid pairs. The signed REST test covers both fields, verifies the prior value survives, and accepts a paired supplementary character, a literal U+FFFD escape and an escaped backslash followed by surrogate-like text. Re-reviewed the other ticket changes with the fix in place and found no remaining actionable issue.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Write-only Manager settings and last saved edit | Names-only projection at `variables.go:96`. Scope and state recheck under the application row lock at `variables.go:163`. Scoped REST paths use current Manager access. | `TestApplicationVariablesREST` and `TestPostgresApplicationVariablesIntegration` cover signed caller scope, concurrent edits, removal, and lack of returned values. | Implemented |
| Shared name and edit limits, exact values, references after deletion | `publicationpack/variables.go:261` sets the 256-byte grammar. `variables_rest.go:46` applies the 64 KiB request limit and validates the JSON fields before the write. `staging.go:279` reads names only for fresh validation. | `TestVariableNameByteLimit`, `TestPackLimits`, signed REST boundary tests, and Stage integration check both name representations, both body transports, preservation of exact bytes and missing authored occurrences. | Implemented |
| Encryption and startup recovery | AES-256-GCM binds ciphertext to exact name and namespace in `variables.go:92`. `verifyVariableKey` compares the existing authenticated check before startup publishes readiness. A names read projects only `name`. | Native SQL checks fresh ciphertext, context binding, damaged values, key preservation and concurrent first initialization. Key integration recovers on the same listener with the original key after absent, malformed and wrong files. | Implemented |
| Protected installer copy, rerun and recovery | `install.ps1:265` through `:305` validates or restores an immutable management Secret. `storage-bootstrap.yaml:25` protects the copy. The temporary Pod mounts only the recovery subdirectory and is deleted before Go deploys. The README covers matching off-cluster backup and restore. | `TestInstallerApplicationVariableKey` executes the production installer against isolated fake kubectl, exercises fresh creation, closed-stdin rerun and original-key restore, and inspects mount boundaries, failure behavior and cleanup. Native key recovery separately proves the original key opens retained data. | Implemented |

## Active Project Guardrails

No active design-lens entries. The scoped storage and settings access preserve Console diagnostic fidelity and the application authorization boundary required by repository instructions.

## Open Questions and Assumptions

None requiring a decision. Publish's use of the value reader and the explicit Validate route have their own later tickets.

## Verification Results

- FAIL — `go -C platform test ./internal/cloudbackend -run '^TestApplicationVariablesREST$' -count=1` with the regression on the pre-fix route. The malformed value returned 204.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestPostgresMigrationIntegration|TestApplicationVariablesREST|TestPostgresApplicationVariablesIntegration|TestApplicationVariableKeyIntegration|TestPostgresStagingIntegration)$' -count=1 -v` after the fix, with disposable PostgreSQL.
- PASS — `go -C platform test ./internal/publicationpack -count=1`.
- PASS — `go -C platform test ./deploy/k3s -run '^TestInstaller' -count=1`.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and the pinned Java wrapper enabled.
- PASS — `git diff --check` and syntax parsing for `install.ps1` and `phase1-acceptance/verify.py`.

## Residual Risks and Optional Developer Checks

The installer tests use an isolated kubectl fixture. Actual replacement-cluster encrypted Longhorn backup and restoration remains an optional operator observation. PR 2.2.12 owns the deployed ingress walkthrough.

## Disposition

`fixes-applied`. Run another independent review against the corrected checkout.

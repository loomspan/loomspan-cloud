# PR 2.3.4 Code Review — Cycle 1

## Scope and Repository State

Reviewed the local `codex/phase3-integration-keys` worktree against `0775c06`, including tracked, unstaged and untracked ticket files. The index had no staged changes. Review covered the new integration schema, shared operations, REST handlers, credential admission, existing Go-to-engine dispatch, audit records, and tests. The main checkout was outside review scope.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Only an Owner can list, create, issue or revoke | `application_integrations.go:48` uses the shared Owner gate for every operation. Mutations recheck lifecycle under the namespace row lock. `application_integrations_rest.go:18` authenticates each management method and bounds creation decoding. | `TestPostgresApplicationIntegrationsIntegration` exercises the four routes, Manager and Caller denial, a direct shared denial, scoped references, and the empty initial listing. `TestIntegrationKeyREST` checks readiness and the unauthenticated challenge. | Implemented |
| Issue secrets once, persist only a digest, and cap active keys at two | `application_integrations.go:82` generates the random credential and hashes the full value. Only the issuance DTO includes the secret. `00011_application_integrations.sql:9` constrains active slots and uniquely indexes the 32-byte digest. `application_integrations.go:196` finds a free slot under the namespace lock. | The isolated SQL fixture observes both issuers waiting on a held lock with one available slot, then checks one success and one conflict. It checks the stored hash, nullable last use, visible key IDs, and the listing and audit fields. | Implemented |
| Verify credentials before body parsing and keep keys scoped to target REST Invoke | `invocation_rest.go:21` selects one authentication branch using the shared Bearer grammar. `application_integrations.go:119` validates the encoded shape before SQL. `application_integrations.go:262` verifies by digest and compares the key's namespace before updating its row. | Classification tests cover malformed, multiple and valid-form bearers, unavailable dependencies, and unread bodies. The SQL Invoke test compares wrong-namespace and missing-app responses, validates invalid and revoked responses, and verifies denial of Publish, membership and integration management. The user-only verifier rejects an integration key for an MCP audience. | Implemented |
| Preserve the trusted end-user identity and exact accepted role names | `invocation.go:38` retains verified user grants. `invocation.go:88` validates machine assertions and derives the issuer from the admitted integration ID. `invocation.go:120` sends both credential paths through one existing engine transport. | The authenticated loopback engine captures both credentials, exact identity and role arrays, including an empty array and unknown roles. Malformed assertions dispatch nothing. User assertions leave signed identity and role grants intact. Existing placement and raw-body tests cover continued Invoke behavior. | Implemented |
| Retain only the presented key's latest successful acceptance time | `application_integrations.go:262` locks the key, confirms its scope, updates by verified digest using PostgreSQL's current time and `GREATEST`, then commits before body decoding and dispatch. | The SQL Invoke test observes the timestamp before engine completion, checks independent last use across keys on success and skill failure, and tests reversed completion and an already newer persisted timestamp. Wrong-scope and rejected credentials leave recorded timestamps intact. | Implemented |
| Rotate without changing integration identity and revoke only the selected credential | `application_integrations.go:237` deletes the selected active row under the app lock. Admission releases its key lock before engine work. `application_integrations.go:138` retains integrations with no active keys. | The SQL Invoke fixture exercises both active keys, zero-key listing, a new key under the same identity, distinct identities for separate integrations, and revocation after admission. The admitted request completes and the next use fails. | Implemented |
| Log effective owner-admin changes without credential material | `application_integrations.go:57`, `:82` and `:103` append only after completed mutation. `operations_log.go:16` projects the actor, timestamp, action, and applicable IDs or display name. | The management fixture checks event order and exact IDs, normalized actor, nonzero event times, and the absence of secrets or verification digests from raw audit JSON. | Implemented |

The machine credential restriction follows the [Application API keys contract](../future/go-backend-roadmap.md#application-api-keys). Owner administration remains a shared capability, with MCP delivery assigned to PR 2.3.5 and browser delivery assigned to the administration UI workstream. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Active Project Guardrails

None recorded in the design lens. Integration assertions preserve accepted domain values. Credential emission is limited by type and authorization.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test -p=2 ./internal/cloudbackend -run 'TestIntegrationKeyREST|TestPostgres(ApplicationIntegrations|IntegrationInvoke|Migration)Integration|TestInvoke' -count=1 -v` — new management and Invoke cases ran against disposable PostgreSQL and the authenticated loopback engine.
- PASS — `go -C platform test -p=2 ./... -count=1` — full Go suite with the disposable PostgreSQL fixture.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — exact local pin and 232 inputs.
- PASS — `git diff --check 0775c06`.
- NOT RUN — Packaged Java invocation and the optional real-duration Invoke deadline fixture — the Go change uses the existing wire transport, and the existing Go budget tests plus the authenticated loopback engine cover the affected boundary.

## Residual Risks and Optional Developer Checks

Public MCP and documentation endpoint exclusion remain assigned to PR 2.3.5, PR 2.3.7 and phase closeout. The current SQL tests cover the user-only verifier boundary and existing REST routes. Phase 3 invocation history also remains a separate delivery. No optional developer checks.

## Disposition

`clean`

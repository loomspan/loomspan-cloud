# PR 2.3.2 Code Review — Cycle 2

## Scope and Repository State

Reviewed the `main` working tree against `9464c02`. Included the tracked Go and Java changes and the untracked role store, REST handlers, PostgreSQL integration tests, and migration. No changes were staged. Other tickets’ plans and research were outside scope. The focused Java check used the isolated reactor for the locked Framework commit `f7644166cbd4495f5ff33171f8180bfd2e109424`. The two changed Java files matched their reactor copies by SHA-256 before the run.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This review produced only this artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Grant a role before sign-in, use application-scoped roles on Invoke, and propagate ordinary role denial | `application_skill_roles.go:111,216` uses the request’s admitted namespace, normalizes the grant email, and checks membership under the application lock. `applications.go:156` reads the verified caller’s application access and grants in a single statement. `invocation.go:30` passes the admitted roles and verified email to the engine. | `TestPostgresInvokeSkillRolesIntegration` captures the trusted metadata with a pre-granted signed caller, an owner with and without a grant, the same role name in a second app, and attempts to override the caller in the request. The test checks the exact 403 message and session ID after revocation. | Implemented |
| Reject unauthorized access and grants to nonmembers before mutation | `application_skill_roles_rest.go` authenticates REST callers and uses deferred input decoding for six routes. The shared operations in `application_skill_roles.go:39,56,85,111` enforce the Owner permission independently. `staging.go:62` checks Deleting again under the application row lock for edits. | `TestPostgresApplicationSkillRolesIntegration` covers unauthorized signed requests and a direct Manager call before input reading, unrelated callers, an invalid bearer, unrelated member and role references, and a Deleting application. It also verifies the grant to the implicit owner. | Implemented |
| Preserve assignments on downgrade, remove them atomically with membership or definition, and record effective changes | `migrations/00010_application_skill_roles.sql` constrains definition and grant keys to the application, with a foreign key from each grant to its definition. `application_memberships.go:194` and `application_skill_roles.go:185,216` serialize grants and cleanup under the same application lock. Mutations return effective changes after commit for the existing best-effort log. | `TestPostgresApplicationSkillRolesIntegration` verifies downgrade, removal and re-add, role deletion and recreation, a concurrent grant and member removal, cross-app isolation, the exact effective audit entries, and persistence when log append fails. `TestPostgresMigrationIntegration` verifies the upgrade path. | Implemented |
| Keep the captured grant through the admitted call and use fresh grants on the next call | `applications.go:156` captures the role and its grants from one PostgreSQL statement snapshot. `invocation.go:30` builds the trusted caller before reading the request and carries it into dispatch. | `TestPostgresInvokeSkillRolesIntegration` revokes access to the skill between admission and dispatch. The first request keeps the grant. The next request sends an explicit empty array. An injected access lookup failure yields retryable 503 before dispatch. | Implemented |
| Map literal role names to distinct Framework authorities and preserve input spelling | `InvocationService.java:33` adds the authority prefix to each literal. `application_skill_roles.go:144` excludes blank, malformed, and oversized definitions. `application_skill_roles_rest.go` rejects malformed Unicode escapes. The pinned `SkillRoleEvaluator` prefixes each literal in the policy when matching. | `InvocationControllerTest` exercises actual policy outcomes for `reviewer` and `ROLE_reviewer` and verifies the resulting authorities. `TestPostgresApplicationSkillRolesIntegration` verifies encoded query strings, Unicode validation, blank names, and literal names with surrounding spaces. | Implemented |

The browser administration workstream delivers the browser controls. PR 2.3.5 wires the same owner-authorized operations into MCP, and PR 2.3.8 wires shared Invoke into MCP. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) · [Phase 3 wire contract](../future/phase-3-api.md#discovery-and-access)

## Active Project Guardrails

The Design Lens records none. The shared operations trust verified identity, return existing permission outcomes, and preserve accepted literal role names and engine invocation content. The internal Java authority change updates its tests in place. [Design Lens](../design-lens.md) · [Platform instructions](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go test ./internal/cloudbackend -run '^(TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration|TestPostgresMigrationIntegration|TestPostgresApplicationMembershipIntegration|TestInvokePlacementIntegration)$' -count=1 -v` with disposable PostgreSQL.
- PASS — `go test -p=3 ./... -count=1` with disposable PostgreSQL.
- PASS — `go test -race ./internal/cloudbackend -run '^(TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration)$' -count=1 -v` with disposable PostgreSQL and MSYS2 cgo.
- PASS — `mvn --offline --batch-mode --no-transfer-progress -f execution-engine/target/phase3-skill-roles/pom.xml -pl engine -am '-Dtest=InvocationControllerTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. Seven tests ran with zero failures or skips.
- PASS — `go test ./internal/cloudbackend -run '^TestInvokeRealJavaIntegration$' -count=1 -v` with the pinned engine JAR and disposable PostgreSQL.
- PASS — `go build -o build/phase3-review2-skill-roles-loomspan-cloud.exe ./cmd/loomspan-cloud`.
- PASS — `go run ./internal/buildtool framework-inputs verify`. Verified all 232 locked inputs.
- PASS — `git diff --check 9464c02`.

## Residual Risks and Optional Developer Checks

None for this ticket. The phased MCP and browser work remains covered by its own delivery and acceptance criteria.

## Disposition

`clean`

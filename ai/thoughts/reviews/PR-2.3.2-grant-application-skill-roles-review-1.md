# PR 2.3.2 Code Review — Cycle 1

## Scope and Repository State

Reviewed the current PR 2.3.2 change against local commit `9464c02`. The scope includes the tracked Go and Java changes, untracked role operations and migration, the new integration tests, and this ticket's research and plans. Other Phase 3 ticket artifacts are outside this review. The review used the actual REST router, isolated loopback PostgreSQL, the exact-pin Java reactor, and its packaged engine.

## Findings

No actionable findings remain after the correction below.

## Findings Resolved in This Context

### [P2] Reject skill-role names the Java wrapper treats as blank

- Location — `platform/internal/cloudbackend/application_skill_roles.go:144` and `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationController.java:66`.
- Scenario — An Owner defines and grants a role whose name consists of ASCII information separators such as U+001C. Go's `strings.TrimSpace` accepted the name, while the wrapper uses Java `String.isBlank` for every role string.
- Impact — A persisted grant of that role made the member's Invoke requests fail with HTTP 400 before Framework, including requests for skills that require no role. The SQL guard and grant checks did not prevent the input from reaching that state.
- Evidence — The signed PostgreSQL integration test returned HTTP 204 for `PUT /skill-roles` with a U+001C-only name before the fix. The Java controller rejects that value while decoding `caller.roles`, before it can call `InvocationService`.
- Fix — The shared Go validation now counts U+001C through U+001F as blank characters in addition to Go whitespace. It rejects wholly blank names without changing accepted literals. The integration test exercises both a single separator and a mix with ordinary whitespace and expects HTTP 400 before storage.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Owner-only definitions and grants with normalized pre-sign-in members and implicit Owner eligibility | The six routes in `backend.go` authenticate before calling `ApplicationOperations`. Shared methods gate on `OwnerPermission` and check grant references within the namespace and row lock. | `TestPostgresApplicationSkillRolesIntegration` checks signed Owner, Manager, Caller, invalid credential, absent role/member, and direct shared access. | Implemented |
| Namespace isolation and transactional grant cleanup | Migration `00010` constrains assignments to a definition by `(namespace, name)`. Role deletion, grant mutation, and member removal acquire the same lifecycle-checked application lock. Membership downgrade leaves assignments intact. | The PostgreSQL tests observe same-name isolation, grant/removal concurrency, removal and re-addition, role deletion and recreation, and preservation of unaffected grants. | Implemented |
| Audit every effective change and preserve the operation outcome on append failure | `application_skill_roles.go` and `application_memberships.go` append after commit from changes reported by the store. The existing log records namespace, action, actor, time, and affected name/email. | The new integration test checks exact effective entries, no-op cases, other-namespace history, and the warning after a failed append. | Implemented |
| Admit verified subject and one snapshot of application and skill permissions | `applications.go` reads effective Cloud access and projected role names in one SQL statement. `invocation.go` holds those roles in the trusted caller through dispatch and does not derive them from the input. | `TestPostgresInvokeSkillRolesIntegration` checks normalized issuer/subject, ignored assertions, assigned and empty roles including Owner, unchanged in-flight grants across a revocation, and no dispatch when access is unavailable. | Implemented |
| Preserve role names and carry ordinary Framework denial | `InvocationService` prefixes each literal once and delegates access checks to Framework. The existing invocation response pipeline keeps engine status and text. | `InvocationControllerTest` exercises both role spellings and their distinct published skill policies. Go integration checks verbatim 403, session ID, and the subsequent empty role array. | Implemented |
| Deliver other interfaces through shared operations according to the phase | The ticket delivers REST and typed operations in the common permission boundary. PR 2.3.5 owns MCP skill-role management. Browser management follows the administration UI workstream and browser Invoke follows the V2 playground. | Shared operation test checks pre-decode denial independently of REST. | Implemented for this ticket |

## Active Project Guardrails

None recorded in the Design Lens. The platform's data fidelity instruction is preserved. Validation rejects input that cannot be forwarded as a valid role. Accepted identifiers and Framework failure text are preserved.

## Open Questions and Assumptions

None requiring a developer decision.

## Verification Results

- FAIL before fix — `go test ./internal/cloudbackend -run '^TestPostgresApplicationSkillRolesIntegration$' -count=1 -v` returned HTTP 204 for the new blank-role case. The expected status was HTTP 400.
- PASS — `go test ./internal/cloudbackend -run '^(TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration|TestPostgresMigrationIntegration|TestPostgresApplicationMembershipIntegration|TestInvokePlacementIntegration)$' -count=1 -v` with disposable PostgreSQL.
- PASS — `go test -p=3 ./... -count=1` from `platform` with disposable PostgreSQL.
- PASS — `mvn --offline --batch-mode --no-transfer-progress -f execution-engine/target/phase3-skill-roles/pom.xml -pl engine -am '-Dtest=InvocationControllerTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. Seven Java controller tests passed. The relevant Java sources matched the reactor copies by SHA-256.
- PASS — `go test ./internal/cloudbackend -run '^TestInvokeRealJavaIntegration$' -count=1 -v` with disposable PostgreSQL and the packaged exact-pin Java wrapper.
- PASS — `go test -race ./internal/cloudbackend -run '^(TestPostgresApplicationSkillRolesIntegration|TestPostgresInvokeSkillRolesIntegration)$' -count=1 -v` with disposable PostgreSQL.
- PASS — `go build -o build/phase3-review1-skill-roles-loomspan-cloud.exe ./cmd/loomspan-cloud` and `go run ./internal/buildtool framework-inputs verify`.
- PASS — `git diff --check 9464c02` and `gofmt -l internal/cloudbackend/application_skill_roles.go internal/cloudbackend/application_skill_roles_integration_test.go`.

## Residual Risks and Optional Developer Checks

No optional developer checks. Local evidence covers the scope of this ticket and uses no deployed issuer or live companion.

## Disposition

`fixes-applied`. A fresh independent review must verify the final candidate.

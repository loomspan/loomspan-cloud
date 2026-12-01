# Full Cloud Application Management over MCP Testing Plan

## Change Summary

Verify the Full Cloud MCP server exposes the contracted application tools through its actual HTTP route, with the same current permissions, outcomes, preserved diagnostic fields, and actor as REST. Exercise the full encoded and decoded pack boundary and the shared Publish wait under a real MCP request. Exercise the required exact-size pack transfer in CI.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Public tool schema | Missing required and optional fields, ambiguous selectors, or invalid nullable unions | List and call tools using the signed Full Cloud HTTP client |
| Permission and attribution | A Caller can mutate, a forbidden result leaks into a missing result, a key gains management access, or history loses the real actor | Real SQL, fresh signed contexts and cross-interface result comparison |
| Pack storage and transport | An encoded HTTP ceiling rejects the contracted ZIP or an oversized/invalid ZIP stages data | Exact-size disk round trip and rejection cases through one authenticated HTTP client session |
| Queued and reviewed publication | An HTTP limit returns early or an unconfirmed outcome loses its ID, duplicates dispatch, or changes the staged revision | A timed live HTTP hold, a controlled engine peer, and SQL status/receipt checks |
| Deployment | A default ingress deadline cancels an otherwise valid Publish call or changes another path | Go classifier tests and installer-rendered ingress assertions |

## Existing Coverage and Environment Constraints

- `platform/internal/cloudbackend/applications_rest_test.go` and `platform/internal/testissuer` sign fixture claims. Set `aud` for the canonical public MCP URL from the configured origin. Sign separate `authenticated` tokens for REST. Reuse the PR 2.3.3 Full Cloud HTTP client and request setup if committed. `platform/internal/mcpadapter/server_test.go` demonstrates official `mcp.StreamableClientTransport` with an HTTP wrapper and standalone SSE disabled for the stateless connection.
- `platform/internal/cloudbackend/database_integration_test.go` exposes `postgresFixtureSettings`, `postgresIsolate`, and `serveFixture`, using only an explicitly configured loopback PostgreSQL server. `reviewed_packs_integration_test.go` and `pack_history_integration_test.go` provide controlled engine exchanges, stage archives, retained-file tests, and Console observations. Extend the fixture with bounded context and existing production handler options needed by the MCP tests. Its normal context is 45 seconds, so allow up to two minutes for the queue case. Allow fixture tokens and the local HTTP client enough lifetime to complete that test without substituting an external refresh flow.
- `publication_test.go` uses `testing/synctest` for queue deadline equality and ambiguous dispatches. `publication_deadline_test.go` supplies patterns for connection loss, controlled JVM observations, and durable original receipt identity. Keep the existing explicit gate on its older wall-clock suite. The new HTTP queue case is required when the disposable database is configured.
- `http_policy_test.go` asserts Go production budgets with counted and uncounted request data. `platform/deploy/k3s/installer_test.go` runs the installer against a fake `kubectl` and asserts rendered resources. Continue using this local evidence for ingress settings. No configured cluster or hosted issuer is required here.
- The CI pack-transfer job must configure `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` with dedicated disposable values. Read test output to confirm required PostgreSQL cases ran without skip during local validation. `platform/AGENTS.md` requires preserved authored data and available user diagnostics. Use fixture-only values and avoid real credentials or externally connected agents.

## Failing Test First

- Name `TestCloudMCPApplicationToolSchemasIntegration`.
- Type. Local signed HTTP MCP contract integration.
- Location `platform/internal/cloudbackend/mcp_application_tools_test.go`.
- Arrange/Act/Assert. Start the PR 2.3.3 production handler with a ready fixture runtime and local issuer. Connect with a token valid for the installed MCP resource and call `tools/list`. Assert that `create_application`, `publish_pack`, and `download_pack` exist in addition to the existing discovery tool.
- Expected pre-fix failure. The discovery-only registration omits the three management tools. Record the exact failing command and missing tool names. After registration extend this test to the complete ticket tool/schema inventory.

## Tests to Add or Update

### 1. `TestCloudMCPApplicationToolSchemasIntegration`

- Type. Lightweight signed HTTP integration with a fixture runtime, without a PostgreSQL dependency for schema inventory.
- Location `platform/internal/cloudbackend/mcp_application_tools_test.go`.
- Assert the 31 names in the Phase 3 discovery/access and Manager tables through PR 2.3.5. Compare exact property names, required versus optional lists and types, including `applicationId` on every applicable scoped tool. Verify empty `list_applications` input, default-false `includeValidation`, both required nullable mission-timeout schema types, required false-capable booleans, and assignment and trace policy enums. Verify `oneOf` branches for the download selectors. Raw call cases should reject neither, both, a supplied null, or an empty selector, a missing `override`, and an explicit null where only a string is allowed. Keep behavior for valid arguments in the SQL cases.
- Use distinct already-signed application user and REST-only bearers to ensure HTTP authentication covers `initialize`, `tools/list`, and `tools/call`. Check generic transport errors are MCP errors or the appropriate HTTP protocol failures. No Console-only tools appear in this endpoint. Existing standalone tests check its profile and local limits remain intact.

### 2. `TestCloudMCPApplicationManagementIntegration` and `TestCloudMCPOwnerAccessIntegration`

- Type. Full Cloud local HTTP integration using isolated PostgreSQL and signed issuer. Location `platform/internal/cloudbackend/mcp_application_tools_integration_test.go`.
- As Owner, use `create_application` twice and compare app and namespace, including `existing`. Grant second identities Manager and Caller access, change and remove membership, and verify `list_members` and `list_applications`. A Caller can discover with its actual role and stable URL but cannot set requests. A Manager can change settings but cannot modify membership, roles or keys. Compare a foreign namespace and nonexistent namespace result. Revoke a granted user and call again on the same client session to prove access changes on the next request.
- Call all role/assignment and integration/key mutation forms and list results. Verify exact fields for an issued key and absence of `secret` from subsequent listing and log. Show `lastUsedAt: null` for unused keys, revoke and list zero keys for a retained integration, and ensure a prefixed integration bearer fails Full Cloud MCP authentication before tool effects. Verify no mutation for denied roles and exact actors in operations history. Compare a representative Owner and Manager operation with its REST equivalent under its separate `authenticated` token, including the inaccessible/forbidden distinction.
- As the non-owner Manager, list, set, replace and remove a fixture variable. Verify the exact stored string through a safe engine fixture capture or existing backing-store helper. Tool responses and the operation log expose only variable names and configured metadata. Check invalid or oversized edit leaves the prior value, including a tested malformed Unicode escape supplied as raw arguments. Exercise accepted and rejected boundary sizes for the compact edit projection. Check trace setting, false/true request switch, save and clear mission timeout, and the status fields for saved and observed values against a controlled authenticated Console snapshot. Compare durable state with REST and show history identifies the Manager.

### 3. `TestCloudMCPPackTransferIntegration`

- Type. Full Cloud local signed HTTP integration and required CI check.
- Location `platform/internal/cloudbackend/mcp_pack_tools_integration_test.go`.
- Reuse `stageArchive` and the sizing pattern in `TestRetainedPackHistoryIntegration`. Choose a valid pack with a stored asset and assert its encoded ZIP is exactly `publicationpack.MaxZIPBytes`. Write it as the first file under `t.TempDir()` and read it from disk for the request. Through one authenticated local SDK client session, call `upload_pack` and use the returned `stagedRevisionId` in `download_pack`. Decode into a different file, then read both source and destination and compare exact bytes and SHA-256. Check the tool's `sha256` against the locally computed digest on the original file. Verify the encoded input exceeded the old 1 MiB request cap and reached Full Cloud HTTP.
- Use the engine fixture to finish first validation and prove identical repeated bytes retain original revision, actor, timestamp and completed validation, including a completed invalid report. Verify default list omission, requested completed report, and explicit null for a revision without a completed attempt. Use the same route for explicit validation, then a temporary unavailable attempt and confirm the previous report remains visible. Download a confirmed publication by version and compare its original bytes and digest. Inspect independent staged and published current flags.
- Send malformed base64 and a separately encoded 1,000,001-byte value through the HTTP connection. Require actionable tool errors, zero new revisions and zero engine work. Verify one valid selector with a missing or wrong-app ID returns the same missing-retained-pack outcome as REST. Verify both selectors, neither and an empty selector fail before transfer. Check a Caller cannot upload or download a Manager pack and a caller with no app access gets the same outcome as an unknown app.
- Required CI job `.github/workflows/console-ci.yml` provisions the same type of PostgreSQL service and runs this test by exact name. It must execute the filesystem and HTTP checks, with no skip due to missing fixture configuration. Existing unrelated CI jobs continue to use their established fixtures.

### 4. `TestCloudMCPQueuedPublishIntegration`

- Type. Full Cloud HTTP integration with isolated PostgreSQL, local signed client and controlled engine/Console peer. Location `platform/internal/cloudbackend/mcp_pack_tools_integration_test.go`.
- Prepare two different valid staged revisions A and B first. Accept a reviewed Publish for A while B is staged. Use real fresh Validate and drop A's engine Publish connection after receiving the outbound request. For A, keep the authenticated Console fixture on a nonmatching snapshot so its ambiguous-dispatch hold remains in effect. Record A's target version and `requestId` independently of the waiting client. Match the current engine/JVM and generation in any released snapshot.
- Start another `publish_pack` for B on the Full Cloud endpoint and observe B's durable `pending` row and queue admission. Capture B's actual request ID and target version. Start the 31-second hold only after B is demonstrably queued. Bound the HTTP client with a production-compatible timeout above the scenario. Confirm B has no engine Publish dispatch and its original result channel is still open past 30 seconds. Query the durable row independently or through a second read call. A may already return `unconfirmed` while its 60-second engine hold is active. If A returns that result, confirm its own original receipt and diagnostic.
- Before the predecessor's hold ends and B's 90-second deadline, expose a fresh matching Console snapshot for A and allow ordinary resolution. Record exactly one new B Validate and Publish exchange. Acknowledge B through the existing peer contract and supply a matching fresh observation where necessary. Verify the same B client call returns `succeeded`, `confirmedAt`, B's recorded `requestId` and target version. Read receipt by ID, verify no duplicate B dispatch, and avoid retrying the tool. Use channels for engine handoffs and bound waits so early response or a stuck caller produces an explicit failure.
- Keep the production queue timers unchanged. The existing `TestPublishQueueDeadline` exercises 90-second still-queued and exact-deadline eligibility without an additional wall-clock hold. Extend `TestHTTPResponseBudgets` to assert `POST /mcp` at 210 seconds for counted and uncounted bodies and earlier context deadlines, while GET and nonmatching paths keep existing behavior. `TestInstallerContract` covers the exact K3s route, service, priority and budgets alongside existing Publish/Invoke and streaming routes.

### 5. `TestCloudMCPReviewedPublishIntegration`

- Type. Full Cloud signed HTTP and disposable SQL lifecycle integration. Location `platform/internal/cloudbackend/mcp_pack_tools_integration_test.go`.
- Restart before a first publication returns `not_yet_published` with meaningful text and no accepted row, version, or engine work. Stage A then B as a non-owner Manager, call Publish A without a confirmation and assert the A/B warning. Stage C, confirm A against now-stale B, and assert the A/C warning and zero accepted Publish requests. Confirm A against C with fresh Validate and Publish. Verify actual dispatched A bytes, accepted receipt fields, durable confirmed history, C still staged, and Manager provenance. Check `already_published`, `no_staged_revision`, and previously evicted retained bytes through existing setup patterns with no extra dispatch; compare typed effect and response fields with REST.
- Verify a known engine failure after acceptance returns a structured failed receipt with the original ID, version, status, and verbatim message. Then create a newer accepted operation and read the older failure through `get_operation_request`. Verify success lookup for an older receipt after Restart and that Restart uses the confirmed publication version with a new ID. Disconnect the controlled Console and read pack history and both receipts. No engine observation is required to serve the retained reads. Compare latest and by-ID response fields and access errors with REST.

## Safe Verification Commands

Run from `platform/`. Set the four fixture environment variables from `deploy/k3s/README.md` to an isolated loopback server for every required SQL check. A normal sandbox may require escalation for local-host networking. Treat required skipped SQL tests as unverified until run with the fixture.

- Starter red test `go test ./internal/cloudbackend -run '^TestCloudMCPApplicationToolSchemasIntegration$' -count=1 -v`.
- Production MCP and required SQL checks `go test ./internal/cloudbackend -run '^TestCloudMCP(ApplicationToolSchemas|ApplicationManagement|OwnerAccess|PackTransfer|QueuedPublish|ReviewedPublish)Integration$' -count=1 -v`.
- Queue and Go route policy `go test ./internal/cloudbackend -run '^(TestHTTPResponseBudgets|TestPublishQueueDeadline)$' -count=1 -v`.
- Rendered ingress `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1`.
- Standalone and prior transport regressions `go test ./internal/mcpadapter ./internal/webhost ./internal/cloudauth -count=1`.
- Broad local suite `go test -p=2 ./... -count=1` with the fixture set and without the unrelated real-Java or explicit extended deadline test gates. Confirm the focused suite proved real SQL and no unintended skip. Apply repository handling of the Framework input lock and other build inputs if baseline checkouts require setup.
- Full Cloud command build `go build -o build/phase3-pr235-loomspan-cloud ./cmd/loomspan-cloud`. Run `git diff --check` from the repository root.

## Optional Developer Checks

The external suite owns the intended companion's real local-file workflow after one sign-in. Report it as an external verification item. The required automated workflow above runs the same disk-to-disk application operation semantics on the local Full Cloud endpoint. [Pack transfer contract](../future/go-backend-roadmap.md#pack-history) · [Phase 3 completion evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)

## Exit Criteria

- [x] The schema red test fails for the missing preregistration tools and passes with the full contracted inventory.
- [x] Local signed HTTP tests execute the applicable schema, permission, lifecycle, content and provenance checks through the actual Full Cloud route. Required database tests run without skip.
- [x] The exact-size pack transfer runs locally and the CI workflow points at the same filesystem-to-filesystem integration test with a disposable service.
- [x] A queued call stays open past 30 seconds, retains its original receipt identity and returns confirmed success after eligibility, with exactly one dispatch. Deterministic unit coverage exercises the exact 90-second boundary.
- [x] Rendered ingress and Go classification match the 210-second MCP POST contract. The full safe suite and command build pass, with any unrelated external checks accurately identified.
- [x] Assertions cover all ticket acceptance criteria and use fixture credentials, loopback services and temporary files. No live service, deployment or remote sync is part of these checks.

## Implementation Evidence

- The initial `go test -p=2 ./internal/cloudbackend -run '^TestCloudMCPApplicationToolSchemasIntegration$' -count=1 -v` failed for the missing `create_application`, `publish_pack` and `download_pack` registrations. The completed HTTP schema test passes against all 31 tools through this ticket.
- `go test -p=2 ./internal/cloudbackend -run '^(TestCloudMCP(ApplicationToolSchemas|ApplicationManagement|OwnerAccess|PackTransfer|QueuedPublish|ReviewedPublish)Integration|TestHTTPResponseBudgets|TestPublishQueueDeadline)$' -count=1 -v` passed with disposable PostgreSQL. The queued case took 31.67 seconds and used the same MCP call and accepted ID through release and confirmation. The disk transfer kept both files and their matching SHA-256 in a temporary directory.
- `go test -p=2 ./deploy/k3s -count=1` passed the route, budget and rollout-order checks. `go build -p=2 -o build/phase3-pr235-loomspan-cloud.exe ./cmd/loomspan-cloud` built the Full Cloud composition.
- `go test -p=2 ./... -count=1` passed with the disposable database, including Cloud, standalone transport, and installer packages. The final cross-interface request-gating assertion also passed with `go test -p=2 ./internal/cloudbackend -run '^TestCloudMCPApplicationManagementIntegration$' -count=1 -v`.
- The `cloud-mcp-pack-transfer` workflow job runs the locally verified pack test with a disposable PostgreSQL service and no hosted credentials. The remote CI job and the real companion check remain outside the local run.

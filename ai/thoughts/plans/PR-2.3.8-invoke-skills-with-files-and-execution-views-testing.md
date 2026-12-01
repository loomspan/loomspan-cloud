# File Invocation and Execution Views Testing Plan

## Change Summary

Verify the same admitted Invoke operation through signed REST, target-app REST integration keys, and signed Full Cloud HTTP MCP. Measure the public envelope before trusted metadata, verify real Java multipart resource behavior, and preserve the contracted result, failure details and single-dispatch semantics. The test plan identifies a Framework prerequisite for one view-failure case. [Implementation plan](PR-2.3.8-invoke-skills-with-files-and-execution-views.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Authentication and access | An adapter bypasses application membership or treats assertions as signed-user identity | Signed users and real issued integration key, separate audiences, real public routes and dispatch counters |
| Decoded request size | Base64/framing, ignored claims, part headers or empty files escape counting, or a transport cap masks the shared error | Exact serialized lengths, independently generated before the request, and real HTTP at each boundary |
| Mapping and preservation | File bytes reach a different input, supplied null is overwritten, or Java rejects a valid upload before mapping | Lightweight engine inspections and packaged Java invocation of a published test skill |
| Observer and diagnostics | Mode changes mid-call, pre-session ID appears, or missing view changes an ordinary result | Controlled responses and setting barrier, pinned Java verification, plus upstream mapper prerequisite |
| Engine transport | Loss after dispatch is misreported or retried | Authenticated engine 503, proven unsent and ambiguous loss fixture dispositions with call counts |
| Runtime/deployment | MCP inherits standalone limits or a lower HTTP deadline, or shared servlet changes invalidate the pack limit | Actual Full Cloud HTTP MCP, rendered ingress assertions, and production Java Validate/Publish checks |

## Existing Coverage and Environment Constraints

`platform/internal/cloudbackend/invocation_rest_test.go` supplies signed REST fixtures and existing raw JSON limit checks. `invocation_integration_test.go` covers real Go placement, authenticated engine responses, routing and pre-diagnostic projection. `invocation_deadline_test.go` and `platform/internal/applicationclient/invocation_test.go` verify real HTTP transport budgets and dispositions. Add the Phase 3 cases to these existing helpers or in focused adjacent files. Use PR 2.3.3/5's actual Full Cloud composition and SDK Streamable HTTP tests. The standalone `mcpadapter` tests prove its independent profile only.

`database_integration_test.go` requires the explicit disposable loopback `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` test settings. Real Java cases also need an absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR`, the packaged wrapper containing the committed Framework pin, matching test fixture classes, and Java 21. Reuse `launchStageJava` and the existing milestone fixture classpath. Test packages without the required environment can skip these cases, so capture verbose output demonstrating execution in Step 4/5. Use the canonical pinned engine build or the verified exact-source offline reactor if Maven snapshot resolution makes host cache identity ambiguous.

The Phase 3 test-suite handoff owns live companions and real hosted sign-in. Repository evidence uses local signed JWTs with REST `authenticated` and Full Cloud MCP audience, local authenticated engine/Console, and disposable DB. No active deployment or production credentials are required.

## Failing Test First

- Name `TestInvokeFileStructure/valid_multipart_with_request_and_file_is_admitted`.
- Type authenticated local Go HTTP test, `platform/internal/cloudbackend/invocation_rest_test.go` or adjacent `invocation_input_test.go`.
- Arrange one published app and a signed Caller, then send `multipart/form-data` containing the required JSON part and one binary part. Use a test engine returning an exact successful envelope and incrementing a dispatch counter.
- Expect the current JSON-only adapter to return 400 and produce zero engine calls. After implementation expect success and one dispatch with the declared pointer, bytes and headers.

## Tests to Add or Update

### 1. `TestInvokeRESTLimits` and `TestInvokeAssertionLimitsIntegration`

- Type core HTTP fixture and disposable Postgres integration. Locations `platform/internal/cloudbackend/invocation_rest_test.go` and `invocation_integration_test.go`.
- REST JSON uses a valid object padded with raw whitespace at 20,971,520 and one byte over. Cover fixed Content-Length and actual unknown-length/chunked requests. Verify a 413 `rejected_before_execution` response with the 20,971,520-byte limit and “skill did not start” wording. Transport/auth bytes outside the body consume none of the allowance.
- Exercise matrix REST JSON/multipart × signed bearer/real issued target key × exact/over. Build valid `caller.subject` strings that consume the last available bytes. Compute the entire multipart stream with final boundary, independently assert its length, then change only one ASCII subject byte for the oversized request. For same-size signed cases include a syntactically valid but ignored assertion field. Use ordinary signed role setup so observed issuer, subject and roles differ visibly from the supplied assertion. For key successes assert the stable derived issuer and exact subject/roles, including the supplied long subject. For every oversized request assert zero dispatch delta.
- Cover exactly 25 and 26 mapped file parts including empty bodies, and test the 413 body limit with a complete caller multipart stream separately from the count. Verify metadata does not count as a file. Overages produce zero engine calls.

### 2. `TestInvokeFileStructure` and `TestCloudMCPInvokeFilesIntegration`

- Type shared Go parser and real HTTP. Locations `platform/internal/cloudbackend/invocation_input_test.go` and new `mcp_invocation_integration_test.go`.
- Inspect real outbound authenticated engine multipart. Compare binary payloads and digest, original names and content types including an escaped or Unicode filename, exact pointer, untouched ordinary arguments, application namespace and trusted admitted identity for one REST call and one signed SDK HTTP MCP call. Use a target integration multipart call with identical files and inspect its asserted identity. Verify JSON and metadata-only multipart semantics match, including exact non-integer JSON and empty object file-only input. Cover nested array paths and order-independent mappings.
- Through the actual adapters, reject invalid MCP base64, REST repeated/missing/unused parts and request metadata duplication, ambiguous reference or two paths referring to one part, and malformed pointers or duplicate decoded destinations in each file transport. Include `~0` and `~1` positive escaped paths and negative invalid escape. Count zero engine dispatches for all caller-side rejections.
- Verify SDK schema via authorized `tools/list` for all three new tools, including optional files, required fields, and object arguments. Unrelated tools and the existing pack transfer keep working. Exercise REST-only bearer rejection at MCP without dispatch and after a role revocation if covered by the shared fixture.

### 3. `TestCloudMCPInvokeFileLimitsIntegration`

- Type signed SDK client through an actual listener and production Full Cloud HTTP handler, in `platform/internal/cloudbackend/mcp_invocation_integration_test.go`. Use disposable Postgres and a counting lightweight authenticated engine.
- Send four boundary cases over the endpoint: 25 and 26 files (some zero length), then complete decoded bodies of 20,971,520 and 20,971,521 bytes. Compute the expected bytes independently using fixed-width boundary and production framing rules (stable generated part identifier shape, headers, metadata JSON, final boundary). Assert the serialized HTTP MCP JSON-RPC payload is larger than the previous interim transport cap. Control padding by changing one byte in binary file content so all other inner fields and both boundaries retain their byte lengths. Test limits separately so each error identifies its own limit.
- Exact cases reach Java through the engine stub once. Over cases produce an MCP tool error with the exact shared limit message and zero dispatch delta. A HTTP 413, truncated transport error, or SDK rejection before the tool cannot pass these shared limit tests. Check that an encoded envelope over 32 MiB triggers the intended new transport admission response independently.

### 4. `TestCloudInvokeExecutionViewsIntegration`

- Type real signed REST and Full Cloud HTTP MCP, in `platform/internal/cloudbackend/mcp_invocation_integration_test.go` or a closely related file. The published application uses one controlled engine, disposable production storage, and separate signed Manager and Caller sessions.
- GET both ways shows false by default and subsequent SET changes it. Manager can change it and Caller cannot read or change it. REST PUT returns 204 and rejects a missing/null/nonboolean value, and the SDK schema requires the boolean. Apply setting independently of publication or any trace policy. Assert no Publish, Restart, or other admin dispatch for the edit.
- For both REST and MCP and both settings, run success with exact string including spaces or JSON text, post-session failure with original message/status/issues/sessionId, and pre-session failure with message/issues and no sessionId. The fixture returns rich diagnostics even when off. Inspect the outgoing trusted payload for absent or `always` request field and ensure caller-supplied mode, namespace and identity cannot override it.
- While enabled, preserve complete available view and failure debug/diagnosis. Exercise view missing or explicit null on success and both failure types with unchanged status/result/message/issues and session IDs. Prefer a legal empty string result and an empty but present issues array in the matrix. While disabled, omit every view-controlled field including on confirmed errors. In MCP assert success fields use structured content and known failure uses an MCP tool error preserving the same fields and verbatim text. Confirm 503 and 502 outcomes are distinguishable without inspecting the Go adapter.
- Hold one engine call using a channel barrier after the engine observes its requested mode. Switch the setting through the other interface, release the first response, and start a second Invoke. The first uses its captured request and response mode, the second uses the new setting. Count one dispatch per allowed call.
- Exercise existing Caller disabled/unpublished/Deleting, no eligible engine, authenticated engine 503 (including missing or partial body) and loss after dispatch, plus one attempted dispatch on each known/unknown outcome. Assert the latter is 502 with the repeat-side-effect warning and no automatic resubmission. Proven-unsent does not become unknown. Disabled 503 has no `Retry-After`.

### 5. `InvocationMultipartControllerTest` and `TestInvokeMultipartRealJavaIntegration`

- Type direct controller/real servlet and Go through the packaged exact-pin Java production route. Locations `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationMultipartControllerTest.java`, `platform/internal/cloudbackend/invocation_java_integration_test.go` and the existing milestone fixture package.
- Add a milestone-only executor method that reads the nested file resource using two separate `getInputStream()` calls, reports both digests and sizes and the received filename, and records a fixture execution count. Author a skill using its target and the pinned Framework's attachment schema with nested array/object parents. Use a known 1,000,001-byte payload, published by the existing real Go Staging/Publish fixture, and verify both reads equal the original bytes by separate length and SHA-256 checks. Capture the tested part's supplied content type at the Java HTTP ingress fixture before relying on Framework media-type detection, which is a separate semantic step. Keep generated fixture metadata in the test profile only and avoid dumping the full file. Include a packaged-connector boundary case with more than 2 MB of JSON metadata and 25 files, plus an accepted filename header exceeding the original 512-byte connector default.
- Exercise malformed internal requests directly at Java's same multipart URI, including no metadata, multiple metadata parts, wrong JSON type, unknown/repeated binary parts, missing part reference, bad escape and duplicate target. The production resolver yields documented known 400, no session ID and no invocation. Run scalar traversal, existing null leaf, existing non-null leaf and array gap via Go with otherwise valid metadata. Each yields one engine transport dispatch, zero final skill runs, preserved Java error message, and omitted sessionId. Include positive file-only input and a populated array with contiguous new file entries listed in reverse order.
- Run the existing pack validation and publication integration checks against the packaged wrapper. Also call both actual Java pack endpoints with a 1,000,001-byte file and required metadata, so the independent ZIP adapter proves the unchanged limit rather than a Go precheck. Assert the two requests are rejected and the previously served publication remains available.
- Extend `InvocationCutoverTest.java` or add a controlled mapper/Framework barrier. Once A's descriptor has been read and the files prepared, publish B with a different input shape, then release ordinary Invoke. Verify B's actual ordinary success or documented known validation failure and only one invocation. No generation ID or consistency condition is asserted.
- For enabled-view local projection run pre-session and post-session failures and supplied/null views. Observe the existing observer method was called with the same trusted identity. A controllable template that succeeds or throws before delivering a view establishes wrapper-side null/status behavior. The Framework pre-return mapping exception has its separate prerequisite below.

### 6. Framework-owned view mapping failure regression

Exercise the adopted pin's ordinary observer overload with a deterministic injecting mapper that throws after one successful skill execution, and after one skill failure. Record original exact text/message/status and root session ID, ensure no view is delivered, and prove only one execution. The Cloud test should additionally demonstrate Java can return `executionView:null` and preserve outcome through both public adapters. A lightweight engine returning null verifies Go projection, but does not prove the failure in the real Framework success finalizer is isolated. Require Framework review/build evidence and an exact catalog-containing pin before closing. [Framework blocker and references](PR-2.3.8-invoke-skills-with-files-and-execution-views.md#framework-view-construction-prerequisite)

### 7. Timeout and standalone regression

In `platform/internal/cloudbackend/invocation_deadline_test.go`, verify the existing maximum-derived Go public and Go-to-engine budgets apply for REST JSON, REST multipart and the authenticated MCP Invoke tool. Use short, injectible clocks or captured context deadlines to prove elapsed HTTP request time is subtracted from the individual tool deadline. Exercise a configured maximum below the shared 210s MCP POST allowance and an installed public Invoke budget above it. In `platform/deploy/k3s/installer_test.go`, read rendered ingress values and confirm the MCP exact POST rule follows the larger applicable allowance while REST Publish keeps 210s. Preserve standalone SDK size and response policy with its existing tests.

## Safe Verification Commands

- From `platform/`, focused `go test ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s -run 'Test.*(Invoke|ExecutionViews|Ingress|MissionTimeout)' -count=1 -v`. Include verbose fixture-gated results.
- From repository root, `pwsh -NoProfile -File execution-engine/build-pinned.ps1 -FrameworkSource ../loomspan-framework`. This runs the Java wrapper suite. If using a local offline exact-source reactor, record the actual command and proof of byte-identical pinned embedded starter.
- Set the absolute packaged wrapper in `LOOMSPAN_TEST_STAGE_ENGINE_JAR`. From `platform/`, `go test ./internal/cloudbackend -run '^(TestInvoke(RealJava|MultipartRealJava)Integration|TestCloudMCPInvokeFilesIntegration|TestCloudMCPInvokeFileLimitsIntegration|TestCloudInvokeExecutionViewsIntegration|TestInvokeAssertionLimitsIntegration)$' -count=1 -v` with disposable PostgreSQL and the fixture classpath.
- From `platform/`, `go test -p=3 ./... -count=1` with disposable PostgreSQL, plus `go run ./internal/buildtool framework-inputs verify`. Run `git diff --check` at repository root.

## Step 4 verification evidence

- The PostgreSQL-backed `TestInvokeFileStructure` reproduced HTTP 400 with zero engine dispatches before the fix. The same request passed and dispatched once after the fix.
- `go test -p=1 ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s -run 'Test.*(Invoke|ExecutionViews|Ingress|MissionTimeout)' -count=1 -v` passed with disposable PostgreSQL and the exact-pin Java wrapper. It includes actual REST and HTTP MCP upload boundaries, both authenticated key and signed-user assertion byte limits, shared lifecycle and diagnostics, request-arrival deadlines, and rendered 210s and 230s MCP rollout budgets.
- `go test -p=1 ./... -count=1` passed with disposable PostgreSQL in the isolated implementation worktree. A late schema refinement excludes null from the optional files array. The final selective rerun `go test -p=1 ./internal/cloudbackend -run 'TestCloudInvokeExecutionViewsIntegration|TestCloudMCPApplicationToolSchemasIntegration|TestCloudMCPInvokeFileLimitsIntegration' -count=1 -v` passed.
- `go run ./internal/buildtool framework-inputs verify` verified 233 inputs from `982497f6868dc3a2b5e12346116fca16b028afc0`. The exact-pin offline reactor ran 73 wrapper tests before the final stream-lifetime cleanup and 22 affected tests after it. The final wrapper SHA-256 is `73835da1b78331a6952742e8b44ea51ad017c73c0a4d65b16b623585cb779e6d`, and its embedded starter SHA-256 is `d06dce77210cb74a6a432eb32a0f9cc9b79de14d9f81502441d9f5a93df00d87`. Real Go through Java verified the original filename, media type, byte count and both 1,000,001-byte digests. Shape failures reached the controller once each and started no skill.
- The raw HTTP MCP test verifies exact diagnostic integers on both successful and failing replies. The tool error reports the same response facts along with the engine or Cloud status because tool replies arrive in an HTTP 200 JSON-RPC envelope.
- The worktree uses a snapshot of the earlier MCP adapter during isolated development. Preserve the existing registrations and extend the exact tool inventory after integrating the intervening tickets. Rerun the merged checkout before independent review. The long, opt-in `TestInvokeOutboundDeadline` was skipped. The focused short header/body and HTTP arrival deadline checks passed.

## Optional Developer Checks

None. The external cross-phase suite covers the live companion, real issuer and user-facing browser acceptance independently.

## Exit Criteria

- [x] Red tests reproduce missing multipart support, and the shared operation and actual endpoint matrix pass after implementation.
- [x] Exact and one-over body/count checks cover REST and actual HTTP MCP, including ignored/accepted REST assertion bytes, with correct response and no rejected engine dispatches.
- [x] Packaged pinned Java consumes a nested repeatable 1,000,001-byte resource, rejects impossible mapping before execution, and enforces both pack ZIP limits.
- [x] Both transports preserve exact results, messages, status/disposition, optional issues/session IDs, and the admitted view setting in all covered cases. Approved Framework pin and deterministic throwing-mapper tests close the upstream gate.
- [x] Timeout/ingress and profile regression checks and broad safe Go/Java suites pass in the isolated worktree. The commands and results above are available for PR 2.3.11. Every new prerequisite-gated Java and PostgreSQL test ran.

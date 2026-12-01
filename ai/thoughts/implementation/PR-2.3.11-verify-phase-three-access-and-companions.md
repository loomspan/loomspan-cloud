# Phase 3 access and companion verification

## Public application operations

The collection is `/api/cloud/v1/applications`. Other REST routes in this table are relative to `/api/cloud/v1/applications/{applicationId}`. The names, input types, optional arguments and selector rules come from the [wire contract](../future/phase-3-api.md). Signed REST and browser requests use the `authenticated` audience. Companion requests use the exact public MCP resource URL. All interfaces use the same scoped operations. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

| REST method and route | HTTP MCP tool and arguments | Minimum access | Browser delivery | Executable evidence |
| --- | --- | --- | --- | --- |
| POST collection | `create_application(slug)` | Signed-in user | Administration UI | `TestPostgresOwnerApplicationsIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| GET collection | `list_applications()` | Signed-in user | Phase 3 picker | `TestPostgresCloudCompanionDiscoveryIntegration`, `TestPhaseThreeCallerWorkflowIntegration` |
| GET /members | `list_members(applicationId)` | Owner | Administration UI | `TestPostgresApplicationMembershipIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| PUT /members | `set_member_role(applicationId, email, role)` | Owner | Administration UI | `TestPhaseThreeCallerWorkflowIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| DELETE /members?email=… | `remove_member(applicationId, email)` | Owner | Administration UI | `TestPhaseThreeCallerWorkflowIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| GET /skill-roles | `list_skill_roles(applicationId)` | Owner | Administration UI | `TestPostgresApplicationSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| PUT /skill-roles | `define_skill_role(applicationId, name)` | Owner | Administration UI | `TestPostgresApplicationSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| DELETE /skill-roles?name=… | `delete_skill_role(applicationId, name)` | Owner | Administration UI | `TestPostgresApplicationSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| GET /skill-role-grants?email=… | `list_skill_role_grants(applicationId, email)` | Owner | Administration UI | `TestPostgresApplicationSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| PUT /skill-role-grants | `grant_skill_role(applicationId, email, name)` | Owner | Administration UI | `TestPostgresInvokeSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| DELETE /skill-role-grants?email=…&name=… | `revoke_skill_role(applicationId, email, name)` | Owner | Administration UI | `TestPostgresApplicationSkillRolesIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| GET /integrations | `list_integrations(applicationId)` | Owner | Administration UI | `TestPostgresApplicationIntegrationsIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| POST /integrations | `create_integration(applicationId, name)` | Owner | Administration UI | `TestPostgresApplicationIntegrationsIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| POST /integrations/{integrationId}/keys | `issue_integration_key(applicationId, integrationId)` | Owner | Administration UI | `TestPostgresIntegrationInvokeIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| DELETE /integrations/{integrationId}/keys/{keyId} | `revoke_integration_key(applicationId, integrationId, keyId)` | Owner | Administration UI | `TestPostgresIntegrationInvokeIntegration`, `TestCloudMCPOwnerAccessIntegration` |
| POST /staging | `upload_pack(applicationId, zipBase64)` | Manager | Phase 3 staging | `TestPostgresStagingIntegration`, `TestCloudMCPPackTransferIntegration` |
| GET /packs | `list_packs(applicationId, includeValidation?)` | Manager | Administration UI | `TestRetainedPackHistoryIntegration`, `TestCloudMCPPackTransferIntegration` |
| GET /packs/download | `download_pack(applicationId, stagedRevisionId?, publicationVersion?)` | Manager | Administration UI | `TestCloudMCPPackTransferIntegration`, `TestCloudMCPApplicationToolSchemasIntegration` |
| POST /validate | `validate_pack(applicationId, stagedRevisionId)` | Manager | Phase 3 exact-revision validation | `TestPostgresExplicitValidationIntegration`, `TestCloudMCPReviewedPublishIntegration` |
| POST /publish | `publish_pack(applicationId, selectedRevisionId, currentStagedRevisionId?)` | Manager | Administration UI | `TestReviewedPublicationIntegration`, `TestCloudMCPReviewedPublishIntegration`, `TestCloudMCPQueuedPublishIntegration` |
| POST /restart | `restart_application(applicationId)` | Manager | Administration UI | `TestRestartPublicationIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| GET /requests/{requestId} | `get_operation_request(applicationId, requestId)` | Manager | Administration UI | `TestPublicationRequestIntegration`, `TestCloudMCPReviewedPublishIntegration` |
| GET /latest-operation | `get_latest_operation(applicationId)` | Manager | Administration UI | `TestApplicationLifecycleHistoryIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| GET /status | `get_application_status(applicationId)` | Manager | Phase 3 status | `TestApplicationLifecycleStatusIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| GET /variables | `list_variables(applicationId)` | Manager | Administration UI | `TestPostgresApplicationVariablesIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| PUT /variables | `set_variable(applicationId, name, value)` | Manager | Administration UI | `TestPostgresApplicationVariablesIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| DELETE /variables?name=… | `remove_variable(applicationId, name)` | Manager | Administration UI | `TestPostgresApplicationVariablesIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| PUT /settings/mission-timeout | `set_mission_timeout(applicationId, override)` | Manager | Administration UI | `TestApplicationLifecycleStatusIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| PUT /settings/trace-policy | `set_trace_policy(applicationId, tracePersistencePolicy)` | Manager | Administration UI | `TestApplicationLifecycleStatusIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| PUT /settings/requests | `set_requests_enabled(applicationId, requestsEnabled)` | Manager | Administration UI | `TestApplicationRequestsAdmissionIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| GET /operations-log | `get_operations_log(applicationId)` | Manager | Administration UI | `TestApplicationOperationsLogIntegration`, `TestCloudMCPApplicationManagementIntegration` |
| POST /promotions | `promote_pack(sourceApplicationId, destinationApplicationId, publicationVersion)` | Manager on both applications | Administration UI | `TestCloudMCPPromotionIntegration`, `TestPostgresPromotionRejectionsIntegration` |
| GET /openapi.json | `get_invocation_documentation(applicationId)` | Caller | Phase 3 documentation | `TestPhaseThreeCallerWorkflowIntegration`, `TestCloudMCPInvocationDocumentationIntegration`, `TestInvocationDocumentationAvailabilityIntegration` |
| POST /invoke | `invoke_skill(applicationId, skill, arguments, files?)` | Caller or target REST integration key | V2 playground | `TestPhaseThreeCallerWorkflowIntegration`, `TestPostgresIntegrationInvokeIntegration`, `TestCloudMCPInvokeFileLimitsIntegration`, `TestInvokeMultipartRealJavaIntegration` |
| GET /settings/execution-views | `get_execution_views(applicationId)` | Manager | Administration UI | `TestCloudInvokeExecutionViewsIntegration` |
| PUT /settings/execution-views | `set_execution_views(applicationId, executionViewsEnabled)` | Manager | Administration UI | `TestCloudInvokeExecutionViewsIntegration` |
| GET /invocation-history | `list_invocations(applicationId, cursor?)` | Manager | Administration UI | `TestPostgresInvocationHistoryIntegration`, `TestPostgresInvocationHistoryPagingIntegration` |

## Integrated evidence

- `TestCloudMCPApplicationToolSchemasIntegration` compares all 37 tools returned through signed HTTP, including the nested optional file array, nullable timeout override, selector and confirmation shape. The disk transfer and reviewed publication tests exercise valid download selectors and the stale confirmation behavior.
- `TestPhaseThreeCallerWorkflowIntegration` publishes through the Owner route before granting the Caller. It checks audience isolation, follows the actual discovery URL path, compares REST and MCP documentation, invokes both entry points, and reads the trusted interface and normalized user identity from Owner history. A Caller Publish produces 403 before revocation and the same 404 as a missing namespace after revocation, with no extra receipt or dispatch.
- `TestPostgresIntegrationInvokeIntegration` uses two active keys against a published application for a success and a known skill failure. Only the presented key updates its timestamp. Both calls retain the integration issuer and record the authenticated integration ID and asserted end-user ID. The test sends both keys to documentation, MCP, management, and another eligible application's Invoke route. Rejection preserves both timestamps and dispatch counts. `TestPostgresInvocationHistoryIntegration` verifies zero Go log output and no dispatch or history entry on disabled REST and MCP invocations.
- `TestPostgresApplicationMembershipLifecycleIntegration` and `TestPostgresApplicationMembershipAdmissionIntegration` cover non-owner Manager operation and revocation, and `TestPostgresInvokeSkillRolesIntegration` covers admitted role snapshots. `TestCloudMCPPackTransferIntegration` proves the exact 1,000,000-byte disk copy. `TestCloudMCPQueuedPublishIntegration` covers one dispatch and the original receipt after a held queue. `TestCloudMCPPromotionIntegration` covers deterministic retry, later restaging and retention of the serving publication.
- `TestCloudMCPInvokeFileLimitsIntegration` sends each file/count limit case through the real Full Cloud HTTP MCP endpoint. `TestInvokeAssertionLimitsIntegration` covers signed and integration input budgets, `TestCloudInvokeExecutionViewsIntegration` covers both view modes, and `TestInvokeMultipartRealJavaIntegration` exercises the exact-pin Java multipart path. A publish between preparation and Framework admission can change the shape. The normal outcome of the admitting generation applies. [Invoke implementation and Framework evidence](../plans/PR-2.3.8-invoke-skills-with-files-and-execution-views-testing.md)
- PR 2.3.10 covers the browser Caller documentation, Manager status/staging and exact-revision validation, tab isolation, and reconnect after upload interruption. The Console-only suite covers its embedded shell, pairing and local MCP settings. [Browser testing plan](../plans/PR-2.3.10-discover-and-stage-applications-in-the-browser-testing.md)
- The exact Framework pin is `982497f6868dc3a2b5e12346116fca16b028afc0`. It contains the namespace catalog contract and the optional execution-view failure fix. Go materializes the corpus from this commit. Java packages the matching Framework starter and preserves the skill outcome when view mapping fails.

### Local verification

The isolated integrated Go checkout passed these six signed tests using disposable loopback PostgreSQL and the local Framework corpus:

```text
go -C platform test -p=1 ./internal/cloudbackend -run '^(TestCloudMCPApplicationToolSchemasIntegration|TestPhaseThreeCallerWorkflowIntegration|TestPostgresIntegrationInvokeIntegration|TestPostgresInvocationHistoryIntegration|TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration)$' -count=1 -v
```

The final checkout incorporates Cloud commits `9464c02`, `0775c06`, `99001d4`, `d1505d8`, `9e14c2a`, `68b0bbf`, `acb784d`, `b49be2f`, `3b52067`, and `9bdb1d4`. Closeout changes were present for the following passing verification with disposable PostgreSQL and the exact-pin Java wrapper.

```text
go -C platform test -p=1 ./internal/cloudbackend -run '^(TestPhaseThreeCallerWorkflowIntegration|TestCloudMCPApplicationToolSchemasIntegration|TestPostgresIntegrationInvokeIntegration|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration|TestInvoke(RealJava|MultipartRealJava)Integration|TestCloudMCPInvokeFileLimitsIntegration|TestInvokeAssertionLimitsIntegration|TestCloudInvokeExecutionViewsIntegration|TestCloudMCP(PackTransfer|QueuedPublish|Promotion)Integration|TestPostgresApplicationMembershipAdmissionIntegration|TestPostgresCloudCompanionDiscoveryIntegration)$' -count=1 -v
```

The real HTTP MCP Publish test held the call for more than 32 seconds and observed one engine dispatch. The Java route recorded the original Unicode filename, media type and byte count and returned two reads of the same 1,000,001-byte resource. Both Go-to-Java tests passed, including a completed admitted call after the Go caller disconnected.

The exact-pin Maven reactor passed 73 wrapper tests. After the final Java stream-closure change, it passed 22 focused tests and repackaged the wrapper. The final Java source and fixture hashes matched the reviewed artifact. The local wrapper at `execution-engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar` has SHA-256 `73835da1b78331a6952742e8b44ea51ad017c73c0a4d65b16b623585cb779e6d`. Its embedded starter matched the exact Framework build at SHA-256 `d06dce77210cb74a6a432eb32a0f9cc9b79de14d9f81502441d9f5a93df00d87`. Framework's 94 targeted tests included the throwing-mapper regressions and public API architecture test. [Invoke verification](../reviews/PR-2.3.8-invoke-skills-with-files-and-execution-views-review-2.md)

Both canonical profile builds passed on Windows with Go 1.26.5, Node 24.18.0, npm 12.0.2, the locked frontend packages and disposable PostgreSQL. Each build typechecked the frontend, passed 642 Vitest cases across 52 files, verified the embedded asset manifest and ran the full Go module suite. The Full Cloud build also enabled `LOOMSPAN_TEST_INVOKE_DEADLINE=1` for the real 75-second loopback exchange tests. Windows package test concurrency was limited with `GOFLAGS=-p=1`.

```text
go -C platform run ./internal/buildtool framework-inputs verify
go -C platform test -p=1 ./internal/cloudbackend -list .
go -C platform run ./internal/buildtool build-cloud
go -C platform run ./internal/buildtool build
npm --prefix platform/web run test:e2e -- --workers=1
```

All 41 Playwright Chromium cases passed against the final local assets. These included the Cloud two-tab case with a disconnected upload, plus the actual Console-only shell, pairing and local MCP controls. The issuer and engine boundaries used disposable local fixtures. The local Phase 1/2 acceptance renderer also passed fixture-only configuration and ingress checks with fake Docker and K3s boundaries.

The earlier Maven-generated directory was preserved at `platform/build/phase3-preexisting-framework-target` outside the verified `.framework-inputs` tree. The final verifier accepted all 233 inputs.

## Delivery handoff

- Phase 3 browser workflows cover signed-in discovery and per-tab selection, invocation documentation, Manager status/staging, and exact-revision validation. Reviewed Publish, Restart, promotion and remaining application management belong to the administration UI. The V2 playground owns browser Invoke. [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)
- Phase 4 retains the application namespace, publication generation/version and root session ID for authorized diagnostic lookup. The deployment mounts `packs`, `engine-traces`, `manual-uploads`, `application-logs` and `catalogs` at the corresponding `/var/lib/loomspan/` paths. Go uses the pack root, catalog root, application-log root and engine-trace root from Cloud configuration constants. The manual-upload mount is ready for Phase 4 trace import. Phase 4 owns subscriptions, authorization rechecks, trace lookup/import and deletion, plus the five-minute physical expiry pass. Invocation history already hides entries at the 30-day boundary. Operations history remains separate. [Cloud mounts](../../../platform/deploy/k3s/manifests/backend.yaml) · [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#handoff)
- `loomspan-cloud-test-suite` owns hosted Supabase compatibility, live companion selection and setup, actual signed-in and signed-out Supabase email consent, named callback and token exchange, automatic Caller discovery and a real invocation. The suite also owns the same-session local-file transfer after one sign-in without token copying and the complex integration scenarios. Manual cross-phase acceptance follows the four backend phases. [Hosted issuer decision](../plans/PR-2.3.3-connect-cloud-users-and-companions-testing.md) · [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases)

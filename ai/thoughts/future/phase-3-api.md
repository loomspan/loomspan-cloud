# Phase 3 Cloud REST and MCP API

This is the wire contract for Full Cloud application operations through Phase 3 and the Phase 4 additions identified below. The browser uses the same authorized operations for its [Phase 3 workflows](../phases/go-backend-phase-3-access-and-companions.md). The [Phase 1](phase-1-rest-api.md) and [Phase 2](phase-2-rest-api.md) contracts continue to define existing REST bodies, outcomes and timing. [Companion sign-in](go-backend-roadmap.md#companion-sign-in) governs the HTTP MCP connection.

## Reading the tables

The REST collection is `/api/cloud/v1/applications`. Except for the two collection operations, paths below are relative to `/api/cloud/v1/applications/{applicationId}`. MCP signatures list named JSON arguments. The `applicationId` argument is the exact assigned namespace. Promotion explicitly names both applications. A trailing `?` denotes an optional argument. IDs, names, secrets, selectors, cursors and timestamps on the wire are strings. Times use RFC 3339. REST query values use URL encoding.

Access is the minimum Cloud role on the named application. Owner includes Manager and Manager includes Caller. Each interface verifies its own credential and calls the same operation. The tool returns the operation’s response fields or the equivalent tool error. Only target-app REST Invoke also accepts an integration credential. See [application permissions](go-backend-roadmap.md#application-permissions) and [integration keys](go-backend-roadmap.md#application-api-keys).

## Discovery and access

The PR column names the ticket that supplies the REST or shared operation, then the MCP ticket when different. Creation’s REST operation already exists.

| PR | REST method and route | MCP tool and arguments | Access | Wire details |
| --- | --- | --- | --- | --- |
| 2.3.5 | POST collection | `create_application(slug)` | Signed-in user | Phase 1 creation result |
| 2.3.1 / 2.3.3 | GET collection | `list_applications()` | Signed-in user | `{applications: [{applicationId, namespace, role, documentationUrl}]}`; empty list when none are accessible |
| 2.4.14 | DELETE application resource | `delete_application(applicationId)` | Owner | REST 202 and MCP structured success with `{applicationId, namespace, state: "Deleting"}` after durable admission |
| 2.3.1 / 2.3.5 | GET /members | `list_members(applicationId)` | Owner | `{members: [{email, role}]}` |
| 2.3.1 / 2.3.5 | PUT /members | `set_member_role(applicationId, email, role)` | Owner | JSON `{email, role}` grants or changes membership |
| 2.3.1 / 2.3.5 | DELETE /members?email=… | `remove_member(applicationId, email)` | Owner | Removes membership and its skill grants |
| 2.3.2 / 2.3.5 | GET /skill-roles | `list_skill_roles(applicationId)` | Owner | `{skillRoles: [name, …]}` |
| 2.3.2 / 2.3.5 | PUT /skill-roles | `define_skill_role(applicationId, name)` | Owner | JSON `{name}` |
| 2.3.2 / 2.3.5 | DELETE /skill-roles?name=… | `delete_skill_role(applicationId, name)` | Owner | Removes definition and assignments |
| 2.3.2 / 2.3.5 | GET /skill-role-grants?email=… | `list_skill_role_grants(applicationId, email)` | Owner | `{email, skillRoles: [name, …]}` for the selected member |
| 2.3.2 / 2.3.5 | PUT /skill-role-grants | `grant_skill_role(applicationId, email, name)` | Owner | JSON `{email, name}` |
| 2.3.2 / 2.3.5 | DELETE /skill-role-grants?email=…&name=… | `revoke_skill_role(applicationId, email, name)` | Owner | Removes the selected assignment |
| 2.3.4 / 2.3.5 | GET /integrations | `list_integrations(applicationId)` | Owner | `{integrations: [{integrationId, name, keys}]}` including integrations with zero keys |
| 2.3.4 / 2.3.5 | POST /integrations | `create_integration(applicationId, name)` | Owner | JSON `{name}`; returns `{integrationId, name, keys: []}` |
| 2.3.4 / 2.3.5 | POST /integrations/{integrationId}/keys | `issue_integration_key(applicationId, integrationId)` | Owner | Returns `{keyId, createdAt, lastUsedAt, secret}` |
| 2.3.4 / 2.3.5 | DELETE /integrations/{integrationId}/keys/{keyId} | `revoke_integration_key(applicationId, integrationId, keyId)` | Owner | Revokes the selected key |

Discovery returns both identity fields with the same value. Use `Owner`, `Manager` and `Caller` for Cloud role values. Only the latter two are assignable. `documentationUrl` is the absolute installation URL of `GET /api/cloud/v1/applications/{applicationId}/openapi.json` for that application. The browser opens the URL returned by discovery. Integration listings expose each active key as `{keyId, createdAt, lastUsedAt}`; `lastUsedAt` is null until first use. Only issuance returns the secret. REST access mutations with no result fields return 204 on success. [Membership](go-backend-roadmap.md#application-permissions) · [Key lifecycle](go-backend-roadmap.md#application-api-keys)

An admitted management write yields a retryable 409 or equivalent MCP tool error. A new Delete against a deleting row yields 409 with `reason: "Deleting"` or the equivalent tool error. An unconfirmed admission yields a retryable 503 or equivalent tool error. The status read reports the persisted application lifecycle while cleanup runs, fails or is interrupted. Discovery includes the row while the caller remains authorized, and a fresh listing omits it after cleanup releases it. Creating with its reserved owner and slug returns the existing application's `applicationId` and `state: "Deleting"` in the conflict. [Application deletion](go-backend-roadmap.md#application-permissions)

## Packs, publication and settings

PR 2.3.5 exposes the existing Phase 1–2 shared operations through MCP. Their selectors, authorization, outcomes, status fields and response budgets follow the linked REST contracts. Each row here requires Manager access. Promotion requires it on both applications.

| PR | REST method and route | MCP tool and arguments | Inputs or result |
| --- | --- | --- | --- |
| 2.3.5 | POST /staging | `upload_pack(applicationId, zipBase64)` | REST takes ZIP bytes; both return the staging result |
| 2.3.5 | GET /packs | `list_packs(applicationId, includeValidation?)` | Optional boolean defaults to false |
| 2.3.5 | GET /packs/download | `download_pack(applicationId, stagedRevisionId?, publicationVersion?)` | Exactly one selector; MCP returns `{zipBase64, sha256}` |
| 2.3.5 | POST /validate | `validate_pack(applicationId, stagedRevisionId)` | Revision-specific validation |
| 2.3.5 | POST /publish | `publish_pack(applicationId, selectedRevisionId, currentStagedRevisionId?)` | Reviewed selection and stale-selection confirmation |
| 2.3.5 | POST /restart | `restart_application(applicationId)` | Restart receipt |
| 2.3.5 | GET /requests/{requestId} | `get_operation_request(applicationId, requestId)` | Durable receipt by ID |
| 2.3.5 | GET /latest-operation | `get_latest_operation(applicationId)` | Latest operation or null |
| 2.3.5 / 2.4.14 | GET /status | `get_application_status(applicationId)` | Includes required persisted `state` (`Active` or `Deleting`), serving status, saved and observed settings, latest operation and last confirmation |
| 2.3.5 | GET /variables | `list_variables(applicationId)` | Names and configuration status |
| 2.3.5 | PUT /variables | `set_variable(applicationId, name, value)` | Write-only string value |
| 2.3.5 | DELETE /variables?name=… | `remove_variable(applicationId, name)` | Selected name |
| 2.3.5 | PUT /settings/mission-timeout | `set_mission_timeout(applicationId, override)` | Required duration string or null for inheritance |
| 2.3.5 | PUT /settings/trace-policy | `set_trace_policy(applicationId, tracePersistencePolicy)` | `NEVER`, `ONERROR` or `ALWAYS` |
| 2.3.5 | PUT /settings/requests | `set_requests_enabled(applicationId, requestsEnabled)` | Boolean |
| 2.3.15 | GET /operations-log | `get_operations_log(applicationId, from?, to?, actor?, action?, requestId?, status?, cursor?)` | [Paged history search](#documentation-invoke-and-invocation-history) |
| 2.3.6 | POST /promotions | `promote_pack(sourceApplicationId, destinationApplicationId, publicationVersion)` | REST path identifies destination; JSON body is `{sourceApplicationId, publicationVersion}`. Returns ordinary destination staging result |

PR 2.3.12 applies one shared Publish/Restart admission decision per application. A busy MCP tool error identifies the active request ID. A terminal unknown outcome identifies the accepted request ID and tells the caller the engine may have applied the change. Either receipt lookup exposes the same durable status as REST. The administration UI consumes these outcomes when its Publish and Restart controls ship.

[Phase 1 staging and publication](phase-1-rest-api.md) · [Phase 2 lifecycle and settings](phase-2-rest-api.md) · [Promotion](go-backend-roadmap.md#publication-promotion)

## Documentation, Invoke and invocation history

| PR | REST method and route | MCP tool and arguments | Access | Wire details |
| --- | --- | --- | --- | --- |
| 2.3.7 | GET /openapi.json | `get_invocation_documentation(applicationId)` | Caller | The same per-application OpenAPI document |
| 2.3.8 | POST /invoke | `invoke_skill(applicationId, skill, arguments, files?)` | Caller; integration key on target REST route only | Local skill name; `arguments` is the ordinary REST `input` object; each optional file entry is `{filename, contentType, dataBase64, path}` |
| 2.3.8 | GET /settings/execution-views | `get_execution_views(applicationId)` | Manager | `{executionViewsEnabled}` |
| 2.3.8 | PUT /settings/execution-views | `set_execution_views(applicationId, executionViewsEnabled)` | Manager | JSON `{executionViewsEnabled}` with a required boolean; REST returns 204 |
| 2.3.15 | GET /invocation-history | `list_invocations(applicationId, from?, to?, skill?, caller?, interface?, routingDecision?, cursor?)` | Manager | Newest by arrival time |
| 2.3.15 | GET /operations-log | `get_operations_log(applicationId, from?, to?, actor?, action?, requestId?, status?, cursor?)` | Manager | Newest by event time |

REST accepts the same optional string fields as URL query parameters. Both endpoints return `{entries, nextCursor}` with up to 50 matches per page. Zero matches yield an empty array. The final cursor is null. To continue, repeat the filters and send the returned opaque cursor. Go checks current Manager access on each request.

Filters use AND. `from` is inclusive and `to` is exclusive. Both are RFC 3339 timestamps and a supplied pair must be increasing. Invocation `skill` matches exactly. `caller` matches normalized email or exact integration ID. `interface` accepts `REST`, `MCP` or `UI`, and `routingDecision` accepts `Engine selected` or `Rejected before dispatch`. Operations `actor` matches normalized email. `action` and `requestId` match exactly. Outcome `status` accepts `succeeded`, `failed` or `outcome_unknown`.

Invalid filters or a cursor from another application creation, history type, or filter set return REST 400 or an MCP tool error. If the history database cannot serve an authorized read, REST returns 503 and MCP reports history unavailable. Searches exclude entries aged 30 days or more at the time of each page read.

REST and MCP invocation share the response rules, including the string `result` and visibility of execution details. The file `path` is a JSON Pointer relative to input. Integration assertions travel in the REST body's `caller` object. The multipart envelope, size accounting and role rules are defined in the [Invoke ticket](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md). Application documentation describes the single real REST operation with a request variant per skill. [Documentation](go-backend-roadmap.md#invocation-documentation) · [Invocation history](go-backend-roadmap.md#application-invocation-log)

## Access changes in the operations log

Extend the [Phase 2 action vocabulary](phase-2-rest-api.md#settings-status-and-history) for effective changes. Every entry has `actor`, `at` and `action`. Email fields identify normalized member addresses; actor identifies the user making the change. Membership role fields use the same values as discovery. A no-op produces no access-change entry. Membership removal and role deletion also clear the corresponding assignments; record effective assignment removals as `skill_role_revoked` for each affected member and role. The existing best-effort append policy applies. [Application operations log](go-backend-roadmap.md#application-operations-log)

| PR | Action | Additional fields |
| --- | --- | --- |
| 2.3.1 | `member_added`, `member_role_changed`, `member_removed` | `email`, `previousRole`, `newRole`; previous is null on add, new is null on removal |
| 2.3.2 | `skill_role_defined`, `skill_role_deleted` | `name` (skill role) |
| 2.3.2 | `skill_role_granted`, `skill_role_revoked` | `email`, `name` (skill role) |
| 2.3.4 | `integration_created` | `integrationId`, `name` (integration display name) |
| 2.3.4 | `integration_key_issued`, `integration_key_revoked` | `integrationId`, `keyId`; keep the key secret out of history |

## Phase closeout

PR 2.3.11 exercises the Full Cloud HTTP MCP endpoint with the local client. Compare the application tools returned by `tools/list` with these tables, including names, required and optional arguments, types and selectors. Exercise discovery with an authorized user and follow the returned `documentationUrl` through REST. Compare the document with the result of `get_invocation_documentation` for the same application. The browser workflows in PR 2.3.10 consume these same operations. [Phase 3 completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

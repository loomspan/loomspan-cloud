# Phase 2 Cloud REST API

This document specifies the HTTP wire contract for this phase. The web UI and MCP use the same authorized application operations under the [Full Cloud interface contract](roadmap.md#internal-apis-and-external-interfaces).

Routes below are relative to `/api/cloud/v1/applications/{applicationId}`. Every route requires a bearer token and current Manager access, including reads, polls and retries. Use the Phase 1 authentication and error conventions (401, 403, 404, 503). Reject management writes to a deleting application with 409 and `reason: "Deleting"` before side effects. Malformed requests, invalid settings and invalid selector combinations return 400 with a human-readable `message`. Bodies are JSON except for a successful ZIP download. Times are RFC 3339 strings. [Phase 1 REST API](phase-1-rest-api.md) · [Application permissions](go-backend-roadmap.md#application-permissions)

## Publication and packs

| Method and route | Input | Response |
| --- | --- | --- |
| `POST /publish` | `selectedRevisionId` and optional `currentStagedRevisionId` from a stale-selection warning | Phase 1 selection outcomes and accepted receipt. See confirmation below. |
| `POST /restart` | No body | Before first publication, 409 with `code: "not_yet_published"` and `message`, without a receipt. Once accepted, use the Publish receipt with `operation: "restart"` and the existing publication version as `targetVersion`. |
| `GET /requests/{requestId}` | No body | 200 with the durable Publish or Restart receipt, including failed receipts. Unknown or foreign request ID returns 404. |
| `GET /latest-operation` | No body | 200 with `{"latestOperation":null}` before first acceptance, otherwise the same field contains the latest accepted receipt. |
| `POST /validate` | `{"stagedRevisionId":"A"}` | 200 with `stagedRevisionId` and the Phase 1 `validation` object for this fresh attempt. A completed check, including an invalid result, adds `completedAt` inside `validation`. An unavailable attempt returns `status: "unavailable"` and `message` inside `validation` and preserves the last completed report. An unknown or unretained revision returns 404. |
| `GET /packs` | Optional `includeValidation=true`, default false | 200 with `staged` and `published` arrays of retained entries. Empty arrays are valid. |
| `GET /packs/download` | Exactly one query parameter, `stagedRevisionId` or `publicationVersion`, with one nonempty value | 200 with the original bytes, `Content-Type: application/zip`, and `X-Content-SHA256` containing the lowercase hexadecimal SHA-256 of those bytes. Unknown or unretained selection returns 404. |

Each staged list entry has `stagedRevisionId`, `stagedBy`, `stagedAt` and boolean `current`. With validation requested, include `validation` containing the last completed Phase 1 report with `completedAt`, or null if none has completed. Otherwise omit the field. Each published entry has `publicationVersion`, `publishedBy`, `firstConfirmedAt` and boolean `current`. The two current markers are independent. MCP encodes the same download bytes as base64 for its tool result. [Pack history](go-backend-roadmap.md#pack-history)

If Go restarts and can prove an accepted Publish or Restart never sent its engine Publish request, record the original receipt as `failed` with `failure_status = 503` and diagnostic `Interrupted before dispatch`. An authorized by-ID GET returns HTTP 200 with the original `requestId`, `operation` and `targetVersion`, plus `status: "failed"` and `message: "Interrupted before dispatch"`. [Interruption and confirmation rules](go-backend-roadmap.md#publication-attempts)

An authorized by-ID GET for an indeterminate Publish or Restart returns 200 with its original receipt, terminal `status: "outcome_unknown"` and a diagnostic. The POST returns 502 for that outcome. Both operations share the [busy conflict and receipt contract](phase-1-rest-api.md#publish-and-request-lookup).

### Reviewed Publish example

1. The Manager submits `{"selectedRevisionId":"A"}` while B is staged. Go returns 409 with `{"code":"stale_selection","selectedRevisionId":"A","currentStagedRevisionId":"B","message":"…"}`.
2. To confirm, submit `{"selectedRevisionId":"A","currentStagedRevisionId":"B"}` to the same route. If C is now staged, Go returns a fresh 409 warning naming A and C. Each warning ends that request before acceptance.
3. With a matching confirmation, publish the reviewed A and leave the current staged revision in place. Phase 1 outcomes still apply, including 200 `already_published` and 409 asking for re-upload when A's ZIP has been removed. Accepted operations use the existing receipt fields and HTTP outcomes, including 200 for confirmed success, 502 for terminal outcome unknown, and the failure status and diagnostic for a terminal failure. [Publish and request lookup](phase-1-rest-api.md#publish-and-request-lookup) · [Restart confirmation](go-backend-roadmap.md#restarting-an-application)

## Settings, status and history

| Method and route | Input | Response |
| --- | --- | --- |
| `GET /variables` | No body | 200 with `variables`, an array of `{name, configured}` objects. List only saved names, each with `configured: true`. Removing a variable removes its entry. |
| `PUT /variables` | `{"name":"app.region","value":"west"}` | 204 after setting or replacing the named value. Names follow the pack grammar and are limited to 256 UTF-8 bytes inclusive. Values are write-only strings. Empty or whitespace-only values return 400. Preserve accepted strings exactly. The entire JSON body is limited to 65,536 bytes inclusive (413 above that limit). A rejected edit preserves the previous value. |
| `DELETE /variables` | One URL-encoded `name` query parameter | 204 when the named value is absent after removal. |
| `PUT /settings/mission-timeout` | `{"override":"45s"}` or `{"override":null}` to inherit | 204. Require the field. A new duration must be positive, have an explicit unit and be strictly below the Framework maximum. Invalid edits preserve the saved selection. |
| `PUT /settings/trace-policy` | `{"tracePersistencePolicy":"ONERROR"}` | 204. Accept `NEVER`, `ONERROR` or `ALWAYS`. |
| `PUT /settings/requests` | `{"requestsEnabled":false}` or `{"requestsEnabled":true}` | 204, including when the setting already matches. |
| `GET /status` | No body | 200 with the application status fields below. |
| `GET /operations-log` | Optional search query parameters | Returns `{entries, nextCursor}` as specified in [Phase 3 history search](phase-3-api.md#documentation-invoke-and-invocation-history). Each entry has `actor`, `at` and `action`. |

Status includes `applicationId`, `requestsEnabled` and `servingStatus`. Serving wire values are `requests_disabled`, `not_yet_published`, `temporarily_unavailable` and `serving`, using roadmap precedence. Phase 4 adds the required `state` field with the persisted application lifecycle (`Active` or `Deleting`). `latestOperation` has the same receipt-or-null shape as the latest lookup. `lastConfirmation` is null or `{operation, confirmedAt}`. `restoreFailure` is null or an object with the namespace's current restore diagnostic in `message`. [Application status](go-backend-roadmap.md#application-status)

Status also includes `missionTimeout` with fields `override` (null for inheritance), `maximum`, `effective`, `aboveMaximum` and `active`. Durations are explicit-unit strings. For a saved 90s override capped at 80s, return `override: "90s"`, `maximum: "80s"`, `effective: "80s"` and `aboveMaximum: true`. The `tracePersistencePolicy` object has `saved` and `active` fields. Each active value comes from the matching namespace in a fresh authenticated snapshot and is null when unavailable. [Mission timeout policy](go-backend-roadmap.md#mission-timeout-policy)

Log actions are `push`, `publish`, `restart`, `requests_enabled`, `requests_disabled`, `variable_set`, `variable_replace` and `variable_remove`. A push includes the newly committed `stagedRevisionId`. Publish and Restart entries include `requestId`, `targetVersion` and `event` (`accepted` or `outcome`), with `status` equal to `succeeded`, `failed` or `outcome_unknown` on outcome. Variable entries identify the name with `name` and omit both values. [Application operations log](go-backend-roadmap.md#application-operations-log)

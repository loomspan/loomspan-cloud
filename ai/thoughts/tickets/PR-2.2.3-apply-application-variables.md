# PR 2.2.3 — Apply encrypted application variables and saved trace policy to the selected pack

## Outcome

A Manager can publish the original pack with its destination namespace’s saved values and trace policy. Each serving generation captures its resolved configuration.

## Requirements

- For staging and explicit validation, compare Phase 1 authored-ZIP occurrences with the destination namespace's configured names. Report every occurrence of a missing name in fixture order with its authored path. Send authored bytes and effective settings to Java even when names are missing, then combine its completed diagnostics with those occurrences. These operations require no variable-value reads.
- For each Publish, Restart or automatic restore attempt, read and decrypt the destination's values once for the distinct referenced names. Capture that map and the effective settings in memory for the selected ZIP. During a new Publish, Go checks missing or blank occurrences against the captured map during fresh validation and sends that same map and settings on engine Publish. Overlapping edits have unspecified timing during capture. V1 requires no configuration version history or edit lock.
- Publish the original ZIP with the required explicit variable map, private visibility and destination settings. No host fallback. Framework captures resolved strings as literal data for that generation. Preserve the fixed session limits: depth 32, 20 MiB per attachment, and skill/tool/linter/model/provider/usage budgets of 64/128/32/64/192/200000. The timeout policy is supplied by the timeout ticket.
- Implement the Manager-authorized `PUT /settings/trace-policy` on the application. Persist the requested `tracePersistencePolicy` (`NEVER`, `ONERROR` or `ALWAYS`), expose the saved selection, and return 204. New applications default to `ONERROR`. [Settings REST contract](../future/phase-2-rest-api.md#settings-status-and-history)
- Keep tenant Vertex credential enforcement in the existing Java [PublicationService](../../../execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java). Its authored check runs on engine Validate. Its effective check runs on every engine Publish, including Restart and restore, before client creation. A tenant Vertex connection must supply nonblank service-account JSON through `gemini.credentials-json`. Surface Java's diagnostic with the connection path. Keep variable values out of settings reads, diagnostics and administrative log entries.

- Preserve the authenticated engine request shapes. Validate sends the original ZIP and metadata containing namespace and complete effective settings. Publish adds publicationVersion and a non-null variableValues map containing exactly one nonblank value per distinct referenced name, or an empty map for a reference-free pack. Reuse that captured combination even if someone saves an edit between validation and engine Publish. [Engine wire contract](../future/execution-engine-api.md#internal-api-requests)

## Acceptance criteria

- [ ] Stage and explicitly revalidate a pack with both a configured name and a missing name referenced at multiple paths. Verify zero calls to the variable-value reader, no value map in either engine Validate request, and every missing occurrence alongside the completed engine diagnostics.

- [ ] With the worked corpus, discover six occurrences in two files and read four names (provider.key, app.region, records.url, records.lookup-path). Publish into two private namespaces with different values and a third host value. Verify the provider and executor receive the correct namespace values. Missing/blank values report every authored location and a failed candidate leaves the previous generation serving.
- [ ] Exercise literal and variable Vertex credentials, missing declaration with host credentials available, missing/invalid values, variable-selected Vertex settings, file/URI credential fields, and an ordinary Gemini API-key connection. Verify the committed generation survives a rejected candidate.
- [ ] With the default `ONERROR` active, send `{"tracePersistencePolicy":"ALWAYS"}` through the Manager's PUT and verify 204. The saved selection becomes `ALWAYS` while the serving generation still reports `ONERROR`. Submit an invalid value and verify 400 with `ALWAYS` still saved. After the next successful Publish, verify the new generation reports `ALWAYS`. Provide the same value/settings resolution for Restart and recovery.

- [ ] Save a new value after a Publish has captured its inputs. Verify the engine receives the originally captured value for that attempt and a subsequent engine Publish uses the edited value. A reference-free pack still publishes with an explicit empty map.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [store application variables](PR-2.2.2-store-application-variables.md). [Encryption and variables](../future/go-backend-roadmap.md#application-variables) · [Variable corpus](../future/application-variable-conformance.md) · [ZIP variable rules](../future/publication-package-format.md#application-variables) · [Runtime and credentials](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes secret storage, deployment recovery and the Go-to-Java publication boundary.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.

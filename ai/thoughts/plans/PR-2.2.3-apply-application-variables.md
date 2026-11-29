# Publication variable and trace policy implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.3-apply-application-variables.md)
- [Research](../research/PR-2.2.3-apply-application-variables.md)
- A Manager can save a trace policy and publish the accepted ZIP with the destination application's exact saved variable strings. The engine captures the inputs in the new private generation.

## Current State

The [variable store](../../../platform/internal/cloudbackend/variables.go) already has a names-only query and an internal authenticated value reader scoped by namespace and requested names. [`stagingOperations.validate`](../../../platform/internal/cloudbackend/staging.go) uses names. [`dispatchPublish`](../../../platform/internal/cloudbackend/publication.go) instead checks an empty map during fresh Validate and sends that empty map to engine Publish. [`postgresPublicationStore.admit`](../../../platform/internal/cloudbackend/publication_store.go) already captures effective settings from the locked application row. The application row defaults to `ONERROR` and the application scanner reads that value. The existing authenticated namespace snapshot carries the serving generation's active trace policy.

[`PublicationService`](../../../execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java) invokes `TenantVertexPolicy` on authored Validate and before every effective Publish preparation. It passes the original resolved inputs to `SkillReloader.prepare` with private visibility. The Java fixture already exercises a real provider configuration, a test executor and independent private namespaces, while the existing Go-to-Java Publish integration covers a reference-free pack.

## Desired End State

Stage and the fresh names-only validation path read configuration presence and combine authored missing occurrences with completed Java findings. A new Publish reads only the distinct referenced values for its own namespace and holds the resulting non-null map and effective runtime settings through Validate and Publish. Every missing or blank value contributes every matching occurrence. On accepted failure the receipt stays addressable, the staged ZIP stays staged, and the last confirmed generation remains available. Both engine exchanges carry the exact accepted bytes. Only Publish carries `publicationVersion` and `variableValues`.

`PUT /settings/trace-policy` authorizes the Manager, persists one of the three supported values, and returns 204. Invalid input preserves the saved policy. Database application reads show the saved selection while authenticated engine snapshots show each serving generation's active policy. The later public status route will combine those sources.

## Scope

### In scope

- Captured values and runtime settings for new Publish and reusable resolution for Restart and restore.
- The usable names-only validation call for Stage and the later explicit recheck, with executable coverage of both uses at the shared operation boundary.
- Manager trace-policy PUT and persistence through the existing application row and its write lock.
- Exercising the existing effective and authored Java Vertex policy and the combined validation, capture and generation boundaries.

### Later tickets

- [PR 2.2.4](../tickets/PR-2.2.4-select-mission-timeouts.md) adds saved timeout selection. Preserve the current complete wire defaults meanwhile.
- [PR 2.2.6](../tickets/PR-2.2.6-publish-reviewed-packs.md) owns the named REST revalidation route, fresh report persistence and reviewed-selection behavior. Reuse the shared names-only check from this ticket for that route.
- [PR 2.2.8](../tickets/PR-2.2.8-restart-published-applications.md) and [PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md) own dispatch and recovery. They resolve the retained ZIP's names and current settings through the same path and call engine Publish without the fresh public Publish Validate exchange.
- [PR 2.2.10](../tickets/PR-2.2.10-inspect-publication-lifecycle.md) owns public status. It reads `Application.TracePersistence` and the active policy from a fresh authenticated matching snapshot.

## Active Project Guardrails

None recorded in the design lens. Preserve the [platform diagnostic fidelity rules](../../../platform/AGENTS.md). Administrative variable values are write-only under the settings contract. Construct diagnostics from authored locations and fixed error reasons, without filtering diagnostic text against variable contents or changing prompt and trace behavior.

## Impact and Risk Analysis

- A second value read after Validate could publish a different configuration than the worker checked. Capture once using the queue worker's context, before Java Validate. Keep the existing settings snapshot at acceptance. The roadmap leaves timing of concurrent edits during input reads unspecified. Settings and values remain fixed after capture, and no configuration edit lock spans engine calls.
- Value lookup and decryption can fail independently of Java. Preserve the accepted receipt and return a 503 diagnostic without input values or raw storage errors. A completed invalid Validate or missing occurrence returns 422 and makes zero engine Publish calls.
- Stage must keep functioning when a configured variable's ciphertext cannot be read. Its configured-name query remains independent from the value reader.
- A Manager PUT may race with a transition to Deleting. Reuse the current owner and lifecycle row lock within the setting write transaction.
- The Java policy must report connection paths while keeping resolved values out of diagnostics. The research concern about substituted connection names is resolved by the [pack grammar](../future/publication-package-format.md#application-variables). Both Go discovery and the pinned Framework `AuthoredYamlVariables.selectExecution` scan connection values. The map's connection name is authored and sits outside substitution. Framework records authored origins for variable-selected unsupported fields through `AuthoredMap.variableKeyLocation` and `ExecutionConfigurationParser.keys`. Exercise this boundary and keep Java's actionable paths and fixed credential failure reasons.

## Implementation Approach

Keep acceptance, dispatch evidence, placement and receipt rules in the existing publication flow. Reuse the exact ZIP inspection and `validatePack` diagnostic ordering. Give `publicationOperations` the same internal value-reader method that the verified runtime store already provides. Have one small resolution path return the original operation settings and a non-null, destination-scoped map by resolving `Discovery.Names`. Reuse the shared ordered missing-occurrence logic for both name presence and nonblank captured values. Stage and the later explicit recheck have a dedicated names-only entry to fresh validation, while new Publish uses its captured map. The existing Java `PublicationService` remains the only tenant credential-policy enforcement point.

## Phase 1 — Share names-only validation and capture Publish inputs

### Changes

- [x] In `platform/internal/cloudbackend/staging.go` and `validation.go`, extract a fresh validation method from `stagingOperations.validate` that obtains names for `app.Namespace` via `configuredNames` under `reportSQLTimeout`, checks eligible placement immediately before dispatch, and calls `validatePack` with `effectivePublicationSettings(app)`. It returns the attempt's completed or unavailable feedback. The existing cached-report lookup and save remain in the existing Stage worker. Keep identical-upload sharing and replay behavior. Make the helper usable with current `Application` and inspected named ZIP from PR 2.2.6. Share calculation of ordered missing occurrences with the publication worker for use before direct Restart/restore dispatch later.
- [x] In `platform/internal/cloudbackend/publication.go` and `startup.go`, pass `state.variables.readValues` to `newPublicationOperations`, updating its test constructor callers. After the accepted ZIP is read and inspected and before Java Validate, obtain exactly one value snapshot with the destination namespace and `pack.Variables.Names` under `reportSQLTimeout`. Allocate an empty map without database work when there are no names. Use `BlankValue` to test capture presence while preserving accepted strings exactly. If a nonempty lookup fails, produce an accepted failed receipt with 503 before Java Validate or dispatch and an input-free message. Select placement after the potentially blocking lookup. Retain the placement rechecks and pre-dispatch write in `dispatchPublish`.
- [x] Use the same original ZIP and `intent.settings` and the same captured map throughout `dispatchPublish`. Validate's metadata has only `namespace` and `runtimeSettings`. Its completed report includes every authored missing occurrence alongside any Java findings. A failing or unavailable Validate leaves the accepted receipt failed and does not dispatch. For a viable candidate, send a non-null value map using `Client.Publish`; include precisely one entry for each referenced name. Keep the pending and confirmation paths unchanged and keep resolved strings out of receipts, logs and stored settings reports.
- [x] In `platform/internal/cloudbackend/publication_inputs_integration_test.go` and `variables_integration_test.go`, exercise the signed-owner and multipart boundaries with the worked corpus and the existing Stage fixture. Verify namespaces, exact bytes, settings, ordered occurrences, capture under an overlapping edit and accepted failures. Keep the authenticated Java generation suite as the downstream proof of actual provider and executor inputs.

### Automated verification

- [x] `go -C platform test ./internal/publicationpack ./internal/applicationclient -count=1` passes the pinned discovery and both multipart wire suites.
- [x] With disposable loopback PostgreSQL, `go -C platform test ./internal/cloudbackend -run '^(TestPostgresApplicationVariablesIntegration|TestPublicationRequestIntegration|TestPublishCapturedInputsIntegration|TestPublishPlacement)$' -count=1` passes. The new capture test demonstrates that changing settings while fresh Validate is blocked affects a subsequent attempt and preserves the in-flight attempt's exact metadata.

## Phase 2 — Persist trace policy and verify live generation behavior

### Changes

- [x] In `platform/internal/cloudbackend/backend.go`, register `PUT /api/cloud/v1/applications/{applicationId}/settings/trace-policy`. In `application_settings_rest.go`, reuse `authorizeManager`, return the shared Deleting response before body processing, require an `application/json` object with `tracePersistencePolicy` exactly `NEVER`, `ONERROR` or `ALWAYS`, and apply the existing bounded settings/body parsing practice. Invalid or malformed edits return 400 without persisting. Success returns 204 without a response body. Match existing application error conventions for missing, denied or unavailable authorization and persistence.
- [x] In `platform/internal/cloudbackend/application_settings.go`, write the validated policy to `cloud_applications.trace_persistence` using a shared operation within a bounded SQL transaction. Lock and recheck with `lockOwnedApplication` before updating by namespace and committing. The existing schema default and guard, current read/scanner and `effectivePublicationSettings` serve all consumers. No engine call, restaging or report invalidation on a settings edit.
- [x] In `platform/internal/cloudbackend/publication_java_integration_test.go`, extend `TestPublishRealJavaIntegration` or add an adjacent subtest for signed-owner trace setting persistence and observed generation policy. Publish the Phase 1 default first, edit to `ALWAYS`, read the saved application field and unchanged active snapshot, reject an invalid edit, then stage a genuinely new revision and expect a new active generation with `ALWAYS`. Preserve original raw ZIP and receipt assertions. Use the [future public status contract](../future/phase-2-rest-api.md#settings-status-and-history) for the saved and active concepts.
- [x] Run the existing `TenantVertexPolicyTest`, `PublicationControllerTest` and `PublicationGenerationTest` against the Framework pin. Extend the targeted Java policy test to establish that a real effective variable-selected unsupported field names its authored occurrence and does not emit the value. Add a selector-boundary case if needed to verify an authored connection name cannot come from `variableValues`. Keep authored and effective checks on the shared `PublicationService` paths, including the same-version engine Publish case.

### Automated verification

- [x] With both disposable PostgreSQL and the pinned Java wrapper, `go -C platform test ./internal/cloudbackend -run '^(TestApplicationTracePolicyREST|TestPublishRealJavaIntegration|TestStageRealJavaIntegration)$' -count=1 -v` passes.
- [x] The Java suites pass using the pinned Framework reactor commands in the testing plan, and `go -C platform test ./... -count=1` passes with local fixtures enabled.

## Test Strategy

Use the shared signed REST fixture and disposable PostgreSQL for namespace authorization, saved values and receipt state. Use deterministic barriers in the loopback mTLS Validate peer for the edit-during-Publish case and assert the exact raw ZIP and metadata. Use the pinned Java wrapper and a fresh authenticated snapshot to prove the saved/active trace policy split. Run the real Java generation and Vertex suites for preparation, private provider/executor input isolation, no host fallback, and cutover after valid or rejected candidates.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Stage and explicit revalidation use configured names and preserve combined diagnostics | Names-only fresh validation used by Stage and handed to PR 2.2.6 | Signed Stage followed by a fresh call of the same helper on the named ZIP, both with unavailable ciphertext, exact Validate metadata, and ordered missing paths |
| Worked corpus resolves six occurrences, reads exactly four names, and keeps namespaces isolated | `publicationpack.Inspect`, scoped `readValues`, captured map, existing private `PublicationService.publish` | Native signed Publish with the original fixture under two destinations, Java `PublicationGenerationTest` for real provider/executor and host-third isolation, and missing/blank failure without replacing current |
| Tenant Vertex accepts eligible credentials and rejects unsupported or missing effective credentials | Existing authored/effective checks in `TenantVertexPolicy`, before `prepare` | `TenantVertexPolicyTest`, `PublicationControllerTest` and real rejected replacement in `PublicationGenerationTest` |
| Trace edit persists while the active generation keeps the previous policy until another Publish | `setTracePersistencePolicy`, existing application scanner and engine snapshot decoder | Signed REST errors and durable setting; real-Java `ONERROR` before and after saving `ALWAYS`, invalid-setting rejection, then new version and generation reporting `ALWAYS` |
| Edit after capture leaves in-flight configuration intact and an empty explicit map remains supported | One value read before Validate, captured settings and original ZIP reused | Controlled Validate barrier and subsequent Publish with new values, plus reference-free real Java and wire tests |

## Risks and Rollback/Recovery

There is no schema change. A failed candidate preserves durable current and releases the failed receipt's ZIP protection as in PR 2.2.1. A settings edit remains in PostgreSQL if an engine is unavailable, and a subsequent successful publication uses the saved policy. PR 2.2.8 and PR 2.2.9 will apply the same resolved inputs when restarting or restoring retained generations.

## References

- [Phase 2 boundary](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Staging and current Publish configuration](../future/go-backend-roadmap.md#staging-revisions-and-validation)
- [Pack variable selection and authored paths](../future/publication-package-format.md#application-variables)
- [Engine metadata](../future/execution-engine-api.md#internal-api-requests)
- [Tenant Vertex credentials](../future/java-execution-engine-roadmap.md#tenant-vertex-ai-credentials)

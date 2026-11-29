# PR 2.2.3 implementation and verification

## Publication inputs

- Publish keeps the settings snapshot taken at acceptance. The worker inspects the accepted ZIP, reads only its distinct referenced values from the destination namespace under the existing SQL deadline, and uses the captured map for both the missing-name check and Java Publish.
- Stage uses `validateConfiguredNames` to check configured-name presence and combine Java's completed findings with every ordered authored missing occurrence. The Stage worker still handles cached reports and writes.
- Placement is checked after the respective variable lookup so an engine that becomes ineligible during database work receives no new Validate. Publish still checks placement again before and after recording the durable dispatch marker.
- The Manager trace setting uses the existing application authorization and row lock. The edit changes the saved policy immediately. The serving JVM reports the policy it captured until another generation is published.

## Acceptance evidence

| Criterion | Evidence |
| --- | --- |
| Names-only Stage and fresh check | `TestPostgresApplicationVariablesIntegration` runs signed Stage and the fresh helper against the same authored ZIP. The referenced configured row has invalid ciphertext. Both return the independent Java diagnostic and ordered missing paths, and only namespace and runtime settings enter Validate metadata. Removing the configured name changes fresh feedback and leaves cached replay intact. |
| Capture destination values and preserve current on failure | `TestPublishCapturedInputsIntegration` verifies six occurrences, four ordered distinct names, one scoped PostgreSQL lookup per attempt and exact Java multipart input in two private namespaces. Missing and authenticated blank values fail after fresh Validate. Corrupt ciphertext and withdrawn placement fail before the engine exchange. Each failure preserves the prior current version and staged revision. The pinned Java `PublicationGenerationTest` independently proves provider and executor isolation with a third host value and preserves the prior generation after rejection. |
| Tenant Vertex restrictions | The offline pinned Java `TenantVertexPolicyTest`, `PublicationControllerTest` and `PublicationGenerationTest` exercise literal and variable credentials, host credentials with no tenant declaration, dynamic selectors, invalid selections and private generation preservation. The effective unsupported-field regression asserts the authored key position without including the resolved key. The [publishable pack grammar](../future/publication-package-format.md#application-variables) places connection names outside variable substitution. |
| Save and apply trace policy | Signed `TestApplicationTracePolicyREST` checks authorization, exact accepted values, invalid or malformed requests and Deleting. `TestPublishRealJavaIntegration` verifies saved `ALWAYS` while a fresh snapshot still reports the original `ONERROR` generation. It then publishes a new revision and observes a different generation with `ALWAYS`. |
| Preserve captured inputs across edits | `TestPublishCapturedInputsIntegration` holds fresh Validate after receipt of the original ZIP, changes a value and the trace setting, and shows that the in-flight attempt uses its original map and settings. The next attempt uses the edited selection. The client wire suite verifies the explicit empty map for a reference-free pack. |

## Verification

| Command | Result |
| --- | --- |
| `go -C platform run ./internal/buildtool framework-inputs verify` | Verified 232 files at Framework commit `4046cbcf5fb00df8967381706585336221b0aefc`. The offline reactor Framework POM also matched the lock's SHA-256. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublishCapturedInputsIntegration$' -count=1 -v` | Expected baseline failure. The fully configured candidate received 422 with every referenced variable reported missing. |
| `go -C platform test ./internal/publicationpack ./internal/applicationclient -count=1` | Passed pinned discovery and authenticated request wire tests. |
| `go -C platform test ./internal/cloudbackend -run '^(TestApplicationTracePolicyREST\|TestPostgresApplicationVariablesIntegration\|TestPublicationRequestIntegration\|TestPublishCapturedInputsIntegration\|TestPublishPlacement\|TestPublishRealJavaIntegration\|TestStageRealJavaIntegration)$' -count=1 -v` | Passed with disposable PostgreSQL and the current pinned Java wrapper. |
| `mvn -o -s "$fixture/settings.xml" "-Dmaven.repo.local=$fixture/repository" -f "$fixture/pom.xml" -pl engine -am '-Dtest=TenantVertexPolicyTest,PublicationControllerTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' test` | Passed all 20 tests in the offline reactor with current engine test sources and the pinned Framework. The retained packaged wrapper has matching production sources. |
| `go -C platform test ./... -count=1` | Passed the full Go suite on the final implementation with both isolated fixtures enabled. |
| `git diff --check` | Passed. |

## Handoff

- [PR 2.2.6](../tickets/PR-2.2.6-publish-reviewed-packs.md) can call `stagingOperations.validateConfiguredNames` on its named retained ZIP and own report persistence for the explicit REST route.
- [PR 2.2.8](../tickets/PR-2.2.8-restart-published-applications.md) and [PR 2.2.9](../tickets/PR-2.2.9-recover-intended-publications.md) can use `publicationOperations.resolveValues` and `missingVariables` for direct engine Publish with settings from the destination application.
- [PR 2.2.10](../tickets/PR-2.2.10-inspect-publication-lifecycle.md) exposes saved `Application.TracePersistence` and the active value from a fresh authenticated engine snapshot through public status.

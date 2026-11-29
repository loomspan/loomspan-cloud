# Publication variable and trace policy testing plan

## Change Summary

Verify the names-only validation boundary, one-time publication capture, exact Go-to-Java inputs, and saved versus active trace settings. Use synthetic variable values in every fixture.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Validation | Reading ciphertext makes a names-only check depend on variable values or loses repeated missing paths | Signed Stage and fresh helper check with corrupted synthetic ciphertext and mixed Java diagnostics |
| Publish | Variable reads use the wrong namespace, repeat after Validate, or lose exact strings | Signed REST, native PostgreSQL and controlled authenticated multipart exchanges |
| Trace policy | Saving immediately changes active settings or an invalid edit overwrites the saved value | Signed PUT and fresh Java observations before and after a new Publish |
| Java preparation | A candidate falls back to host credentials, exposes a resolved value in a diagnostic or replaces a serving generation despite failure | Native Java policy, controller and generation suites |

## Existing Coverage and Environment Constraints

- `variables_integration_test.go` already establishes native ciphertext, name-only Stage under corrupted ciphertext, and authorization with signed owners. `publication_integration_test.go` captures both engine exchanges and verifies durable accepted 422 failures. `applicationclient/publication_test.go` asserts Validate and Publish wire shapes.
- `publicationpack/variables_test.go` uses the corpus verified by the Framework lock. `publication_java_integration_test.go` and `staging_java_integration_test.go` launch the pinned wrapper on loopback.
- Pinned Java `PublicationGenerationTest` exercises Framework's actual connection properties and executor input. The `TenantVertexPolicyTest` and `PublicationControllerTest` fixtures build credentials locally and make no live provider calls.
- Enable `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` for an explicitly provisioned disposable loopback PostgreSQL fixture. Set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the absolute verified wrapper build. The test launcher also needs the `test-classes` directory beside the JAR. Neither fixture points to a deployed or shared service. Use the host's required local loopback execution approval where applicable and keep fixture details and value contents out of logs and artifacts.

## Failing Test First

- **Name** `TestPublishCapturedInputsIntegration` in `platform/internal/cloudbackend/publication_inputs_integration_test.go`.
- **Boundary** Signed REST through the native store and an mTLS loopback peer.
- **Arrange** Save all four required synthetic values through Manager PUT, create a staged ZIP with the worked declarations, and have the Validate peer acknowledge its metadata before releasing a controlled barrier. A successful Publish response from the peer is available if called.
- **Act and assert** Publish the new revision and require the accepted receipt to succeed. Check that Validate receives only authored ZIP and settings, and Publish receives the identical ZIP and the four exact values.
- **Expected baseline failure** The accepted Publish returns 422 missing-variable failure after completed fresh Validate, with zero downstream Publish calls. If the full edit barrier test initially requires the new trace route, first run the same no-edit case to isolate the missing-value baseline.

## Tests to Add or Update

### 1. Names-only Stage and fresh validation

- **Location** `platform/internal/cloudbackend/variables_integration_test.go`, under `TestPostgresApplicationVariablesIntegration` or a focused companion case.
- Use the signed Stage endpoint, the configured names query and the fresh validation function called directly on the same retained revision's exact inspected bytes and current application settings. The HTTP `/validate` route and report replacement behavior remain with PR 2.2.6.
- Set a referenced name and deliberately damage its synthetic ciphertext. Include a different missing name at multiple paths and a fake Java validation issue. Completed results must identify only the missing name with every pack-relative source and authored path in order, alongside the independent issue. Inspect the exact metadata keys and ZIP for both exchanges. Prove zero reads from the value reader by wiring a counting wrapper if available at setup and by keeping the corrupted value unreadable throughout both actions.
- Remove the configured name between fresh checks to prove a new name lookup. Preserve the existing duplicate-upload cached report behavior.

### 2. Captured values, order and failure before dispatch

- **Locations** `platform/internal/cloudbackend/publication_inputs_integration_test.go` for `TestPublishCapturedInputsIntegration` and `publication_integration_test.go` for the existing `TestPublicationRequestIntegration`.
- Load the pinned `worked` execution YAML, skill and expected occurrence set. Select the destination owner key for each pack at archive construction. Verify the six authored occurrences and the four ordered distinct names `provider.key`, `app.region`, `records.url`, `records.lookup-path`. Stage each destination ZIP as authorized. Seed two private namespaces with different exact values under the same four names and add an unrelated configured name. Have the fixture observe the value-reader namespace and requested names once per accepted variable-bearing dispatch while delegating to real PostgreSQL.
- Capture the complete independent Validate and Publish metadata in the loopback mTLS peer. Hold the first Publish's new Validate after receipt of its request body. Edit a variable and the saved trace policy while Validate is held, then release it. Assert exact original bytes, the original map, `ONERROR` where applicable, the receipt's target version, and the entire settings struct including the fixed limits. A subsequent staged revision in the same namespace uses the edited values and `ALWAYS`. Publish into the second namespace and verify its distinct map. Use channel barriers for synchronization instead of arbitrary sleeps.
- Clear a referenced value for a new candidate and check fresh Validate still runs and returns all its ordered missing occurrences along with independent Java findings. A seeded authenticated blank value or injected blank reader result exercises the same missing check. Assert 422, no engine Publish call, stable staged and current pointers, readable accepted failure by ID, and no stored values in the diagnostic. For a synthetic authentication/read failure, expect an accepted 503 without dispatch. Keep the explicit JSON `{}` assertion for a reference-free pack in the existing client/native tests.
- Pause the value reader and withdraw the previous engine placement before releasing it. Assert the accepted Publish fails with a placement diagnostic and sends no Validate or Publish.

### 3. Signed trace policy and Java active observation

- **Locations** `platform/internal/cloudbackend/application_settings_rest_test.go` (`TestApplicationTracePolicyREST`) and `publication_java_integration_test.go` (`TestPublishRealJavaIntegration`).
- Check no bearer, another owner, missing application, and Deleting outcomes under the shared authentication fixture. Check valid values, invalid policy, absent/wrong field, and malformed JSON, returning 204 only on success and preserving the saved selection on a bad edit. Include the existing access-store failure pattern if needed to establish 503 without settings writes.
- Publish the reference-free sample with `ONERROR` in real Java. Save `ALWAYS` through signed PUT and confirm the durable `Application.TracePersistence` is `ALWAYS` while a fresh authenticated mTLS probe still returns the previous version/generation and `ONERROR`. Reject an invalid edit and confirm both sources retain their prior values. Stage a different ZIP, Publish, and compare a fresh observation's target version, new generation ID and `ALWAYS`. Confirm the edit alone sent zero engine dispatches.

### 4. Real Java tenant policy and private generations

- **Locations** `execution-engine/src/test/java/ai/loomspan/cloud/engine/TenantVertexPolicyTest.java`, `PublicationControllerTest.java` and `PublicationGenerationTest.java`.
- Run literal and variable service-account JSON cases, missing declaration despite a synthetic host credential, missing, blank and invalid variable values, variable-selected driver, mode and nested field, forbidden file/URI fields, and a Gemini API-key connection. Assert that authored policy failures name the pack field and rejected effective settings identify the connection or authored nested key. A diagnostic for an unsupported effective field must carry the authored key position without the synthetic lookup value. Connection selector names sit outside discovery and substitution by the pack grammar.
- Assert authored Validate never enters preparation. Assert effective rejection occurs before `reloader.prepare` and retains the prior generation, including a same-version operation. The real worked generation test establishes exact private provider and executor properties in two namespaces despite a third host value. It also checks captured admitted work and a blocked invalid replacement. Together with native Go multipart assertions this covers storage, Go dispatch, Java preparation and consumption.

## Safe Verification Commands

- From the repository root, verify the materialized pin with `go -C platform run ./internal/buildtool framework-inputs verify`.
- Focused Go units `go -C platform test ./internal/publicationpack ./internal/applicationclient -count=1`.
- Focused native Go `go -C platform test ./internal/cloudbackend -run '^(TestApplicationTracePolicyREST|TestPostgresApplicationVariablesIntegration|TestPublicationRequestIntegration|TestPublishCapturedInputsIntegration|TestPublishPlacement|TestPublishRealJavaIntegration|TestStageRealJavaIntegration)$' -count=1 -v` with the local fixtures above. Check the output for executed required integration cases.
- Real Java suites with the existing offline reactor rooted at `execution-engine/target/pr215-offline-pin`. Verify its Framework POM/source provenance at the current lock. Its scratch `engine/src` is a copy. Before running Maven, compare affected checkout sources and copy the current changed Java files into the corresponding scratch paths, preserving the known verified engine fixture. Do not run a Java verification on a stale copy of a changed test. From the repository root use the local Maven cache and avoid fetch/update operations:

  ```powershell
  $fixture = (Resolve-Path 'execution-engine/target/pr215-offline-pin').Path
  mvn -o -s "$fixture/settings.xml" "-Dmaven.repo.local=$fixture/repository" -f "$fixture/pom.xml" -pl engine -am '-Dtest=TenantVertexPolicyTest,PublicationControllerTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' test
  ```

  The existing wrapper under `$fixture/engine/target` may serve loopback Go tests when the relevant production sources and fixture classes still match that verified artifact. If Java engine production or launcher fixture code changes, package the current copy using the same offline reactor with `-DskipTests package`, update local build provenance for the resulting wrapper using its actual wrapper and embedded starter hashes, and use that artifact for Go. Preserve the local pin and avoid committing reactor or credential files. The maintained reproducible online build when access is available is `pwsh -NoProfile -File execution-engine/build-pinned.ps1 -FrameworkSource ../loomspan-framework`.
- Broad Go `go -C platform test ./... -count=1` with the required local fixture environment. Check working-tree diff whitespace with `git diff --check`.

## Optional Developer Checks

None for this ticket. The deployed two-namespace lifecycle is scheduled for [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md).

## Exit Criteria

- [x] The focused baseline test demonstrates that a fully configured variable-bearing candidate cannot publish before the fix.
- [x] Names-only Stage and fresh checks return combined diagnostics with zero variable-value reads, and Validate never sends a value map.
- [x] The exact captured values, settings and original ZIP are reused through Publish despite an overlapping edit. The next attempt uses the newly saved selection, and a reference-free Publish sends `{}`.
- [x] Native PostgreSQL, signed REST, pinned Java policy and generation, and Go authenticated Java integration cases pass with their required fixtures enabled.
- [x] A trace policy edit is visible in saved settings while the active generation keeps its prior policy until a new successful operation.
- [x] Broad Go verification and diff checks pass. Tests exercise only isolated loopback infrastructure and synthetic values.

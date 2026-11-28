# PR 2.1.5 implementation handoff

## Runtime behavior

The developer approved two validation resource limits. A pack may produce up to 32 MiB of Go-generated missing-variable diagnostic JSON, inclusive. Above that limit, Stage returns HTTP 400 before staging and preserves prior feedback. Go accepts a Java Validate response up to 16 MiB inclusive and checks for EOF. An oversized response leaves the accepted revision staged and returns validation unavailable without partial findings or a saved completed report.

The pack inspector counts compact JSON bytes across documents before materializing each authored path. It returns `variable-diagnostics-too-large` on excess. `TestPostgresStagingIntegration` verifies the previous revision, completed report and pack directory stay intact with zero Validate calls. It also verifies an oversized engine response leaves the new revision staged with no completed report or check time. An identical upload retries validation on that revision. `TestPackLimits` and `TestValidateWireProtocol` exercise the exact byte ceilings and one byte above each.

The Manager-only REST operation `POST /api/cloud/v1/applications/{applicationId}/staging` accepts `application/zip` and returns the staged revision ID with completed or unavailable validation. The bearer, owned-application lookup, and lifecycle check precede body reads. The final owner and lifecycle check uses the application row lock. The pack inspector reads each entry to its actual expanded limit, verifies its CRC, checks layout and naming, and discovers variables from authored YAML in execution-first and ZIP skill order. The inspector computes SHA-256 over the exact upload. It supports stored and deflated files, single-disk ZIP64, archive comments, legacy CP437 names and UTF-8-flagged names.

Goose migration 3 adds the application's same-namespace staged revision pointer and revision history rows. Each row records the digest, V1 format, verified actor, staging time, and an optional matched completed report and check time. Go opens the application pack directory below the pack mount, verifies the retained file before reuse, and finalizes new bytes before updating the PostgreSQL pointer. Both application pointers can coexist. The pack mount is `/var/lib/loomspan/packs` in deployment. Native fixtures set an explicit temporary root.

Per-revision validation shares an attempt across requests, and the server owns its lifetime once the revision is accepted. A disconnect only stops that caller's wait. A completed report survives retry and process restart. An interrupted attempt leaves the original revision eligible for retry. Go performs deployment eligibility using the synchronized observer and its authenticated snapshot. An eligible target has exactly one nonterminating matching pod and can have zero publications with Ready false. A terminating pod and replacement visible simultaneously yield zero dispatch. A bounded SQL context saves feedback for the original revision after the separate outbound HTTP exchange.

## PR 2.1.6 Publish boundaries

- Use `lockOwnedApplication` inside the acceptance transaction and `lookupStagedRevision` with the selected application's `revisionKey`. Read `CurrentStagedRevision` and `CurrentPublication` separately for the Phase 1 selection policy. The row lock protects references while `packStore.read` verifies the previously stored bytes and digest.
- Call `publicationpack.Inspect` to discover authored variable occurrences for the selected original ZIP. `validatePack` combines the Go occurrences and fresh Java validation. Build settings once with `effectivePublicationSettings` and reuse that value across Validate and Install. Stage's `stagingOperations` owns reuse of completed advisory reports.
- `applicationclient.PublicationDeadline` is 30 seconds per call from before connection through response EOF. The publication HTTP transport uses the authenticated client's installation-only roots, management mTLS leaf and engine DNS SNI against the discovered Pod IP. It uses the same request deadline during TCP and TLS setup. Reuse `publicationRequestContext` for Install's fresh deadline and `publicationBody` for its raw ZIP part and typed JSON metadata.
- Both pack readers recognize the exact `loomspan/skills/` execution subtree. The wrapper composes authored YAML aliases under the same rules as the Framework. Go and Framework each enforce the logical-node limit at their authored parsing boundaries.

## PR 2.1.7 sample

The [reference-free authored ZIP sources and upload procedure](../../../loomspan-console/internal/cloudbackend/testdata/staging/README.md) provide the one-skill `echo` fixture. Use the namespace assigned by Create. The local Java fixture supplies its `milestone-host:echo-release` executor. Invoke will use `text: hello` and expect `staged/hello`.

Real Java Stage returned a valid report identifying `u1-sales:echo` under an authenticated Go listener. The Go test's submitted ZIP and file on disk both had SHA-256 `062a0f8e16d9f63bceefc847e7f3deadfe3dad572188425cbc4eab7f14887c43`. A separately authored pack returned the Framework's independent `executor` issue on `loomspan/skills/changed.yaml` alongside `region` at `config.release` and `config.headers[0]`, and `host` at `config.headers[1]`. An identical invalid replay used durable feedback. A blank marker returned a preflight 400 at `config.release` and left that feedback intact. The Java access log counted two exchanges at that point and three after a corrected marker produced a new revision.

A fourth real Java exchange checked an executor configuration that reused one mapping through 51 aliases. Java completed validation and Go reported 52 missing occurrences at their authored locations.

## Local verification

Go commands run from `loomspan-console/` with Go 1.26.5. Buildtool used Node 24.18.0 and npm 12.0.2. Native tests used disposable PostgreSQL 17.12 on an explicitly bound loopback port, isolated databases, a fixture-only password file and a temporary pack volume. The PostgreSQL container and password file were removed after verification.

| Command | Observed result |
| --- | --- |
| `go run ./internal/buildtool framework-inputs verify` | Passed. Framework lock `4046cbcf5fb00df8967381706585336221b0aefc`, 232 materialized files. |
| `go test ./internal/cloudbackend -run '^TestStageRouteRequiresBearer$' -count=1 -v` | The ready mux returned 404 before route wiring, exercising the expected red test. The implemented path returns 401 JSON and passes in the focused suite. |
| `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend -count=1` | Passed with the 11-case authored YAML corpus, all archive boundaries, authorized raw upload and overlap, and the mTLS Validate wire suite. |
| `go test ./internal/cloudbackend -run '^Test(Postgres(Migration|OwnerApplications|Staging)Integration|StageRealJavaIntegration)$' -count=1 -v` | Passed with the explicit fixture variables and freshly built pinned Java wrapper. Native SQL verified a V2 migration, scoped references, exact bytes, completed replay, supersession, restart and file/report failure recovery. The real Java fixture exercised the actual mTLS filter, ZIP adapter and Framework reports. |
| `go test ./internal/cloudbackend -run '^TestPostgresStagingIntegration$' -count=3 -v` | Passed. Repeated the native Stage race between requests and the locked transition to Deleting, verifying completed identical replies and original actor/time. |
| `go test ./internal/cloudbackend -run '^TestStageOutboundDeadline$' -count=1 -v` | Passed with `LOOMSPAN_TEST_STAGE_DEADLINE=1`. Delayed headers completed at 11.012 seconds. The partial and silent responses returned unavailable at 30.010 and 30.011 seconds. Identical requests attached to one attempt, and each timeout retry shared one new attempt. |
| `go test ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./internal/cloudidentity ./cmd/loomspan-cloud ./deploy/k3s/... -count=1` | Passed. |
| `go test ./...` | Passed with native Windows ACL support. The sandbox run reported unprotected DACLs on temporary profile and workspace fixtures. |
| `go run ./internal/buildtool verify` | Passed in offline npm cache mode, including 612 frontend tests. The initial sandbox npm cache missed a locked tarball and registry DNS was restricted. |
| `go run ./internal/buildtool build-cloud` | Passed. |
| `go test -race ./internal/publicationpack ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` | Passed with MSYS2 GCC, `CGO_ENABLED=1`, and the real PostgreSQL fixture. |
| `git diff --check` | Passed. |

The usual `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` from `execution-engine/` materialized the expected lock and stopped at the pinned JSLT Git fetch because sandbox DNS could not resolve GitHub. The offline rebuild verified the locked Framework POM hash and exported its production source directly from the pinned Git object. It recovered the exact compiled JSLT `cf30e6d9be247d489dac6bf53bf930322c8fd663` artifact from the recorded local pinned wrapper (SHA-256 `d21ca4fa8e216d8be2f292b12d8ce50cee16a1419b9af5eeeb12025ed623f5b8`). A disposable local reactor built that Framework source and the current wrapper using:

```powershell
mvn -o --batch-mode --no-transfer-progress --no-snapshot-updates "-Daether.offline.protocols=file" "-Dmaven.repo.local=$repository" -s $settings -f $reactor verify
```

The isolated repository contained the exact pinned JSLT bytes and used a file-only mirror of the existing Maven dependency cache. The refreshed wrapper passed all 66 tests, including `PublicationGenerationTest`. Its embedded Framework starter matched the standalone starter byte for byte. The Framework starter SHA-256 is `9e11f6668922e20fb00355228126fa1ea167114746357d9e3ca2e7bd5eae231f` and the refreshed wrapper SHA-256 is `b34afdef187162100148cbf3a4ec1535c98b49611ffb08cf1e946abd2b95353f`. Go's real Java acceptance ran with `LOOMSPAN_TEST_STAGE_ENGINE_JAR` pointing to the absolute path of `execution-engine/target/pr215-offline-pin/engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar`. The runner copies only the milestone fixture classes from the neighboring `test-classes` directory so other Java tests' Spring application configurations cannot enter the process.

The separately authorized environment checks in the [PR 2.1.2 readiness and storage ledger](PR-2.1.2-backend-readiness.md) and [PR 2.1.3 engine observation ledger](PR-2.1.3-engine-observation.md) remain open with their existing prerequisites.

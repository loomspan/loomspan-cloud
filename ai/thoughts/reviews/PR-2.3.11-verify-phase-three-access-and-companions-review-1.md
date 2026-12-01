# PR 2.3.11 Code Review — Cycle 1

## Scope and Repository State

Reviewed `main` against `9bdb1d4`. The index was empty. The working diff extends application integration tests, the shared MCP test client, and the disposable Phase 1/2 acceptance renderer. The untracked Caller test, closeout evidence, research, and plans were included. The ten earlier Cloud commits and the local Framework commit at `982497f6868dc3a2b5e12346116fca16b028afc0` provided the prerequisite baseline.

## Findings

No actionable findings.

The Caller scenario traverses signed REST and HTTP MCP, publishes an eligible application before the grant, follows the advertised documentation route, and compares application and engine state before and after both Publish denials. The key regression independently exercises the two accepted credentials and an eligible non-target application. It checks dispatch, history attribution, and each key's stored timestamp. The fixture uses the existing loopback TLS engine and its in-memory pod source. That source creates a new map for each update, so marking the fixture pod ready introduces no shared-map mutation.

The changed Python renderer only supplies local fixture configuration. It preserves the rendered HTTPS public origin alongside the issuer CA and retains the installation-derived MCP timeout behavior. No production routes, credential handling, request persistence, or visibility semantics changed in this ticket. The SDK-backed test client now consumes all tool pages before checking the exact inventory, including duplicate detection and independent selector and nested file requirements.

## Findings Resolved in This Context

None. This context made no implementation edits.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Complete MCP schema and authorized discovery documentation parity | `mcp_application_tools_test.go`, `mcptest/client.go`, `phase_three_integration_test.go` | Signed production HTTP inventory with 37 tools, exact property and required sets, selector rejection, and REST/MCP document comparison | Implemented |
| Caller discovery, Invoke, 403 then matching 404 without side effects | `TestPhaseThreeCallerWorkflowIntegration` | Independently reran signed audiences, trusted history interface, two public Invoke paths, unchanged publication and dispatch counts, and discovery removal | Implemented |
| Prior permission, transfer, promotion, generation, limit, and view behavior | Closeout evidence names the existing production-boundary tests | Inspected 17 passing integrated focused cases, including the held Publish and exact archive round trip. Independently reran catalog parity and availability and the exact-pin Java multipart test | Implemented |
| Browser workflows, history expiry and both release profiles | Phase 3 browser modules, history pagination and closeout handoff | Independently reran 40 browser cases and both signed history scenarios. Build evidence records 642 Vitest cases for each canonical profile and 41 Chromium cases | Implemented |
| Key scope, last-use, attribution, and disabled logging | `TestPostgresIntegrationInvokeIntegration` and `TestPostgresInvocationHistoryIntegration` | Independently reran success and decoded engine denial, both keys across production scope boundaries, and the zero-disabled-log assertion | Implemented |
| Three-interface delivery and external ownership | [Operation matrix and handoff](../implementation/PR-2.3.11-verify-phase-three-access-and-companions.md) | All 37 documented REST method/route and MCP signature pairs matched the wire tables. Every referenced Go test name resolved. Shared-volume mounts, Phase 4 ownership, browser administration, V2 Invoke and the external acceptance suite are accounted for | Implemented |

## Active Project Guardrails

The design lens has no active entries. The repository's data-fidelity rules and shared-operation boundary are preserved. Test credentials and package verification remain local. The evidence matrix follows the staged delivery allowed by the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Open Questions and Assumptions

None. The developer assigned the hosted Supabase check to `loomspan-cloud-test-suite`. That scenario stays separate from the verified local issuer and profile cases.

## Verification Results

- PASS — `go -C platform test -p=1 ./internal/cloudbackend -run '^(TestCloudMCPApplicationToolSchemasIntegration|TestPhaseThreeCallerWorkflowIntegration|TestPostgresIntegrationInvokeIntegration|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestCloudMCPInvocationDocumentationIntegration|TestInvocationDocumentationAvailabilityIntegration|TestInvokeMultipartRealJavaIntegration)$' -count=1 -v` with disposable loopback PostgreSQL and the exact-pin Java wrapper. All eight top-level cases ran and passed.
- PASS — `npm --prefix platform/web run test -- src/cloud src/app/routes.test.tsx src/app/BrowserBootstrap.test.tsx src/security/BrowserSessionProvider.test.tsx` with Node 24.18.0. All 40 cases across five files passed.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified all 233 inputs. `git -C C:/opendev/code/loomspan-framework rev-parse --verify '982497f6868dc3a2b5e12346116fca16b028afc0^{commit}'` resolved the exact local commit. `Get-FileHash -LiteralPath execution-engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar` and streaming SHA-256 of the sole embedded Framework starter matched the recorded proof.
- PASS — `python -B -` with local assertions compared all 37 wire and evidence rows and resolved the documented Go test functions. A separate fixture-only `python -B -` run checked the actual startup and deployment renderers using fake Docker and K3s operations, including budgets below and above 210 seconds. The initial probe assumed unquoted YAML for the public origin and passed after its assertion was corrected. No repository change was required.
- PASS — `git diff --check 9bdb1d4`.
- NOT RUN again — `go -C platform run ./internal/buildtool build-cloud`, `go -C platform run ./internal/buildtool build`, and `npm --prefix platform/web run test:e2e -- --workers=1`. The retained integrated evidence shows both successful profile builds with their full Go and browser suites, the real loopback timeout case, and 41 passing Chromium cases. Independent focused tests rechecked the relevant paths without rebuilding the unchanged artifact.

## Residual Risks and Optional Developer Checks

The hosted issuer check, real email delivery, and live companion acceptance are assigned to `loomspan-cloud-test-suite`. The disposable renderer check does not stand in for a deployed K3s run. No additional optional developer checks for this local closeout.

## Disposition

- `clean`

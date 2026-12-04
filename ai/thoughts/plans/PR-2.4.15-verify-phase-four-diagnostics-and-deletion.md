# Phase 4 diagnostics and deletion verification Implementation Plan

## Overview

- [Ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- [Research](../research/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
- Complete the cumulative local Phase 4 verification with two integrated witnesses and update the existing installation and live-companion handoff.

## Current State

Baseline `2aa6097` contains the Phase 4 functionality through PR 2.4.14. Signed Cloud REST/MCP in `TestPhaseThreeCallerWorkflowIntegration`, real Java and signed retained-run Chromium in `TestPostgresRetainedRunsRealJavaIntegration`, and named companion consent in `platform/web/src/cloud/auth.test.tsx` prove individual parts of the invocation workflow. The Phase 3 workflow uses a simulated engine, and the retained-run integration invokes as Owner via REST. `TestPostgresCloudLiveDiagnosticsPermissions` uses real signed relays with a database-controlled removal and injected activity. `TestPostgresRetentionPassReuse` exercises the authenticated worker using SQL-controlled replacement. `TestApplicationDeletionCleanupRealPinnedJava` exercises actual cleanup and reuse with pinned Java and old selections using internal calls. Together they leave two combinations unproven at their actual entry points.

## Desired End State

The local evidence follows one created namespace through public application discovery and documentation, staging and publishing, multiple signed users invoking the same JVM skill, and a Manager opening the exact retained run by its views-off root session. A Caller with views enabled can receive their execution view while remaining forbidden from live and retained diagnostics. The lifecycle evidence uses real public Delete and Create while prior signed relays and an authenticated retention worker are pending. It verifies original-socket continuity and closure, the absent-at-check case, and creation isolation for retained files and quota measurements. The existing phase handoff records passing local checks and the exact outstanding environment-dependent acceptance.

## Scope

### In scope

- Two local cross-component tests, signed Chromium coverage for the composed invocation workflow, existing evidence for both Console profiles and all other Phase 4 criteria, cumulative local verification and producer provenance, and one update to the existing phase verification handoff.

### Out of scope

- V2 browser invocation and live AI companion setup or explanation. V1 permits Caller invocation over REST/MCP and provides browser discovery and documentation. The external suite owns the after-Phase-4 live walkthrough. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Verification across phases](../future/go-backend-roadmap.md#verification-across-phases)
- Installer actions without an operator-designated environment. Local fixtures provide the application evidence and installed observations stay pending under the storage contract. [Durable execution traces](../future/roadmap.md#durable-execution-traces)

## Active Project Guardrails

None recorded in [Design Lens](../design-lens.md). Root and platform `AGENTS.md` also apply. The Full Cloud operations and role checks span all three interfaces under the contract, including the explicit V1 Invoke delivery split and internal scheduled cleanup. Preserve canonical content and rely on access checks. The development checkout permits breaking changes where a verified defect requires them and prohibits shims. Expected changes are test fixtures and the handoff. Preserve the pre-existing untracked `platform/web/debug.log` unopened and unstaged. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API](../future/phase-3-api.md)

## Impact and Risk Analysis

- A fixture can accidentally bypass Cloud authorization or fabricate diagnostic evidence. Use real audience-specific JWTs on loopback, actual signed MCP initialize/calls and real browser asset requests. Restrict issuer doubles to fixture identity and companion consent/token issuance. Wait for authenticated JVM observation of the publication and use distinct root IDs, unique invocation markers and exact selected trace bytes.
- An elapsed-time race can produce a permission check at the wrong lifecycle state. Configure a long interval before opening the relays, verify the initial state on the original responses, and advance the existing reloadable schedule only at the selected state boundary. Use bounded channels, context cancellation and genuine activity, and verify denial plus end of response on the affected relay.
- Identical namespace reuse makes path-only checks misleading. Pause the real retention pass after it selects the old directory/file and reject a demonstrably old report with a later timestamp through the authenticated internal listener. Keep a same-path replacement file with different valid bytes and read public quotas before and after. Prior narrow tests cover both sides of the creation recheck and both SQLite tables.

## Implementation Approach

Add narrowly scoped phase-close tests in `platform/internal/cloudbackend` that reuse the retained Java, deletion, relay and retention integration fixtures. Existing tests continue to own detailed edge cases. Keep the end-to-end assertions at public Cloud and authenticated worker boundaries and use controlled test hooks for timing, provenance and independent state observation. Prefer fixture consolidation only where a helper already owns the behavior. If a new witness finds a real defect, trace it against the governing contract before changing the relevant shared operation and checking its other interfaces.

## Phase 1: Trace signed invocations through Full Cloud diagnostics

### Changes

- [x] Add `TestPostgresPhaseFourSignedInvocationWorkflow` in `platform/internal/cloudbackend/phase_four_invocation_integration_test.go`. Reuse `launchStageJava`, `verifyDrainTestJar`, `authoredStageSample`, signed issuer helpers, `cloudMCPSession`/`fixtureMCP`, and the staged/publish and retained-run helpers. Serve the actual browser assets. Reuse the named consent shape from `platform/web/src/cloud/auth.test.tsx` and the local signed browser descriptor pattern from `retained_runs_browser_integration_test.go`. Bind Owner approval of the named local fixture companion to delivery of a signed canonical-MCP-audience credential to the initiating local client. The issuer step may use a fixture authorization handle and controlled callback/token issuance. Cloud identity, discovery, management, invocation and diagnostics use their production handlers.
- [x] Create as Owner, share with a Manager and distinct Callers through public operations, select `ALWAYS` trace persistence and stage and publish the Java `echo` pack. Read discovery and invocation documentation with Caller credentials, then verify the exact publication receipt version for the namespace in the authenticated engine observation before invocation. Invoke as multiple signed users across REST and MCP. Overlap the views-off invocations using the existing executor signal and compare separate roots, retaining the root that the Manager will open. Enable views through a public Manager or Owner operation and invoke as Caller again to prove the response includes the caller's own execution view without granting diagnostic access.
- [x] Add `platform/web/e2e/cloud-phase-four-invocation.spec.ts` with the signed fixture descriptor and browser context conventions. Use the same backend, namespace, version and selected root as the Go test. Verify the named local Owner consent, Caller workspace/documentation and hidden diagnostic navigation/direct-access rejection, and Manager Run History lookup and trace inspection. Route the issuer fixture only. Use signed Manager MCP lookup by the chosen root session, inspect the selected trace ID and assemble bounded original ranges. Compare to original JVM bytes and assert the record set identifies the chosen root and skill, with evidence sufficient for a local client to explain the run.

### Automated verification

- [x] From `platform`, use current built web assets and `LOOMSPAN_TEST_PHASE_FOUR_CHROMIUM=1` with `go test -count=1 -v ./internal/cloudbackend -run '^TestPostgresPhaseFourSignedInvocationWorkflow$'`. Require actual Chromium and two distinct views-off roots, the views-on Caller’s restricted access, and an exact public REST, browser and MCP match for the chosen root.

### Optional developer checks

- The external live walkthrough uses real sign-in, companion setup and an explanation for the selected root. Stage 4 records its owner and pending status in the phase handoff.

## Phase 2: Verify public deletion during relay checks and retention

### Changes

- [x] Add `TestPostgresPhaseFourDeletionAcrossPendingWork` in `platform/internal/cloudbackend/phase_four_deletion_integration_test.go`. Reuse `startRetentionIntegrationWithBackend` for real Go service, reload, storage and mTLS peer, plus the stage observer and verified Java launcher. Create, share, publish and invoke using signed public operations. Use the SSE helpers in `live_diagnostics_integration_test.go` to open original Owner and Manager streams and read genuine activity for the original publication. Keep them open across signed Owner DELETE, observed lifecycle completion and same-slug POST. Assert 202/`Deleting`, absence after completion, same namespace, new creation ID, and replacement with only Owner access. Wait for the exact new publication to be authenticated at the JVM.
- [x] Run `newRetentionPass(...).run` using the real authenticated worker and park its old selection at `retentionTraces.beforeRemove` after successful recheck and opening the original directory, or reuse the proven earlier `afterSelection` seam with the post-recheck pinned-file case credited to PR 2.4.13. Resume the pass after real deletion and recreation at the same path. Send a delayed old-creation measurement captured before deletion through `retentionClient.report` and require HTTP 409. Public Owner quota reads must first exclude old usage and then retain a known authentic new-creation measurement after the later old report. Compare replacement bytes at the exact selected trace path and preserve the genuine replacement run. Keep detailed pack and SQLite races credited to the earlier tests.
- [x] After recreation advance the actual reloadable schedule and require `application_access_lost` and EOF on the former Manager's original response. Trigger a real replacement invocation and check its exact root on the still-open original Owner response, with no fresh Owner subscription and no prior-creation activity in replacement paging. On a subsequent real Delete, hold recreation until the next configured check observes absence and closes Owner's original relay. Check a public Manager read of the recreated namespace is denied, and assert public disappearance before the absence check.

### Automated verification

- [x] `go test -count=1 -v ./internal/cloudbackend -run '^TestPostgresPhaseFourDeletionAcrossPendingWork$'` from `platform`, using real PostgreSQL, verified Java, and disposable roots. Require both scheduled outcomes, successful same-path protection and stale measurement rejection. Repeat the test with `-count=3` to confirm barrier ordering.

### Optional developer checks

- Use the installer probes only in an operator-designated environment, including actual JVM exit and pod replacement during active deletion. Keep current status pending in their absence.

## Phase 3: Close the cumulative verification handoff

### Changes

- [x] Update `ai/thoughts/phases/go-backend-phase-4-diagnostics-and-deletion.md` under `## Ticketing handoff`. Map the completion evidence to earlier passing named tests and review receipts plus the two new integrated scenarios. Record actual command outcomes, skipped or unavailable checks, build evidence for both profiles, and closure of named PR 2.4.2, 2.4.3 and 2.4.11 deferrals. Cite the actual resource identity chain and fixture boundaries with no credentials or transient paths.
- [x] Trace the local producer to Cloud PR 2.4.12 (`880a33a`) and Framework `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. Cite its matched lock, producer source/tests and packaged acceptance, verify the reusable wrapper receipt and byte-equal sole embedded starter and rerun the consumed pinned drain witness. The current wrapper receipt uses the same Framework pin. Record the artifact version and digests without the on-disk locations.
- [x] Confirm declared storage and mounts against `platform/deploy/k3s/manifests/backend.yaml`, `engine.yaml`, `retention.yaml` and `platform/deploy/k3s/README.md` including the recovery path. Record distinct engine traces/uploads/packs, backend-only normal SQLite access, engine-trace-only data mount for scheduled cleanup, and Go's pack/history cleanup ownership. Carry actual mounted layout, exclusive contention and reacquisition on distinct nodes, same-directory rename on encrypted RWX, retained lookup after engine replacement, the two installed writer-exit proofs and ingress streaming/pod workspace checks as pending with installation owner and observable acceptance. Carry live companion selection/setup, real email sign-in, consent/exchange, local-file transfer, invocations, and retained-run explanation to `loomspan-cloud-test-suite` after all four phases.

### Automated verification

- [x] From `platform` run strict `go run ./internal/buildtool framework-inputs verify`, uncached `go test -count=1 ./...`, `go run ./internal/buildtool verify`, and both profile builds via `go run ./internal/buildtool build` and `go run ./internal/buildtool build-cloud`. Run the focused real PostgreSQL/JVM/browser and locked Playwright commands in the testing plan. Verify selected acceptance tests executed and the handoff links the correct receipts.

### Optional developer checks

- No operator-designated installation or live companion workflow is available in this pipeline. The phase handoff carries these checks with their accountable owners.

## Test Strategy

Use the two new integrated tests for the specific cross-component combinations. Require real JVM-produced traces/activity and real public permissions. Reuse passing component evidence for profile upload workflows, bounded imports/downloads, gaps and slow viewers, concurrent usage/Publish, both deletion writer exits, preservation across failure or interruption and isolated deletion of two populated applications. The [Testing Plan](PR-2.4.15-verify-phase-four-diagnostics-and-deletion-testing.md) specifies fixtures, commands and exit criteria.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code or handoff evidence | Planned test evidence |
| --- | --- | --- |
| Run the completed Go, browser and MCP stack and follow the signed companion/Caller/Manager scenario | Composed signed Java runner and Chromium spec. Contractual V1 browser discovery, documentation and diagnostic navigation. | Exact authenticated publication version, distinct root session IDs, view-enabled Caller access boundaries, views-off Manager lookup and original bytes through actual MCP. |
| Close Phase 4 and close remaining local composition gaps | Phase handoff maps prior component evidence and records installation/live status and cumulative builds. | Actual public Owner deletion/recreation during scheduled relay and authenticated retention work, plus earlier passing uploads, bounded downloads, quotas/races, stream gaps, slow viewers and isolation. |
| Use earlier deletion evidence and report deployment status | Existing phase handoff links locally verified producer, deletion drain/exit and installer configuration. | Prior deletion and interruption evidence plus rerun pinned drain witness. Installed layout, cross-node acceptance, endpoint continuity and live demonstration use their designated owners. |

## Risks and Rollback/Recovery

Use temporary loopback databases, namespaces, directories and process contexts. Release gates on cancellation and tear down browsers, Java and listeners even after failure. If strict verification encounters the generated `.framework-inputs/target`, use the temporary path and restoration procedure in the testing plan. If a check fails, preserve the legitimate test result and diagnose the boundary before retrying. Test or handoff changes can be reverted independently of the cumulative phase functionality.

## References

- [Phase 4 completion and handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [V1 demonstration](../future/v1-prototype-brief.md#proposed-v1-demonstration) · [Namespace drain](../future/execution-engine-api.md#namespace-drain-observation)
- [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Console proxy](../future/go-backend-roadmap.md#console-proxy) · [Trace cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job) · [Retained lookup](../future/go-backend-roadmap.md#look-up-retained-traces)
- [Producer evidence](PR-2.4.12-verify-namespace-drain-testing.md#exact-build-evidence) · [Installer and recovery instructions](../../../platform/deploy/k3s/README.md)

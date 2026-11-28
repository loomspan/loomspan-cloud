# PR 2.1.7 Invoke the first published skill implementation plan

## Overview

- [Ticket](../tickets/PR-2.1.7-invoke-first-skill.md)
- [Research](../research/PR-2.1.7-invoke-first-skill.md)
- An authenticated owner takes a fresh application through Create, Stage, Publish and Invoke against the installed Java wrapper. Use the REST response, authenticated Console observation, durable publication and original ZIP to correlate one real result. Use a second, failing invocation to locate a completed trace that survives engine replacement.
- Full pipeline Steps 2 and 3. Baseline `bd25860` contains PRs 2.1.1–2.1.6. Planning adds this plan and its testing plan alongside the Step 1 research artifact.

## Current State

- `loomspan-console/internal/cloudbackend/backend.go` registers Create, Stage, Publish and request lookup. `server.go:servingHandler` names those startup JSON routes. `http_policy.go:responseBudget` and `loomspan-console/deploy/k3s/manifests/ingress.yaml` already classify the exact Invoke POST with 90 seconds. The ready mux has no Invoke handler.
- `applications.go:RequireApplication` reads a current authorized row for the verified email and Caller is a supported permission. `publication_store.go:currentConfirmedPublication` follows the same-namespace pointer to the `succeeded` request and returns version, staged revision and ZIP digest. A missing record returns `sql.ErrNoRows`. The app settings and pointer arrive independently of the current engine observations.
- `engine_observation.go:InvokeTarget` is an in-memory selection of the sole matching Ready, nonterminating Pod with a live authenticated Console observation of the namespace. The target includes the direct Pod-IP application client and Pod/JVM identity. `RefreshEngine` is a separate operation used for Publish confirmation.
- `internal/applicationclient/client.go:New` builds the mounted client with an installation CA, a management client leaf and the engine DNS identity. `publication.go:Install` already implements a fresh, nonreplayable HTTP/1.1 exchange with conservative connection handoff tracking. Console, Validate and Install have distinct timing requirements.
- Java's `InvocationController` and `InvocationService` supply exact result text, top-level Framework session identity and validation issues. Java continues an admitted run when the request disconnects. Both deployment manifests mount the same trace directory through separate claims. The existing single-skill Java integration fixture covers Stage and Publish.

## Desired End State

`POST /api/cloud/v1/applications/{applicationId}/invoke` accepts ordinary JSON with required `skill` and object `input`, up to 20,971,520 received bytes, and requires the current Caller permission. The operation checks Deleting, requests enabled, durable confirmation and in-memory eligibility before a single trusted mTLS dispatch. Java admits against its active generation and receives the authorized namespace, caller's skill and input, and the derived `loomspan-cloud` caller with canonical signed email and empty roles. Go preserves the applicable Java result, top-level session ID, message and issues according to the response matrix below. The deployed walkthrough and the migrated standalone diagnostic smoke provide the Phase 1 evidence for Phase 2.

## Scope

### In scope

- Go route, shared authorization and dispatch, inclusive public input bound, typed Invoke transport and REST outcome mapping.
- Safe local component and service integration coverage, a tracked disposable K3s HTTPS real-Java walkthrough and its result ledger, and both supported build profiles with the existing standalone diagnostic smoke.

### Out of scope

- Application settings administration, publication recovery and automatic reinstallation on replacement (Phase 2).
- Multipart, MCP, API keys, skill-role assignments, configurable response details and application-visible invocation logs (Phase 3).
- Retained trace lookup via Cloud API (Phase 4) and live Supabase email-code sign-in (post-V1 suite).
- Execution of the operator-designated procedures in the deferred PR 2.1.2 and 2.1.3 ledgers. Those procedures remain required for Phase 1 sign-off.

## Active Project Guardrails

`ai/thoughts/design-lens.md` records none. Root `AGENTS.md` points to the roadmap and requires surfacing consequential open product decisions. `loomspan-console/AGENTS.md` requires preserving prompt, input, result and diagnostic fidelity. Select explicit fields from synthetic fixture evidence and keep generated credentials out of evidence. Preserve the original messages, session IDs, issues and result strings.

## Impact and Risk Analysis

- **Current authority.** Authorize before exposing state or consuming bodies. Read application access for every HTTP request. Reject Deleting immediately after authorization, including if both durable and observed state are available. Avoid long-lived row locks spanning body reads or skill execution.
- **Independent gates.** An observed namespace alone could belong to an old or empty generation. Check the same-namespace successful journal pointer. An existing durable pointer alone cannot establish a live, ready target. Choose the target immediately before dispatch and allow an already admitted run to drain.
- **Wire fidelity.** The byte bound includes JSON syntax and whitespace, independent of Content-Length. The trusted envelope adds bytes. Raw JSON input avoids a float64 conversion and ensures Java receives the original precision. Typed public output preserves an empty or JSON-looking result as a string and omits optional fields through presence checks. Return the ID unchanged after validating that a successful ID is nonblank.
- **Admission and loss.** A request whose result is lost can have side effects. Direct mTLS and a one-use connection allow proof of authenticated engine status and limit retries. Treat attempted or partial writes as potentially dispatched. Caller cancellation may end Go's HTTP wait while Java continues a run already started.
- **Evidence.** A localhost Java process cannot prove K3s eligibility, ingress behavior or mount durability. A controlled peer makes faults and dispatch counts deterministic. The isolated K3s real-engine run checks the actual production route and portable workflow. Shared single-node fixture storage proves Pod replacement for the local workload. The designated ledgers retain their additional storage, certificate and topology gates.

## Implementation Approach

Add a REST adapter and shared invocation methods in `cloudbackend`. Keep bearer verification and JSON handling at the REST boundary and application authorization, durable eligibility, trusted identity, target selection and dispatch in the shared operation. Reuse the already loaded runtime for dependencies. Check authorization and Deleting before any body read, and reject a disabled authorized application without Retry-After. Validate the bounded JSON body before selecting a target. Use `currentConfirmedPublication` with the authorized namespace and a bounded SQL context. Use `sql.ErrNoRows` for `not_yet_published` and the existing unavailable-data style for a database failure. Durable evidence is an eligibility gate. Request and placement types carry no required publication version.

Reply with the documented status and structured fields. For a complete authenticated success, require a string result and nonblank Framework ID. Preserve every character of each value. For a complete authenticated non-503 error, forward the status, original string message, available top-level issues and supplied session ID. For an authenticated engine 503, the wire status establishes pre-start rejection. Forward a complete valid engine message verbatim and use a short Cloud-authored rejection message if reads or parsing yield no complete engine message. Use 502 unknown for a possibly dispatched request with transport loss, intermediary or broken/invalid result envelope, including a 200 missing a usable session ID. Never infer a session ID and never send another Invoke. Return 400 JSON `message` for malformed input or unsupported media type using the existing REST pattern.

The developer approved the public mapping recorded in the ticket and REST contract. When Go can prove the Invoke was unsent after placement, return 503 with `outcome: "rejected_before_execution"`, `reason: "no_eligible_engine"` and the exact `message: "Could not reach the selected engine. The skill did not start."`. Use affirmative evidence that the one-use HTTP/1.1 exchange failed before an authenticated connection was handed to net/http, following the evidence model in Install. A timeout or reset alone provides insufficient evidence. After handoff, use 502 `outcome: "unknown"` with the side-effect warning whenever the request may have reached the engine and Go lacks a definitive response. Disable automatic retry in both cases.

## Phase 1 — Add authorized routing and outbound exchange

### Changes

- [x] `loomspan-console/internal/cloudbackend/invocation_rest.go` (new). Introduce `invokeApplicationPath`, the REST adapter and typed response writers. Verify the bearer with `verifyRESTCaller`. Call the shared authorization gate and retain the authorized row. Enforce `application/json` and read through EOF with `io.ReadAll(http.MaxBytesReader(...))`. Map `*http.MaxBytesError` to 413 with the 20,971,520-byte limit and confirmation that the skill did not start. Require one top-level object with a nonblank local skill string and object `input`. Use `json.RawMessage` for the input. Derive trusted fields independently of the public body.
- [x] `loomspan-console/internal/cloudbackend/backend.go`, `server.go`, `invocation.go` (new). Register the exact POST in `New` and `servingHandler`. Implement shared Invoke admission and dispatch through `ApplicationOperations.RequireApplication(..., CallerPermission)`, `currentConfirmedPublication` and `InvokeTarget`. Call the existing observer once with the authorized namespace and pass the target's mounted client to the exchange. Keep enablement/lifecycle reads current for each invocation. Reuse `Caller.Email()` as the verifier-normalized subject. Always send a nonnil empty role slice. Apply the outcome fields for authorization-admitted pre-start and unknown cases, with no additional invocation persistence.
- [x] `loomspan-console/internal/applicationclient/invocation.go` (new), `client.go` and `publication.go` only where useful to share the existing single-use exchange settings. Add a Cloud-only typed `Client.Invoke` for the fixed POST `/internal/v1/invoke`. Marshal the typed namespace, skill, raw object and caller. Omit execution-view and publication metadata. Use an independent 75-second context before connecting through response body EOF, inheriting a shorter caller deadline. Reuse installation trust, management client leaf and SNI. Clone the existing transport setup with HTTP/1.1 only, keepalives disabled, `GetBody = nil`, redirect refusal, no proxy and a response-header wait governed by the outbound context. Keep diagnostic and publication timing. Parse complete JSON envelopes with top-level field presence/type checks. Keep authenticated 503 status distinct from body completeness. Distinguish failures before handoff from ambiguous losses and never replay.
- [x] `loomspan-console/internal/cloudbackend/invocation_rest_test.go`, `invocation_integration_test.go`, `invocation_deadline_test.go` and `loomspan-console/internal/applicationclient/invocation_test.go` (new). Implement the component and native SQL placement tests described in the testing plan. Reuse TLS, bearer, controlled Console/Pod watch and PostgreSQL fixtures. Assert request counts as well as HTTP outcomes.

### Automated verification

- [x] `go test ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s/... -count=1` from `loomspan-console/` passes the route, protocol and prior independent timeout checks.
- [x] With explicit disposable PostgreSQL and the timing opt-in documented in the testing plan, run `go test ./internal/cloudbackend -run '^(TestInvokePlacementIntegration|TestInvokeOutboundDeadline)$' -count=1 -v -timeout=5m`. Show zero requests for each pre-dispatch state, the exact proven-unsent 503 with one connection attempt and zero engine requests, 502 unknown with one attempt after possible dispatch, direct eligible routing and recovery only after a fresh authenticated observation.

### Optional developer checks

None.

## Phase 2 — Prove the portable deployed workflow and preserve stand-alone diagnostics

### Changes

- [x] `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/MilestoneExecutorConfiguration.java`. Keep `hello` success and `fail` post-session throw. Add a deterministic large-input branch matching the expected ASCII payload and returning a small known value. Add a bounded delayed-success branch that runs longer than 30 seconds and within the 60-second default. Expose controlled request-count and response/session evidence through a test-only fixture class under this package with profile `milestone-fixture`. Use no production hook. The evidence must come from the real controller and Framework, including errors generated before session creation. Make the normal caller and outcome observations selective so fixture tokens, private keys, full request/result bodies and debug details do not print.
- [x] `loomspan-console/deploy/k3s/testissuer/main.go` and its `README.md`. Extend the fixture mint API with an explicit verified email override for the local test identity so the signed claim arrives as `Owner@Example.com`. Reuse the existing signing code and standard verifier. Keep the stock owner and nonowner defaults for earlier verification.
- [x] `loomspan-console/internal/cloudbackend/invocation_java_integration_test.go` (new), `staging_java_integration_test.go` only for reusable launcher changes, and `internal/cloudbackend/testdata/staging/README.md`. Reuse the archived one-skill sample and `PropertiesLauncher` mechanism. Verify public wire parity with the real Java result and session IDs, correlate the observed namespace/version with durable data and compare retained ZIP bytes. Keep the sample reference-free and use default runtime settings.
- [x] `loomspan-console/deploy/k3s/phase1-acceptance/verify.ps1` and `README.md` (new). Track the portable walkthrough and any fixture-only helper files needed to run it. Adapt the PR 2.1.4/2.1.6 disposable Docker bridge/node, private PostgreSQL and issuer recipe and repository IngressRoute, RBAC and workloads. Build or import verifiably pinned images. Launch the actual pinned Java wrapper under the fixture profile with only its compiled fixture classes added, preserving the engine TLS filter, Console authentication, production readiness and management mount inputs. Keep any ignored PR 2.1.6 script caches as a reference during development. Carry all reproducible logic forward in tracked source. No fixture or runtime may target an ambient kubeconfig.
- [x] Use fixture-owned static single-node storage mounted from one data root, with management's writable packs and engine-traces subpaths and engine's trace-only mount. Scope the root to the disposable node lifecycle, preserve it across Pod replacement and provision permissions for UID/GID 10001. Generate trusted HTTPS ingress, issuer and engine identities and document fixture substitutions. Verify from both named workloads that the completed trace is on the shared directory, then force a fixture-only engine Deployment rollout and verify changed UID and byte-identical content from the new engine mount.
- [x] `ai/thoughts/implementation/PR-2.1.7-invoke-first-skill.md` (Step 4). Record exact commands, fixture provenance and artifact hashes, authorized and rejected outcomes, real Java/REST session comparison, ingress observations, trace path/digest and old/new Pod UIDs. Record the migrated standalone trace evidence. Link the open designated ledgers with their prerequisites and actual observed state. Preserve commands and actual failures for any inherited check carried forward under ticket Pipeline notes.

### Automated verification

- [x] Build the pinned Java wrapper using `pwsh -NoProfile -File ./build-pinned.ps1 -FrameworkSource ../../loomspan-framework` from `execution-engine/`. If pinned artifact fetching fails, use the byte-verified offline reactor from the [PR 2.1.5 handoff](../implementation/PR-2.1.5-stage-and-validate.md#local-verification) with the current wrapper sources and fixture classes.
- [x] From `loomspan-console/`, run `go run ./internal/buildtool build`, `go run ./internal/buildtool build-cloud`, `go run ./internal/buildtool verify` and the fixture-enabled Go/Java and race commands in the testing plan. Compare executable versions to the verified Framework pin.
- [x] From `loomspan-console/`, run `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar` once Step 4 creates it. Require fresh verified inputs, the real Java process, active priority-200 Invoke and its 90-second ingress budgets, proof of >30-second success, exact and one-byte-over caller JSON outcomes, end-to-end session correlation and retained trace replacement proof.
- [x] From `loomspan-console/`, run `pwsh -NoProfile -File ./scripts/verify-framework-target.ps1 -FrameworkSource ../../loomspan-framework`. Require the existing local pairing, real Framework Console connection and Chromium diagnostic display for `default / trace-single-attempt-success / session-single-attempt-success`.

### Optional developer checks

None for local implementation acceptance.

### Deferred designated-environment gates for Phase 1 sign-off

Carry forward the original operator-designated procedures with their approved deferral. The [PR 2.1.2 ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) covers Initialize, unattended Reconcile, encrypted Longhorn mounts and two-node locking, RBAC, designated HTTPS responder timing/body/streams, startup recovery and Recover. The [PR 2.1.3 ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) adds cert-manager identity, CNI denial, actual mounts, watch interruption/recovery, same-UID restart, engine replacement and trace marker evidence in that environment. Local implementation can proceed. Phase 1 sign-off requires verification of those procedures in the designated environment and recording actual results in the existing handoffs.

## Test Strategy

Start with ready-mux auth red, then exact JSON and transport unit tests. Prove route eligibility and no probes through a live controlled watch and authenticated stream with barriers and separate counters. Exercise native current-publication joins and one real-Java Go REST path before the deployed run. Prove the 75-second budget with a clock-bound controlled peer for lost headers and incomplete body. Use deployed ingress for the long real Java success and public-byte edge. Re-run both product builds and the accumulated Phase 1 suite with explicitly checked environment preconditions. See the [testing plan](PR-2.1.7-invoke-first-skill-testing.md).

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Authorized Deleting row with a current publication and eligible engine returns 409 before dispatch | Shared Caller access and lifecycle gate, Invoke outcome writer | Native SQL `TestInvokePlacementIntegration` asserts preconditions, reason and zero Invoke. |
| Direct dispatch under an eligible observation and rejection until fresh authentication after disconnect | `InvokeTarget` immediately before the exchange | Controlled watch/Console counters and reconnect barriers in `TestInvokePlacementIntegration`. |
| Real Java success after >30s through ingress | Separate 75s outbound context and 90s Go/Traefik route | Disposable HTTPS runner records >30s, mission default, route identity and valid result and ID. |
| Exactly 20,971,520 bytes succeeds and 20,971,521 bytes returns 413 from Go with zero Java calls | Bounded raw REST body read, typed envelope, Java fixture large-input result | Handler known-length and streaming checks plus deployed HTTPS exact and excess lengths and Java counter deltas. |
| Verified mixed-case owner produces exact derived caller object | Typed `caller` with canonical verified email and array of zero roles | `TestInvokeWire` and real deployed fixture assert the JSON object and trusted namespace. |
| Fresh Create, repeat, Stage original bytes, Publish, Invoke and correlate | Existing durable application, staging, publication and observed routing, new Invoke | Real-Java service integration and deployed runner prove Create 201/200, unchanged namespace, Stage, persisted ZIP digest, confirmed request/version, authenticated observation and matching result/session ID. |
| Zero dispatch for inaccessible, unpublished, disabled, offline, terminating or oversized requests and one dispatch for a lost response | Shared preconditions, request bound and one-use result handling | Signed REST/Pg/peer tests and deployed checks observe zero rejected dispatches. Controlled loss after an accepted request and a real Java delayed reply correlate one dispatch and 502. |
| Selected placement with proven-unsent failure returns exact 503 and zero engine invocations. A loss after possible dispatch returns 502 unknown. Neither exchange is retried. | Positive before-handoff evidence and one-use mTLS transport. Exact public message for the proven-unsent classification and side-effect warning for unknown. | `TestInvokeWire`, `TestInvokePlacementIntegration` and `TestInvokeOutboundDeadline` assert status, outcome and exact 503 fields, eligible target, handoff boundary, one transport attempt and zero or one accepted engine request. |
| Session ID parity on success, started failure and pre-session failure, plus standalone smoke | Typed response fields, Java's existing session identity, no-view projection | `TestInvokeRealJavaIntegration`, deployed real response evidence and canonical browser diagnostic smoke. |
| ONERROR completed trace retains identical bytes across engine replacement | Existing trace writer and trace mounts, fixture-only durable storage projection | Same failing session ID, completed file and terminal event, SHA-256 from both mounts and after a changed engine Pod UID. |

## Risks and Rollback/Recovery

Deploy the Go artifact through the existing deployment procedure. Rolling back to the preceding artifact restores its route behavior and leaves prior application data, staging and publication rows usable. A local fixture failure must stop the walkthrough, report its stage and delete only resources it created. Keep evidence of actual completed runs and rerun under a fresh scope after correction. A lost Invoke result requires a caller decision to retry because an already started execution may have finished. The replacement observation proves trace retention while application restoration remains a Phase 2 gate.

## References

- [Phase 1 REST contract](../future/phase-1-rest-api.md#invoke) · [Engine Invoke contract](../future/execution-engine-api.md#invoke-responses) · [Go limits and response visibility](../future/go-backend-roadmap.md#invocation-response-visibility) · [Phase 1 completion](../phases/go-backend-phase-1-first-application.md#completion-evidence)
- Prerequisite handoffs for [Console](../implementation/PR-2.1.1-console-home.md), [readiness and storage](../implementation/PR-2.1.2-backend-readiness.md), [engine discovery](../implementation/PR-2.1.3-engine-observation.md), [issuer and owner operations](../implementation/PR-2.1.4-owner-applications.md), [Stage and pinned Java](../implementation/PR-2.1.5-stage-and-validate.md) and [Publish and HTTPS ingress](../implementation/PR-2.1.6-first-publication.md).

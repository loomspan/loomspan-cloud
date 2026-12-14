# Publish and restart applications Implementation Plan

## Overview
- Ticket: `ai/thoughts/tickets/06-2026-12-13-publish-and-restart-applications.md`
- Research: `ai/thoughts/research/06-2026-12-13-publish-and-restart-applications.md`
- Outcome: Manage a reviewed publication, configuration changes and restart in Full Cloud. Verify invocation and diagnostics through the installed development environment.
- Installed fixture: Developer approved a temporary cluster-local OpenAI Responses stub with non-secret sample configuration and removal after verification.

## Current State

`platform/web/src/cloud/ApplicationManagementPage.tsx` derives the revision from stage/validation feedback or the current staged pack. The latter can change across refresh and navigation. StatusFacts separates lifecycle, serving, latest receipt and confirmation. The pack list also returns the current published version, unused here. `useApplicationResource.ts` can report fresh after error. `applicationApi.ts` treats every 502 as disconnected before parsing.

`platform/internal/cloudbackend/publication_rest.go` accepts a selection for Publish and no body for Restart. `publication_store.go` checks current staging inside admission, preserves newer work and advances the confirmed pointer only on successful Publish. `publication.go` validates using saved values and records outcomes independently of client cancellation.

## Desired End State

Owners and Managers can review and publish a specific pack, correct missing configuration and explicitly approve older work. They can restart the confirmed pack with saved settings. A pending or failed candidate and an uncertain request remain distinguishable from observed serving. AC1–5 are mapped below.

## Scope
### In scope
- Full Cloud Management, scoped review selection, Variables navigation, REST result handling, tests, author guidance and combined local #5/#6 verification.
### Out of scope
- Browser invocation, standalone changes, new lifecycle or retry logic, migrations, unrelated dirty files, destructive installation actions and commits.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Follow product intent and platform instructions on access, diagnostics fidelity and write-only values.

## Impact and Risk Analysis

An older review must survive configuration work without silently selecting a different pack. Another client can stage again between every read and write. Browser checks guide the user while server admission remains decisive. Failed and unknown target versions need independent labels. Pack history filters unavailable files, so a missing published row cannot disprove confirmation. Lost responses can leave no request ID. Another client's successful request, reconnect or a serving observation cannot resolve that ambiguity.

## Implementation Approach

Use existing authorized endpoints and retained pack metadata. Keep publication-specific decoding local to these calls to avoid changing gateway recovery for other views. Keep explicit review identity in memory within the signed-in workspace, scoped to application and role. Rebuild reports on return from authorized reads. Keep consent transient and local to Management.

## Phase 1: Publish a reviewed revision and restart a confirmed pack

### Changes
- [x] `platform/web/src/cloud/applicationApi.ts` — type retained published metadata and add a single authenticated POST helper for Publish (JSON selectedRevisionId, optional explicit currentStagedRevisionId) and Restart (empty body). Read once, recognize well-formed operation-matched receipts including failed HTTP responses and 502 outcome_unknown, distinguish already_published (200 without receipt), conflicts and access errors. Treat unrecognized success or indeterminate gateway/server responses conservatively. Retain abort and Cloud authentication handling.
- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` — extend pending and synchronous active guard for both actions. Require authorized, fresh active state with no known pending operation. Require a known reviewed revision and successful pack read for Publish. Enable Restart only with lastConfirmation. Explain ZIP/version reuse with saved variables and runtime settings. Show current published publicationVersion from packs separately from latest target and serving, refreshing after changes to confirmation. Keep namespace visible. Show dated validation results, missing names, corrective guidance and a Variables link. Allow explicit retry after edits because publication revalidates.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` — start with first publication and add admission, body, pending, failed candidate and restart cases. Until Phase 2 require server rejection of stale selection and never auto-confirm.
### Automated verification
- [x] From `platform/web`, `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` and `npm run typecheck` — exercise exact submitted bodies, role gates and receipt rendering.
### Optional developer checks
- None.

## Phase 2: Preserve review identity through conflicts, navigation and recovery

### Changes
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.tsx` — scope reviewed ID to SignedInWorkspace identity and application/role. Preserve it on Variables round trips, clear on scope exit, access loss or observed deletion. Store no variable values or approvals.
- [x] `platform/web/src/cloud/ApplicationManagementPage.tsx` — pin the reviewed ID including initial review and before posting. Display both IDs on divergence. Offer deliberate selection of current work. Handle missing retained review with re-review guidance. On stale_selection present the returned pair after refresh. Use an accessible dialog with cancel/Escape and focus return. Send the exact confirmed pair only on approval. Invalidate consent on change, refresh, disconnect, scope loss and submission. A new mismatch needs fresh approval.
- [x] In the same component separate submitted outcome from StatusFacts. Refresh status, packs and discovery on settlement or recovery using reload/reportLost. Keep unknown notices when no receipt correlates. Distinguish another pending request by ID, refresh without replay, ignore aborted or stale responses. Clear obsolete dialog and publication state on deletion or denial. Preserve existing upload, validation and delete behavior.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` — update the competing-stage assertion that currently hides revision B. Cover configuration detours, consent, interruption and scope changes.
- [x] `docs/publication-packs.md` — describe the controls, retry after configuration, confirmation and how to check uncertain results before further action.
### Automated verification
- [x] In Linux `platform/web`, `npm test`, `npm run typecheck`, `npm run build:web` — all workspace and standalone regressions pass and assets build.
### Optional developer checks
- None.

## Phase 3: Verify the combined installation

### Changes
- [x] Follow `docs/development/linux-build.md`, `docs/deployment/local.md` and `docs/runbook-k3s.md` on Ubuntu WSL2. Use main at /mnt/c/opendev/code/loomspan-cloud, isolating Linux dependencies and outputs with an up-to-date source copy as necessary. Preserve Windows node_modules and the separate older Linux checkout. Inspect context, disk headroom, installed images, readiness and volume health. Use compatible reconcile only with both fresh digest overrides, preserving database, credentials and volumes.
- [x] After verifying the context, use `sudo bash platform/scripts/local-installer.sh reconcile --context default --backend-image "$backend_image" --engine-image "$engine_image"` with both references from the successful import. Check both deployments and their images before testing.
- [x] Prepare an ephemeral Responses fixture in a fresh uniquely labeled scope using a temporary manifest outside the checkout. Use a ClusterIP service with no external ingress, no mounted credentials and no request logging. Route only to this local service via the pack's explicit OpenAI base-url. Use a non-secret dummy key. Return fixed responses distinguished by a non-secret application variable in a connection header, accepting only the expected sample markers. Keep the shipped engine unchanged.
- [x] Use only the agreed issue-6-roundtrip app and non-secret samples. Verify browser Variables and publication, MCP name agreement, restart with newer staged work, deterministic MCP invocation and the matching retained run. Use the application's saved trace policy ALWAYS before the tested generation if needed. Record evidence in the ticket execution notes.
- [x] Remove only this run's stub resources after verification or failure, verify removal, and preserve the app and retained evidence. Document the need to recreate the stub for another invocation.
### Automated verification
- [x] `bash platform/scripts/build-cloud.sh` — pinned engine, tested backend and embedded current browser assets. Use documented local Framework source option if available.
- [x] `sudo bash platform/scripts/local-images.sh` then `sudo bash platform/scripts/local-installer.sh check --context default --cluster-issuer loomspan-local` after verifying local context. Verify both digest references. Follow documented reconcile and compare deployed images and readiness before exercising the app.
### Optional developer checks
- None. Installed acceptance is required separately from routine tests.

## Test Strategy

Use mocked authenticated requests and deferred promises for concurrency and interrupted writes. Verify installed MCP result and retained diagnostics through supported interfaces separately. No routine test touches the installation.

## Acceptance-Criteria Traceability
| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| 1 First publish and roles | Management guards and API helper | First publication, direct Caller denial |
| 2 Missing variables and failure | Review persistence, recovery link and independent facts | Variables trip, failed B with confirmed A |
| 3 Concurrent stage | Pinned selection and pair-specific consent | A/B cancel, A/B/C conflict, preserved C |
| 4 Restart and interruption | Bodyless restart, single submission and read-only recovery | POST counts, failed/unknown receipts, installed restart |
| 5 MCP and retained run | Existing invocation and Run History | Installed result, namespace and session correlation |

## Risks and Rollback/Recovery

Never replay uncertain writes. Refresh authoritative reads and identify the request where possible. Stop on installation mismatch or unhealthy rollout, retain previous image references and existing storage, and diagnose before further reconciliation. Preserve unrelated baseline edits.

## References

Ticket and research above, `docs/product-intent.md`, `platform/AGENTS.md`, `platform/internal/cloudbackend/pack_history.go`, `platform/framework-inputs.lock`, `execution-engine/pom.xml`.

## Installed fixture decision

Verification used an isolated Linux copy at `/tmp/issue6.hW0WrpTX` of the shared main checkout, including the pending web changes. The Go hosted-fetch fixture needs Git HEAD for `git archive`. An initial copy lacking Git metadata failed that fixture. After adding the matching local Git snapshot at 72650e3 the focused fixture passed. A transient Maven TLS failure interrupted a retry. The complete `bash platform/scripts/build-cloud.sh --framework-source ~/src/loomspan-framework` subsequently passed, including 78 engine tests and 715 web tests. The Linux copy can be reused for read-only or isolated browser suite verification with the matching source. Avoid re-running deployment or app writes as routine review.

The approved WSL root invocation used the Ubuntu local wrapper because noninteractive sudo required a password in the ordinary user shell. Both imported images passed crictl inspection, installer preflight found the required API evidence and compatible reconcile succeeded. Preflight does not establish cross-node storage or full ingress behavior. Existing development storage and credentials were preserved. Previous backend digest `7bcc1487447a0796958d91160fb8a2d80fad4474494419b1f8942c9d1de04bb4`, engine digest `e10e7fc214103326892cc4bab61700dfe4d9931124a57a02ff7ae40982cd6119`. Installed evidence and new digests are in the ticket.

At the locked Framework commit a46d1f65, YamlSkillCatalog.validateDeclarationForm allows only executor or model YAML. JSLT transforms require an executor. The production engine and starter register no deterministic executor. MilestoneExecutorConfiguration is a test-only instrumented profile. ExecutionConfigurationParser supports base-url and headers, and SpringAiProviderIntegration.openAi uses the Responses adapter. The developer chose a temporary local Responses stub to avoid extending the shipped engine. The test pack requires that local dependency for each run.

### Final deployment

The subsequent browser build superseded the ticket's round-trip images on the same development installation. The current pair is `loomspan.local/backend@sha256:598bd3f5b9fcfcb95b043c8b4f2c5defef6cdd89f03ac1e262c5e4241f81db25` and `loomspan.local/execution-engine@sha256:9b27366737de98c22519cc47918dd22a333ef1668360bbc028ff480ffedb9b94`. Both were Ready with zero restarts after compatible reconcile. The confirmed version, serving state, retained session and volume bindings survived replacement. The temporary fixture remains removed.

# Publish reviewed packs and restart applications — Code Review Cycle 1

## Scope and Repository State

Full 5-Step Pipeline on shared main at 72650e3, two commits ahead of origin/main. Reviewed the uncommitted ticket, publication guide, five web files and untracked research and plans. No staged work. Ubuntu's unrelated CRLF differences disappear with git diff --ignore-cr-at-eol. Preserved both existing commits, the separate Linux checkout and Windows dependencies.

## Findings

No open actionable findings.

## Findings Resolved in This Context

### [P1] Keep the review through a discovery outage

- Location `platform/web/src/cloud/CloudApplicationWorkspace.tsx:82`
- Scenario and impact. A JSON 503 from application discovery during a publication refresh removed the selected role, remounting the review scope. A later successful read could replace reviewed A with B, dropping the uncertain outcome and bypassing the expected A/B prompt on the next click.
- Evidence. The new test at `CloudApplicationWorkspace.test.tsx:768` failed to find the unknown notice after recovery. It now checks the exact pair and one POST.
- Fix. Enable the existing temporary 5xx retention on Management and Variables. The list error and retry stay visible. Actual role changes still remount the scope and access denials still clear the review. Status, packs, variables and mutations keep independent authorization.

### [P2] Decode recorded engine rejections before access errors

- Location `platform/web/src/cloud/applicationApi.ts:71,91`
- Scenario and impact. The engine can reject a management request with 403 or an empty text diagnostic. The browser treated a recorded failure as access loss or an uncertain outcome, losing the request ID and target.
- Evidence. `internal/applicationclient/publication.go:241` preserves rejection status and diagnostic. `internal/cloudbackend/publication_store.go:408` includes even empty diagnostics. Both new Restart cases at `CloudApplicationWorkspace.test.tsx:799` failed before the change.
- Fix. Check for a complete operation-matched receipt first and accept a string failure diagnostic including the empty string. Genuine access errors without receipts retain the denial path.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| First publication and access | Management requires fresh active status, authorized role, current and retained staging. REST and MCP share Manager admission in application_operations.go. | Owner and Manager first upload, pending duplicate click, Caller downgrade and write denials. | Implemented |
| Configuration and failure | ApplicationScope pins the ID. ValidationDetails and PublicationNotice provide diagnostics and Variables navigation. Only successful publish advances the backend pointer. | Variables trip, unavailable validation, failed V2 with V1 retained, installed candidate failure. | Implemented |
| Competing stage | Challenge tied to both IDs and refresh. selectPublicationPack checks the pair under lock. | Cancel, Escape, refresh, A/B then A/C, explicit switch and removed ZIP. | Implemented |
| Restart and interruptions | Bodyless restart requires confirmation. Separate receipt, status and published metadata. No write retry on recovery. | Pending, malformed, disconnected, rejected, uncertain, discovery failure and late response tests. Installed restart retained original version and newer stage. | Implemented |
| MCP round trip and retention | Approved temporary Responses fixture removed. Existing invocation and retained-run interfaces unchanged. | Read-only MCP checks matched ticket session f7942b55-07c9-45a8-9482-6c43081e06af to trace cceb405e-1fb4-44f5-846c-a3a729e2fbe0 in u1-issue-6-roundtrip. SUCCEEDED, nine records and sample-two confirmed. | Implemented |

## Active Project Guardrails

None recorded in design-lens. The implementation preserves diagnostic text and write-only values. No new logs, credentials, persistent browser storage, deployment settings or external providers. Only a revision ID crosses the Variables detour. Pack reads refresh on confirmation changes and explicit refresh, avoiding a new polling loop.

## Open Questions and Assumptions

None.

## Verification Results

Ubuntu WSL2 in /tmp/issue6.hW0WrpTX, matching shared web source and lockfile. npm commands run in platform/web.

- FAIL before fixes — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx -t "keeps the review"` and `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx -t "engine rejection"` reproduced the missing notices.
- PASS — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` after both fixes, 56 tests.
- PASS — `diff -qr platform/web/src /tmp/issue6.hW0WrpTX/platform/web/src` and `git diff --check --ignore-cr-at-eol -- platform/web docs/publication-packs.md`.
- PASS — `bash platform/scripts/build-cloud.sh --framework-source ~/src/loomspan-framework` including 78 engine tests, typecheck, 718 browser tests with coverage, asset generation and Go verification.
- PASS — `npm run test:e2e -- cloud-applications.spec.ts` with Chromium and the newly linked Console, one test.
- PASS — `sudo bash platform/scripts/local-images.sh` and `sudo bash platform/scripts/local-installer.sh check --context default --cluster-issuer loomspan-local` on loomspan-wsl. Both imported digests verified.
- PASS — `sudo bash platform/scripts/local-installer.sh reconcile --context default --backend-image loomspan.local/backend@sha256:598bd3f5b9fcfcb95b043c8b4f2c5defef6cdd89f03ac1e262c5e4241f81db25 --engine-image loomspan.local/execution-engine@sha256:9b27366737de98c22519cc47918dd22a333ef1668360bbc028ff480ffedb9b94`. Both pods Ready, zero restarts, unchanged volume bindings. Read-only MCP status confirmed serving and the original successful restart. The retained session still resolved to the same trace.

## Residual Risks and Optional Developer Checks

The live round trip used the original build. Verified both fixes with controlled response fixtures and a fresh build. Did not repeat any installed mutation or invocation after stub removal. The single-node installer check does not establish cross-node storage or all ingress behavior.

## Disposition

fixes-applied. Fresh independent review required.

# Publish and restart applications Code Review — Cycle 2

## Scope and Repository State

Reviewed shared main at 72650e3, including Issue 5 as the baseline. The two commits ahead of origin predate this ticket. No staged changes. Reviewed the five changed web files, publication guidance, ticket and untracked research and plans. Excluded audit records and unrelated line-ending differences. Full 5-Step Pipeline remains appropriate for the publication lifecycle.

Traced responses through authenticated fetch, REST and MCP admission, publication storage, pack retention and status reads. Both operations require Manager permission. Only successful Publish changes the confirmed pointer. Restart resolves the existing digest and version. The browser keeps the reviewed ID in application and role scope, keeps consent local, and escapes diagnostics as text. No new logging, stored secrets, polling loop, deployment contract or migration.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. First publish and permissions | ApplicationManagementPage checks role, active state, retained selection and pending work. application_operations.go enforces admission. | CloudApplicationWorkspace.test.tsx lines 450, 539 and 813 exercise direct access, downgrade, first POST and denial. Installed first receipt succeeded. | Implemented |
| 2. Missing configuration and failed candidate | Management links to Variables. ApplicationScope preserves the ID. publication.go validates again. | Lines 580 and 664 exercise edits, selected retry and failure. Installed second receipt identifies app.missing while the first version remains confirmed. | Implemented |
| 3. Concurrent staging | runPublication requires explicit reviewed/current consent. selectPublicationPack compares the pair under lock. Recording success leaves staging untouched. | Lines 621 and 1268 assert exact A/B and A/C requests, cancellation, refresh and intentional review change. | Implemented |
| 4. Confirmed restart and uncertainty | submitPublication sends an empty Restart and parses matched receipts before gateway errors. Management keeps submitted outcome separate from independent status and pack reads. | Lines 664–855 cover pending, failures, repeated clicks, broken replies, recovery, discovery loss and scope changes. Installed restart matched the first publication. | Implemented |
| 5. Invoked result and retained evidence | Existing MCP invocation and application Run History remain the diagnostic path. Browser invocation stays deferred. | Confirmed all three ticket sessions through retained listing and original trace reads. Outputs were sample-one, sample-one, sample-two. Final session f7942b55-07c9-45a8-9482-6c43081e06af maps to trace cceb405e-1fb4-44f5-846c-a3a729e2fbe0 with sample-two in record 6. | Implemented |
| Plan scope and operations | docs/publication-packs.md covers retry, selection, restart and uncertainty. No changes to lifecycle or standalone features. | Verified final image references and fixture removal independently. | Implemented |

## Active Project Guardrails

None recorded in the design lens. Application permissions and diagnostic fidelity follow the repository instructions. No additional engine recovery behavior is needed for the documented V1 guarantees.

## Open Questions and Assumptions

None.

## Verification Results

Ubuntu WSL2 with Node 24.18.0 and npm 12.0.2. Web commands ran in the matching isolated copy under /tmp/issue6.hW0WrpTX/platform/web.

- PASS — `git diff --check` and `git diff --ignore-cr-at-eol --name-only` in the shared checkout.
- PASS — `diff -qr platform/web/src /tmp/issue6.hW0WrpTX/platform/web/src | head` produced no differences.
- PASS — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` (56 tests).
- PASS — `npm run typecheck`.
- PASS — `npm test` (718 tests in 55 files).
- PASS — `npm run build:web` (chunk size warning).
- PASS — `LD_LIBRARY_PATH=/tmp/issue6.hW0WrpTX/chromium-libs/usr/lib/x86_64-linux-gnu npm run test:e2e -- cloud-applications.spec.ts` (Chromium tab isolation and upload reconnect).
- PASS — `k3s kubectl config current-context` and `k3s kubectl --context default get pods -A -o custom-columns=NS:.metadata.namespace,POD:.metadata.name,READY:.status.containerStatuses[].ready,IMAGE:.spec.containers[].image | grep loomspan.local` showed the Ready Cloud and engine pods with both final plan digests.
- PASS — `k3s kubectl --context default get namespace issue6-hw0wrptx --ignore-not-found` returned no namespace.
- PASS — Read-only MCP get_application_status, list_packs, list_variables and get_operation_request on u1-issue-6-roundtrip confirmed serving, current version Q2Z7FUBGEYR5IGS6ZBLGY2D3E6, newer staged GRWQONXC5DBHSZSWOABDYS2XJT and all three receipts. LOOMSPAN_list_traces, LOOMSPAN_get_trace by trace ID and LOOMSPAN_read_trace_artifact verified retained evidence.
- NOT RUN — Full image rebuild, reinstall and new live writes or invocations. This review changed no shipping files. The agreed temporary dependency is removed. Existing installed receipts, original traces and local tests cover the acceptance paths.

## Residual Risks and Optional Developer Checks

A fresh sample invocation requires recreating the temporary fixture. A lost reply without a request ID cannot be correlated from serving state. This is an intentional limit and the UI retains uncertainty. No optional developer checks.

## Disposition

clean

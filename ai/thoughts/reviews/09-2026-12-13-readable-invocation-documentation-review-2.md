# Issue 9 Code Review — Cycle 2

## Scope and Repository State

Reviewed main at 0a73e5c, including the six unstaged documentation, component, style and test files, both untracked schema files and the ticket. No staged edits. Issues 7 and 8 are already in that base. Excluded prior review records. The Ubuntu build tree at `/tmp/loomspan-issue9-9yoN3P` has the same HEAD and identical web source and e2e trees.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. Only this review record changed.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Discovery, roles, application and version | InvocationDocumentationPage uses existing discovery and Caller-authorized InvocationDocumentation. The catalog verifies unique names and policy clauses. The view presents conditions without deciding access. | Caller workspace fixtures and installed Owner page, shared Caller permission for Manager | Implemented |
| Multi-skill schemas, outputs and fallback | describeSchema and Fields preserve nested properties, required flags, arrays and map values. Partial summaries point to the original document. | Five-skill workspace fixture with nested arrays, policy conditions, optional output and missing declarations | Implemented |
| Reliable examples | Skill wraps supported object examples with the published name. Unhandled constraints, excessive depth or incomplete required fields suppress examples. | Schema tests include literal property names, patterns and references. Installed sample has empty object input. | Implemented |
| Reference and read-only behavior | Compared ApiReference with invocationOpenAPI, invocationMultipartOpenAPI and invocationOpenAPIResponses. The only document read uses the existing application URL checks. | Workspace request assertions and installed method, two credentials, file mapping, limits, success and failure text | Implemented |
| Raw fidelity and untrusted content | DocumentText passes raw response text to React, Clipboard and Blob. Object URLs expire. No markup renderer or reference loader. | Exact clipboard argument, literal markup, original downloaded file including whitespace and extension | Implemented |
| Selection, refresh and errors | useApplicationResource scopes by application, role and document URL, aborts obsolete work and gates display on freshness. Empty paths use publication version to distinguish the two empty states. | Workspace tests for switching, refresh, denial, unavailability and empty states. Installed refresh retained the current version. | Implemented |
| Keyboard and layout | Native pressed buttons, focusable preformatted text, wrapping grid and fields | Chromium exercised Tab and Enter and checked page width at 320 and 1280 CSS pixels | Implemented |

No plans on the approved Fast-Track 2-Step Pipeline — Implementation & Review. The selected profile still fits this bounded browser change. No contract, credential, persistence or lifecycle changes. The docs guide explains how to prepare requests.

## Active Project Guardrails

None recorded in the design lens. Product intent and platform instructions preserve published text, existing access checks and the browser playground deferral.

## Open Questions and Assumptions

The readable views target the current Loomspan-generated envelope. Unsupported schema details remain available in Raw OpenAPI.

## Verification Results

Commands below ran in Ubuntu from the build tree, with npm commands in `platform/web`. The build and Chromium commands used `LD_LIBRARY_PATH=/tmp/issue6.hW0WrpTX/chromium-libs/usr/lib/x86_64-linux-gnu`. Local K3s commands used Ubuntu root after noninteractive sudo required a password.

- PASS — `git diff --check` in the Windows checkout.
- PASS — `npm test -- invocationSchema CloudApplicationWorkspace` (65), `npm run typecheck`, `npm test` (727 across 56 files).
- PASS — `go -C platform run ./internal/buildtool build-cloud --expected-version 1.0.0-beta.10 --linux-images` including coverage, asset generation and verification, Go tests and Linux backend builds.
- PASS — `go -C platform build -trimpath -ldflags=-X=github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.10\ -X=github.com/loomspan/loomspan-cloud/platform/internal/release.frameworkCompatibilityVersion=1.0.0-beta.10 -o build/loomspan-console ./cmd/loomspan-console` and `npm run test:e2e -- cloud-applications.spec.ts` (1).
- PASS — `bash platform/scripts/local-images.sh >review2-images.env 2>review2-images.log`. The helper imported both images. The engine digest matched the running deployment.
- PASS — `bash platform/scripts/local-installer.sh reconcile --context default --backend-image loomspan.local/backend@sha256:6bb2d5f5bc9f5a0f8b482b93567824cda2e88f526094e72e9eda70f436dc9d02 --engine-image loomspan.local/execution-engine@sha256:9b15adae01cb5c8a2315c97f1b67718cd50eadaa012b6d4d2e802e5c36996589 </dev/null`. This refresh supersedes the earlier backend receipt in the ticket. No initialization, credential replacement or database changes.
- PASS — `k3s kubectl get deployments -A -o wide | grep loomspan.local`, `k3s kubectl get pods -A -o wide | grep -E "loomspan-cloud-|execution-engine-"`, `k3s kubectl -n loomspan-management get pvc`, `k3s kubectl get volumes.longhorn.io -A -o custom-columns=NAME:.metadata.name,ENCRYPTED:.spec.encrypted,HEALTH:.status.robustness`. Both workloads ready on loomspan-wsl with zero restarts. Data and history remained bound to the same healthy encrypted volumes.
- PASS — Installed Chrome observation at [Documentation](https://cloud.loomspan.localhost/applications/u1-issue-6-roundtrip/documentation). Active Documentation link, Skills selected, unrestricted sample with open object, API Reference including 25 files and 20,971,520 bytes, raw document identical before and after refresh. Version Q2Z7FUBGEYR5IGS6ZBLGY2D3E6 unchanged. No invocation or publication.

## Residual Risks and Optional Developer Checks

- NOT RUN — `LOOMSPAN_TEST_PHASE_FOUR_CHROMIUM=1 go test ./internal/cloudbackend -run TestPostgresPhaseFourSignedInvocationWorkflow` requires a separately configured disposable database and runs publication and invocation. Signed multi-role integration remains unverified here. Caller fixtures, shared authorization and installed Owner checks cover the browser change without mutating the published application.

## Disposition

clean

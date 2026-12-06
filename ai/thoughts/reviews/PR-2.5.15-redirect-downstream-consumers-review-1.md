# PR 2.5.15 Code Review — Cycle 1

## Scope and Repository State

Reviewed the approved Full 5-Step Pipeline ticket, research, implementation plan, and testing plan. Inspected staged, unstaged, and untracked changes in Cloud and the seven downstream checkouts. The five downstream change sets cover Sidecar documentation, the Sidecar test suite skill, Extensions, the Venue demo, and the website. Travel's Framework corpus reference and the Cloud test suite's engine credential guidance remain valid. The Cloud test suite's pending README is outside the commit scope.

Reconstructed the Extensions ticket candidate by exporting `a6de3966e771a27683d9f6d8f4f91ba0006c3844` and applying the thirteen-path patch with SHA-256 `aed7f1cc87c3ddc4b41a79ce5d46eac9e2bc11bad5d9ebaba0c84460cbf526eb`. A second export overlaid tracked modifications, removals, and untracked source files from the live checkout. The resulting 53-file ticket and 52-file combined source trees match the corresponding Step 4 inputs, accounting for Git's line-ending normalization. The actual Extensions index is empty. The additional publication qualification and its dependent pack changes stay outside the patch. The working tree's overlapping harness and publication changes use the current Framework calls and retain the pending credential and generation-capture assertions.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. The review made no implementation changes.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Verification evidence | Result |
| --- | --- | --- | --- |
| Switch active consumers to Cloud Console and preserve their existing runtime guidance | Sidecar setup and upgrades distinguish the installed Console skill version from Sidecar's bundled Framework version. The package, source and skill paths belong to Cloud. Venue compares the Console compatibility marker with the Framework version in its POM before optional inspection. The website links to the Cloud Console guide. | Checked the named Cloud Git paths and materialization anchor. Compared the Sidecar instrumentation and application authentication section byte for byte and confirmed the Venue version in its POM. Checked the preserved Travel and Cloud test suite boundaries. | Implemented |
| Resolve and freeze the Sidecar skill while keeping the other lock entries intact | The Console entry selects the canonical Cloud folder with `copy` mode. Scoped LF checkout attributes keep the Windows checkout bytes stable. | Rehashed the six Cloud `26f8c9e` Git blobs and compared every file with the managed copy and both retained clean Skills CLI replays. The Console digest is `2bd0cf0b077253c60ffe041cd77991585787fe53c2c2249024098aade924d2bb`. All other lock entries match the baseline. | Implemented |
| Run the current Framework example against the native Cloud executable and establish provenance | The recipe pins Framework source. The namespace and local name are supplied separately. The returned result provides native text and the session ID. The test imports the native trace, distinguishes the Cloud product and Framework compatibility markers, and checks the results through successful browser and MCP calls. | Exact Windows handoff and Framework JAR hashes verified. The ticket and combined candidates each ran the native profile with provider and Console confined to loopback. The profiles exercised successful, oversized, failed and mixed mission traces. The CLI printed a session and the expected policy route. | Implemented |
| Preserve independent Extensions work and isolate the local commit | Shared namespace documentation, pending TypeSafe pack changes, and the additional publication qualification remain in the working tree. The ticket patch carries only the sample migration and Console ownership changes. | The patch applied to the clean baseline and passed against the empty real index. Reviewed both suite variants and checked the combined-only qualification in Surefire. | Implemented |
| Carry published candidate checks to PR 2.5.19 | Ticket records the release page, tagged installation guide and canonical skill source, along with the lock and byte comparison follow-up. | Verified underlying local paths and the local lock replay. Tagged downloads and the lock regenerated from the published tag stay with PR 2.5.19. | Implemented for this ticket |

## Active Project Guardrails

The Cloud design lens records no active guardrails. The [Console profiles contract](../future/roadmap.md#console-deployment-profiles) governs standalone loopback binding, browser pairing, and a separate authenticated MCP flow. The consumer uses those existing entry points and imports original trace bytes. The ticket changes no Full Cloud operation or interface availability. The Extensions starter calls use the current public API and the published planner credential remains application-supplied through the explicit variable map.

## Open Questions and Assumptions

None. The Framework checkout currently points at PR 2.5.16's release candidate. This review uses the exact cleaned snapshot `83824c22a4e3ced276299ff2421ba8f8594c6b2d` and the 2.5.14 Windows handoff. The snapshot POM and source tree match the corresponding Cloud lock input revision.

## Verification Results

- PASS — `git -C ../loomspan-extensions apply --cached --check C:/opendev/code/loomspan-cloud/platform/dist/p2515-extensions-index.patch`, `git diff --check`, and `python -B platform/dist/p2515/audit-full.py`. Scope, indexes, exact skill bytes and lock hash, local links, and preserved documentation passed across all affected checkouts.
- PASS — `Get-FileHash -Algorithm SHA256 platform/dist/p2514-handoff/loomspan-console.exe`, `go version -m platform/dist/p2514-handoff/loomspan-console.exe`, and `& $console --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT`. The Windows executable hash is `00e0437dca45adb8edb6ec801a306c1f009929f434a874b261d3490e93fe1c5d`, the canonical Go command is `github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-console`, and the executable reported Cloud version `1.0.0-beta.10-SNAPSHOT`. The copied, installed Framework starter hash is `7d7c6618fadc3083ff9a2de3275a4fc2c7e1e2af780a792634b90a04070dd10f`.
- PASS — `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/pom.xml clean install`. The reconstructed ticket-only source passed 84 pack tests, and the combined source passed 86. For each, the built and installed Decisions pack hashes matched.
- PASS — `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml clean verify -Pconsole "-Dloomspan.console.executable=$console" "-Dloomspan.console.version=$version"`. The independent ticket-only and combined runs passed 20 and 21 consumer tests, respectively, with zero failures or skips. Both contained a passing `ConsoleConsumerTest`. The combined reports also contained the passing `foreignLeavesAndParentUseConsumerKeysWithRetainedPublicationCapture` case.
- PASS — `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml -DskipTests compile exec:java`. The independently reconstructed ticket-only CLI reported a nonempty trace session and the expected returns priority policy.
- PASS — Independently parsed the four retained Step 4 pack and consumer Surefire report sets and both native version-control logs. Missing or incorrect expected product versions failed at the intended version assertions. Compared the files and lock entries produced by the retained clean Skills CLI add and frozen restore with current Git blobs. These existing negative controls and Skills CLI operations were sufficient with the independent source and output checks.

## Residual Risks and Optional Developer Checks

PR 2.5.19 still needs the published native candidate, tagged sources, and regenerated Console skill lock. No optional developer check is required for this local cutover. The exact reviewed patch and original handoff remain available for the local commit-tree comparison.

## Disposition

`clean`. Commit the reviewed local changes using the ticket title. Apply only the reviewed patch to the Extensions index and confirm the unrelated author changes remain unstaged.

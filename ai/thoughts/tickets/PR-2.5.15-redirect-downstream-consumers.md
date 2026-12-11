# PR 2.5.15 — Use Cloud Console from active downstream repositories

## Outcome

Users following Sidecar, extension, demo or website instructions reach the maintained Console and matching skill.

## Requirements

Sidecar's docs/console-setup.md and related upgrade guidance must retain Java instrumentation/authentication details. For Console downloads show where to compare the tested Framework version with Sidecar's bundled Framework; use the installed Console version for separate skill setup. Regenerate the Sidecar test suite’s skills-lock.json and managed copy/hash using the actual skill source.

In Extensions update the support-triage README and executable verification example. Check the venue-demo walkthrough's pinned old README and the website's public Console link. Preserve valid Java fixture references in travel-demo and engine credential references in cloud-test-suite.

Switch local consumers directly and preserve the existing component identities when regenerating lockfiles.

## Acceptance criteria

- [x] Resolve the Sidecar skill in a clean checkout and compare its bytes with Cloud. Run the Extensions support-triage example using the Cloud executable and check its documented build/version provenance.
- [x] Verify each active website, Sidecar and demo reference lands on the intended source, install guide or download. Record final-tag URLs and regenerated lock entries that require the published candidate so PR 2.5.19 can close them.

## Context

Verify the named active entry points: `loomspan-sidecar/docs/console-setup.md`, `loomspan-sidecar-test-suite/skills-lock.json`, `loomspan-extensions/extensions/decisions/examples/support-triage/README.md`, `loomspan-venue-demo/docs/demo-walkthrough.md`, and `loomspan-website/public/index.html`. Resolve the final public link and lock values in PR 2.5.19 if the unsynced checkout cannot verify them yet.

Depends on [PR 2.5.9](PR-2.5.9-package-native-console.md), [PR 2.5.13](PR-2.5.13-resolve-console-skill.md), [PR 2.5.14](PR-2.5.14-retire-framework-console.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** The affected mappings are known but require coordinated edits and independent consumer verification.
- **Reassessment triggers:** Use the full route if verification exposes a required change to a production contract or release mechanism.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Execution notes

The local verification uses Cloud source `26f8c9e` and the [PR 2.5.14 Windows handoff](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.14-retire-framework-console-testing.md). The handoff executable at `platform/dist/p2514-handoff/loomspan-console.exe` reports product and tested Framework version `1.0.0-beta.10-SNAPSHOT`. Its SHA-256 is `00e0437dca45adb8edb6ec801a306c1f009929f434a874b261d3490e93fe1c5d`. Go build metadata identifies `github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-console`. The Extensions Console profile takes an explicit expected product version and checks it through the browser bootstrap and MCP, independently of the Framework compatibility check.

The clean Framework `83824c2` starter and clean Extensions pack built offline. Compiling the example against that starter failed at `TriageApplication.java:56`. The example uses the earlier `SkillTemplate.invoke(localName, input, observer)` API. The current Framework requires namespace and local name separately and returns `SkillInvocationResult`. The interim recipe edit identifies the exact older starter source `cd1c15237cb31770853dfb78a7399f1a4594dbd0` from its existing tested-builds history. Both Framework Git objects declare `1.0.0-beta.10-SNAPSHOT`. With the historical starter, the Decisions suite passed 84 tests and the Console profile passed its 19 ordinary consumer tests.

The first Console run paired over loopback and passed browser bootstrap and MCP initialization before the old assertion expected 13 tools from the 16-tool catalog. The test now requires the five named diagnostic tools used by the example and keeps their metadata and trace checks. The following run reached trace import. A byte-exact `cd1c1523` trace reports the expected `1.0.0-beta.10-SNAPSHOT` compatibility marker and the older `default-decision` identity in `TRACE_STARTED`. Cloud requires `namespace:local-name` in the captured identity and responded with HTTP 422 `INVALID_ARTIFACT` during this historical run.

A clean export of the intervening Framework commit `200c09a3f57298b273f3484c11a4c85ed3866e27` retains the older invocation signature and uses colon-qualified identities. Its pack build passed all 84 tests. The Console profile compiled and ended with 19 errors among 20 tests. It failed during generation preparation because the example still publishes `loomspan.connections.local.api-key-ref`, which the intervening Framework source rejects. Against the historical starter, missing and incorrect Console product-version controls failed at the expected assertions. A direct check using Cloud's trace processor rejected the original support-triage trace as `UNSUPPORTED_VALUE` and accepted the current Framework's unchanged `advisor-retry.ndjson` reference fixture.

The developer approved upgrading the selected profile from Fast-Track to the Full 5-Step Pipeline and migrating support-triage. Restart at research against the preserved current checkouts. Use the current Framework invocation, credential/settings, and trace identity contracts and keep the provider fixture on loopback. Preserve the developer's overlapping `ConsumerHarness.java` and `PublicationConsumerTest.java` edits and stage only ticket work. Replace the interim historical starter instructions with the exact qualified Framework source and rerun the full Extensions Console profile before closing the first acceptance item. PR 2.5.16 may continue in its separate Framework checkout. PR 2.5.19 owns the published-candidate checks below.

The migrated sample invokes a skill by its namespace and local name and reads the native text and trace session ID from `SkillInvocationResult`. Framework resolves the native planner credential through the explicit published `api-key: {$var: planner-key}` value and the supplied credential map. The verified Windows Console accepted the unchanged Framework `83824c22a4e3ced276299ff2421ba8f8594c6b2d` traces, including the canonical `default:decision` identity. The real Console test compared browser and MCP data for four trace cases. The ticket-only run passed 84 pack tests and 20 consumer tests. The combined run passed 86 pack tests and 21 consumer tests, including the independently pending cross-namespace publication and retained invocation qualification. The CLI printed the session, native payload and existing returns priority policy. Exact commands, artifact hashes and negative version controls are in the [testing plan](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.15-redirect-downstream-consumers-testing.md#observed-local-results).

| Repository | Local base | Ticket commit scope |
| --- | --- | --- |
| Cloud | `7a7ad06` | This ticket's research, plans and execution evidence. Local source and skill link checks use `26f8c9e`. |
| Sidecar | `e1d7395` | `docs/console-setup.md`, `docs/setup.md`, `docs/upgrades.md`. |
| Sidecar test suite | `a1e6db3` | `.gitattributes`, `skills-lock.json`, and changed managed files under `.agents/skills/loomspan-console/`. |
| Extensions | `a6de396` | Thirteen paths in the verified HEAD-to-ticket patch at `platform/dist/p2515-extensions-index.patch`, scoped for `git apply --cached` from the Extensions checkout. Use the patch for the two Decisions documents and the example's recipe, POM, application and eight Java test sources. The working tree also contains pending developer edits, including overlapping documentation, the shared harness and the additional publication test. |
| Venue demo | `e854b23` | `docs/demo-walkthrough.md`. Its optional trace instructions require the tested Framework version to match the POM's `0.1.0-SNAPSHOT`. |
| Website | `41597f7` | `public/index.html`. |

Travel's Java fixture reference at `f394c7f` and the Cloud test suite's engine credential guidance at `6f4f192` remain valid. Neither repository is in the commit scope. The Sidecar instrumentation and authentication sections, existing Extensions changes across 16 files, and the Cloud test suite's pending README edits were checked against the starting worktrees.

In a clean Windows archive export of the Sidecar test suite, `skills add ../loomspan-cloud/platform/agent-skills/loomspan-console --skill loomspan-console --agent codex --copy --yes` used the canonical skill from a sibling archive export of Cloud `26f8c9e`. A separate clean export restored the resulting local entry with `skills experimental_install --frozen-lockfile`. The six managed files match Cloud's Git blobs byte for byte after each operation. The computed SHA-256 is `2bd0cf0b077253c60ffe041cd77991585787fe53c2c2249024098aade924d2bb`. The local entry keeps the `loomspan-console` identity and `copy` install mode. Scoped LF checkout attributes preserve the hash on Windows. A field-by-field comparison verified that the other lock identities and values were preserved.

The Sidecar, Venue, and Website links were checked against their intended Cloud Git paths and anchors. PR 2.5.19 verifies the published [release and archives](https://github.com/loomspan/loomspan-cloud/releases/tag/v1.0.0-beta.10), [tagged install and compatibility guide](https://github.com/loomspan/loomspan-cloud/blob/v1.0.0-beta.10/platform/release/README.md), and [tagged canonical skill](https://github.com/loomspan/loomspan-cloud/tree/v1.0.0-beta.10/platform/agent-skills/loomspan-console) once the approved candidate is public. That ticket will download the candidate, check the product and tested Framework version, and regenerate the `loomspan-console` entry and managed copy from the published tag. The unsynced checkout supplies the local lock evidence above.

### Local commit handoff

| Repository | Reviewed local commit |
| --- | --- |
| Sidecar | `e00b5c07e4613682811c62dc031deda51b68d60c` |
| Sidecar test suite | `fef98c101a8c9c583f631157d25d3b09578cd81d` |
| Extensions | `577f55f675dceba4fb429c9631d90548c0805516` |
| Venue demo | `caa36230e1e8d7bc4bcc6997e2dc946be565db13` |
| Website | `575d959e1b322632911c65bcec487fa5714774c7` |

The reviewed Extensions patch reversed cleanly against the committed index. All 16 pre-existing Extensions changes and the separate Cloud test suite README change remain unstaged. Removed the ticket-owned scratch and disposable staging patch after checking the commits. No repository was synced. [Independent review](../reviews/PR-2.5.15-redirect-downstream-consumers-review-1.md)

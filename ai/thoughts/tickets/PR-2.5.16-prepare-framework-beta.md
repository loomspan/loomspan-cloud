# PR 2.5.16 — Prepare and verify the Framework beta.10 release source

## Outcome

The exact Framework starter and producer fixtures used for the first Cloud beta have a releasable local source commit.

## Requirements

This is the initial paired release only. Give PR 2.5.17 the local commit whose root Maven POM declares 1.0.0-beta.10, not the old development version 1.0.0-beta.10-SNAPSHOT. Record exact identity after the developer commits, or have the receiving ticket resolve and verify that commit. A release-source commit may still be absent from the remote when Cloud first materializes it.

The agreed public order is cleaned Framework tag and Maven starter first, then the Cloud tag at its tested commit. Under this ticket prepare and verify the source and tag preconditions locally. Keep repository syncing, public tagging and Maven publication in the later release window.

This ticket runs in loomspan-framework. It prepares the release source from which Cloud will build the pinned engine.

## Acceptance criteria

- [x] Verify producer byte comparisons after the version change, the versioned Framework skills, the Maven coordinate and the public-tag match preflight. Verify Console's old tag publisher has been retired.
- [x] Hand off the local source commit, POM and verified corpora for the candidate lock and identify which hosted fetch/Maven publication results require PR 2.5.19.

## Context

Hand the exact verified commit and `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10` coordinate to PRs 2.5.17 and 2.5.19. Keep the local release-source handoff usable without creating a public tag.

Depends on [PR 2.5.14](PR-2.5.14-retire-framework-console.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs)

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** The established Framework release procedure is bounded; pin provenance and producer results require review.
- **Reassessment triggers:** Use the full route if verification exposes a required change to a production contract or release mechanism.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Execution notes

- Framework started clean at `83824c22a4e3ced276299ff2421ba8f8594c6b2d`. `python -B scripts/loomspan_version.py set 1.0.0-beta.10` updated 94 tracked paths. A byte comparison against the original Git blobs accounted for each change as an exact version replacement or the artifact fixture’s derived 2,551-byte `Content-Length`. The Framework Maven workflow is byte-identical to the baseline. The duplicate Console tree and both legacy Console workflows remain absent. Cloud changes for PR 2.5.15 are outside this ticket.
- The exact Framework working diff matches the independently indexed scratch patch at tree `d3bd3b3e423b98df26292240d140a591175629a0`. Before the local commit, compare the actual staged tree to that value. After the commit, record the exact local commit for PR 2.5.17 and verify its tree before regenerating the Cloud lock. The release coordinate is `ai.loomspan:loomspan-spring-boot-starter:1.0.0-beta.10`.
- The POM SHA-256 is `a9be8129ae44133129d350cb5e40e977511461bc36168f5ccec011c44e50bda7`. The locked path inventory remains 233 entries, with 81 changed digests. The compact, sorted UTF-8 JSON maps from full repository paths to SHA-256 digests identify the 207 Console fixture files by SHA-256 `0b4e46f3c28fea39a913b996fc00431be6507bcbc1f5be74490352036aef1b64` and the 25 variable fixture files by `9e4da4d734f70eaa2afaa4957913f2236b3cdf008b3b7266ec12fdadbea524d7`. PR 2.5.17 owns regenerating the per-file Cloud lock and affected evaluation hashes from the actual release commit.
- The inline Python tag predicate from Framework’s existing Maven workflow exited 0 for synthetic `refs/tags/v1.0.0-beta.10` against the prepared source. It exited 1 for `refs/tags/v1.0.0-beta.11`, `refs/heads/main`, and a snapshot tag against the baseline snapshot source. The planned tag name passed `git check-ref-format` and was unused locally. The preflight did not create a tag. PR 2.5.19 owns hosted confirmation that the Framework tag resolves to the exact release commit, Maven Central publishes its starter, and the hosted Cloud run can fetch that exact pin after sync. [Phase 5 release order](../phases/go-backend-phase-5-console-cutover-and-distribution.md#release-order) · [Public verification](PR-2.5.19-verify-public-beta.md)
- In the exact indexed Framework scratch tree, `python -B scripts/loomspan_version.py check`, `python -B -m unittest discover scripts/tests -v`, and `uv run --offline --frozen --project skills-ref-validation skills-ref validate agent-skills/<skill>` passed. All 20 root Python cases passed, and uv 0.11.7 validated `loomspan`, `loomspan-docs`, and `loomspan-install` against the frozen reference tooling.
- With Java 21.0.2, Maven Wrapper 3.9.11 and the existing pinned JSLT in the isolated Maven cache at `platform/dist/p2512-m2`, `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$maven" clean verify` passed 2,594 tests with zero failures or errors and two existing opt-in `Pr18RecordedHandoffDiagnosticTest` skips. Surefire confirmed all 33 producer comparisons across `ConsoleTraceFixtureCorpusTest` (18), `ConsoleRestFixtureCorpusTest` (2), `ConsoleSseFixtureCorpusTest` (1), `ConsoleArtifactFixtureCorpusTest` (1), and `VariableMarkerFixtureTest` (11), plus eight `LoomspanPublicSurfaceArchitectureTest` cases.
- `./mvnw.cmd --offline --batch-mode --no-transfer-progress "-Dmaven.repo.local=$maven" -Prelease '-DskipTests' '-Dgpg.skip=true' verify` passed. ZIP integrity, representative API class/source/Javadoc entries, and the binary JAR's embedded Maven coordinate passed direct checks. The observed binary, sources and Javadoc JAR SHA-256 values were `540b75a697d963d8d1010fc38e24acc1258f411c5e5e86d2c6db8f0d5b28f226`, `386490e2fb47448bd5ecd96d4f6813b5fd7adbece314f3efe2e385a8e5cc35b5`, and `12a3c43e0ebf99d8fa9835eb31be2b1a1c1f7359edcbef42816488868cd8918d`. No signing files, publication or Git sync were produced. These are local preflight bytes. PR 2.5.17 builds its pinned candidate from the exact Framework release commit.
- Framework release-source commit `a46d1f65a5f4d0f5683fd444845e18db976a7927` has reviewed tree `d3bd3b3e423b98df26292240d140a591175629a0`. PR 2.5.17 can regenerate the lock from that local commit. The ticket-owned verification scratch was removed after matching the committed tree. Shared tool caches remain available. [Independent review](../reviews/PR-2.5.16-prepare-framework-beta-review-1.md)

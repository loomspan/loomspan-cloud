# PR 2.5.16 — Prepare and verify the Framework beta.10 release source

## Outcome

The exact Framework starter and producer fixtures used for the first Cloud beta have a releasable local source commit.

## Requirements

This is the initial paired release only. Give PR 2.5.17 the local commit whose root Maven POM declares 1.0.0-beta.10, not the old development version 1.0.0-beta.10-SNAPSHOT. Record exact identity after the developer commits, or have the receiving ticket resolve and verify that commit. A release-source commit may still be absent from the remote when Cloud first materializes it.

The agreed public order is cleaned Framework tag and Maven starter first, then the Cloud tag at its tested commit. Under this ticket prepare and verify the source and tag preconditions locally. Keep repository syncing, public tagging and Maven publication in the later release window.

This ticket runs in loomspan-framework. It prepares the release source from which Cloud will build the pinned engine.

## Acceptance criteria

- [ ] Verify producer byte comparisons after the version change, the versioned Framework skills, the Maven coordinate and the public-tag match preflight. Verify Console's old tag publisher has been retired.
- [ ] Hand off the local source commit, POM and verified corpora for the candidate lock and identify which hosted fetch/Maven publication results require PR 2.5.19.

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

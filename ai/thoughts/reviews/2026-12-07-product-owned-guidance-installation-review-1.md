# Cloud-owned guidance installation review, cycle 1

## Findings

No actionable Cloud findings. The integrated review corrected Framework
knowledge-set installation wording and requires a fresh review.

## Scope

Reviewed all unstaged and untracked ticket changes against preserved Cloud
`1b71ec5`. No files were staged. Existing published-starter/build-input changes
were baseline behavior. Read Cloud and platform AGENTS guidance, the governing
ticket and plans, then inspected installer instructions, owning setup text,
installer validation, shared manifest validation callers, build preflight,
workflow declarations, host mechanics and fixtures. No Cloud implementation file
was edited during this review.

The new validator reuses existing manifest rules with explicit expected name and
component. Runtime Console validation still uses `loomspan-console` and `console`.
The build preflight validates both skills while native packaging continues to
copy the existing six-file Console bundle. Framework docs are selected and fetched
by the product-owned instruction workflow at installation time.

## Conformance and independent replay

The actual installer accepts one Cloud release and reads its direct starter
dependency in `execution-engine/pom.xml`, respecting literal/local-property
resolution. It preserves product and Framework version independence, resolves
exact tags once, validates the complete source set and exact Framework markers,
and reports source-specific errors before host writes. Product instance access
and another product/version choice are unnecessary for installation.

Independent replay used the candidate instructions and explicit fixture-host
source reads/install calls. Fourteen synthetic cases covered literal/property
success, missing docs, each marker mismatch, unresolved/chained/snapshot versions,
absent/duplicate/profile-only dependencies, missing version and an injected second
install failure. Source validation failures made zero install calls. Cloud 5.1.0
selected Framework 4.5.0 for both successful POM forms. The injected host failure
retained the first product folder and reported actual partial state.

A complete integration used an explicitly synthetic Cloud 5.1.0 source containing
the complete six-file Console bundle and a local POM property selecting published
Framework beta.10. All 35 installed files matched selected source bytes. Cloud
publication evidence is synthetic until an actual Cloud release tag is available.

The reviewer ran `review1-replay.py` and `review1-published.py` by absolute path
from Framework under the shared `guidance-work` directory. Observations were saved
before expected rubrics were read. Ordered source operations, candidate hashes
and installed SHA-256 inventories are in `guidance-work/review1-replay`; complete
captured sources and provenance are in `guidance-work/review1-captured-sources`.
Published Framework beta.10 peels to
`a46d1f65a5f4d0f5683fd444845e18db976a7927`.

## Verification

- PASS `go test -timeout 5m ./internal/agentskills ./internal/buildtool` from `platform`.
- PASS `python -m unittest discover -s tests/guidance_install -v` from `platform`, four tests.
- PASS `uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console`.
- PASS `uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-cloud-install`.
- PASS independent fourteen-case synthetic replay, complete-source integration,
  installed inventory/byte assertions and no-write failure checks.
- PASS `git -c core.safecrlf=false diff --check`.
- NOT RUN full runtime/browser/image/native builds, as their production behavior
  and archive content did not change.

Go validation used existing exact pinned materialized inputs and
`GOCACHE=guidance-work/go-cache`. The default sandbox run was interrupted when its
local Git fixture transport required escalation. The repeated scoped escalated
suite passed. Official validators passed with `UV_CACHE_DIR=guidance-work/uv-cache`
after the per-command sandbox cache failed to persist interpreter metadata.

## Compatibility and residual risks

No REST/MCP/browser runtime capability or protocol contract changed. No sensitivity
classification or diagnostic rewriting was introduced. The internal validator
refactoring preserves existing callers and protected Console packaging tests.
There is no new application-facing API or compatibility shim.

An optional replay of Cloud's first published tag and an observation in the
preferred real host can supplement current evidence. Transfer to the original
checkout, exact diff/byte equivalence checks and local commit remain orchestrator
work after a fresh clean review.

## Disposition

No actionable Cloud findings. The integrated cycle returns `fixes-applied` for
the Framework documentation correction. A fresh review must establish completion.

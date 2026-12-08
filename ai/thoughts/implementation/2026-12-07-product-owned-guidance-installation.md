# Product-owned guidance installation implementation

Implemented the approved Full 5-Step Pipeline plan. Guidance installation stays
host-managed and instruction-driven. Test-only hosts expose explicit immutable
source reads, enumeration, and temporary complete directory installation. The
executing assistant selected sources after reading the candidate instructions and
actual POM/manifests, then compared observations to expected rubrics afterward.

## Replay evidence

The adjacent `2026-12-07-product-owned-guidance-installation-replay.json` records
candidate manifest SHA-256, source reads and file hashes, ordered host calls,
installed file inventories and actual reported outcomes. Installation state and
complete captured sources remain under
`C:/Users/mgiacomi/.codex/visualizations/2026/12/08/01a2546a-03b1-7d03-bd94-26ef13d0776a/guidance-work/implementation-replay-final`.
Expected rubrics were read after reports were written. Every source failure had
zero install calls. No branch, newer release, or guessed Framework docs were read.

Temporary Python orchestration scripts invoked the fixture host API and were
removed after recording evidence. The owning fixture README documents CLI operation
forms for fresh independent replay. The host itself has no version resolver or
expected-answer input.

The 14 reduced synthetic release cases cover literal/property starter versions,
missing docs, all three metadata mismatches, unresolved/chained properties,
snapshots, absent/duplicate/profile-only dependencies, missing version and an
injected second-install failure. Success installed Cloud 5.1.0 guidance and
Framework 4.5.0 docs. The injected failure retained the first product installation
and reported the actual partial state.

A separate synthetic Cloud 5.1.0 release used complete current six-file Console
guidance with the product marker changed to 5.1.0 and a POM pinning Framework
1.0.0-beta.10. The published Framework tag's complete 29-file docs bundle was
installed, giving 35 files whose source and installed bytes matched.
Cloud origin advertises no release tags, so this is synthetic Cloud evidence.
Framework beta.10 provenance is peeled commit
`a46d1f65a5f4d0f5683fd444845e18db976a7927`.

## Verification

- PASS `go test ./internal/agentskills ./internal/buildtool` from `platform`.
- PASS `python -m unittest discover -s tests/guidance_install -v`, four tests.
- PASS official pinned validation via
  `uv run --frozen --project skills-ref-validation skills-ref validate ./agent-skills/loomspan-console`
  and the same command for `./agent-skills/loomspan-cloud-install`.
- Baseline `git cat-file -e HEAD:platform/agent-skills/loomspan-cloud-install/SKILL.md`
  failed as expected because the new installer was absent in the preserved baseline.
- Initial focused suite failed on missing `.framework-inputs` and restricted MSYS
  local Git transport. `go run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework`
  supplied the exact locked 233 files. The final focused suite passed with scoped
  execution escalation for its local transport fixture.
- Full runtime/browser/image builds were unnecessary for scoped distribution validation.

The existing six-file Console archive inventory and runtime guidance remain covered
by their existing package tests. Installer validation joins the build preflight,
CI and release schema declarations. No Framework docs are embedded into Cloud packages.

## Remaining pipeline work

Fresh independent Step 5 must replay the final candidate and establish completion.
The orchestrator will transfer verified downstream changes to the original checkouts,
verify equivalence and create the requested local commits after a clean review.
An optional real-host observation after release can confirm host-specific integration.
Cloud's first published release can be replayed when it exists.

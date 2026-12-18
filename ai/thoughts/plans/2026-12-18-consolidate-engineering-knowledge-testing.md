# Engineering knowledge consolidation testing plan

## Change Summary

Verify the documentation-only change against the implementation plan, current CLI, working roadmap and existing distribution. Collect evidence only in pipeline artifacts.

## Impacted Areas and Risks
| Category | Risk | Planned evidence |
| --- | --- | --- |
| Independence | Hidden dependencies or lost observations | Whole-tree audit and extraction comparison |
| Intent | Exceptions erased or evidence promoted | Six-gate comparison and credentials walkthrough |
| Installation | Missing guard, profile or eligibility | CLI and fixture comparison, source and archive walkthroughs |
| Recovery | Empty pod path mistaken for data loss | Remount walkthrough |

## Existing Coverage and Environment Constraints

Use Ubuntu from repository root, Git, rg, Python 3 and platform/go.mod toolchain with cached dependencies. TestInstallerBundleRunbookLinks in platform/internal/buildtool/installer_bundles_test.go extracts actual payload documents with fixture references, checks bytes and links and exercises missing files and invalid anchors. platform/deploy/k3s/network_preflight_test.go uses local fixtures for failed controls, stale inventory, candidate promotion and maintenance. Neither checks source guide consistency. No live access, credentials, publication or external suite execution.

## Failing Test First
- Name: Permanent guidance independence
- Type: Static regression
- Location: Repository root excluding ai/thoughts/
- Arrange/Act/Assert: Before edits run the focused scan below. Require no individual temporary references after edits.
- Expected pre-fix failure: Roadmap references in docs and three missing handoffs in platform/deploy/k3s/phase1-acceptance/README.md. Workflow path syntax is allowed.

## Tests to Add or Update

Use one-off checks only, without adding a permanent framework.

### 1. Permanent references and local Markdown
- Type and location: Static audit of the working tree, including new files.
- Inputs: Use `git ls-files --cached --others --exclude-standard` and filter out deleted files and ai/thoughts/. Search text including comments, fixtures and prompts for transient paths, dated stems, PR identifiers and prose. Classify hits by meaning. Require `test ! -e ai/thoughts/future/documentation-roadmap.md`.
- Isolation and edges: Use an inline Python check on permanent guidance and inbound references. Resolve relative Markdown targets from each file, including same-page fragments, against that filtered inventory and directory prefixes. Decode URL escapes, ignore code examples and external URLs, check anchors against normalized headings including punctuation and duplicate suffixes. Inspect any ambiguous links in context. No target may rely on ignored or transient files. Run archive check separately.

### 2. Decision and evidence comparison
- Type and location: Static comparison of docs/product-intent.md, ai/security/*.md, docs/development/verification-follow-up.md and platform/AGENTS.md against HEAD.
- Proves: One authoritative treatment for each rule. Compare CLOUD-OUT-1 through CLOUD-OUT-6 individually for unchanged outcomes and open blocking status, topology, evidence and stop conditions. Preserve Cloud requirements and suite ownership across integration checks, release provenance and native proof. Confirm browser deferral, integration key limits, diagnostic fidelity and narrow journal exception.
- Inputs and edges: Start at docs/README.md and the lens for an extension using variables and Vertex. Reach lifecycle silence even for public destinations, implicit SDK authority, invalid JSON/path and host fallback rejection, canaries, actual receiver and listener authorization. Distinguish a transport finding from customer exposure.

### 3. Installation and recovery walkthroughs
- Type and location: Static walkthroughs from docs/README.md and the unpacked runbook against platform/scripts/local-installer.sh, platform/deploy/k3s/{cli,check,network_preflight}.go and installerPayload.
- Source: Trace every surviving example and prompt from fresh host through guard and restart, prepare, optional check, verify-nodes, UID/label, Secrets and initialize. Check sudo argument forwarding, digests, issuer and CA, failed checks, consent, no credential exposure, reconcile and replacement recovery. Require independent public access with local callbacks blocked.
- Bundle: Use only packaged references for both runbooks. Confirm architecture and checksum, profile in actual process, same safety sequence, bundled defaults and interrupted install versus completed bootstrap.
- RWX: From local troubleshooting distinguish healthy host/export from empty root ext4 in a pod. Find conditional 9p and propagation remedies, new boot, same claim/PV identity, real mapper and NFSv4.1 mounts and read-only byte proof. Single-node results cannot close cross-node obligations.
- Isolation: Compare working roadmap before removal with final guidance and transient pending actions. Check old sign-in evidence cannot imply current qualification. Never execute examples.

## Safe Verification Commands
- Focused: `rg --hidden --no-ignore -n -i 'thoughts/|documentation[- ]roadmap|PR-2[.]1[.][23]|PR-2[.]2[.]12' -g '!.git/**' -g '!ai/thoughts/**' -g '!**/node_modules/**' -g '!**/build/**' .` plus filtered inventory above for tracked exclusions.
- Related suite: `go -C platform test ./internal/buildtool -run '^TestInstallerBundleRunbookLinks$' -count=1`
- Full safe suite for this change: `go -C platform test ./internal/buildtool ./deploy/k3s -run '^Test(InstallerBundleRunbookLinks|GuardPreflight|GuardCandidatePromotion|GuardRevisionMaintenance)$' -count=1` and `git diff --check`. No application build needed for prose-only edits.

## Optional Developer Checks
- None. Live qualification remains outstanding.

## Exit Criteria
- [x] AC1 baseline reproduced, no permanent dependencies after edits, roadmap extracted and deleted, unrelated work intact.
- [x] AC2 all six IDs, exceptions and evidence ownership verified.
- [x] AC3 four walkthroughs recorded with reachable sources and proof limits.
- [x] AC4 link and offline checks pass, commands match CLI, live work explicitly unverified.
- [ ] AC5 independent reviewer compares removed and retained material for omissions and unnecessary duplication. No permanent cleanup report.

## Implementation evidence

The baseline focused search found the roadmap and three absent handoffs. The broader inventory also found a PR 13 plan citation in traceanalysis/limits.go. Removed that and related historical labels from comments and evaluation guidance. Compared all changed Go files against HEAD excluding line comments, with identical remaining lines. The final filtered Git inventory covered 1,038 permanent files, 57 Markdown documents and 176 local links with no missing targets or fragments. Only repository and command workflow paths remained. All six requirement bodies matched HEAD byte for byte.

- Extension walkthrough from docs/README.md through extension-security, trust-model, credentials and network-isolation reaches variable-resolved Vertex JSON, rejection of path and ambient identity, canaries, lifecycle silence, actual receivers and listener authority. Diagnostic transport and customer exposure stay distinct. Product intent retains browser deferral, integration-key limits and diagnostic journal exception.
- Source walkthrough from deployment/local via linux-build and back reaches the imported digests, separate guard, explicit sudo profile, issuer and CA. Checked wrapper forwarding and candidate versus labeled inventory against cli.go, check.go and network_preflight.go.
- Bundle walkthrough from runbook-k3s via packaged network example, Supabase, auth SQL and K3s README reaches trusted architecture selection, guard restart, prepare, optional check, verification, UID and label, Secrets, default images and retries. Package link test passed. Guard fixtures exercised failed controls, stale inventory, promotion and revision changes.
- RWX walkthrough from deployment index reaches the 9p and propagation conditions and fresh read-only proof across boot IDs. The original roadmap was CRLF-only relative to HEAD. Host actions remain in future/local-validation.md. Neither single-node evidence nor offline tests demonstrate release qualification. No live checks ran.

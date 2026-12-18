# Consolidate engineering knowledge code review — Cycle 1

## Scope and Repository State

Reviewed the working tree on main against 38994f2, the supplied ticket baseline. The two commits ahead of upstream establish the lens and ticket. No staged changes. Included the deleted roadmap, permanent guidance, Go comments, untracked research, both plans and future/local-validation.md. Excluded the unrelated executable bit on future/data-extension.md. The original roadmap differed from HEAD only in line endings per handoff.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Independence and extraction | Local troubleshooting, Linux build, Supabase runbook, phase-one fixture and pending local validation | Filtered inventory, roadmap comparison and link audit below. Only workflow paths remain. | Implemented |
| 2. Decision ownership | Product intent retains product scope and points to security details. Verification follow-up retains installed, OAuth, variable and native promotion outcomes. | Compared all six requirement bodies with HEAD and matched moved topology, evidence, authorization, stop and release conditions to the previous verification page. | Implemented |
| 3. Four discovery paths | Engineering index, extension security, deployment index, local guide and packaged runbooks | Walkthroughs below | Implemented |
| 4. Examples and distribution | Local wrapper, cli.go, check.go, network_preflight.go and installerPayload | Source link audit, archive test and candidate, failure and maintenance fixtures | Implemented |
| 5. Independent pruning review | Task indexes replace future plans and user instructions. Operational safeguards survive prompt removal. | Compared retired material against retained guidance and pending work. This record is transient. | Implemented |

## Active Project Guardrails

- From docs/README.md, extension review reaches trust and credential rules. Trace variables to effective Vertex service-account JSON, reject missing or invalid inputs, paths and ambient fallback. Check implicit SDK authority with canaries. Require silence until invocation even for public destinations, then inspect actual receivers. A transport gap alone cannot establish customer exposure. Loopback readiness retains authentication, narrow snapshot authority and independence from management.
- The lens still selects by effect. Product intent retains interface parity, browser invocation deferral, REST invocation key limits and the platform journal exception. Cloud owns outcomes, local clients and signed fixtures. The integration suite owns scenarios and receipts. All six gates remain open.
- From local installation, the Linux build returns with imported immutable references. The sudo wrapper forwards arguments and pins local kubectl. Explicit profile flags survive sudo. CLI reads the profile except for Prepare. The local-only origin remains blocked for engine callbacks while independent public connectivity is mandatory.
- From the archive, verify the checksum, host and node architectures, reviewed inventory, guard and K3s restart before Prepare. Check requires RuntimeClass and leaves live observations pending. Verify candidates before UID confirmation and labeling. Provision Secrets and check database grants before initialization. The bundle supplies image defaults. Source mutations need both digests. Retry interrupted bootstrap with identical inputs, reconcile completed bootstrap and reverify replacement nodes before recovery. Fixture assertions check failure before prompt or mutation, credential-free probes and revision enforcement.
- From the deployment index, distinguish the 9p parser failure from healthy host NFS with empty pod ext4. Preserve shared kubelet propagation before K3s and isolate the Docker mount only in its namespace. Verify changed boot, stable claims and PVs, mapper and NFS mounts and fresh read-only bytes. Single-node locking leaves cross-node proof open.
- Retaining local warnings about sudo, authority, secret handling, storage and stop points prevents concrete errors. The removed prompts' project, cost, mailbox, IP, restart and initialization checks survive. Temporary key rotation, certificate renewal and outstanding rehearsals remain tracked separately. No runtime, persistence, resource or distribution changes. No added secret values identified.

## Open Questions and Assumptions

None beyond the roadmap line-ending attribution above.

## Verification Results

- PASS — `git diff --check`
- PASS — `python3 -` with an inline audit using `git ls-files --cached --others --exclude-standard` excluding missing files and ai/thoughts/. Inspected transient path, roadmap, PR and dated stem matches. Resolved 176 local links in 57 Markdown files among 1,038 permanent files, including URL decoding, directory prefixes and normalized heading fragments. Compared changed Go files after stripping line comments and compared the complete CLOUD-OUT-1 through CLOUD-OUT-6 section with HEAD. No differences.
- PASS — `go -C platform test ./internal/buildtool -run ^TestInstallerBundleRunbookLinks$ -count=1` checks real packaged documents and invalid link cases.
- PASS — `go -C platform test ./internal/buildtool ./deploy/k3s -run "^Test(InstallerBundleRunbookLinks|GuardPreflight|GuardCandidatePromotion|GuardRevisionMaintenance)$" -count=1`

## Residual Risks and Optional Developer Checks

No live operations authorized or attempted. Protected installation on WSL2 and native Ubuntu, authenticated use, redeployment, cross-node storage and release qualification still require designated environments. The historical sign-in observation predates mandatory protection.

## Disposition

clean

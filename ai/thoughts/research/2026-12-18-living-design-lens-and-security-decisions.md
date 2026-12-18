---
date: 2026-12-18
repository: loomspan-cloud
branch: main
commit: ad6619c87cf8fd6f864991ac1ee3ab6dcb2ea691
ticket: ai/thoughts/tickets/2026-12-18-living-design-lens-and-security-decisions.md
tags: [design-lens, security, verification, workflow]
---

# Living design lens and Cloud security decisions research

## Research Question

What survives cleanup, what intent explains the observed enforcement, and where does the workflow carry that information?

## Summary

The checkout retains product rules, deployment procedures and local checks. Cleanup removed the rationale and six detailed release obligations. The lens declares itself inactive. Two links point into the deleted material. The historical final review still distinguishes implementation from live evidence for every gate.

## Repository State

2026-12-18T11:41:20-08:00. At entry the new ticket was untracked and the only tracked difference was the unrelated mode change 100644 to 100755 on `ai/thoughts/future/data-extension.md`. That file also has a ticket-relevant broken reference at line 88. Its original contents at lines 89–91 separate extension development from proving isolation before exposure.

## Current Behavior and Data Flow

- `AGENTS.md:3–9` routes consequential choices to product intent, preserves ordinary autonomy and escalates conflicting requirements. Before the move to `ai/design-lens.md`, the original lens (lines 3–33) contained inclusion tests, illustrative AI topics and a sample entry. It had no security index. `docs/product-intent.md:17–29,41` owns deployment, vetting, public and private access, authenticated readiness, one backend and engine, recovery and tenant Vertex requirements. Lines 7–11 distinguish Full Cloud and standalone Console.
- In `ai/commands/`, `write_ticket.md:18,42–61` separates requirements from suggestions and estimates risk. `0_run_pipeline.md:102–105,152–159` routes both shorter profiles directly to implementation. `1_research_codebase.md:35–63` separates evidence and history. These three commands have no explicit lens reference.
- `2_create_plan.md:12,38,85–87` records guardrails, `3_testing_plan.md:12` inherits them, `4_implement_plan.md:14–16,29–46` also assesses them directly without plans, and `5_code_review.md:12,188–189` records conformance. Direct execution has no reviewer. `shared/automation-protocol.md:104–121` carries decisions through artifacts or ticket Execution notes and separates review audit records. These temporary records disappear on cleanup.

## Affected Areas

| Area | Current behavior and evidence |
| --- | --- |
| Cluster and host trust | `docs/runbook-k3s.md:37–43,82–84` assigns trusted operators control of labels, admission, routes, IPv4 aliases, DNS and upstream translations. The pod sees pre-translation addresses. Even globally numbered infrastructure can be private. The narrow shared-address exception depends on proof of exclusive public ingress on TCP 443. |
| Transport | `platform/internal/engineguard/rules.go:8–28` rejects non-IPv4, admits established replies and loopback TCP 8443, drops local destinations and direct TCP/UDP 2049, permits designated DNS and optional ingress, then applies exclusions before general TCP/UDP. This alone cannot attest to the final receiver. |
| Launch | `platform/deploy/k3s/manifests/engine.yaml:18–33` selects the guarded runtime, verified scheduling label and launcher. `execution-engine/src/main/docker/guard-launch.sh:3–8` exits before Java on missing or stale marker. The marker records startup only. Running sandboxes keep their rules across file changes. |
| Installation | Under `platform/deploy/k3s/`, `initialize.go:36`, `reconcile.go:82` and `recover.go:82` share `initialize.go:375–433`. It checks policy, secrets, certificate admission, independent public hostname, network probes and engine dry-run admission before bootstrap. It omits replica ownership and `deploy.go:304–306` rejects fixed placement. Controls must be reachable for denial to mean anything. |
| Authority | In `execution-engine/src/main/java/ai/loomspan/cloud/engine/`, `EngineClientIdentityConfiguration.java:37,181` scopes the readiness client. `TenantVertexPolicy.java:29–30,71–81,137–172` bars file/URI selection and checks effective service-account JSON. Network reachability does not authorize use of the process's secrets. |
| Evidence ownership | `docs/development/verification-follow-up.md:18,32–36` names the companion suite for live companion tests and links all six open outbound gates to a deleted testing plan. The new ticket explicitly assigns integration scenarios, procedures and run evidence to the suite. No sibling checkout was used. |

## Existing Tests and Fixtures

`platform/internal/engineguard/guard_test.go:15,62,94` checks rules, inventory and setup. `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java:98` exercises deferred I/O for a fixture. The prior plan identifies OpenAI coverage, leaving other provider canaries open. Local fixtures cannot establish live routing, host enforcement, admission, actual mounts or all SDK defaults. Research used repository reads only. No live operations or qualification ran.

## Historical Context

Commit `82ac7d0653a075da917c0b927920171abf8e7ce5` immediately precedes cleanup. The following references are under `ai/thoughts/` with stem `2026-12-16-outbound-network-protections`.

- `tickets/<stem>.md:13–76,78–124` settles customer causation through vetted code, pre-invocation silence including SDK and pool behavior, universal protected installation and no restricted fallback. Local client-only names remain valid. The trusted host assumption excludes loss of installed live rules, monitoring and automatic repair. Supported changes still preserve protection or stop work. Lines 126–167 explain why per-client checks, dedicated exit addresses, gateway and cluster replacements do not independently establish local isolation.
- `research/<stem>.md:879–910` records receiver-confirmed customer work succeeding on the first admitted invocation with policy objects present and controller absent, and with delayed protection. Ordinary restart successes established no safe delay. `tickets/<stem>.md:175–220` separates diagnostic packets from this result. Unready publication and restore could construct a client. Management downtime broke backend-driven readiness and in-process ping missed connector/TLS failures. Node rules missed self or affected unrelated shared workloads. A Ready node and even a matching marker could lack external routing.
- `research/<stem>.md:1242–1255` describes pre-implementation gaps. `plans/<stem>.md:115–121` records the later independent network revision, promotion checks and limited provider coverage. `reviews/<stem>-review-1.md:9–35` corrected admission ordering, scale conflicts and false independent probes through shared ingress. Cycle 2 lines 9–19 corrected scheduling bypass. Cycle 3 lines 9–28 found no remaining actionable issues and still recorded six open live gates.
- `tickets/<stem>.md:287–361` defines release obligations. `plans/<stem>-testing.md:69–99` separates minimum installer checks, offline results and required designated evidence. The distinctions include controlled private TCP/UDP denial versus login failure, real external non-web TCP and non-DNS UDP, platform traffic and callback authorization parity including missing and insufficient credentials, actual translated receivers and per-extension credentials, fail-closed launch and first restored invocation despite controller outage, and protected maintenance, rollback and replacement-cluster recovery. Single-node evidence cannot prove cross-node behavior. Both Linux architectures, IPv6-enabled hosts on IPv4 clusters, controls, receiver observations and unresolved gaps matter. No later implementation commit intervenes.

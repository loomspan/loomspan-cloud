---
date: 2026-12-18
repository: loomspan-cloud
branch: main
commit: 38994f2178469a8c0b32cd741f2165045a146348
ticket: ai/thoughts/tickets/2026-12-18-consolidate-engineering-knowledge.md
tags: [engineering, documentation, k3s, verification]
---

# Engineering knowledge research

## Research Question

Where do durable decisions, procedures and evidence boundaries live, and which paths depend on temporary material or differ from the current installer?

## Repository State

At 2026-12-18T14:48:34-08:00 main was two ahead of origin/main. The roadmap working copy was read in full and differs only by line endings. The unrelated ai/thoughts/future/data-extension.md has a pre-existing 100644 to 100755 change. No live operations or external checks were performed.

## Summary

AGENTS.md:3–13 and ai/design-lens.md:3–29 route consequential decisions by effect. docs/README.md:3–32 routes by activity but mixes skill usage and planned work with engineering references. docs/deployment/README.md:7–17 and docs/development/README.md:5–22 depend on prompt anchors and describe a historical startup without its security baseline. The packaged procedure and source installer already distinguish candidate verification from admission to service.

## Key Components

- docs/product-intent.md:5–29 owns interface parity and exceptions, standalone access, deployment and recovery promises. Lines 31–81 distinguish roles, credential boundaries, generation and unknown outcomes, deletion drain, trace fidelity and intentionally soft or concurrent limits. The journal exception points to platform/AGENTS.md. Lines 83–85 discuss old plans.
- Product lines 19–23 and 41 overlap ai/security/trust-model.md:3–7 and credentials.md:3–11. Security adds the trusted-operator assumption, diagnostic versus customer-driven exposure, implicit SDK authority even without disclosure, effective application Vertex JSON after substitution, rejection of paths and fallback, and the independent authenticated snapshot rationale. extension-security.md:3–7 requires zero attempts even to public targets before invocation, separately from enforcement.
- ai/security/network-isolation.md:5–21 describes actual receivers versus original addresses, narrow shared ingress, IPv4 only, controller timing failures and startup-only attestation. Lines 23–51 define CLOUD-OUT-1 through CLOUD-OUT-6 and link back to docs/development/verification-follow-up.md:30–36 for open blocking status, suite ownership, topology, safety and evidence boundaries.
- Follow-up lines 5–28 also cover installed recovery and old writers, retained runs, ingress, permissions and OAuth, fixture parity and variable isolation across Restart and replacement. Lines 38–49 distinguish actual promotion, public artifacts and native execution from local builds. platform/README.md:176,265 links to that specific section. Cloud owns outcomes, signed fixtures and local clients. The ticket assigns integration procedures and evidence to loomspan-cloud-test-suite.

## Current Behavior and Data Flow

1. platform/scripts/build-cloud.sh:8 builds the installer. platform/scripts/local-installer.sh:4–11 pins kubeconfig and kubectl and forwards arguments. It supplies neither guard nor profile. The architecture-specific guard and checksum are packaged separately from workload images (platform/internal/buildtool/installer_bundles.go:268–275,311–320).
2. docs/runbook-k3s.md:35–52 describes quarantined node preparation, trusted matching bundle, reviewed per-installation route and translation union, candidate UIDs, independent HTTPS probe, private and NFS controls, digest-pinned backend probe image, runtime restart and revision checks. A local-only origin cannot receive engine callbacks. Public connectivity remains mandatory.
3. platform/deploy/k3s/cli.go:79,93–177 reads --network-profile defaulting to LOOMSPAN_NETWORK_PROFILE for every operation except prepare. docs/development/linux-build.md:53–65 and docs/deployment/local.md:98–140 invoke sudo without supplying the path. An export in the caller does not establish the elevated process environment. Source Initialize, Reconcile and Recover also require both image references.
4. docs/runbook-k3s.md:54–78 runs prepare (namespaces and RuntimeClass), optional check, verify-nodes, UID confirmation and administrator labeling. platform/deploy/k3s/README.md:98–113 shows check first and acknowledges missing RuntimeClass. check.go:26–57 returns nonzero for absent runtime or failed inventory even though the informational live checks always print unverified. The read-only check cannot prove isolation.
5. network_preflight.go:77–99,167–215 in that directory distinguishes unlabeled candidates from eligible nodes, runs actual control and guarded pods in separate namespaces, then repeats inventory. cli.go:166–174 prints the exact label on success. initialize.go:417 uses full eligibility. docs/runbook-k3s.md:80–115 covers maintenance, stopping incompatible updates and replacement recovery. platform/deploy/k3s/README.md:127–144 distinguishes interrupted initialization from completed bootstrap reconciliation.
6. Local prompts at docs/deployment/local.md:16–55,110–116 also govern restart consent, target and cost confirmation, account versus project tool verification, mailbox and public registration, disposable resource scope, private input and stop points. docs/runbook-supabase.md:48–71,103–150 covers email, Auth and database checks. platform/deploy/k3s/README.md:93 warns Longhorn Pod specs can expose passphrases even without Secret dumps.

## Dependencies and Operational Constraints

Tracked searches for thoughts, dated filenames and PR identifiers found roadmap references in docs/README.md:32, deployment/README.md:17, deployment/local.md:5,16,171 and development/{README.md:22,verification-follow-up.md:7} under docs. The preparation prompt also names it in prose at line 24. platform/deploy/k3s/phase1-acceptance/README.md:74,136–137 cites three already absent handoffs. Lines 62–73 and 120–139 describe the isolated fixture versus installed checks. The other thoughts paths in AGENTS.md and ai/commands describe workflow directories.

platform/internal/buildtool/installer_bundles.go:234–260 includes both docs runbooks, K3s README, examples, auth SQL, manifests and license. Other engineering pages are absent in the archive. .gitattributes:2–3 forces LF for both runbooks.

## Historical Context

bc4fa32 precedes 82ac7d0 (mandatory isolation) and 2d364ec (decision lens). Working roadmap observations apply to one machine.

- Lines 48–67 distinguish kernel iSCSI support from installed tools, physical backing space from virtual headroom, and a Docker Desktop 9p seven-field mount record from ordinary kubelet failure. The service override hid that mount only inside K3s and depended on the service command.
- Lines 69–83 show a healthy encrypted export and host NFS mount while the pod saw empty root ext4 after shutdown. The demonstrated correction self-bound /var/lib/kubelet if needed and recursively shared it before K3s, preserved propagation with unshare --mount --propagation unchanged and made the Docker mount private before local unmount. A changed boot ID, same claim UIDs and PVs, fresh read-only byte comparison and actual mapper ext4 and TCP NFSv4.1 mounts confirmed recovery. Same-node rename and lock contention/release did not test cross-node behavior.
- Lines 79–111 distinguish Traefik upgrade, loopback forwarding to a changeable Service IP, explicit certificate trust versus default trust, residual sequence grants, missing IPv6 routing and pooler CA verification. Machine-specific outstanding items include certificate renewal before 2027-06-10 04:33 UTC and temporary SMTP key rotation and retest.
- Lines 115–173 report December 13 source build and trusted sign-in page only through unauthenticated discovery and rejection. Authenticated use, publication before application Restart, redeployment, persistence, reset, resource measurement, fresh protected installation and native Ubuntu remain unproven by that record.

## Existing Tests and Fixtures

platform/internal/buildtool/installer_bundles_test.go:227–286 extracts the real documentation payload and checks Markdown references, missing and unexpected files and invalid paths. platform/deploy/k3s/network_preflight_test.go:15,64,109,158,188 exercises offline guard behavior including maintenance and promotion. Neither establishes installed qualification or checks consistency across source prompts. platform/deploy/k3s/README.md:392–804 contains designated live procedures requiring operator authority and real infrastructure.

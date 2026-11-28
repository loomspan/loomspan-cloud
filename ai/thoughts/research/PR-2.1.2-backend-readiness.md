---
date: 2026-11-28
repository: loomspan-cloud
branch: main
commit: 502af6f4511b87940bc6c3f9860b99c1a14c1476
ticket: ai/thoughts/tickets/PR-2.1.2-backend-readiness.md
tags: [full-cloud, k3s, longhorn, postgres, readiness, configuration]
---

# Full Cloud backend readiness research

## Research Question

Which parts of deployable Full Cloud startup exist at the PR 2.1.1 checkpoint, and what evidence is available for mounted configuration, Postgres, ingress, durable storage, and the engine-observation handoff?

## Summary

The Full Cloud command composes its four in-process components and waits for cancellation. It has no HTTP listener, deployed readiness endpoint, mounted configuration reader, Postgres driver, or migration runner. The current Cloud tree has an execution-engine image but no Full Cloud installer or K3s ingress/storage manifests. The archived PR 1 RBAC and rollout examples show the required role scoping and deployment strategy. Its pack and database setup served a different contract.

## Repository State

At 02:29 Pacific on November 28, 2026, the Cloud working tree was clean on `main`. HEAD is the local PR 2.1.1 checkpoint, `502af6f4511b87940bc6c3f9860b99c1a14c1476`. The sibling test-suite files and the Cloud tree at `75358f8` were inspected as historical source only. Research was limited to local reads, focused local tests, and this artifact.

## Current Behavior and Data Flow

1. `cmd/loomspan-cloud/main.go:15–33` prints the linked version for `--version`, rejects other arguments, and gives `run` a SIGINT/SIGTERM context. `run` creates a `cloudbackend.Backend`, then blocks on cancellation. There is no bind or health path.
2. `internal/cloudbackend/backend.go:19–47` creates an empty `http.ServeMux` and shares one Console proxy among the Cloud API, placement controller, and invocation router. The proxy creates the moved `applicationclient.Client` using the linked exact compatibility version and caller-supplied transport policy. The current transport accepts trusted roots, with no Cloud client certificate or pod DNS override in `internal/applicationclient/client.go:66–77`. PR 2.1.3 owns authenticated discovery and transport use.
3. `internal/config/config.go:15–38` and `internal/config/decode.go:13–65` describe the standalone YAML format and parser. It has `version`, `listener`, `trace-workspace`, and optional `target` sections and validates them as one document. There is no Full Cloud `startup` or `reloadable` section, mounted password, or per-application quota state there. `internal/webhost/host.go:75–77` gives that standalone listener a 30-second global write timeout. The Full Cloud job does not use that listener. The standalone browser activity writer flushes the response repeatedly (`internal/browserapi/activity.go:108–171`), and the shared client already has separate treatment for streamed and bounded responses.
4. `internal/skillidentity/identity.go:9–18` implements exact portable component syntax and rejects the reserved substrings `anthropic` and `claude`. The helper allows 64 bytes and general portable namespace names. The Cloud application contract adds the `u{numericUserId}-{appSlug}` shape and the 61-character ASCII limit. An override uses the namespace string itself as its key and is independent of whether a database row exists. [Go configuration and application creation](../future/go-backend-roadmap.md#go-backend-configuration) · [Portable naming](../future/publication-package-format.md#namespace-and-skill-names)

Go paths in this section are relative to `loomspan-console/`.

## Key Components

- `loomspan-console/go.mod:1–12` names the Cloud-owned module and pins Go 1.26.5. It already depends on `go.yaml.in/yaml/v4`; native Postgres and Goose are absent from the current module.
- `loomspan-console/internal/buildtool/main.go:53–79` derives the linked release from verified Framework inputs and builds the distinct Cloud executable. The linker invocation is in `loomspan-console/internal/buildtool/runner.go:61–79`. The previous handoff records the pinned input materialization, exact release compatibility, and native commands. [PR 2.1.1 implementation handoff](../implementation/PR-2.1.1-console-home.md)
- Historical `loomspan-cloud-test-suite/deploy/k3s/rbac.yaml:1–29` places the ServiceAccount in the management namespace and binds it to an engine-namespace Role whose only verbs are `list` and `watch` on core `pods`. `execution-engine.yaml:10–16` pairs the archived engine selector with identical pod-template labels. The designated environment is an operator input for this ticket.
- Historical `loomspan-cloud-test-suite/deploy/k3s/management-backend.yaml:6–50` has one `Recreate` replica and a read-only management TLS Secret mount. The Deployment reads `database-url` from a Secret into its environment and uses a read-only pack PVC. `deploy/k3s/README.md:23` applies two SQL migrations out of process and describes transaction pooling. At Cloud commit `75358f8`, `management-backend/internal/publication/postgres.go:23–37` parses a complete database URL and opens pgx with the execution mode chosen for that old setup.

## Affected Areas

| Area | Current evidence and governing behavior |
| --- | --- |
| Readiness and lifecycle | The checkout has cancellation and composition only. Startup must retry invalid config and unavailable Postgres, become ready after Goose succeeds or finds nothing pending, and stay unready on migration failure. An unreachable issuer, an empty engine, and absence of applications do not enter the readiness calculation. Backend readiness and the prerequisite Secret for pod scheduling are separate. [Go configuration](../future/go-backend-roadmap.md#go-backend-configuration) |
| Config and reload | The sole operator-edited YAML lives on durable storage and mounts read-only in Go. Postgres connection fields are in YAML, with a separate Secret file for the password. After readiness the startup settings stay active until restart. Valid reloadable edits apply as a unit; invalid installation-wide reloads retain the prior snapshot. A malformed override skips that entire application while valid entries and global defaults remain usable. The 60-second subscription check and each 100,000,000-byte default are independent, and zero is an actual override. No namespace lookup or issuer request belongs to validation. [Go configuration](../future/go-backend-roadmap.md#go-backend-configuration) |
| Public transport | The current Cloud mux exposes none of the business routes. Phase 1 uses POST `/api/cloud/v1/applications/{applicationId}/publish`, `/invoke`, and `/staging` under the same application path. Publish and Invoke require 210 and 90 seconds respectively at ingress and Go. The ingress must forward 20,971,520- and 20,971,521-byte Invoke bodies so the Go handler owns the documented rejection. For Stage the 1,000,000-byte limit measures the original ZIP. The public ingress has one HTTPS hostname and Java remains internal. [Phase 1 REST contract](../future/phase-1-rest-api.md) · [K3s ingress](../future/roadmap.md#starting-point-for-placement-and-routing) |
| Persistent storage | No current manifest proves Longhorn compatibility. The contract calls for one physical encrypted RWX backing volume, separate workload-visible directories, and the identical trace backing directory in both namespaces. Claims are namespaced, so the historical management-only claim gives no evidence of sharing. Go needs writable packs and traces and read-only config. The engine sees only traces. Operator recovery material stays outside workload mounts. Reruns preserve existing Secret, storage identity and data or stop explicitly on an incompatible or missing prerequisite. [Shared storage](../future/roadmap.md#durable-execution-traces) |
| Follow-on integration | PR 2.1.3 consumes the service account identity, exact selector, TLS cert/key/CA paths and engine trace mount. It issues the required management TLS Secret and tests writing through the engine and reading through Go. PR 2.1.4 consumes the issuer setting and runtime database and owns the first business schema. PR 2.1.5 consumes the writable pack root, PR 2.1.6 exercises a Publish lasting past 90 seconds, and PR 2.1.7 owns live Invoke. Quota consumers are later work. [Phase 1 boundaries](../phases/go-backend-phase-1-first-application.md) · [PR 2.1.3](../tickets/PR-2.1.3-engine-observation.md) |

## Existing Tests and Fixtures

- `loomspan-console/cmd/loomspan-cloud/main_test.go:9` checks that cancellation returns. `internal/cloudbackend/backend_test.go:13` checks proxy sharing and confirms the empty Cloud mux excludes standalone routes. Neither exercises listener startup or backend readiness.
- `loomspan-console/internal/config/config_test.go:17–119` exercises canonical defaults, duplicate or unknown keys, multiple documents, overflow, durations and CA configuration for the standalone schema. `internal/skillidentity/identity_test.go:14` covers portable grammar and lengths, without Cloud owner-prefix or 61-character checks.
- `loomspan-console/internal/applicationclient/client_test.go:190` checks custom trust roots with a local test server. `internal/applicationclient/activity_test.go:142–199` exercises activity streaming and cancellation, and `internal/applicationclient/artifact_test.go:180` verifies a streamed body can outlive a bounded JSON request. These checks give adjacent transport evidence only.
- Baseline `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/config ./internal/skillidentity` passed locally with the cached pinned Go 1.26.5 executable and module network access disabled. Initially, invoking the system Go launcher with its checksum database disabled could not verify the auto-selected toolchain. Calling the cached pinned executable directly allowed the same package checks to run.
- The current tree has no encrypted-volume, readiness recovery, reload-loop, Goose, or ingress-budget checks. None of the archived PR 1 K3s observations or migrations is evidence for this checkout.

## Dependencies and Operational Constraints

Go, kubectl, and a Docker client were discoverable locally. No native `psql` or `pg_ctl` was found on PATH. This establishes tool presence only. No context, ingress hostname or class, authorized database target, credential references, or node inventory was supplied. There was no cluster query, database access, or test deployment during research. The archived cluster identifier is historical.

The configuration parser, local issuer validation, lifecycle/reload behavior, and request classification can be exercised independently of K3s. Actual Goose lock and recovery semantics require a real, disposable native PostgreSQL target. Ingress timeout/body behavior, encryption, unattended rerun identity and retention, replacement-pod persistence, same-directory rename, and cross-node locking require the deployed substrate. Two pods on the same node cannot establish the required cross-node result. A renderer, stub, or local file test cannot supply those observations.

The ticket explicitly keeps the management client TLS Secret required. If its absence prevents deployment or readiness checks, the implementation handoff records the command, observed failure, reason, and PR 2.1.3 as the recipient, with a link from its Pipeline notes. PR 2.1.3 expressly accepts the blocked readiness and deployment checks after cert-manager issues the Secret. Missing designation or database access also prevents environment execution, including storage checks that do not depend on the TLS mount. Those remain unverified. The phase still requires real volume and cross-node evidence. The kickoff provided no operator credential material or authorization for any named environment.

## Historical Context

PR 1 observed and invoked a single engine using K3s RBAC, a full connection URL, separately applied publication/invocation SQL, and pre-seeded global pack lookup. The Phase 1 roadmap retains the identity, discovery, and exact ZIP-byte integrity concepts. Current pack ownership and quota references are application-scoped, while schema objects belong to their owning feature tickets. PR 2.1.1 relocated the Console client and created the shared Full Cloud composition that PR 2.1.2 starts.

## Open Questions

- Which ingress controller/version and TLS termination prerequisites does the designated K3s installation use? Repository requirements specify the observable method/path budgets and one public hostname, but the current checkout and historical manifests establish no controller-specific implementation.
- Which Longhorn version and supported cross-namespace exposure can present one existing encrypted backing volume while constraining the engine mount to traces? Verify support for the concrete installer assets and cluster rather than inferring it from RWX labels or separate claim names.
- When Postgres configuration first validates and the database stays unreachable, does an operator edit to those startup settings affect that same still-unready process? The contract requires rereading invalid configuration, reconnecting to an offline database, and applying startup edits on restart after readiness. It does not explicitly describe an edit after successful validation during the initial DB wait. Also unspecified is whether a failed migration is retried automatically or requires operator remediation and restart.
- The contract requires `u{numericUserId}` and database-generated IDs, but does not explicitly settle acceptance of noncanonical numeric spellings in an override that can never match a namespace generated by the later application service. The source's portable validator alone cannot settle the Cloud-specific form.

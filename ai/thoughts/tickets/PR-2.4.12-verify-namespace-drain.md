# Establish when a deleting namespace can no longer write

## Outcome

The Go deletion worker can distinguish a safe cleanup signal from a stale or incomplete observation. Framework owns the drain observation and Go consumes it.

## Requirements

- Verify the Framework build actually used by Cloud emits boolean `priorGenerationsDrained` on the authenticated Console snapshot’s active namespace entry. Identify the producer actually loaded by the [engine dependency](../../../execution-engine/pom.xml) and its build/test evidence. The [Console fixture pin](../../../platform/framework-inputs.lock) alone proves neither the engine artifact nor its drain semantics. If missing or incomplete, supply the producer change through the owning Framework build/dependency and verify it before declaring the dependency satisfied. Do not substitute a Go-side active-executions heuristic or claim fixture-only evidence validates the producer.
- True covers every earlier generation of that namespace on that JVM, including work admitted before execution registration, child work, and final trace write/rename/removal. Once true for the current generation, earlier work cannot resume writing. Another namespace’s activity is independent. Keep the current compatibility version.
- Use the watched pod UID and authenticated snapshot’s JVM instanceId. A new instanceId may belong to the same pod. A replacement may reuse its predecessor’s name/address. Go accepts one fresh matching observation for the JVM, namespace and empty-pack publication/generation of this deletion. A disconnected cached snapshot, missing signal, false, wrong identity or replacement discovery alone is insufficient. On reconnect to the same JVM obtain a fresh snapshot. Alternatively Kubernetes may confirm the old writing process exited during a same-pod JVM restart or pod replacement. A terminating pod, elapsed time, empty executions or a Console disconnect alone gives no clearance.

## Acceptance criteria

- [ ] Against the consumed Framework build, pause a call after admission but before registration. Advance two generations, ending on the deletion empty pack. Hold through final trace IO, keep a second namespace active, and show precisely when the first namespace becomes drained.
- [ ] Go fixtures reject stale/mismatched observations and accept a fresh matching true after reconnect. Prove both distinct Kubernetes-confirmed process exits can clear the gate, while unconfirmed termination cannot. Deliver evidence distinguishing tested Go consumption from verified Framework production.

## Context

[Namespace drain API](../future/execution-engine-api.md#namespace-drain-observation) · [Pod and JVM identity](../future/execution-engine-api.md#pod-and-jvm-identity) · [Framework acceptance](../future/java-execution-engine-roadmap.md#verifying-namespace-drain) · [Existing observation path](PR-2.1.3-engine-observation.md). PR 2.4.13 consumes this evidence; the engine adapter and Framework source have separate owners.

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** A producer/consumer protocol determines whether old work can still write after deletion.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.

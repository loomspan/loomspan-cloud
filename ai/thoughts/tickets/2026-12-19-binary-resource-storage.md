# Configure temporary binary resources for Cloud execution engines

## Outcome

Give each Cloud engine replica local scratch space for binary resources and
ship finite capacity defaults. Operators can choose different limits or manage
capacity outside Loomspan. Missing overrides or unlimited settings must never
block startup, readiness, publication or invocation.

## Dependency

Implement after the Framework work in
`loomspan-framework/ai/thoughts/future/binary-resources.md` is available to
the execution engine. This is a follow-up deployment task. Framework defaults
to the JVM temporary directory under `loomspan-vfs` and leaves all four
limits unlimited. Framework cleans up its own sessions. Cloud owns recovery
of abandoned files on its deployment volumes.

## Requirements

Supply these defaults through Cloud's engine deployment configuration.
Keep each setting independently overridable by the operator.

```yaml
loomspan:
  resources:
    directory: /var/loomspan/resources
    max-resource-size: 100MB
    max-session-size: 200MB
    max-engine-size: 5GB
    max-resources-per-session: 100
```

- Omission of a Cloud override leaves the corresponding Framework default
  available. Zero explicitly means unlimited for that limit. At most issue
  an advisory startup warning for missing overrides or unlimited limits.
  Do not restore a finite limit over an operator's explicit zero. Keep
  ordinary handling of malformed configuration, failed I/O and exceeded
  finite limits.
- In `platform/deploy/k3s/manifests/engine.yaml`, mount a dedicated disk-backed
  Kubernetes `emptyDir` at the configured resource path. Preserve the
  read-only root filesystem, existing /tmp mount and persistent trace storage.
  Each replica uses the same path and its own volume. The engine budget is
  per replica and does not reserve node disk. Document sizing for concurrent
  replicas, other ephemeral usage and filesystem overhead.
- A container restart within a pod can leave abandoned files on its volume.
  Clean up abandoned session directories before new work starts on the
  dedicated volume, including on container restart. A pod initialization
  step alone misses container restarts. Pod removal releases the volume.
- Restrict cleanup to the known, isolated resource location. If the override
  is absent or points to storage whose isolation is unknown, skip destructive
  cleanup and report the condition. Never sweep a shared JVM temporary root,
  unrelated files, trace storage or another replica's volume. Report recovery
  failures to operators.
- Evaluate periodic recovery only if startup recovery and normal Framework
  cleanup leave a demonstrated gap. Any live sweep must reliably exclude
  active sessions and work still closing. File age alone cannot establish
  ownership. Keep deployment logic out of Framework and extensions.

## Verification

- Verify the rendered deployment and effective engine settings, including
  individual overrides, explicit zero and absent Cloud settings. Prove that
  missing or unlimited values alone do not prevent execution.
- Run concurrent sessions in two replicas using identical paths. Exercise
  each finite limit, capacity recovery and isolation during cleanup.
- Exercise normal completion, a container crash and restart in the same pod,
  and pod replacement. Verify abandoned data is reclaimed on the dedicated
  volume while unrelated files, live sessions and persistent traces survive.
- Document the settings, warning behavior, recovery boundaries and operator
  responsibility for physical capacity in the Cloud deployment runbook.

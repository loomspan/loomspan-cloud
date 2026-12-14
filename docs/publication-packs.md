# Prepare a publication pack

A publication ZIP contains the companion instructions, Framework skills, and portable execution configuration for one application. Create the destination application first and use its assigned namespace for the archive's top-level directory. No manifest or version file is required inside the ZIP.

## Arrange the files

```text
u42-order-support/
  SKILL.md
  references/
    order-statuses.md
  loomspan/
    execution.yaml
    skills/
      orders/
        find-order.yaml
      explain-status.yaml
```

The `SKILL.md` frontmatter name must match that top-level directory. Include a description and useful instructions for the companion:

```markdown
---
name: u42-order-support
description: Look up an order and explain its status to a support representative.
---

Ask for the order number. Use the published order lookup skill in the
authorized Loomspan application. Consult references/order-statuses.md
when explaining the result.
```

Under `loomspan/`, include exactly one `execution.yaml` and zero or more `.yaml` skill files beneath `skills/`. Each skill file defines one Framework skill. Use lowercase directory and file names for skill paths. For an empty execution configuration, use:

```yaml
loomspan: {}
```

Connections, models, and executor configuration belong in the portable configuration. Any namespace key under `loomspan.executor-config` must match the destination application. Do not include `loomspan.session` or `loomspan.execution-trace`, even as empty sections: Cloud supplies administrative settings separately.

Namespace and local skill names use lowercase ASCII letters, digits, and single hyphens between segments, starting with a letter. Each name is at most 64 characters and excludes the substrings `anthropic` and `claude`. The namespace length plus two plus the local skill name length must fit within 64 characters. Local skill names must be unique within the application. In skill YAML, a local reference such as `find-order` refers to the owning namespace; a qualified reference such as `u42-order-support:find-order` names the namespace explicitly.

## Supply application variables

Use a mapping containing only `$var` to reference a saved value:

```yaml
region: { $var: app.region }
```

Names are case-sensitive nonblank strings, with no surrounding whitespace, up to 256 UTF-8 bytes. Each resolved value is a literal string. References are recognized within connection and executor settings and the top-level `config` mapping of executor-backed skills; they may occur in keys, values, or sequence elements. Connection names and executor namespace selector keys are not variable references. A mapping containing additional keys alongside `$var` is ordinary data.

In Full Cloud, select the destination application and open **Variables** as an Owner or Manager. Choose **Add variable** before staging, or use **Set value** for a name reported missing when the current staged revision was validated. Paste the literal value, including any line breaks, and save. Choose **Replace** to supply a new value or **Remove** and confirm the name and application to delete one.

The missing names belong to the dated validation report. **Configured now** reflects the saved state. Use **Rerun validation** in **Management** for a fresh result. Management reads show names and configuration status, not saved values. Staged validation checks authored content without resolving saved values; publication resolves the destination's values. Saved edits take effect on successful publication or Restart, which requires a first publication.

For Vertex AI connections, supply service-account JSON through `gemini.credentials-json`, either literally or through an application variable. Do not depend on the engine host's default credentials.

## Create and review the archive

Use regular files and directories only. Avoid symlinks, traversal paths, and names that differ only by case anywhere in the archive. The current V1 package limits are:

| Measure | Maximum, inclusive |
| --- | --- |
| Complete ZIP, including metadata | 1,000,000 bytes |
| Expanded file contents | 10,000,000 bytes |
| Entries, including explicit directories | 1,000 |

## Publish and restart in Full Cloud

As an Owner or Manager, check the application namespace in **Management**, choose the ZIP and select **Upload ZIP**. Staging leaves the current publication serving. Check the reviewed revision and the dated validation report. Follow **Configure variables** for missing names, return to **Management** and select **Rerun validation**. If validation was unavailable, a previous report can still be visible. **Publish** always validates again.

If someone stages another pack, compare the reviewed and current revision IDs. Choose **Review current revision** to switch, or **Publish** and explicitly confirm the older revision. Canceling leaves both unchanged. Publishing the older one keeps the newer work staged. Another change requires fresh confirmation. Promotion to another application stages the transformed pack for review and uses the destination's own variables and administrative settings.

After the first confirmation, use **Restart** to apply saved variables and runtime settings to the confirmed ZIP and version. A failed candidate leaves the previous publication in place. Check the operation outcome separately from serving status.

If a request is interrupted, wait for reconnection and use **Refresh application**. Compare the request ID, if available, with the latest operation and **History** → **Operations** before deciding whether to try again. Another client's success or a serving version cannot establish that an uncertain request succeeded. Reconnecting never repeats the write.

Keep private maintenance material outside the pack. The planned client-only export excludes the top-level `loomspan/` subtree but treats all other contents as distributable companion material; automatic delivery of such packs to invited users remains future work.

This guide retains author-facing guidance, not an independent implementation specification. For exact validation behavior, inspect the [Cloud backend](../platform/internal/cloudbackend/) and [engine](../execution-engine/) with their tests.

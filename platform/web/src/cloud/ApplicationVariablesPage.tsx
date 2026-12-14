import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { formatDateTime } from "../activity/activityPresentation";
import {
  applicationJSON, applicationPath, browserApplicationPath, ApplicationProblem, applicationResponse, CloudDisconnected, type StagedPack,
} from "./applicationApi";
import { useCloudApplication, usePackReview } from "./CloudApplicationWorkspace";
import { useApplicationResource } from "./useApplicationResource";

type VariableList = { variables: { name: string; configured: boolean }[] };
type Edit = { action: "save"; name?: string } | { action: "remove"; name: string };

export function ApplicationVariablesPage() {
  const { discovered, discoveryAvailable } = useCloudApplication();
  return <section className="foundation-card cloud-application-page cloud-variables">
    <h2>Variables</h2>
    {discovered?.role === "Owner" || discovered?.role === "Manager"
      ? <Variables applicationId={discovered.applicationId} />
      : discovered ? <p role="alert">Manager access is required to manage variables.</p>
      : discoveryAvailable ? <p role="alert">Application not found.</p> : null}
  </section>;
}

function Variables({ applicationId }: { applicationId: string }) {
  const { review } = usePackReview();
  const { request, disconnected, refresh, reload, reportLost, reloadDiscovery } = useCloudApplication();
  const path = applicationPath(applicationId, "variables");
  const [changes, setChanges] = useState(0);
  const list = useApplicationResource(applicationId, refresh + changes, !disconnected,
    (signal) => applicationJSON<VariableList>(request, path, { signal }), reportLost);
  const packs = useApplicationResource(applicationId, refresh, !disconnected,
    (signal) => applicationJSON<{ staged: StagedPack[] }>(request, applicationPath(applicationId, "packs?includeValidation=true"), { signal }),
    reportLost);
  const [edit, setEdit] = useState<Edit>();
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState("");
  const [success, setSuccess] = useState("");
  const [writeDenied, setWriteDenied] = useState(false);
  const active = useRef<AbortController | null>(null);
  const description = useId();
  const denied = writeDenied || [list.error, packs.error].some(
    (error) => error instanceof ApplicationProblem && error.accessDenied);
  useEffect(() => () => active.current?.abort(), []);
  useEffect(() => {
    if (denied) {
      review(undefined);
      setEdit(undefined);
      setSuccess("");
      reloadDiscovery();
    }
  }, [denied, reloadDiscovery, review]);

  const configured = new Set(list.data?.variables.filter((item) => item.configured).map((item) => item.name));
  const current = packs.data?.staged.find((pack) => pack.current);
  const missing = new Set(current?.validation?.missingVariables?.map((item) => item.name));
  const ready = !denied && list.fresh && !!list.data && !pending;

  function begin(next: Edit) {
    setSuccess("");
    setFailure("");
    setEdit(next);
  }

  async function write(name: string, value?: string) {
    if (!ready || active.current) return;
    const controller = new AbortController();
    const { signal } = controller;
    active.current = controller;
    setPending(true);
    setEdit(undefined);
    try {
      if (value === undefined) {
        await applicationResponse(request, path + "?" + new URLSearchParams({ name }), { method: "DELETE", signal });
      } else {
        await applicationResponse(request, path, {
          method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name, value }), signal,
        });
      }
      if (signal.aborted) return;
      setSuccess(value === undefined ? "Variable removed." : "Variable saved.");
      setChanges((previous) => previous + 1);
    } catch (error) {
      if (signal.aborted) return;
      if (error instanceof CloudDisconnected) {
        reportLost();
        setFailure("Could not confirm the change. Check the configured names after reconnecting.");
      } else if (error instanceof ApplicationProblem && error.accessDenied) {
        setWriteDenied(true);
      } else {
        if (error instanceof ApplicationProblem && error.status === 413) {
          setFailure("The variable edit exceeds the 65,536-byte request limit.");
        } else if (error instanceof ApplicationProblem && error.status === 400 && value !== undefined) {
          setFailure("Could not change the variable. Use a nonblank value and a name of up to 256 UTF-8 bytes without surrounding whitespace.");
        } else {
          setFailure("Could not change the variable. Refresh the list and try again.");
        }
      }
    } finally {
      active.current = null;
      if (!signal.aborted) setPending(false);
    }
  }

  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (edit?.action !== "save") return;
    const form = new FormData(event.currentTarget);
    void write(edit.name ?? String(form.get("name")), String(form.get("value")));
  }

  return <>
    <p>You can replace saved values, but you cannot view them. Changes take effect on the next successful publication or restart.</p>
    <div className="view-actions">
      <button type="button" disabled={!ready || !!edit} onClick={() => begin({ action: "save" })}>Add variable</button>
    </div>
    {pending && <p role="status">Saving changes…</p>}
    {failure && <p role="alert">{failure}</p>}
    {denied ? <p role="alert">Variable access is unavailable. Refresh to check your permissions.</p> : <>
      {success && <p role="status">{success}</p>}
      {edit?.action === "save" && <form className="cloud-variable-form" autoComplete="off" onSubmit={save}>
        {edit.name === undefined
          ? <label>Variable name (case-sensitive)<textarea name="name" rows={1} autoFocus required
              autoCapitalize="none" autoCorrect="off" spellCheck={false} /></label>
          : <p>Set <code>{edit.name}</code></p>}
        {edit.name === undefined && <p>Using an existing name replaces its value.</p>}
        <label>New value<textarea name="value" rows={5} required autoComplete="off" spellCheck={false}
          autoCapitalize="none" autoCorrect="off" autoFocus={edit.name !== undefined} /></label>
        <div className="view-actions">
          <button type="submit" disabled={!ready}>Save variable</button>
          <button type="button" onClick={() => setEdit(undefined)}>Cancel</button>
        </div>
      </form>}
      {edit?.action === "remove" && <div role="alertdialog" aria-label="Confirm variable removal"
        aria-describedby={description} className="mcp-confirm" onKeyDown={(event) => {
          if (event.key === "Escape") setEdit(undefined);
        }}>
        <p id={description}>Remove <code>{edit.name}</code> from <code>{applicationId}</code>?</p>
        <div className="view-actions">
          <button type="button" autoFocus onClick={() => setEdit(undefined)}>Cancel</button>
          <button type="button" disabled={!ready} onClick={() => void write(edit.name)}>Remove variable</button>
        </div>
      </div>}
    </>}
    <div className="cloud-variable-heading">
      <h3>Configured variables</h3>
      <button type="button" disabled={disconnected || pending}
        title="Reload variable names and the saved validation report without rerunning validation"
        onClick={() => { setWriteDenied(false); reload(); }}>Refresh</button>
    </div>
    {!denied && !disconnected && (!list.fresh ? <p role="status">Loading variables…</p>
      : list.error ? <p role="alert">Could not load variables. Refresh to try again.</p> : <>
        <p>{configured.size ? "These variables have saved values for this application." : "No variables configured."}</p>
        {Array.from(configured, (name) => <div className="cloud-variable-row" key={name}>
          <code>{name}</code>
          <button type="button" disabled={!ready || !!edit} onClick={() => begin({ action: "save", name })}>Replace</button>
          <button type="button" disabled={!ready || !!edit} onClick={() => begin({ action: "remove", name })}>Remove</button>
        </div>)}
        {packs.fresh && !!packs.error && <p role="alert">Could not load staged validation.</p>}
        {packs.fresh && current?.validation && missing.size > 0 && <section className="cloud-variable-validation">
          <h3>Missing variables in the staged revision</h3>
          <p>These variables were missing when the current staged revision was last validated.
            {" "}After setting their values, <Link to={browserApplicationPath(applicationId, "management")}
              onClick={() => review(current.stagedRevisionId)}>review this revision in Management</Link> and select Rerun validation.</p>
          <div className="cloud-variable-metadata">
            <div>Revision <code>{current.stagedRevisionId}</code></div>
            <div>Last validated <time dateTime={current.validation.completedAt}>{formatDateTime(current.validation.completedAt)}</time></div>
          </div>
          {Array.from(missing, (name) => <div className="cloud-variable-row" key={name}>
            <code>{name}</code>
            {configured.has(name) ? <span>Configured now</span>
              : <button type="button" disabled={!ready || !!edit} onClick={() => begin({ action: "save", name })}>Set value</button>}
          </div>)}
        </section>}
      </>)}
  </>;
}

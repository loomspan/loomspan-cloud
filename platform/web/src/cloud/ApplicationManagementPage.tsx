import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router";
import {
  applicationJSON, applicationPath, ApplicationProblem, CloudDisconnected, deleteApplication,
  browserApplicationPath, submitPublication, type PackHistory, type PublicationAction, type PublicationResult,
  type ApplicationStatus, type CompletedValidation, type StageFeedback, type Validation,
} from "./applicationApi";
import { errorMessage, useCloudApplication, usePackReview } from "./CloudApplicationWorkspace";
import { useApplicationResource } from "./useApplicationResource";

const servingLabels: Record<string, string> = {
  serving: "Serving",
  not_yet_published: "Not yet published",
  temporarily_unavailable: "Temporarily unavailable",
  requests_disabled: "Requests disabled",
};

type Selection = { recovery: number; id: string; validation: Validation; completed?: CompletedValidation };
type Submission = { action: PublicationAction; result: PublicationResult };

export function ApplicationManagementPage() {
  const { applicationId = "" } = useParams();
  const { revision, review } = usePackReview();
  const [challenge, setChallenge] = useState<{ reviewed: string; current: string; refresh: number }>();
  const publishButton = useRef<HTMLButtonElement>(null);
  const publishMessage = useId();
  const { request, discovered, discoveryResolved, disconnected, refresh, recovery, reload, reloadDiscovery, reportLost } =
    useCloudApplication();
  const scope = JSON.stringify([applicationId, discovered?.role]);
  const [acceptedAt, setAcceptedAt] = useState<number>();
  const status = useApplicationResource(scope, refresh, !disconnected && discoveryResolved,
    (signal) => applicationJSON<ApplicationStatus>(request, applicationPath(applicationId, "status"), { signal }),
    reportLost, 15_000, true);
  const statusDenial = status.error instanceof ApplicationProblem && status.error.accessDenied;
  const reconciledAcceptance = acceptedAt !== undefined && status.fresh && refresh !== acceptedAt &&
    (statusDenial || (!!status.data && !status.error));
  const deleting = status.data?.state === "Deleting" || (acceptedAt !== undefined && !reconciledAcceptance);
  useEffect(() => {
    if (reconciledAcceptance) setAcceptedAt(undefined);
  }, [reconciledAcceptance]);

  const [packRefresh, setPackRefresh] = useState(0);
  const [packScopeVersion, setPackScopeVersion] = useState(0);
  const readPacks = (signal: AbortSignal) =>
    applicationJSON<PackHistory>(request, applicationPath(applicationId, "packs?includeValidation=true"), { signal });
  const packs = useApplicationResource(JSON.stringify([scope, packScopeVersion, deleting, status.data?.lastConfirmation]), refresh + packRefresh,
    !disconnected && !!status.data && !status.error && !deleting, readPacks, reportLost);

  const [selection, setSelection] = useState<Selection>();
  const [file, setFile] = useState<File>();
  const [notice, setNotice] = useState<{ message: string; details?: unknown }>();
  const [pending, setPending] = useState<"stage" | "validate" | "delete" | PublicationAction["operation"]>();
  const [submission, setSubmission] = useState<Submission>();
  const [confirming, setConfirming] = useState(false);
  const [deleteNotice, setDeleteNotice] = useState<string>();
  const [mutationDenial, setMutationDenial] = useState<{ error: ApplicationProblem; refresh: number }>();
  const fileInput = useRef<HTMLInputElement>(null);
  const deleteButton = useRef<HTMLButtonElement>(null);
  const confirmationMessage = useId();
  const lifetime = useRef<AbortController>(null);
  const active = useRef(false);
  const packDenial = packs.error instanceof ApplicationProblem && packs.error.accessDenied;
  const activeDenial = mutationDenial && (mutationDenial.refresh === refresh || !status.fresh);
  const denied = !!(statusDenial || packDenial || activeDenial);
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    if (deleting || denied) {
      review(undefined);
      // A later Active status can belong to a new creation at this namespace.
      if (deleting) setPackScopeVersion((previous) => previous + 1);
      setSubmission(undefined);
      setSelection(undefined);
      setFile(undefined);
      setNotice(undefined);
      setPending(undefined);
      active.current = false;
    }
    return () => controller.abort();
  }, [deleting, denied, review]);

  useEffect(() => {
    if (statusDenial || packDenial) reloadDiscovery();
  }, [statusDenial, packDenial, reloadDiscovery]);

  const selected = selection?.recovery === recovery && selection.id === revision ? selection : undefined;
  const current = packs.data?.staged.find((pack) => pack.current);
  const currentId = current?.stagedRevisionId;
  const retained = packs.data?.staged.find((pack) => pack.stagedRevisionId === revision);
  const completed = selected?.completed ?? retained?.validation ?? undefined;
  const unavailable = selected?.validation.status === "unavailable" ? selected.validation.message : undefined;
  const activeStatus = !disconnected && !pending && !status.error && status.fresh && status.data?.state === "Active" && !deleting;
  const canDelete = discovered?.role === "Owner" && activeStatus && !denied;
  const writable = activeStatus && packs.fresh && !denied;
  const manager = discovered?.role === "Owner" || discovered?.role === "Manager";
  const canSubmit = activeStatus && manager && !denied && !confirming && status.data?.latestOperation?.status !== "pending";
  const canRestart = canSubmit && !!status.data?.lastConfirmation;
  const canPublish = canSubmit && packs.fresh && !!retained && !!current;
  const published = packs.data?.published?.find((pack) => pack.current);
  const variablesPath = browserApplicationPath(applicationId, "variables");
  const diverged = currentId && currentId !== revision;
  const asking = challenge && canPublish && challenge.refresh === refresh && challenge.current === currentId &&
    challenge.reviewed === revision && diverged;
  useEffect(() => {
    if (!revision && currentId && writable && manager) review(currentId);
  }, [currentId, manager, review, revision, writable]);
  useEffect(() => {
    if (challenge && (disconnected || denied || deleting || challenge.refresh !== refresh ||
      (status.fresh && packs.fresh && !asking))) setChallenge(undefined);
  }, [challenge, disconnected, denied, deleting, refresh, status.fresh, packs.fresh, asking]);

  function cancelPublish() {
    setChallenge(undefined);
    publishButton.current?.focus();
  }
  useEffect(() => {
    if (!canDelete) setConfirming(false);
  }, [canDelete]);

  async function runPublication(action: PublicationAction) {
    const signal = lifetime.current?.signal;
    if (!signal || signal.aborted || active.current || !(action.operation === "publish" ? canPublish : canRestart)) return;
    if (action.operation === "publish" && diverged && !action.currentStagedRevisionId) {
      setChallenge({ reviewed: action.selectedRevisionId, current: currentId, refresh });
      return;
    }
    active.current = true;
    setChallenge(undefined);
    setPending(action.operation);
    setSubmission(undefined);
    setMutationDenial(undefined);
    try {
      const result = await submitPublication(request, applicationId, action, signal);
      if (signal.aborted) return;
      setSubmission({ action, result });
      if (result.kind === "stale" && action.operation === "publish") {
        setChallenge({ reviewed: action.selectedRevisionId, current: result.current, refresh: refresh + 1 });
      }
    } catch (error) {
      if (signal.aborted) return;
      if (error instanceof CloudDisconnected) reportLost();
      if (error instanceof ApplicationProblem && error.accessDenied) setMutationDenial({ error, refresh });
      else setSubmission({ action, result: { kind: "unknown" } });
    } finally {
      if (!signal.aborted) {
        active.current = false;
        setPending(undefined);
        reload();
      }
    }
  }

  function cancelDelete() {
    setConfirming(false);
    deleteButton.current?.focus();
  }

  async function confirmDelete() {
    const signal = lifetime.current?.signal;
    if (!signal || signal.aborted || !canDelete || !confirming || active.current) return;
    active.current = true;
    setConfirming(false);
    setPending("delete");
    setDeleteNotice(undefined);
    setMutationDenial(undefined);
    try {
      const accepted = await deleteApplication(request, applicationId, signal);
      if (signal.aborted) return;
      if (accepted.state === "Deleting" && accepted.applicationId === applicationId) setAcceptedAt(refresh);
      reload();
    } catch (error) {
      if (signal.aborted) return;
      if (error instanceof CloudDisconnected) {
        reportLost();
        setDeleteNotice("The deletion result could not be confirmed. Check application status after reconnecting.");
      } else {
        setDeleteNotice(errorMessage(error));
        if (error instanceof ApplicationProblem) {
          if (error.accessDenied) setMutationDenial({ error, refresh });
          if (error.accessDenied || error.status === 503 || (error.status === 409 &&
            error.details && typeof error.details === "object" && "reason" in error.details &&
            error.details.reason === "Deleting")) reload();
        }
      }
    } finally {
      if (!signal.aborted) {
        active.current = false;
        setPending(undefined);
      }
    }
  }

  async function submit(action: "stage" | "validate") {
    const signal = lifetime.current?.signal;
    if (!signal || signal.aborted || !writable || active.current || (action === "stage" ? !file : !revision)) return;
    setChallenge(undefined);
    active.current = true;
    setPending(action);
    setNotice(undefined);
    setMutationDenial(undefined);
    try {
      const result = await applicationJSON<StageFeedback>(request, applicationPath(applicationId, action === "stage" ? "staging" : "validate"), {
        signal,
        method: "POST",
        headers: { "Content-Type": action === "stage" ? "application/zip" : "application/json" },
        body: action === "stage" ? file : JSON.stringify({ stagedRevisionId: revision }),
      });
      if (signal.aborted) return;
      const matchingReport = result.stagedRevisionId === revision ? completed : undefined;
      review(result.stagedRevisionId);
      setSelection({
        id: result.stagedRevisionId, recovery, validation: result.validation,
        completed: result.validation.status === "completed" ? result.validation : matchingReport,
      });
      if (action === "stage" || (result.validation.status === "unavailable" && !matchingReport)) {
        setPackRefresh((previous) => previous + 1);
      }
      if (action === "stage") {
        setFile(undefined);
        if (fileInput.current) fileInput.current.value = "";
      }
    } catch (error) {
      if (signal.aborted) return;
      if (error instanceof CloudDisconnected) {
        reportLost();
        setNotice({
          message: action === "stage"
            ? "The upload result could not be confirmed. Check the staged revision after reconnecting."
            : "The validation result could not be confirmed. Check the saved report after reconnecting.",
        });
      } else if (error instanceof ApplicationProblem && (error.status === 403 || (error.status === 404 && action === "stage"))) {
        setMutationDenial({ error, refresh });
        reload();
      } else {
        setNotice({ message: errorMessage(error), details: error instanceof ApplicationProblem ? error.details : undefined });
        if (error instanceof ApplicationProblem && error.status === 404) reload();
      }
    } finally {
      if (!signal.aborted) {
        active.current = false;
        setPending(undefined);
      }
    }
  }

  function stage(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void submit("stage");
  }

  const managementProblem = status.error ?? (packDenial && !deleting ? packs.error : undefined) ??
    (activeDenial ? mutationDenial?.error : undefined);
  const showStatus = !denied && (deleting || (!!status.data && !status.error));
  const showPacks = !!status.data && !status.error && !deleting && !denied;
  return <div className="cloud-management">
    <section className="foundation-card cloud-application-page" aria-label="Application management">
      <h2>Application management</h2>
      <p className="cloud-application-identifier">{applicationId}</p>
      {showStatus && <dl className="cloud-application-facts">
        <div><dt>Lifecycle state</dt><dd>{deleting ? "Deleting" : status.data?.state}</dd></div>
      </dl>}
      {showStatus && status.data && (!deleting || status.data.state === "Deleting") && <StatusFacts status={status.data} />}
      {showPacks && manager && <>
        {packs.fresh && published && status.data?.lastConfirmation &&
          <p>Confirmed version <code>{published.publicationVersion}</code></p>}
        <p>Restart uses the last confirmed ZIP and version with saved variables and runtime settings.
          Staged changes stay staged.{!status.data?.lastConfirmation && " Publish a pack first."}</p>
        <button type="button" disabled={!canRestart} onClick={() => void runPublication({ operation: "restart" })}>
          {pending === "restart" ? "Restarting…" : "Restart"}
        </button>
      </>}
      {!deleting && !denied && submission && <PublicationNotice {...submission} variablesPath={variablesPath} />}
      {managementProblem ? <>
        <p role="alert">{errorMessage(managementProblem)}</p>
        <button type="button" onClick={reload} disabled={disconnected || !!pending}>Retry status</button>
      </> : showStatus ? <>
        <button type="button" onClick={reload} disabled={disconnected || !!pending}>Refresh application</button>
      </> : !disconnected && <p role="status">Loading application status…</p>}
      {discovered?.role === "Owner" && showStatus && !deleting &&
        <button type="button" ref={deleteButton} disabled={!canDelete} onClick={() => {
          setDeleteNotice(undefined);
          setConfirming(true);
        }}>{pending === "delete" ? "Requesting deletion…" : "Delete"}</button>}
      {confirming && canDelete && <div className="mcp-confirm" role="alertdialog" aria-label="Confirm application deletion"
        aria-describedby={confirmationMessage} onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.preventDefault();
            cancelDelete();
          }
        }}>
        <p id={confirmationMessage}>Permanently delete {applicationId} and its packs, traces and history?</p>
        <div className="view-actions">
          <button type="button" autoFocus onClick={cancelDelete}>Cancel</button>
          <button type="button" onClick={() => void confirmDelete()}>Delete application</button>
        </div>
      </div>}
      {deleteNotice && (!managementProblem || deleteNotice !== errorMessage(managementProblem)) && <p role="alert">{deleteNotice}</p>}
    </section>
    {showPacks && <section className="foundation-card cloud-application-page" aria-label="Staged pack">
      <h2>Staged pack</h2>
      {!!packs.error && <p role="alert">{errorMessage(packs.error)}</p>}
      {revision ? <>
        <dl className="cloud-application-facts">
          <div><dt>Reviewed revision</dt><dd>{revision}</dd></div>
          {diverged && <div><dt>Current staged revision</dt><dd>{currentId}</dd></div>}
          {retained && <>
            <div><dt>Staged by</dt><dd>{retained.stagedBy}</dd></div>
            <div><dt>Staged at</dt><dd><time dateTime={retained.stagedAt}>{retained.stagedAt}</time></dd></div>
          </>}
        </dl>
        {packs.fresh && packs.data && !retained && <p role="alert">The reviewed ZIP is unavailable.
          Upload it again or review the current staged revision.</p>}
        {diverged && <button type="button" disabled={!writable} onClick={() => {
          setChallenge(undefined);
          setSelection(undefined);
          review(currentId);
        }}>Review current revision</button>}
        {completed ? <ValidationDetails completed={completed} /> : <p>No completed validation report.</p>}
        {!!completed?.missingVariables?.length && <p>Missing at validation — {[...new Set(completed.missingVariables.map((item) => item.name))].join(", ")}.
          {" "}<Link to={variablesPath}>Configure variables</Link> then rerun validation.</p>}
        {unavailable && <p role="status">{unavailable}</p>}
        <p>Check the report and correct any issues. Publish validates this revision again with saved settings.</p>
        <button type="button" disabled={!writable || !retained} onClick={() => void submit("validate")}>
          {pending === "validate" ? "Validating…" : "Rerun validation"}
        </button>
        {manager && <button type="button" ref={publishButton} disabled={!canPublish}
          onClick={() => void runPublication({ operation: "publish", selectedRevisionId: revision })}>
          {pending === "publish" ? "Publishing…" : "Publish"}
        </button>}
        {asking && <div role="alertdialog" aria-label="Publish older revision" aria-describedby={publishMessage}
          className="mcp-confirm" onKeyDown={(event) => {
            if (event.key === "Escape") cancelPublish();
          }}>
          <p id={publishMessage}>Publish reviewed revision {challenge.reviewed} in {applicationId}?
            Newer revision {challenge.current} will stay staged.</p>
          <div className="view-actions">
            <button type="button" autoFocus onClick={cancelPublish}>Cancel</button>
            <button type="button" onClick={() => void runPublication({ operation: "publish",
              selectedRevisionId: challenge.reviewed, currentStagedRevisionId: challenge.current })}>Publish older revision</button>
          </div>
        </div>}
      </> : packs.data && !current && <p>No pack staged.</p>}
      <form className="cloud-stage-form" onSubmit={stage}>
        <label>Pack ZIP <input type="file" accept=".zip,application/zip" ref={fileInput}
          disabled={!writable} onChange={(event) => setFile(event.target.files?.[0])} /></label>
        <button type="submit" disabled={!writable || !file}>{pending === "stage" ? "Uploading…" : "Upload ZIP"}</button>
      </form>
      {notice && <div role="alert">
        <p>{notice.message}</p>
        <ProblemDetails details={notice.details} />
      </div>}
    </section>}
  </div>;
}

const operationOutcomeLabels: Record<NonNullable<ApplicationStatus["latestOperation"]>["status"], string> = {
  pending: "Pending",
  succeeded: "Succeeded",
  failed: "Failed",
  outcome_unknown: "Outcome unknown",
};

function PublicationNotice({ action, result, variablesPath }: Submission & { variablesPath: string }) {
  const label = action.operation === "publish" ? "Publish" : "Restart";
  const receipt = result.kind === "receipt" ? result.receipt : undefined;
  return <div role={receipt?.status === "succeeded" ? "status" : "alert"}>
    {receipt && <>
      <p>{label} {operationOutcomeLabels[receipt.status].toLowerCase()} · Request {receipt.requestId} · Target {receipt.targetVersion}</p>
      {receipt.message && <pre className="cloud-application-json">{receipt.message}</pre>}
      {receipt.status === "failed" && <p>Review the failure and <Link to={variablesPath}>check Variables</Link> before retrying.</p>}
    </>}
    {result.kind === "rejected" && <p>{label} did not start. {result.message}
      {result.busyRequest && <> Check request {result.busyRequest} before trying again.</>}</p>}
    {result.kind === "stale" && <p>Publish did not start. Staging changed to {result.current}. Check both revisions before publishing.</p>}
    {(result.kind === "unknown" || receipt?.status === "outcome_unknown") &&
      <p>{!receipt && <>{label} outcome unknown. </>}Check the latest operation and History before another attempt.
        Serving status cannot confirm this request.</p>}
  </div>;
}

function StatusFacts({ status }: { status: ApplicationStatus }) {
  const { servingStatus, latestOperation, lastConfirmation, restoreFailure } = status;
  return <>
    <dl className="cloud-application-facts">
      <div><dt>Serving status</dt><dd>{servingLabels[servingStatus] ?? servingStatus}</dd></div>
    </dl>
    {latestOperation && <div>
      <h3>Latest operation</h3>
      <dl className="cloud-application-facts">
        <div><dt>Operation</dt><dd>{latestOperation.operation}</dd></div>
        <div><dt>Outcome</dt><dd>{operationOutcomeLabels[latestOperation.status]}</dd></div>
        <div><dt>Target version</dt><dd>{latestOperation.targetVersion}</dd></div>
        <div><dt>Request ID</dt><dd>{latestOperation.requestId}</dd></div>
      </dl>
      {latestOperation.message && <p>{latestOperation.message}</p>}
    </div>}
    {lastConfirmation && <div>
      <h3>Last confirmation</h3>
      <dl className="cloud-application-facts">
        <div><dt>Operation</dt><dd>{lastConfirmation.operation}</dd></div>
        <div><dt>Confirmed at</dt><dd><time dateTime={lastConfirmation.confirmedAt}>{lastConfirmation.confirmedAt}</time></dd></div>
      </dl>
    </div>}
    {restoreFailure && <p>{restoreFailure.message}</p>}
  </>;
}

function ValidationDetails({ completed }: { completed: CompletedValidation }) {
  const valid = completed.engineReport.valid && !completed.cloudIssues?.length && !completed.missingVariables?.length;
  return <div aria-label="Completed validation report">
    <p>{valid ? "Validation passed" : "Validation failed"} · <time dateTime={completed.completedAt}>{completed.completedAt}</time></p>
    {Object.entries({
      "Engine report": completed.engineReport,
      "Cloud issues": completed.cloudIssues,
      "Missing variables": completed.missingVariables,
    }).map(([label, report]) => <details key={label}>
      <summary>{label}</summary>
      <pre className="cloud-application-json">{JSON.stringify(report, null, 2)}</pre>
    </details>)}
  </div>;
}

function ProblemDetails({ details }: { details: unknown }) {
  if (!details || typeof details !== "object" || !("reason" in details || "locations" in details || "source" in details)) return null;
  return <details>
    <summary>Upload details</summary>
    <pre className="cloud-application-json">{JSON.stringify(details, null, 2)}</pre>
  </details>;
}

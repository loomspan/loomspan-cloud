import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { BrowserDisconnected } from "../app/browserTransport";
import { PersistentTraceExplorer } from "../observability/TraceExplorer";
import { browserApplicationPath } from "./applicationApi";
import { errorMessage, useCloudApplication } from "./CloudApplicationWorkspace";
import { downloadTrace } from "./downloadTrace";
import { cloudRetainedRuns, retainedAccessDenied, retainedProblemCode, retainedSessionPath } from "./retainedRunsApi";
import { useApplicationResource } from "./useApplicationResource";

const loadingMessage = "Run history is still loading. Try again shortly.";
type RetainedAPI = ReturnType<typeof cloudRetainedRuns>;

export function CloudRunHistoryRoute() {
  const { applicationId, sessionId } = useParams<"applicationId" | "sessionId">();
  const workspace = useCloudApplication();
  if (!applicationId || workspace.disconnected) return null;
  const path = browserApplicationPath(applicationId, "runs");
  return <section className="overview-card">
    <div className="view-header">
      <h2>{sessionId === undefined ? "Run History" : "Retained run"}</h2>
      {sessionId !== undefined && <Link className="view-back-link" to={path}>Back to Run History</Link>}
    </div>
    <RunHistoryView key={JSON.stringify([applicationId, sessionId, workspace.recovery])}
      applicationId={applicationId} sessionId={sessionId} path={path} />
  </section>;
}

function RunHistoryView({ applicationId, sessionId, path }: { applicationId: string; sessionId?: string; path: string }) {
  const workspace = useCloudApplication();
  const { request, reportLost, reload, discoveryAvailable, discoveryResolved, discovered, refresh } = workspace;
  const api = useMemo(() => cloudRetainedRuns(request, applicationId), [request, applicationId]);
  const [denial, setDenial] = useState<{ refresh: number; error: unknown }>();
  const onError = useCallback((error: unknown) => {
    if (error instanceof BrowserDisconnected) reportLost();
    if (retainedAccessDenied(error)) setDenial({ refresh, error });
  }, [reportLost, refresh]);
  if (denial?.refresh === refresh) {
    return <div>
      <p role="alert">{errorMessage(denial.error)}</p>
      <button type="button" onClick={reload}>Retry</button>
    </div>;
  }
  if (discoveryAvailable && !discovered) {
    return <p role="alert">Application not found.</p>;
  }
  if (discovered?.role === "Caller") {
    return <p role="alert">You do not have permission for this application operation.</p>;
  }
  if (discovered?.role !== "Manager" && discovered?.role !== "Owner") {
    return <p role="status">{discoveryResolved ? "Run history is temporarily unavailable." : "Loading run history…"}</p>;
  }
  return sessionId === undefined
    ? <RunCollection api={api} path={path} />
    : <RunDetail api={api} applicationId={applicationId} sessionId={sessionId} onError={onError} />;
}

function RunCollection({ api, path }: { api: RetainedAPI; path: string }) {
  const { refresh, reportLost, reload } = useCloudApplication();
  const navigate = useNavigate();
  const [sessionId, setSessionId] = useState("");
  const collection = useApplicationResource(path, refresh, true, api.list, reportLost, 5000);
  return <>
    <form className="trace-search" onSubmit={(event) => {
      event.preventDefault();
      if (sessionId.trim()) void navigate(retainedSessionPath(path, sessionId.trim()));
    }}>
      <label>Root session ID <input value={sessionId} onChange={(event) => setSessionId(event.target.value)} required /></label>
      <button type="submit">Open run</button>
      <button type="button" onClick={reload}>Refresh history</button>
    </form>
    {collection.error !== undefined && <p role="alert">{errorMessage(collection.error)}</p>}
    {collection.data?.loading && <p role="status">{loadingMessage}</p>}
    {!collection.data && collection.error === undefined && <p role="status">Loading run history…</p>}
    {collection.data?.runs.length ? <div className="observability-table-region" role="region" aria-label="Retained runs" tabIndex={0}>
      <table className="observability-table">
        <thead><tr><th scope="col">Root session ID</th><th scope="col">Entry skill</th><th scope="col">Started</th><th scope="col">Outcome</th></tr></thead>
        <tbody>{collection.data.runs.map((run) => <tr key={run.sessionId}>
          <td><Link to={retainedSessionPath(path, run.sessionId)}>{run.sessionId}</Link></td>
          <td>{run.entrySkill}</td><td><time dateTime={run.startedAt}>{new Date(run.startedAt).toLocaleString()}</time></td>
          <td>{run.outcome}</td>
        </tr>)}</tbody>
      </table>
    </div> : collection.data && !collection.data.loading && <p>No retained runs.</p>}
  </>;
}

function RunDetail({ api, applicationId, sessionId, onError }: {
  api: RetainedAPI; applicationId: string; sessionId: string; onError(error: unknown): void;
}) {
  const { refresh, reportLost, reload, request } = useCloudApplication();
  const inspection = useApplicationResource(sessionId, refresh, true, (signal) => api.inspect(sessionId, signal), reportLost);
  const detail = inspection.fresh ? inspection.data : undefined;
  const code = retainedProblemCode(inspection.error);
  return <>
    {!inspection.fresh && <p role="status">Opening retained run…</p>}
    {inspection.fresh && inspection.error !== undefined && <>
      <p role={code === "RUN_HISTORY_LOADING" ? "status" : "alert"}>{errorMessage(inspection.error)}</p>
      <button type="button" onClick={reload}>Retry</button>
    </>}
    {detail && <dl className="status-grid">
      <div><dt>Root session ID</dt><dd>{detail.sessionId}</dd></div>
      <div><dt>Trace ID</dt><dd>{detail.traceId}</dd></div>
      <div><dt>Entry skill</dt><dd>{detail.entrySkill}</dd></div>
      <div><dt>Elapsed time</dt><dd>{detail.elapsedMillis} ms</dd></div>
    </dl>}
    {/* Returning from the save picker refreshes inspection. Keep the transfer scoped to the run. */}
    {(inspection.data || code === "trace_unreadable" || code === "TRACE_NO_LONGER_AVAILABLE") &&
      <RunDownload key={inspection.data?.traceId} refreshing={!inspection.fresh} onError={onError} download={(signal) => downloadTrace(request, api.rawURL(sessionId), "trace.ndjson", signal)} />}
    {detail && <RunAnalysis key={`analysis-${refresh}`} api={api} applicationId={applicationId} sessionId={sessionId}
      traceId={detail.traceId} revision={refresh} onError={onError} />}
  </>;
}

function RunDownload({ download, onError, refreshing }: {
  download(signal: AbortSignal): Promise<void>; onError(error: unknown): void; refreshing: boolean;
}) {
  const active = useRef<AbortController | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  useEffect(() => () => active.current?.abort(), []);
  async function run() {
    if (active.current) return;
    const controller = new AbortController();
    active.current = controller;
    setBusy(true);
    setMessage("");
    try {
      await download(controller.signal);
    } catch (error) {
      if (controller.signal.aborted) return;
      onError(error);
      setMessage(errorMessage(error));
    } finally {
      active.current = undefined;
      if (!controller.signal.aborted) setBusy(false);
    }
  }
  if (refreshing) return null;
  return <div className="target-actions">
    <button type="button" disabled={busy} onClick={() => void run()}>Download original</button>
    {message && <p role="alert">{message}</p>}
  </div>;
}

function RunAnalysis({ api, applicationId, sessionId, traceId, revision, onError }: {
  api: RetainedAPI; applicationId: string; sessionId: string; traceId: string; revision: number; onError(error: unknown): void;
}) {
  const [signal, setSignal] = useState<AbortSignal>();
  useEffect(() => {
    const controller = new AbortController();
    setSignal(controller.signal);
    return () => controller.abort();
  }, []);
  const analysis = useMemo(() => signal && api.analysis(sessionId, signal, onError), [api, sessionId, signal, onError]);
  return analysis && <PersistentTraceExplorer source="RETAINED_RUN" namespace={applicationId} selectionId={sessionId}
    traceId={traceId} revision={revision} analysis={analysis} />;
}

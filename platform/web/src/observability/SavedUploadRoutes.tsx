import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { BrowserAPIError } from "../api/client";
import type { InstanceStatus } from "../api/contracts";
import { cloudSavedUploads, localSavedUploads, uploadProblem, validUploadId } from "../api/savedUploads";
import { useReportConsoleLoss } from "../app/App";
import { BrowserDisconnected } from "../app/browserTransport";
import { ApplicationProblem, browserApplicationPath } from "../cloud/applicationApi";
import { useCloudApplication } from "../cloud/CloudApplicationWorkspace";
import { downloadTrace } from "../cloud/downloadTrace";
import { useApplicationResource } from "../cloud/useApplicationResource";
import { useBrowserSession } from "../security/BrowserSessionProvider";
import { useTarget } from "../target/TargetProvider";
import { useObservability } from "./ObservabilityProvider";
import { SavedUploadDetail } from "./SavedUploadDetail";
import { LocalBulkRemoval, SavedUploadCollection, SavedUploadImport, UploadError, type UploadView } from "./SavedUploads";
import { TraceStorage } from "./TraceStorage";

const localPath = "/trace-storage";
const localCollectionPath = (namespace: string) => localPath + "?" + new URLSearchParams({ namespace });

function useLocalUploads() {
  const session = useBrowserSession();
  const security = session.status === "paired" ? session.bootstrap : undefined;
  const reportLost = useReportConsoleLoss();
  const [revision, setRevision] = useState(0);
  const reload = useCallback(() => setRevision((value) => value + 1), []);
  const { revalidate } = session;
  const onError = useCallback((error: unknown) => {
    if (error instanceof BrowserAPIError && (error.code === "SESSION_REQUIRED" || error.code === "BROWSER_SECURITY_REJECTED")) {
      void revalidate();
    }
  }, [revalidate]);
  const api = useMemo(() => security && localSavedUploads(security, (error) => {
    if (error instanceof BrowserDisconnected) reportLost();
    else onError(error);
  }), [security, reportLost, onError]);
  if (!api) throw new Error("Pairing is required for saved uploads.");
  return { api, revision, reload, reportLost, onError };
}

export function LocalTraceStorage() {
  const view = useLocalUploads();
  const { target, scopeGeneration, error: targetError } = useTarget();
  const { instance } = useObservability();
  const [params, setParams] = useSearchParams();
  const saved = useApplicationResource("local-upload-namespaces", view.revision, true, view.api.namespaces, view.reportLost);
  const { onError } = view;
  useEffect(() => {
    if (saved.error !== undefined) onError(saved.error);
  }, [saved.error, onError]);
  const connected = target.status.targetConnection === "REACHABLE" && target.status.targetAuthentication === "ESTABLISHED" &&
    target.status.javaGoCompatibility === "COMPATIBLE";
  const status = instance?.status as InstanceStatus | undefined;
  const currentInstance = status && status.targetScopeId === target.status.targetScopeId ? status : undefined;
  const waitingForTarget = connected && !currentInstance && !instance?.error;
  const exposed = connected ? (currentInstance?.namespaces ?? []).map((entry) => entry.namespace).sort() : [];
  const firstConnected = exposed.includes("default") ? "default" : exposed[0];
  const explicit = params.get("namespace") || undefined;
  const namespace = explicit ?? firstConnected ?? (waitingForTarget ? undefined : saved.data?.slice().sort()[0]);
  const currentNamespace = namespace && exposed.includes(namespace) ? namespace : firstConnected;
  const namespaces = [...new Set([...(namespace ? [namespace] : []), ...exposed, ...(saved.data ?? [])])].sort();
  const select = useCallback((next: string, replace = false) => setParams((parameters) => {
    const updated = new URLSearchParams(parameters);
    updated.set("namespace", next);
    return updated;
  }, { replace }), [setParams]);
  useEffect(() => {
    if (!explicit && namespace) select(namespace, true);
  }, [explicit, namespace, select]);
  return <TraceStorage>
    <section className="view-subsection" aria-labelledby="local-saved-uploads-title">
      <h3 id="local-saved-uploads-title">Saved uploads</h3>
      {saved.error !== undefined && <UploadError error={saved.error} />}
      {namespaces.length > 0 && <label>Saved upload namespace <select value={namespace ?? ""} onChange={(event) => select(event.target.value)}>
        {!namespace && <option value="" disabled>Select a namespace</option>}
        {namespaces.map((option) => <option key={option} value={option}>{option}</option>)}
      </select></label>}
      <SavedUploadImport key={JSON.stringify([namespace, currentNamespace, scopeGeneration])} view={view} currentNamespace={currentNamespace}
        unavailable={!currentNamespace && <p>{targetError?.message || instance?.error?.message ||
          "Connect a compatible target with a permitted namespace to save a trace."}</p>}
        onSaved={(destination) => { select(destination); view.reload(); }} />
      {namespace ? <SavedUploadCollection key={namespace} view={view} namespace={namespace}
        detailPath={(uploadId) => localPath + "/" + encodeURIComponent(namespace) + "/" + uploadId} /> :
        saved.fresh && !waitingForTarget ? <p>No saved uploads.</p> : <p role="status">Loading saved upload namespaces…</p>}
      <LocalBulkRemoval view={view} deleteAll={view.api.deleteAll} />
    </section>
  </TraceStorage>;
}

export function LocalSavedUploadRoute() {
  const view = useLocalUploads();
  const { namespace, uploadId } = useParams<"namespace" | "uploadId">();
  const navigate = useNavigate();
  if (!namespace || !uploadId || !validUploadId(uploadId)) return <p role="alert">The saved upload link is invalid.</p>;
  const collectionPath = localCollectionPath(namespace);
  return <SavedUploadDetail key={JSON.stringify([namespace, uploadId])} view={view} namespace={namespace} uploadId={uploadId}
    collectionPath={collectionPath} onRemoved={() => void navigate(collectionPath)} />;
}

export function CloudSavedUploadsRoute() {
  const workspace = useCloudApplication();
  const { applicationId, uploadId } = useParams<"applicationId" | "uploadId">();
  if (!applicationId || workspace.disconnected) return null;
  if (uploadId !== undefined && !validUploadId(uploadId)) return <p role="alert">The saved upload link is invalid.</p>;
  return <CloudUploadView key={JSON.stringify([applicationId, uploadId, workspace.recovery])}
    namespace={applicationId} uploadId={uploadId} />;
}

function CloudUploadView({ namespace, uploadId }: { namespace: string; uploadId?: string }) {
  const workspace = useCloudApplication();
  const navigate = useNavigate();
  const [denial, setDenial] = useState<{ at: number; error: ApplicationProblem }>();
  const currentRefresh = useRef(workspace.refresh);
  useLayoutEffect(() => { currentRefresh.current = workspace.refresh; }, [workspace.refresh]);
  const downloadActive = useRef(false);
  const [downloadBusy, setDownloadBusy] = useState(false);
  const role = workspace.discovered?.role;
  const knownDenial = role === "Caller" || (workspace.discoveryAvailable && !workspace.discovered);
  const onError = useCallback((error: unknown, destination = namespace) => {
    if (destination === namespace && error instanceof ApplicationProblem && error.accessDenied &&
        (uploadId !== undefined || uploadProblem(error).code !== "NOT_FOUND")) {
      setDenial({ at: currentRefresh.current, error });
    }
  }, [namespace, uploadId]);
  const { request, reportLost } = workspace;
  const api = useMemo(() => cloudSavedUploads(request, (error) => {
    if (error instanceof BrowserDisconnected) reportLost();
    else onError(error);
  }), [request, reportLost, onError]);
  const view: UploadView = {
    api, revision: workspace.refresh, reload: workspace.reload, reportLost, onError,
    downloadBusy,
    async download(url, signal) {
      if (downloadActive.current) return;
      downloadActive.current = true;
      setDownloadBusy(true);
      try {
        await downloadTrace(request, url, "trace.ndjson", signal);
      } finally {
        downloadActive.current = false;
        setDownloadBusy(false);
      }
    },
  };
  const collectionPath = browserApplicationPath(namespace, "trace-storage");
  if (denial?.at === workspace.refresh) return <section className="overview-card">
    <h2>{uploadId ? "Saved upload" : "Trace Storage"}</h2>
    {uploadId && <Link className="view-back-link" to={collectionPath}>Back to Trace Storage</Link>}
    <UploadError error={denial.error} />
  </section>;
  if (uploadId) return <SavedUploadDetail view={view} namespace={namespace} uploadId={uploadId} deny={knownDenial}
    collectionPath={collectionPath} onRemoved={() => { view.reload(); void navigate(collectionPath); }} />;
  return <section className="overview-card" aria-labelledby="cloud-trace-storage-title">
    <h2 id="cloud-trace-storage-title">Trace Storage</h2>
    <section className="view-subsection" aria-labelledby="cloud-saved-uploads-title">
      <h3 id="cloud-saved-uploads-title">Saved uploads</h3>
      <SavedUploadCollection view={view} namespace={namespace} deny={knownDenial}
        detailPath={(id) => collectionPath + "/" + id}>
        <SavedUploadImport view={view} currentNamespace={namespace}
          onSaved={(destination) => {
            void navigate(browserApplicationPath(destination, "trace-storage"));
            view.reload();
          }} />
      </SavedUploadCollection>
    </section>
  </section>;
}

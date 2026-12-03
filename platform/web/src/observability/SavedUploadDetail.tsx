import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router";
import { uploadProblem } from "../api/savedUploads";
import { useApplicationResource } from "../cloud/useApplicationResource";
import { PersistentTraceExplorer } from "./TraceExplorer";
import { SavedUploadDownload, SavedUploadRemove, UploadError, type UploadView } from "./SavedUploads";

type Props = {
  view: UploadView;
  namespace: string;
  uploadId: string;
  collectionPath: string;
  onRemoved(): void;
  deny?: boolean;
};

export function SavedUploadDetail({ view, namespace, uploadId, collectionPath, onRemoved, deny }: Props) {
  const identity = JSON.stringify([namespace, uploadId]);
  const inspection = useApplicationResource(identity, view.revision, true, async (signal) => {
    const result = await view.api.inspect(namespace, uploadId, signal);
    if (result.namespace !== namespace || result.uploadId !== uploadId || result.source !== "SAVED_UPLOAD" ||
        result.metadata.traceId !== result.traceId) {
      throw new Error("The saved upload did not match the selected destination and upload ID.");
    }
    return result;
  }, view.reportLost);
  useEffect(() => {
    if (inspection.error !== undefined) view.onError(inspection.error);
  }, [inspection.error, view.onError]);
  const mismatch = uploadProblem(inspection.error).code === "INCOMPATIBLE_ARTIFACT";
  const upload = inspection.data;
  return <section className="overview-card" aria-labelledby="saved-upload-title">
    <div className="view-header">
      <h2 id="saved-upload-title">Saved upload</h2>
      <Link className="view-back-link" to={collectionPath}>Back to Trace Storage</Link>
    </div>
    {deny ? <p role="alert">You do not have access to manage saved uploads for this application.</p> :
      !upload && inspection.error === undefined ? <p role="status">Loading saved upload…</p> : <>
        {inspection.error !== undefined && <UploadError error={inspection.error} />}
        {(upload || mismatch) && <>
          <dl className="status-grid">
            <div><dt>Destination</dt><dd>{namespace}</dd></div>
            {upload && <>
              <div><dt>Trace ID</dt><dd>{upload.traceId}</dd></div>
              <div><dt>Recorded namespace</dt><dd>{upload.metadata.entryNamespace || "Unspecified"}</dd></div>
              <div><dt>Size (bytes)</dt><dd>{upload.sizeBytes}</dd></div>
            </>}
          </dl>
          <div className="target-actions">
            <SavedUploadDownload view={view} namespace={namespace} uploadId={uploadId} />
            <SavedUploadRemove view={view} namespace={namespace} uploadId={uploadId} onRemoved={onRemoved} />
          </div>
          {upload && <SavedAnalysis key={JSON.stringify([identity, view.revision])} view={view} namespace={namespace} uploadId={uploadId} traceId={upload.traceId} />}
        </>}
      </>}
  </section>;
}

function SavedAnalysis({ view, namespace, uploadId, traceId }: { view: UploadView; namespace: string; uploadId: string; traceId: string }) {
  const [signal, setSignal] = useState<AbortSignal>();
  useEffect(() => {
    const controller = new AbortController();
    setSignal(controller.signal);
    return () => controller.abort();
  }, []);
  const analysis = useMemo(() => signal && view.api.analysis(namespace, uploadId, signal), [view.api, namespace, uploadId, signal]);
  return analysis ? <PersistentTraceExplorer source="SAVED_UPLOAD" traceId={traceId} namespace={namespace}
    selectionId={uploadId} revision={view.revision} analysis={analysis} /> : null;
}

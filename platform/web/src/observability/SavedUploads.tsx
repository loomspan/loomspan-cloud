import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "react-router";
import { uploadProblem, validUploadId, type cloudSavedUploads } from "../api/savedUploads";
import type { SavedUploadBulkResult, SavedUploadPreview } from "../api/contracts";
import { BrowserDisconnected } from "../app/browserTransport";
import { useApplicationResource } from "../cloud/useApplicationResource";

export type SavedUploadsAPI = ReturnType<typeof cloudSavedUploads>;
export type UploadView = {
  api: SavedUploadsAPI;
  revision: number;
  reload(): void;
  reportLost(): void;
  onError(error: unknown, destination?: string): void;
  download?: (url: string, signal: AbortSignal) => Promise<void>;
  downloadBusy?: boolean;
};

export function UploadError({ error }: { error: unknown }) {
  const { message, details, quota } = uploadProblem(error);
  return <div role="alert" className="target-error">
    <p>{message}</p>
    {details?.expectedCompatibilityVersion && details.observedCompatibilityVersion &&
      <p>Expected version {details.expectedCompatibilityVersion}. Recorded version {details.observedCompatibilityVersion}.</p>}
    {quota && <p>Current usage {quota.currentUsageBytes} bytes. Effective limit {quota.effectiveLimitBytes} bytes. Excess {quota.excessBytes} bytes.</p>}
  </div>;
}

export function useUploadActions(view: Pick<UploadView, "reportLost" | "onError">) {
  const lifetime = useRef<AbortController | undefined>(undefined);
  const active = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  useLayoutEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    return () => { controller.abort(); };
  }, []);
  const run = async (action: (signal: AbortSignal) => Promise<void>, destination?: string) => {
    const signal = lifetime.current?.signal;
    if (!signal || signal.aborted || active.current) return;
    active.current = true;
    setBusy(true);
    setError(undefined);
    try {
      await action(signal);
    } catch (failure) {
      if (signal.aborted) return;
      if (failure instanceof BrowserDisconnected) view.reportLost();
      else {
        view.onError(failure, destination);
        setError(failure);
      }
    } finally {
      active.current = false;
      if (!signal.aborted) setBusy(false);
    }
  };
  return { busy, error, run };
}

export function SavedUploadDownload({ view, namespace, uploadId }: {
  view: UploadView; namespace: string; uploadId: string;
}) {
  const { busy, error, run } = useUploadActions(view);
  const url = view.api.rawURL(namespace, uploadId);
  const transfer = view.download;
  return <>
    {transfer ? <button type="button" disabled={busy || view.downloadBusy} onClick={() => void run((signal) => transfer(url, signal))}>
      {busy ? "Downloading original…" : "Download original"}
    </button> : <a href={url} download>Download original</a>}
    {error !== undefined && <UploadError error={error} />}
  </>;
}

export function SavedUploadRemove({ view, namespace, uploadId, onRemoved }: {
  view: UploadView; namespace: string; uploadId: string; onRemoved(): void;
}) {
  const { busy, error, run } = useUploadActions(view);
  return <>
    <button type="button" disabled={busy} onClick={() => void run(async (signal) => {
      await view.api.remove(namespace, uploadId, signal);
      if (!signal.aborted) onRemoved();
    })}>Delete</button>
    {error !== undefined && <UploadError error={error} />}
  </>;
}

export function SavedUploadCollection({ view, namespace, detailPath, deny, children }: {
  view: UploadView; namespace: string; detailPath(uploadId: string): string; deny?: boolean; children?: ReactNode;
}) {
  const uploads = useApplicationResource(namespace, view.revision, true, async (signal) => {
    const result = await view.api.list(namespace, signal);
    if (result.some((entry) => entry.namespace !== namespace || !validUploadId(entry.uploadId))) {
      throw new Error("The saved uploads did not match the selected destination or contained an invalid upload ID.");
    }
    return result;
  }, view.reportLost);
  useEffect(() => {
    if (uploads.error !== undefined) view.onError(uploads.error);
  }, [uploads.error, view.onError]);
  if (uploads.error !== undefined) return <UploadError error={uploads.error} />;
  if (deny) return <p role="alert">You do not have access to manage saved uploads for this application.</p>;
  if (!uploads.data) return <p role="status">Loading saved uploads…</p>;
  return <>{children}
  {!uploads.data.length ? <p>No saved uploads in {namespace}.</p> : <div className="observability-table-region">
    <table className="observability-table" aria-label="Saved uploads">
      <thead><tr><th>Trace ID</th><th>Size (bytes)</th><th>Actions</th></tr></thead>
      <tbody>{uploads.data.map((entry) => <tr key={entry.uploadId}>
        <td><code>{entry.traceId}</code></td>
        <td>{entry.sizeBytes}</td>
        <td><div className="target-actions">
          <Link to={detailPath(entry.uploadId)}>Open</Link>
          <SavedUploadDownload view={view} namespace={namespace} uploadId={entry.uploadId} />
          <SavedUploadRemove view={view} namespace={namespace} uploadId={entry.uploadId} onRemoved={view.reload} />
        </div></td>
      </tr>)}</tbody>
    </table>
  </div>}
  </>;
}

type ImportDraft = {
  file: File;
  preview: SavedUploadPreview;
  destination: string;
  duplicate: boolean;
};

export function SavedUploadImport({ view, currentNamespace, unavailable, onSaved }: {
  view: UploadView; currentNamespace?: string; unavailable?: ReactNode; onSaved(namespace: string): void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<ImportDraft>();
  const { busy, error, run } = useUploadActions(view);
  const confirm = (overwrite: boolean) => {
    if (!draft?.destination) return;
    void run(async (signal) => {
      try {
        await view.api.save({
          destination: draft.destination,
          uploadId: draft.preview.uploadId,
          recordedNamespace: draft.preview.recordedNamespace,
          overwrite,
        }, draft.file, signal);
      } catch (failure) {
        if (signal.aborted) return;
        if (!overwrite && uploadProblem(failure).code === "ARTIFACT_ALREADY_EXISTS") {
          setDraft({ ...draft, duplicate: true });
          return;
        }
        setDraft(undefined);
        throw failure;
      }
      if (signal.aborted) return;
      setDraft(undefined);
      onSaved(draft.destination);
    }, draft.destination);
  };
  return <div className="view-subsection">
    {unavailable}
    {!draft && <button type="button" disabled={!currentNamespace || busy} onClick={() => input.current?.click()}>Import Trace File</button>}
    <input ref={input} type="file" hidden accept="application/x-ndjson,.ndjson" aria-label="Trace file to save"
      disabled={!currentNamespace || busy || !!draft} onChange={(event) => {
        const file = event.currentTarget.files?.[0];
        event.currentTarget.value = "";
        if (!file || !currentNamespace) return;
        void run(async (signal) => {
          const preview = await view.api.preview(currentNamespace, file, signal);
          if (signal.aborted) return;
          const destination = preview.permittedDestinations.includes(preview.proposedDestination) ? preview.proposedDestination : "";
          setDraft({ file, preview, destination, duplicate: false });
        });
      }} />
    {draft && <section className="trace-import" aria-label="Confirm saved upload">
      <h4>{draft.duplicate ? "Overwrite the existing uploaded trace?" : "Confirm destination"}</h4>
      <p>Recorded namespace <code>{draft.preview.recordedNamespace || "Unspecified"}</code></p>
      {draft.duplicate ? <p>Destination <code>{draft.destination}</code></p> :
        <label>Destination <select value={draft.destination} disabled={busy} onChange={(event) => setDraft({ ...draft, destination: event.target.value })}>
          <option value="">Select a destination</option>
          {draft.preview.permittedDestinations.map((namespace) => <option key={namespace} value={namespace}>{namespace}</option>)}
        </select></label>}
      {!draft.preview.permittedDestinations.length && <p role="alert">No permitted destination is available.</p>}
      <div className="target-actions">
        <button type="button" disabled={busy || !draft.destination} onClick={() => confirm(draft.duplicate)}>{draft.duplicate ? "Overwrite" : "Save"}</button>
        <button type="button" disabled={busy} onClick={() => setDraft(undefined)}>Cancel</button>
      </div>
    </section>}
    {error !== undefined && <UploadError error={error} />}
  </div>;
}

export function LocalBulkRemoval({ view, deleteAll }: {
  view: UploadView; deleteAll(signal: AbortSignal): Promise<SavedUploadBulkResult>;
}) {
  const [confirm, setConfirm] = useState(false);
  const [result, setResult] = useState<SavedUploadBulkResult>();
  const { busy, error, run } = useUploadActions(view);
  return <div className="view-subsection">
    {confirm ? <div>
      <p>Delete all locally saved uploads across every namespace?</p>
      <div className="target-actions">
        <button type="button" onClick={() => {
          setConfirm(false);
          void run(async (signal) => {
            const next = await deleteAll(signal);
            if (signal.aborted) return;
            setResult(next);
            view.reload();
          });
        }}>Delete all</button>
        <button type="button" onClick={() => setConfirm(false)}>Cancel</button>
      </div>
    </div> : <button type="button" disabled={busy} onClick={() => setConfirm(true)}>Delete all locally saved uploads</button>}
    {result && <div role="status">
      <p>Deleted {result.deletedCount}. Failed {result.failedCount}.</p>
      {result.error && <p>{result.error.message}</p>}
    </div>}
    {error !== undefined && <UploadError error={error} />}
  </div>;
}

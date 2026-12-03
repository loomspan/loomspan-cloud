import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { expect, test, vi } from "vitest";
import { BrowserAPIError } from "../api/client";
import { BrowserDisconnected } from "../app/browserTransport";
import { ApplicationProblem } from "../cloud/applicationApi";
import { createTraceAnalysisClient } from "../api/traceAnalysis";
import type { SavedUploadInspection } from "../api/contracts";
import { SavedUploadDetail } from "./SavedUploadDetail";
import { LocalBulkRemoval, SavedUploadCollection, SavedUploadImport } from "./SavedUploads";

const namespace = "destination";
const traceId = "trace-1";
const uploadId = "a".repeat(64);
const entry = { namespace, uploadId, traceId, sizeBytes: 1235, confirmedAt: "2026-12-03T00:00:00Z" };
const file = new File(["{}\n"], "trace.ndjson");
const preview = { traceId, uploadId, recordedNamespace: "recorded", proposedDestination: "recorded",
  permittedDestinations: ["recorded", namespace] };

function setup() {
  const reportLost = vi.fn();
  const onError = vi.fn();
  const reload = vi.fn();
  const api = {
    preview: vi.fn().mockResolvedValue(preview),
    save: vi.fn().mockResolvedValue(entry),
    list: vi.fn().mockResolvedValue([entry]),
    inspect: vi.fn<() => Promise<SavedUploadInspection>>(),
    remove: vi.fn().mockResolvedValue(undefined),
    rawURL: vi.fn().mockReturnValue("/fixture/raw"),
    analysis: vi.fn().mockReturnValue(createTraceAnalysisClient(async <T,>() => ({ source: "SAVED_UPLOAD", traceId,
      outcome: "SUCCEEDED", frameCount: 0, recordCount: 0, items: [] }) as T)),
  };
  const view = { api, reportLost, onError, reload, revision: 0 };
  return { api, view };
}

function chooseFile() {
  fireEvent.change(screen.getByLabelText("Trace file to save"), { target: { files: [file] } });
}

async function selectDestination() {
  await screen.findByRole("heading", { name: "Confirm destination" });
  await screen.findByText("recorded", { selector: "code" });
  fireEvent.change(screen.getByLabelText("Destination"), { target: { value: namespace } });
}

test("keeps the confirmed file and facts, requiring a separate overwrite click", async () => {
  const { api, view } = setup();
  api.save.mockRejectedValueOnce(new BrowserAPIError("ARTIFACT_ALREADY_EXISTS", "Duplicate.", 409))
    .mockRejectedValueOnce(new BrowserAPIError("ARTIFACT_ALREADY_EXISTS", "Duplicate.", 409));
  const onSaved = vi.fn();
  render(<SavedUploadImport view={view} currentNamespace="recorded" onSaved={onSaved} />);
  chooseFile();
  await selectDestination();
  expect(api.save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("heading", { name: "Overwrite the existing uploaded trace?" });
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(api.save).toHaveBeenCalledTimes(1);
  expect(onSaved).not.toHaveBeenCalled();
  chooseFile();
  await selectDestination();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("heading", { name: "Overwrite the existing uploaded trace?" });
  fireEvent.click(screen.getByRole("button", { name: "Overwrite" }));
  await waitFor(() => expect(onSaved).toHaveBeenCalledWith(namespace));
  expect(api.save).toHaveBeenNthCalledWith(1, {
    destination: namespace, uploadId, recordedNamespace: "recorded", overwrite: false,
  }, file, expect.any(AbortSignal));
  expect(api.save).toHaveBeenNthCalledWith(3, {
    destination: namespace, uploadId, recordedNamespace: "recorded", overwrite: true,
  }, file, expect.any(AbortSignal));
});

test("does not offer a write without a permitted destination and forwards a transport loss once", async () => {
  const { api, view } = setup();
  api.preview.mockResolvedValueOnce({ ...preview, permittedDestinations: [] });
  render(<SavedUploadImport view={view} currentNamespace="recorded" onSaved={vi.fn()} />);
  chooseFile();
  await screen.findByRole("alert");
  expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  api.save.mockRejectedValueOnce(new BrowserDisconnected());
  chooseFile();
  await selectDestination();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(view.reportLost).toHaveBeenCalledTimes(1));
  expect(api.save).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("heading", { name: "Overwrite the existing uploaded trace?" })).toBeNull();
});

test("reports partial bulk counts after an explicit confirm and preserves the cancel boundary", async () => {
  const { view } = setup();
  const deleteAll = vi.fn().mockResolvedValue({
    deletedCount: 2, failedCount: 1, error: { code: "LOCAL_STORAGE_UNAVAILABLE", message: "Scan incomplete." },
  });
  render(<LocalBulkRemoval view={view} deleteAll={deleteAll} />);
  fireEvent.click(screen.getByRole("button", { name: "Delete all locally saved uploads" }));
  await screen.findByText("Delete all locally saved uploads across every namespace?");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(deleteAll).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Delete all locally saved uploads" }));
  fireEvent.click(screen.getByRole("button", { name: "Delete all" }));
  expect(await screen.findByRole("status")).toHaveTextContent("Deleted 2. Failed 1.");
  expect(screen.getByRole("status")).toHaveTextContent("Scan incomplete.");
  expect(deleteAll).toHaveBeenCalledTimes(1);
  expect(view.reload).toHaveBeenCalledTimes(1);
});

test("renders exact size, scoped open and original links, and removes one copy", async () => {
  const { api, view } = setup();
  const detailPath = (id: string) => "/trace-storage/destination/" + id;
  render(<MemoryRouter><SavedUploadCollection view={view} namespace={namespace} detailPath={detailPath} /></MemoryRouter>);
  const row = await screen.findByRole("row", { name: /trace-1/ });
  expect(within(row).getByText("1235")).toBeInTheDocument();
  expect(within(row).getByRole("link", { name: "Open" })).toHaveAttribute("href", detailPath(uploadId));
  expect(within(row).getByRole("link", { name: "Download original" })).toHaveAttribute("href", "/fixture/raw");
  fireEvent.click(within(row).getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(view.reload).toHaveBeenCalledTimes(1));
  expect(api.remove).toHaveBeenCalledWith(namespace, uploadId, expect.any(AbortSignal));
});

test("reports the stored version mismatch with original actions and no analysis request", async () => {
  const { api, view } = setup();
  api.inspect.mockRejectedValue(new ApplicationProblem("Incompatible trace.", 409, {
    code: "INCOMPATIBLE_ARTIFACT", details: { expectedCompatibilityVersion: "new", observedCompatibilityVersion: "old" },
  }));
  const onRemoved = vi.fn();
  render(<MemoryRouter><SavedUploadDetail view={view} namespace={namespace} uploadId={uploadId}
    collectionPath="/trace-storage?namespace=destination" onRemoved={onRemoved} /></MemoryRouter>);
  await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("Expected version new. Recorded version old."));
  expect(screen.getByRole("link", { name: "Download original" })).toBeInTheDocument();
  expect(api.analysis).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  await waitFor(() => expect(onRemoved).toHaveBeenCalledTimes(1));
});

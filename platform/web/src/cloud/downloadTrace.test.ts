import { afterEach, expect, test, vi } from "vitest";
import { BrowserDisconnected } from "../app/browserTransport";
import { downloadTrace } from "./downloadTrace";

const path = "/api/cloud/v1/applications/warehouse/uploads/trace/raw";
const filename = "trace.ndjson";
const signal = new AbortController().signal;

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(window, "showSaveFilePicker");
});

function picker(sink: UnderlyingSink<Uint8Array>) {
  const createWritable = vi.fn().mockImplementation(async () => new WritableStream(sink));
  const pick = vi.fn().mockResolvedValue({ createWritable });
  Object.defineProperty(window, "showSaveFilePicker", { configurable: true, value: pick });
  return { pick, createWritable };
}

test("streams the original bytes to the chosen file without buffering a response", async () => {
  const chunk = new Uint8Array(64 * 1024);
  const count = 320;
  let generated = 0;
  let written = 0;
  const response = new Response(new ReadableStream<Uint8Array>({
    pull(controller) {
      if (generated === count) controller.close();
      else {
        const part = chunk.slice();
        part[0] = generated % 256;
        generated++;
        controller.enqueue(part);
      }
    },
  }));
  const { pick } = picker({ write(data) {
    expect(data.byteLength).toBe(chunk.length);
    expect(data[0]).toBe(written % 256);
    written++;
  } });
  const blob = vi.spyOn(response, "blob");
  const array = vi.spyOn(response, "arrayBuffer");
  const text = vi.spyOn(response, "text");
  const request = vi.fn().mockResolvedValue(response);
  await downloadTrace(request, path, filename, signal);
  expect(written).toBe(count);
  expect(pick).toHaveBeenCalledWith({ suggestedName: filename });
  expect(request).toHaveBeenCalledExactlyOnceWith(path, { signal, cache: "no-store" });
  expect(blob).not.toHaveBeenCalled();
  expect(array).not.toHaveBeenCalled();
  expect(text).not.toHaveBeenCalled();
});

test("rejects an empty download before committing a file or creating a Blob URL", async () => {
  const request = async () => new Response(new Uint8Array());
  const createURL = vi.spyOn(URL, "createObjectURL");
  await expect(downloadTrace(request, path, filename, signal)).rejects.toThrow("The trace download was empty.");
  expect(createURL).not.toHaveBeenCalled();
  const abort = vi.fn();
  const close = vi.fn();
  picker({ abort, close });
  await expect(downloadTrace(request, path, filename, signal)).rejects.toThrow("The trace download was empty.");
  expect(abort).toHaveBeenCalledOnce();
  expect(close).not.toHaveBeenCalled();
});

test("picker cancellation precedes any authenticated request", async () => {
  const { pick } = picker({});
  pick.mockRejectedValue(new DOMException("User cancelled", "AbortError"));
  const request = vi.fn();
  await downloadTrace(request, path, filename, signal);
  expect(request).not.toHaveBeenCalled();
});

test("stream failures abort the file and preserve the failure boundary", async () => {
  const abort = vi.fn();
  picker({ abort });
  const failedBody = new Response(new ReadableStream({ pull(controller) { controller.error(new Error("body interrupted")); } }));
  await expect(downloadTrace(vi.fn().mockResolvedValue(failedBody), path, filename, signal)).rejects.toBeInstanceOf(BrowserDisconnected);
  expect(abort).toHaveBeenCalledTimes(1);

  const cancelled = vi.fn();
  picker({ write() { throw new Error("disk full"); } });
  const body = new Response(new ReadableStream({ pull(controller) { controller.enqueue(new Uint8Array([1])); }, cancel: cancelled }));
  await expect(downloadTrace(vi.fn().mockResolvedValue(body), path, filename, signal)).rejects.toThrow("disk full");
  expect(cancelled).toHaveBeenCalledTimes(1);
});

test("aborts the reader and incomplete file when switching views", async () => {
  const controller = new AbortController();
  const abort = vi.fn();
  const cancel = vi.fn();
  const { createWritable } = picker({ abort });
  const hold = new Response(new ReadableStream({ cancel }));
  const pending = downloadTrace(vi.fn().mockResolvedValue(hold), path, filename, controller.signal);
  await vi.waitFor(() => expect(createWritable).toHaveBeenCalled());
  controller.abort();
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
  expect(abort).toHaveBeenCalledTimes(1);
  expect(cancel).toHaveBeenCalledTimes(1);
});

test("structured denial never opens the writable file", async () => {
  const { createWritable } = picker({});
  const request = vi.fn().mockResolvedValue(Response.json({ message: "Application access denied." }, { status: 403 }));
  await expect(downloadTrace(request, path, filename, signal)).rejects.toMatchObject({ message: "Application access denied.", status: 403 });
  expect(createWritable).not.toHaveBeenCalled();
});

test("hands off an exact Blob with a same-document URL and releases it", async () => {
  const raw = new Uint8Array([0, 128, 13, 10, 255]);
  const response = new Response(raw);
  const saved = await response.clone().blob();
  const createURL = vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:saved");
  const revokeURL = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
    expect(this.href).toBe("blob:saved");
    expect(this.download).toBe(filename);
    expect(this.isConnected).toBe(true);
  });
  await downloadTrace(vi.fn().mockResolvedValue(response), path, filename, signal);
  expect(click).toHaveBeenCalledTimes(1);
  expect(document.querySelector("a[download]")).toBeNull();
  const blob = createURL.mock.calls[0][0] as Blob;
  expect(new Uint8Array(await blob.arrayBuffer())).toEqual(new Uint8Array(await saved.arrayBuffer()));
  await vi.waitFor(() => expect(revokeURL).toHaveBeenCalledWith("blob:saved"));
});

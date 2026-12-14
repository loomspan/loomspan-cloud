import { applicationResponse, CloudDisconnected, type CloudRequest } from "./applicationApi";

type NativeSavePicker = (options: { suggestedName: string }) => Promise<{
  createWritable(): Promise<WritableStream<Uint8Array>>;
}>;

export async function downloadTrace(request: CloudRequest, path: string, filename: string, signal: AbortSignal) {
  const browser = window as Window & { showSaveFilePicker?: NativeSavePicker };
  signal.throwIfAborted();
  if (typeof browser.showSaveFilePicker === "function") {
    let file: Awaited<ReturnType<NativeSavePicker>>;
    try {
      file = await browser.showSaveFilePicker({ suggestedName: filename });
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      throw error;
    }
    signal.throwIfAborted();
    const response = await applicationResponse(request, path, { signal, cache: "no-store" });
    if (!response.body) throw new Error("The trace download was empty.");
    const body = response.body;
    let destination: WritableStream<Uint8Array>;
    try {
      destination = await file.createWritable();
    } catch (error) {
      await body.cancel().catch(() => {});
      throw error;
    }

    // Preserve the read error separately from a local write failure.
    const reader = body.getReader();
    let received = false;
    const stream = new ReadableStream<Uint8Array>({
      async pull(controller) {
        let chunk: ReadableStreamReadResult<Uint8Array>;
        try {
          chunk = await reader.read();
        } catch (error) {
          controller.error(signal.aborted ? error : new CloudDisconnected());
          return;
        }
        if (chunk.done) {
          if (!received) controller.error(new Error("The trace download was empty."));
          else controller.close();
          return;
        }
        received ||= chunk.value.byteLength > 0;
        controller.enqueue(chunk.value);
      },
      cancel: (reason) => reader.cancel(reason),
    });
    try {
      await stream.pipeTo(destination, { signal });
    } finally {
      reader.releaseLock();
    }
    return;
  }

  const response = await applicationResponse(request, path, { signal, cache: "no-store" });
  let blob: Blob;
  try {
    blob = await response.blob();
  } catch (error) {
    if (signal.aborted) throw error;
    throw new CloudDisconnected();
  }
  signal.throwIfAborted();
  if (!blob.size) throw new Error("The trace download was empty.");
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.append(link);
  try {
    link.click();
  } finally {
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 0);
  }
}

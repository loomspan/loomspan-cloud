import { useEffect, useEffectEvent, useState } from "react";
import { ApplicationProblem } from "./applicationApi";
import { BrowserDisconnected } from "../app/browserTransport";

type ReadResult<T> = { data: T; error?: never } | { data?: T; error: unknown };

export function useApplicationResource<T>(
  scope: string, refresh: number, enabled: boolean,
  load: (signal: AbortSignal) => Promise<T>, reportLost: () => void, interval?: number, retainOnUnavailable = false,
) {
  const [read, setRead] = useState<{ scope: string; refresh: number; result: ReadResult<T> }>();
  const readResource = useEffectEvent(load);
  const disconnect = useEffectEvent(reportLost);
  const keepLastSuccess = useEffectEvent((error: unknown) =>
    retainOnUnavailable && error instanceof ApplicationProblem && error.status !== undefined && error.status >= 500);
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    let timer: number | undefined;
    const { signal } = controller;
    async function run() {
      try {
        const data = await readResource(signal);
        if (!signal.aborted) setRead({ scope, refresh, result: { data } });
      } catch (error) {
        if (!signal.aborted) {
          if (error instanceof BrowserDisconnected) disconnect();
          else {
            const retain = keepLastSuccess(error);
            setRead((prior) => ({
              scope, refresh, result: { error, data: retain && prior?.scope === scope ? prior.result.data : undefined },
            }));
          }
        }
      } finally {
        if (!signal.aborted && interval !== undefined) timer = window.setTimeout(() => void run(), interval);
      }
    }
    void run();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [enabled, interval, refresh, scope]);

  const result = read?.scope === scope ? read.result : undefined;
  return { data: result?.data, error: result?.error, fresh: enabled && read?.scope === scope && read.refresh === refresh };
}

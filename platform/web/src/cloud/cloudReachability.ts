import { useCallback, useEffect, useRef, useState } from "react";
import { isGatewayFailure } from "./applicationApi";

export function useCloudReachability(reload: (recovered: boolean) => void) {
  const [disconnected, setDisconnected] = useState(false);
  const lost = useRef(false);
  const lossGeneration = useRef(0);
  const schedule = useRef<(refresh?: boolean) => void>(() => undefined);
  const reportLost = useCallback(() => {
    lossGeneration.current += 1;
    lost.current = true;
    setDisconnected(true);
    schedule.current();
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    let timer: number | undefined;
    let running = false;
    let focused = false;
    const signal = controller.signal;

    async function probe(refresh = false) {
      focused ||= refresh;
      if (running || signal.aborted) return;
      window.clearTimeout(timer);
      running = true;
      const generation = lossGeneration.current;
      try {
        const response = await fetch("/api/browser/profile", {
          cache: "no-store",
          redirect: "error",
          signal: AbortSignal.any([signal, AbortSignal.timeout(5_000)]),
        });
        if (isGatewayFailure(response)) throw new Error("Gateway unavailable");
        if (response.ok) {
          const profile: unknown = await response.json();
          if (!signal.aborted && generation === lossGeneration.current &&
              profile && typeof profile === "object" && "profile" in profile && profile.profile === "cloud") {
            const recovered = lost.current;
            const shouldReload = recovered || focused;
            focused = false;
            lost.current = false;
            setDisconnected(false);
            if (shouldReload) reload(recovered);
          }
        }
      } catch {
        if (!signal.aborted) {
          lost.current = true;
          setDisconnected(true);
        }
      } finally {
        running = false;
        if (!signal.aborted) {
          const delay = generation !== lossGeneration.current ? 0 : lost.current ? 2_000 : 15_000;
          timer = window.setTimeout(() => void probe(), delay);
        }
      }
    }

    const onFocus = () => void probe(true);
    schedule.current = (refresh) => void probe(refresh);
    window.addEventListener("focus", onFocus);
    window.addEventListener("online", onFocus);
    void probe();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("online", onFocus);
      schedule.current = () => undefined;
    };
  }, [reload]);

  return { disconnected, reportLost };
}

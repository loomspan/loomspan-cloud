import { useCallback, useEffect, useRef, useState } from "react";

export function useBrowserReachability(expectedProfile: "cloud" | "console-only",
  reload: (recovered: boolean, signal: AbortSignal) => void | Promise<void>,
) {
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
      const attempt = AbortSignal.any([signal, AbortSignal.timeout(5_000)]);
      try {
        const response = await fetch("/api/browser/profile", {
          cache: "no-store",
          redirect: "error",
          signal: attempt,
        });
        if (!response.ok) throw new Error("Browser profile unavailable");
        const profile: unknown = await response.json();
        if (!profile || typeof profile !== "object" || !("profile" in profile) || profile.profile !== expectedProfile) {
          throw new Error("Unexpected browser profile");
        }
        if (signal.aborted || generation !== lossGeneration.current) return;
        const recovered = lost.current;
        const shouldReload = recovered || focused;
        focused = false;
        if (shouldReload) await reload(recovered, attempt);
        if (signal.aborted || generation !== lossGeneration.current) return;
        lost.current = false;
        setDisconnected(false);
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
  }, [expectedProfile, reload]);

  return { disconnected, reportLost };
}

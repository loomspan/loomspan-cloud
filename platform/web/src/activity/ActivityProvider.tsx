import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useReducer,
  useRef,
} from "react";
import {
  BrowserAPIError,
  fetchRecentActivities,
  openActivityStream,
  type ActivityStreamCallbacks,
} from "../api/client";
import type { Activity, ConnectionFact, Continuity, RecentActivityResponse } from "../api/contracts";
import { useBrowserSession } from "../security/BrowserSessionProvider";
import { useTarget } from "../target/TargetProvider";
import { useOptionalObservability } from "../observability/ObservabilityProvider";
import {
  activityReducer,
  initialActivityState,
  type ActivityState,
} from "./reducer";

type ActivityContextValue = ActivityState & {
  loadRecent: (cursor?: string) => Promise<void>;
};

const authoritativeRefreshDelayMillis = 250;

type AuthoritativeRefresh = {
  instance?: boolean;
  activeExecutions?: boolean;
  recoverExecutions?: boolean;
  traces?: boolean;
};

const ActivityContext = createContext<ActivityContextValue | undefined>(undefined);

export function ActivityProvider({ children }: { children: ReactNode }) {
  const { target, scopeGeneration } = useTarget();
  const session = useBrowserSession();
  const tabId = session.status === "paired" ? session.bootstrap.tabId : null;
  const csrfToken = session.status === "paired" ? session.bootstrap.csrfToken : null;
  const connected = target.status.targetConnection === "REACHABLE" &&
    target.status.targetAuthentication === "ESTABLISHED";
  const transport = useMemo<ActivityTransport>(() => ({
    open: (callbacks, cursor) => openActivityStream(callbacks, { tabId: tabId!, csrfToken: csrfToken! }, cursor),
    recent: (cursor) => fetchRecentActivities(cursor ? { cursor } : undefined, tabId && csrfToken ? { tabId, csrfToken } : undefined),
  }), [tabId, csrfToken]);
  return <ScopedActivityProvider transport={transport} enabled={connected && !!tabId && !!csrfToken}
    scopeId={target.status.targetScopeId ?? null} scopeGeneration={scopeGeneration}>{children}</ScopedActivityProvider>;
}

export type ActivityTransport = {
  open(callbacks: ActivityStreamCallbacks, cursor?: string): () => void;
  recent(cursor?: string, signal?: AbortSignal): Promise<RecentActivityResponse>;
  onAccessLost?(error: BrowserAPIError): void;
};

export function ScopedActivityProvider({ children, transport, enabled, scopeId, scopeGeneration = 0 }: {
  children: ReactNode;
  transport: ActivityTransport;
  enabled: boolean;
  scopeId: string | null;
  scopeGeneration?: number;
}) {
  const observability = useOptionalObservability();
  const loadInstance = observability?.loadInstance;
  const loadActiveExecutions = observability?.loadActiveExecutions;
  const loadTraces = observability?.loadTraces;
  const [state, dispatch] = useReducer(activityReducer, initialActivityState);
  const generationRef = useRef(0);
  const lastCursorRef = useRef<string | null>(null);
  const intervalRef = useRef<string | null>(null);
  const closeStreamRef = useRef<(() => void) | null>(null);
  const openStreamRef = useRef<(() => void) | null>(null);
  const resyncingRef = useRef(false);
  const recoveryNeeded = useRef(false);
  const recentRequest = useRef<AbortController | null>(null);
  const authoritativeRefreshTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingAuthoritativeRefreshRef = useRef<AuthoritativeRefresh>({});
  useEffect(() => {
    generationRef.current++;
    lastCursorRef.current = null;
    intervalRef.current = null;
    resyncingRef.current = false;
    recoveryNeeded.current = false;
    recentRequest.current?.abort();
    dispatch({ type: "reset" });
    if (closeStreamRef.current) {
      closeStreamRef.current();
      closeStreamRef.current = null;
    }
    if (authoritativeRefreshTimerRef.current) {
      clearTimeout(authoritativeRefreshTimerRef.current);
      authoritativeRefreshTimerRef.current = null;
    }
    pendingAuthoritativeRefreshRef.current = {};
  }, [scopeId, scopeGeneration]);

  useEffect(() => () => {
    generationRef.current++;
    resyncingRef.current = false;
    recoveryNeeded.current = false;
    recentRequest.current?.abort();
    openStreamRef.current = null;
    if (closeStreamRef.current) {
      closeStreamRef.current();
      closeStreamRef.current = null;
    }
    if (authoritativeRefreshTimerRef.current) {
      clearTimeout(authoritativeRefreshTimerRef.current);
      authoritativeRefreshTimerRef.current = null;
    }
    pendingAuthoritativeRefreshRef.current = {};
  }, []);

  const queueAuthoritativeRefresh = useCallback((requested: AuthoritativeRefresh) => {
    pendingAuthoritativeRefreshRef.current = {
      instance: pendingAuthoritativeRefreshRef.current.instance || requested.instance,
      activeExecutions: pendingAuthoritativeRefreshRef.current.activeExecutions ||
        requested.activeExecutions,
      recoverExecutions: pendingAuthoritativeRefreshRef.current.recoverExecutions ||
        requested.recoverExecutions,
      traces: pendingAuthoritativeRefreshRef.current.traces || requested.traces,
    };
    if (authoritativeRefreshTimerRef.current) return;
    authoritativeRefreshTimerRef.current = setTimeout(() => {
      authoritativeRefreshTimerRef.current = null;
      const pending = pendingAuthoritativeRefreshRef.current;
      pendingAuthoritativeRefreshRef.current = {};
      if (pending.instance) void loadInstance?.();
      if (pending.activeExecutions) {
        if (transport.onAccessLost) void loadActiveExecutions?.(undefined, pending.recoverExecutions ? "recovery" : "background");
        else void loadActiveExecutions?.();
      }
      if (pending.traces) void loadTraces?.();
      if (pending.activeExecutions && transport.onAccessLost) {
        dispatch({ type: "baseline-refreshed", observedAt: new Date().toISOString() });
      }
    }, authoritativeRefreshDelayMillis);
  }, [loadInstance, loadActiveExecutions, loadTraces, transport]);

  const reportError = useCallback((error: unknown, message: string, kind: "stream-error" | "recent-error") => {
    const problem = error instanceof BrowserAPIError ? error
      : new BrowserAPIError("CONSOLE_ERROR", error instanceof Error ? error.message : message, 0);
    if (transport.onAccessLost && [401, 403, 404].includes(problem.status)) {
      dispatch({ type: "reset" });
      transport.onAccessLost(problem);
      return;
    }
    dispatch({ type: kind, error: problem });
  }, [transport]);

  const recoverStream = useCallback(async () => {
    if (resyncingRef.current) return;
    resyncingRef.current = true;
    const generation = generationRef.current;
    recentRequest.current?.abort();
    const request = new AbortController();
    recentRequest.current = request;
    try {
      const response = await transport.recent(undefined, request.signal);
      if (request.signal.aborted || generation !== generationRef.current) return;
      const latest = response.items.at(-1);
      lastCursorRef.current =
        response.resumeCursor ?? latest?.cursor ?? response.continuity?.lastCursor ?? null;
      intervalRef.current = response.continuity?.intervalId ?? null;
      dispatch({
        type: "recent-success",
        items: response.items,
        hasMore: response.hasMore,
        nextCursor: response.nextCursor,
        append: false,
        continuity: response.continuity,
        coverage: response.coverage,
        resumeCursor: response.resumeCursor,
      });
      queueAuthoritativeRefresh({ instance: true, activeExecutions: true, recoverExecutions: true, traces: true });
      resyncingRef.current = false;
      recoveryNeeded.current = false;
      openStreamRef.current?.();
    } catch (error) {
      if (request.signal.aborted || generation !== generationRef.current) return;
      resyncingRef.current = false;
      reportError(error, "Failed to resynchronize live activity.", "stream-error");
    }
  }, [transport, queueAuthoritativeRefresh, reportError]);

  const openStream = useCallback(() => {
    if (!enabled) return;
    if (closeStreamRef.current) {
      closeStreamRef.current();
      closeStreamRef.current = null;
    }
    const close = transport.open(
      {
        onActivity: (activity: Activity) => {
          lastCursorRef.current = activity.cursor;
          dispatch({ type: "stream-activity", activity });
          const executionStarted = activity.kind === "TRACE_STARTED";
          const traceCompleted = activity.kind === "TRACE_COMPLETED";
          const executionEnded = traceCompleted ||
            activity.kind === "EXECUTION_OBSERVATION_ENDED";
          queueAuthoritativeRefresh({
            activeExecutions: true,
            instance: executionStarted || executionEnded,
            traces: traceCompleted,
          });
        },
        onConnection: (fact: ConnectionFact) => {
          if (fact.reason === "application_access_unavailable") {
            closeStreamRef.current?.();
            closeStreamRef.current = null;
            reportError(new BrowserAPIError("CONSOLE_ERROR", "Could not verify access to the application. Retry the request.", 503),
              "Could not verify access to the application.", "stream-error");
            return;
          }
          if (fact.reason === "application_access_lost") {
            closeStreamRef.current?.();
            transport.onAccessLost?.(new BrowserAPIError("TARGET_ACCESS_BLOCKED", "Access to execution diagnostics ended.", 403));
            return;
          }
          dispatch({ type: "stream-connection", fact });
          if (fact.connected) {
            dispatch({ type: "stream-connected" });
            if (!transport.onAccessLost || fact.reason === "upstream_resumed") {
              queueAuthoritativeRefresh({ instance: true, activeExecutions: true, recoverExecutions: true, traces: true });
            }
          }
        },
        onContinuity: (continuity: Continuity) => {
          if (intervalRef.current !== continuity.intervalId && (intervalRef.current != null || !transport.onAccessLost)) {
            lastCursorRef.current = null;
          }
          intervalRef.current = continuity.intervalId;
          dispatch({ type: "stream-continuity", continuity });
          if (transport.onAccessLost) dispatch({ type: "stream-opened" });
        },
        onReplayGap: (reason: string) => {
          if (resyncingRef.current) return;
          if (closeStreamRef.current) {
            closeStreamRef.current();
            closeStreamRef.current = null;
          }
          dispatch({ type: "stream-replay-gap", reason });
          recoveryNeeded.current = Boolean(transport.onAccessLost);
          void recoverStream();
        },
        onBaselineRefreshed: (observedAt?: string) => {
          dispatch({
            type: "baseline-refreshed",
            observedAt: observedAt ?? new Date().toISOString(),
          });
          queueAuthoritativeRefresh({
            instance: true,
            activeExecutions: true,
            traces: true,
          });
        },
        onError: (error: Error) => {
          if (resyncingRef.current) return;
          reportError(error, "Failed to follow live activity.", "stream-error");
        },
        onClose: () => {
          if (resyncingRef.current) return;
          dispatch({ type: "stream-closed" });
        },
      },
      lastCursorRef.current ?? undefined,
    );
    closeStreamRef.current = close;
  }, [enabled, transport, queueAuthoritativeRefresh, reportError, recoverStream]);
  openStreamRef.current = openStream;

  useEffect(() => {
    if (!enabled) {
      if (closeStreamRef.current) {
        closeStreamRef.current();
        closeStreamRef.current = null;
      }
      return;
    }
    queueAuthoritativeRefresh({ instance: true });
    openStream();
    return () => {
      if (closeStreamRef.current) {
        closeStreamRef.current();
        closeStreamRef.current = null;
      }
    };
  }, [enabled, scopeId, scopeGeneration, openStream, queueAuthoritativeRefresh]);

  useEffect(() => {
    if (state.reconnectAttempt <= 0 || !enabled) return;
    const delay = Math.min(1000 * 2 ** (state.reconnectAttempt - 1), 30_000);
    const retryRecovery = recoveryNeeded.current;
    const timer = setTimeout(() => {
      if (retryRecovery) {
        if (recoveryNeeded.current) void recoverStream();
      } else {
        openStream();
      }
    }, delay);
    return () => clearTimeout(timer);
  }, [state.reconnectAttempt, enabled, openStream, recoverStream]);

  const loadRecent = useCallback(async (cursor?: string) => {
    if (recoveryNeeded.current) return recoverStream();
    if (resyncingRef.current) return;
    const gen = generationRef.current;
    recentRequest.current?.abort();
    const request = new AbortController();
    recentRequest.current = request;
    dispatch({ type: "recent-loading" });
    try {
      const response = await transport.recent(cursor, request.signal);
      if (request.signal.aborted || gen !== generationRef.current) return;
      dispatch({
        type: "recent-success",
        items: response.items,
        hasMore: response.hasMore,
        nextCursor: response.nextCursor,
        append: cursor != null,
        continuity: response.continuity,
        coverage: response.coverage,
        resumeCursor: response.resumeCursor,
      });
    } catch (error) {
      if (request.signal.aborted || gen !== generationRef.current) return;
      reportError(error, "Failed to load recent activities.", "recent-error");
    }
  }, [transport, reportError, recoverStream]);

  const value = useMemo<ActivityContextValue>(
    () => ({ ...state, loadRecent }),
    [state, loadRecent],
  );

  return (
    <ActivityContext.Provider value={value}>
      {children}
    </ActivityContext.Provider>
  );
}

export function useActivity() {
  const value = useContext(ActivityContext);
  if (!value) throw new Error("ActivityProvider is missing");
  return value;
}

export function useOptionalActivity() {
  return useContext(ActivityContext);
}

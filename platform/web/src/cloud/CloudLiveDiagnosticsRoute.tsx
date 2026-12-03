import { useCallback, useMemo, useRef, useState } from "react";
import { Outlet, useOutletContext, useParams } from "react-router";
import { ScopedActivityProvider } from "../activity/ActivityProvider";
import { LiveActivity } from "../activity/LiveActivity";
import type { BrowserAPIError } from "../api/client";
import { ScopedActiveExecutionDetailView } from "../observability/ActiveExecutionDetail";
import { ActiveExecutions } from "../observability/ActiveExecutions";
import { ScopedActiveExecutionsProvider } from "../observability/ObservabilityProvider";
import { browserApplicationPath } from "./applicationApi";
import { useCloudApplication } from "./CloudApplicationWorkspace";
import { cloudLiveDiagnostics, diagnosticBrowserError } from "./liveDiagnosticsApi";

type DiagnosticViews = {
  listPath: string;
  readDetail: ReturnType<typeof cloudLiveDiagnostics>["detail"];
  reportError(error: unknown): BrowserAPIError;
};

export function CloudLiveDiagnosticsRoute() {
  const { applicationId = "" } = useParams();
  const workspace = useCloudApplication();
  const { request, discovered, discoveryAvailable, discoveryResolved, disconnected, reloadDiscovery } = workspace;
  const [accessError, setAccessError] = useState<BrowserAPIError | null>(null);
  const requestRef = useRef(request);
  requestRef.current = request;
  const reportError = useCallback((error: unknown) => {
    const problem = diagnosticBrowserError(error);
    if (problem.code === "TARGET_ACCESS_BLOCKED") {
      setAccessError(problem);
    }
    return problem;
  }, []);
  const transport = useMemo(() => cloudLiveDiagnostics((path, init) => requestRef.current(path, init), applicationId, setAccessError),
    [applicationId]);
  if (accessError) {
    return <section className="overview-card">
      <p role="alert">{accessError.message}</p>
      <button type="button" onClick={() => { reloadDiscovery(); setAccessError(null); }}>Retry diagnostics</button>
    </section>;
  }
  if (discoveryAvailable && (!discovered || discovered.role === "Caller")) {
    return <p role="alert">You do not have permission for this application operation.</p>;
  }
  if (!discoveryResolved || !discoveryAvailable || disconnected) {
    return <section className="overview-card">
      <p role="status">{discoveryResolved ? "Execution diagnostics are temporarily unavailable." : "Loading execution diagnostics…"}</p>
      {discoveryResolved && <button type="button" onClick={reloadDiscovery}>Retry diagnostics</button>}
    </section>;
  }
  const listPath = browserApplicationPath(applicationId, "active-executions");
  const views: DiagnosticViews = { listPath, readDetail: transport.detail, reportError };
  return <ScopedActiveExecutionsProvider read={transport.list} onError={reportError}>
    <ScopedActivityProvider transport={transport.activity} enabled scopeId={applicationId}>
      <Outlet context={views} />
    </ScopedActivityProvider>
  </ScopedActiveExecutionsProvider>;
}

export function CloudActiveExecutions() {
  const { listPath } = useOutletContext<DiagnosticViews>();
  return <>
    <ActiveExecutions executionPath={(sessionId) => listPath + "/" + encodeURIComponent(sessionId)} />
    <LiveActivity applicationScoped />
  </>;
}

export function CloudActiveExecutionDetail() {
  const { listPath, readDetail, reportError } = useOutletContext<DiagnosticViews>();
  return <ScopedActiveExecutionDetailView listPath={listPath} loadDetail={readDetail} recoverError={reportError} />;
}

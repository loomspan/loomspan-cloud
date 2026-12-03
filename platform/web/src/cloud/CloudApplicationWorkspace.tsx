import { createContext, Fragment, useCallback, useContext, useId, useState } from "react";
import { NavLink, useMatch, useNavigate, useOutlet } from "react-router";
import {
  applicationJSON, applicationListPath, browserApplicationPath, type CloudRequest, type DiscoveredApplication,
} from "./applicationApi";
import { CloudSignInPage, CloudSignOut } from "./CloudSignInPage";
import { useCloudSession } from "./CloudSessionProvider";
import { useBrowserReachability } from "../app/browserReachability";
import { useApplicationResource } from "./useApplicationResource";

const workspacePollMs = 15_000;

type ApplicationWorkspace = {
  request: CloudRequest;
  discovered: DiscoveredApplication | undefined;
  discoveryResolved: boolean;
  discoveryAvailable: boolean;
  disconnected: boolean;
  refresh: number;
  recovery: number;
  reload(): void;
  reloadDiscovery(): void;
  reportLost(): void;
};

const WorkspaceContext = createContext<ApplicationWorkspace | undefined>(undefined);

export function useCloudApplication() {
  const workspace = useContext(WorkspaceContext);
  if (!workspace) throw new Error("Cloud application workspace is required");
  return workspace;
}

type WorkspaceHome = { to: string; label: string };

export function CloudApplicationWorkspace({ home }: { home: WorkspaceHome }) {
  const { state } = useCloudSession();
  if (state.status !== "signed-in") return <CloudSignInPage />;
  return <SignedInWorkspace key={state.identity.email} email={state.identity.email} home={home} />;
}

function SignedInWorkspace({ email, home }: { email: string; home: WorkspaceHome }) {
  const { authenticatedFetch } = useCloudSession();
  const [refresh, setRefresh] = useState(0);
  const [recovery, setRecovery] = useState(0);
  const [discover, setDiscover] = useState(0);
  const reload = useCallback(() => {
    setRefresh((old) => old + 1);
    setDiscover((old) => old + 1);
  }, []);
  const reloadDiscovery = useCallback(() => setDiscover((old) => old + 1), []);
  const reloadReachableView = useCallback((recovered: boolean) => {
    if (recovered) setRecovery((old) => old + 1);
    reload();
  }, [reload]);
  const { disconnected, reportLost } = useBrowserReachability("cloud", reloadReachableView);
  const onHistory = !!useMatch("/applications/:applicationId/history");
  const discovery = useApplicationResource(email, discover, !disconnected,
    (signal) => applicationJSON<{ applications: DiscoveredApplication[] }>(authenticatedFetch, applicationListPath, { signal }),
    reportLost, workspacePollMs, onHistory);
  const apps = discovery.data?.applications ?? [];
  const applicationId = useMatch("/applications/:applicationId/*")?.params.applicationId;
  const selected = apps.find((app) => app.applicationId === applicationId);
  const navigate = useNavigate();
  const view = useOutlet();
  const picker = useId();

  return <WorkspaceContext.Provider value={{
    request: authenticatedFetch, discovered: selected, discoveryResolved: !!(discovery.data || discovery.error),
    discoveryAvailable: !!discovery.data,
    disconnected, refresh, recovery, reload, reloadDiscovery, reportLost,
  }}>
    <div className="cloud-workspace">
      <header className="foundation-card cloud-workspace-header">
        <div>
          <h1>Loomspan Cloud</h1>
          <p>Signed in as {email}</p>
        </div>
        <CloudSignOut />
      </header>
      {disconnected && <p role="status" className="foundation-card cloud-connection-notice">Disconnected</p>}
      <section className="foundation-card cloud-application-picker" aria-label="Application picker">
        <div className="cloud-picker-control">
          <label htmlFor={picker}>Application</label>
          <select id={picker} value={selected?.applicationId ?? ""} disabled={!apps.length}
            onChange={(event) => {
              const id = event.target.value;
              void navigate(id ? browserApplicationPath(id, "documentation") : home.to);
            }}>
            <option value="">Select an application</option>
            {apps.map((app) => <option key={app.applicationId} value={app.applicationId}>{app.namespace}</option>)}
          </select>
        </div>
        {selected && <p>{selected.role}</p>}
        {!!discovery.error && <div>
          <p role="alert">{errorMessage(discovery.error)}</p>
          <button type="button" onClick={reloadDiscovery} disabled={disconnected}>Retry applications</button>
        </div>}
        {!disconnected && !discovery.data && !discovery.error && <p role="status">Loading applications…</p>}
        {discovery.data && !apps.length && <p>No applications available.</p>}
        <nav aria-label="Cloud applications">
          <NavLink to={home.to} end>{home.label}</NavLink>
          {selected && <NavLink to={browserApplicationPath(selected.applicationId, "documentation")}>Documentation</NavLink>}
          {selected && (selected.role === "Owner" || selected.role === "Manager") &&
            <>
              <NavLink to={browserApplicationPath(selected.applicationId, "management")}>Management</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "history")}>History</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "active-executions")}>Active Executions</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "runs")}>Run History</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "trace-storage")}>Trace Storage</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "quotas")}>Quota</NavLink>
            </>}
        </nav>
      </section>
      <Fragment key={JSON.stringify([applicationId, selected?.role])}>{view}</Fragment>
    </div>
  </WorkspaceContext.Provider>;
}

export function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : "Loomspan Cloud could not complete the request.";
}

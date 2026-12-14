import { createContext, useCallback, useContext, useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from "react";
import { NavLink, useLocation, useMatch, useNavigate, useOutlet } from "react-router";
import logo from "../assets/loomspan-logo.png";
import { BrowserDisconnected } from "../app/browserTransport";
import {
  applicationJSON, applicationListPath, browserApplicationPath, createApplication, type CloudRequest, type DiscoveredApplication,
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

const ReviewContext = createContext<{
  revision: string | undefined;
  review(id: string | undefined): void;
} | undefined>(undefined);

function ApplicationScope({ children }: { children: ReactNode }) {
  // Only the ID follows the user to Variables and back. Reports and consent stay local to Management.
  const [revision, review] = useState<string>();
  return <ReviewContext.Provider value={{ revision, review }}>{children}</ReviewContext.Provider>;
}

export function usePackReview() {
  const value = useContext(ReviewContext);
  if (!value) throw new Error("Application scope is required");
  return value;
}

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
  const onManagement = !!useMatch("/applications/:applicationId/management");
  const onVariables = !!useMatch("/applications/:applicationId/variables");
  // A transient list failure must not reset the role-keyed review or discard a publication outcome.
  const discovery = useApplicationResource(email, discover, !disconnected,
    (signal) => applicationJSON<{ applications: DiscoveredApplication[] }>(authenticatedFetch, applicationListPath, { signal }),
    reportLost, workspacePollMs, onHistory || onManagement || onVariables);
  const apps = discovery.data?.applications ?? [];
  const applicationId = useMatch("/applications/:applicationId/*")?.params.applicationId;
  const selected = apps.find((app) => app.applicationId === applicationId);
  const navigate = useNavigate();
  const view = useOutlet();
  const picker = useId();
  const location = useLocation();
  const welcome = !!discovery.data && !apps.length && !discovery.error;

  return <WorkspaceContext.Provider value={{
    request: authenticatedFetch, discovered: selected, discoveryResolved: !!(discovery.data || discovery.error),
    discoveryAvailable: !!discovery.data,
    disconnected, refresh, recovery, reload, reloadDiscovery, reportLost,
  }}>
    <div className="cloud-workspace">
      <header className="foundation-card cloud-workspace-header">
        <h1><img src={logo} alt="Loomspan" width={520} height={134} /> Cloud</h1>
        <p>Signed in as {email}</p>
        <CloudSignOut />
      </header>
      {disconnected && <p role="status" className="foundation-card cloud-connection-notice">Disconnected</p>}
      <section className="foundation-card cloud-application-picker" aria-label="Application picker">
        {apps.length > 0 && <div className="cloud-picker-control">
          <label htmlFor={picker}>Application</label>
          <select id={picker} value={selected?.applicationId ?? ""}
            onChange={(event) => {
              const id = event.target.value;
              void navigate(id ? browserApplicationPath(id, "documentation") : home.to);
            }}>
            <option value="">Select an application</option>
            {apps.map((app) => <option key={app.applicationId} value={app.applicationId}>{app.namespace}</option>)}
          </select>
        </div>}
        {selected && <p>{selected.role}</p>}
        {!!discovery.error && <div>
          <p role="alert">{errorMessage(discovery.error)}</p>
          <button type="button" onClick={reloadDiscovery} disabled={disconnected}>Retry applications</button>
        </div>}
        {!disconnected && !discovery.data && !discovery.error && <p role="status">Loading applications…</p>}
        {applicationId && discovery.data && !apps.length && <p>No applications available.</p>}
        {!applicationId && <ApplicationCreator key={location.key} welcome={welcome} />}
        {location.state?.existingApplication === applicationId && selected &&
          <p role="status">You already own {selected.namespace}. Opened the existing application.</p>}
        {applicationId && <nav aria-label="Cloud applications">
          <NavLink to={home.to} end>{home.label}</NavLink>
          {selected && <NavLink to={browserApplicationPath(selected.applicationId, "documentation")}>Documentation</NavLink>}
          {selected && (selected.role === "Owner" || selected.role === "Manager") &&
            <>
              <NavLink to={browserApplicationPath(selected.applicationId, "management")}>Management</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "variables")}>Variables</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "history")}>History</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "active-executions")}>Active Executions</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "runs")}>Run History</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "trace-storage")}>Trace Storage</NavLink>
              <NavLink to={browserApplicationPath(selected.applicationId, "quotas")}>Quota</NavLink>
            </>}
        </nav>}
      </section>
      <ApplicationScope key={JSON.stringify([applicationId, selected?.role])}>{view}</ApplicationScope>
    </div>
  </WorkspaceContext.Provider>;
}

function ApplicationCreator({ welcome }: { welcome: boolean }) {
  const { request, disconnected, reportLost, reloadDiscovery } = useCloudApplication();
  const navigate = useNavigate();
  const hint = useId();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState("");
  const active = useRef<AbortController | null>(null);
  useEffect(() => () => active.current?.abort(), []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (active.current || disconnected) return;
    const slug = String(new FormData(event.currentTarget).get("slug"));
    const controller = new AbortController();
    active.current = controller;
    setPending(true);
    setNotice("");
    try {
      const app = await createApplication(request, slug, controller.signal);
      if (controller.signal.aborted) return;
      reloadDiscovery();
      void navigate(browserApplicationPath(app.applicationId, "management"), {
        state: app.existing ? { existingApplication: app.applicationId } : null,
      });
    } catch (error) {
      if (controller.signal.aborted) return;
      if (error instanceof BrowserDisconnected) reportLost();
      setNotice(errorMessage(error));
    } finally {
      active.current = null;
      setPending(false);
    }
  }

  if (open) return <form className="cloud-create" onSubmit={(event) => void submit(event)}>
    <h2>Create application</h2>
    <label>Application slug
      <input name="slug" required autoFocus autoCapitalize="none" spellCheck={false} disabled={pending}
        placeholder="sales-reports" aria-describedby={hint} pattern="[a-z0-9]+(-[a-z0-9]+)*" />
    </label>
    <p id={hint}>Use lowercase letters, numbers and single hyphens between words. Loomspan adds your owner prefix
      to form a namespace like <code>u42-sales-reports</code>. If you already own this slug, we’ll open that application.</p>
    {notice && <p role="alert">{notice}</p>}
    <div>
      <button type="submit" disabled={pending || disconnected}>{pending ? "Creating…" : "Create application"}</button>
      <button type="button" disabled={pending} onClick={() => { setOpen(false); setNotice(""); }}>Cancel</button>
    </div>
  </form>;

  const action = <button type="button" className="cloud-create-action" disabled={disconnected} onClick={() => setOpen(true)}>
    <span aria-hidden="true">+</span> Create application
  </button>;
  if (!welcome) return action;
  return <div className="cloud-welcome">
    <svg aria-hidden="true" viewBox="0 0 48 48" width="48" height="48" fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round">
      <path d="M24 5 45 16 24 27 3 16Z" fill="var(--bf-accent-soft)" />
      <path d="m3 24 21 11 21-11" />
      <path d="m3 32 21 11 21-11" stroke="var(--bf-violet)" />
    </svg>
    <h2>Welcome to Loomspan Cloud</h2>
    <p>Create your first application to upload a skill pack, configure it and publish it.</p>
    {action}
  </div>;
}

export function errorMessage(error: unknown) {
  return error instanceof Error ? error.message : "Loomspan Cloud could not complete the request.";
}

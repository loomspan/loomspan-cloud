import { type ReactNode, useEffect } from "react";
import { NavLink, Outlet } from "react-router";
import { PairingPage } from "../security/PairingPage";
import { useBrowserSession } from "../security/BrowserSessionProvider";
import { TargetProvider, useTarget } from "../target/TargetProvider";
import { ObservabilityProvider, useObservability } from "../observability/ObservabilityProvider";
import { ActivityProvider } from "../activity/ActivityProvider";
import type { InstanceStatus } from "../api/contracts";
import type { ConsoleModule } from "./modules";
import logo from "../assets/loomspan-logo.png";

export function App({ modules }: { modules: readonly ConsoleModule[] }) {
  const activeExecutionsLink = modules.flatMap((module) => module.navigation).find((item) => item.activeExecutionContext);
  const session = useBrowserSession();
  const brand = (
    <h1 className="brand">
      <img src={logo} alt="loomspan Console" width={520} height={134} />
    </h1>
  );
  if (session.status !== "paired") {
    return (
      <main className="auth-shell" id="main-content">
        <div className="auth-card">
          {brand}
          <p className="product">Developer console</p>
          <PairingPage />
        </div>
      </main>
    );
  }
  return (
    <div className="app-frame">
      <a className="skip-link" href="#main-content">Skip to content</a>
      <header className="sidebar">
        {brand}
        <p className="product">Developer console</p>
        <nav className="global-nav" aria-label="Console">
          {modules.filter((module) => module.navigation.length > 0).map((module) => (
            <NavigationModule key={module.id} module={module} />
          ))}
        </nav>
        <footer className="sidebar-footer">
          <span className="workspace-path">
            <span className="sidebar-footer-label">Verified workspace</span>
            <code title={session.bootstrap.workspacePath}>{session.bootstrap.workspacePath}</code>
          </span>
          <span className="build-meta">
            <span className="sidebar-footer-label">Console</span>
            <code data-testid="console-version">{session.bootstrap.consoleVersion}</code>
          </span>
        </footer>
      </header>
      <main className="shell-main" id="main-content">
        <TargetProvider initial={session.bootstrap.target} defaults={session.bootstrap.targetFormDefaults}>
          <ObservabilityProvider>
            <ActivityProvider>
              <ConsoleWorkspace activeExecutionsPath={activeExecutionsLink?.to} />
            </ActivityProvider>
          </ObservabilityProvider>
        </TargetProvider>
      </main>
    </div>
  );
}

function NavigationModule({ module }: { module: ConsoleModule }) {
  return (
    <>
      {module.section && <p className="nav-label">{module.section}</p>}
      {module.navigation.map((item) => (
        <NavItem key={item.to} to={item.to} end={item.end} icon={item.icon}>{item.label}</NavItem>
      ))}
    </>
  );
}

function NavItem({ to, end, icon, children }: { to: string; end?: boolean; icon: ReactNode; children: string }) {
  return (
    <NavLink to={to} end={end}>
      <svg className="icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">{icon}</svg>
      <span>{children}</span>
    </NavLink>
  );
}

function ConsoleWorkspace({ activeExecutionsPath }: { activeExecutionsPath?: string }) {
  const { target } = useTarget();
  const { instance, loadInstance } = useObservability();
  const established =
    target.status.targetAuthentication === "ESTABLISHED" &&
    target.status.javaGoCompatibility === "COMPATIBLE";

  useEffect(() => {
    if (established && instance === null) void loadInstance();
  }, [established, instance, loadInstance]);

  const status = instance?.status as InstanceStatus | undefined;
  return (
    <>
      <aside className="global-context" aria-label="Current target and live context">
        <strong className="context-address">{target.address ?? "No target selected"}</strong>
        <ContextChip label="Connection" value={target.status.targetConnection} />
        <ContextChip label="Authentication" value={target.status.targetAuthentication} />
        <ContextChip label="Compatibility" value={target.status.javaGoCompatibility} />
        <ContextChip label="Runtime" value={target.status.runtimeIdentity} />
        <ContextChip
          label="Instance"
          value={status?.instanceId ?? target.status.instanceId ?? "Not established"}
        />
        {target.unencrypted && (
          <strong className="context-warning">Unencrypted target connection</strong>
        )}
        {activeExecutionsPath && (
          <NavLink className="context-link" to={activeExecutionsPath}>
            Active executions: {status?.activeExecutionCount ?? "Unavailable"}
          </NavLink>
        )}
      </aside>
      <Outlet />
    </>
  );
}

const chipTones: Record<string, string> = {
  ESTABLISHED: "positive",
  COMPATIBLE: "positive",
  REACHABLE: "positive",
  AVAILABLE: "positive",
  SELECTED: "positive",
  INCOMPATIBLE: "negative",
  BLOCKED: "negative",
  UNAVAILABLE: "negative",
  REQUIRED: "caution",
  UNKNOWN: "caution",
  NOT_CHECKED: "caution",
};

function ContextChip({ label, value }: { label: string; value: string }) {
  return (
    <span className="context-chip" data-tone={chipTones[value] ?? "neutral"}>
      <span className="context-chip-label">{label}</span>
      {value}
    </span>
  );
}

export function NotFound() {
  return (
    <section aria-labelledby="not-found-title" className="foundation-card">
      <p className="eyebrow">Not found</p>
      <h2 id="not-found-title">This Console route does not exist</h2>
      <p>Check the address and return to the Console Overview.</p>
    </section>
  );
}

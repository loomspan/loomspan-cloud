import { useEffect, useId, useState, type FormEvent, type KeyboardEvent } from "react";
import { formatDateTime } from "../activity/activityPresentation";
import { useParams } from "react-router";
import { applicationJSON, applicationPath, ApplicationProblem, type HistoryPage } from "./applicationApi";
import { CloudAuthProblem } from "./auth";
import { errorMessage, useCloudApplication } from "./CloudApplicationWorkspace";

type Tab = "invocations" | "operations";
type Field = { name: string; label: string; options?: readonly string[]; type?: string };

const timeFilters: Field[] = [
  { name: "from", label: "From (inclusive, local time)", type: "datetime-local" },
  { name: "to", label: "Before (exclusive, local time)", type: "datetime-local" },
];
const fields: Record<Tab, Field[]> = {
  invocations: [
    { name: "skill", label: "Skill" },
    { name: "caller", label: "Caller email or integration ID" },
    { name: "interface", label: "Interface", options: ["REST", "MCP", "UI"] },
    { name: "routingDecision", label: "Routing decision", options: ["Engine selected", "Rejected before dispatch"] },
  ],
  operations: [
    { name: "actor", label: "Actor email" },
    { name: "action", label: "Action" },
    { name: "requestId", label: "Request ID" },
    { name: "status", label: "Outcome status", options: ["succeeded", "failed", "outcome_unknown"] },
  ],
};

export function ApplicationHistoryPage() {
  const { applicationId = "" } = useParams();
  const { discovered, discoveryResolved } = useCloudApplication();
  const [tab, setTab] = useState<Tab>("invocations");
  const [poll, setPoll] = useState(false);
  const tabId = useId();
  const allowed = discovered?.role === "Owner" || discovered?.role === "Manager";
  function navigateTabs(event: KeyboardEvent<HTMLButtonElement>) {
    let target: Tab;
    switch (event.key) {
      case "Home": target = "invocations"; break;
      case "End": target = "operations"; break;
      case "ArrowLeft":
      case "ArrowRight": target = tab === "invocations" ? "operations" : "invocations"; break;
      default: return;
    }
    event.preventDefault();
    setTab(target);
    document.getElementById(tabId + target)?.focus();
  }
  return <section className="foundation-card cloud-application-page cloud-history">
    <h2>Application History</h2>
    {!allowed && <p role="status">{discoveryResolved ? "Manager access is required to view application history." : "Checking application access…"}</p>}
    {allowed && <>
      <div className="cloud-history-controls">
        <div role="tablist" aria-label="History type" className="cloud-history-controls">
          {(["invocations", "operations"] as const).map((type) => <button key={type} type="button" role="tab"
            id={tabId + type} aria-controls={tabId + "panel"} aria-selected={tab === type} tabIndex={tab === type ? 0 : -1}
            onClick={() => setTab(type)} onKeyDown={navigateTabs}>
            {type === "invocations" ? "Invocations" : "Operations"}
          </button>)}
        </div>
        <label><input type="checkbox" checked={poll} onChange={(event) => setPoll(event.target.checked)} /> Auto-refresh</label>
      </div>
      <div id={tabId + "panel"} role="tabpanel" aria-labelledby={tabId + tab} className="cloud-history">
        <HistoryTab key={JSON.stringify([applicationId, tab])} applicationId={applicationId} tab={tab} poll={poll} />
      </div>
    </>}
  </section>;
}

function HistoryTab({ applicationId, tab, poll }: { applicationId: string; tab: Tab; poll: boolean }) {
  const [filters, setFilters] = useState("");
  const [cursors, setCursors] = useState<(string | null)[]>([null]);
  const [index, setIndex] = useState(0);
  const [revision, setRevision] = useState(0);
  const [denial, setDenial] = useState<string>();

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = new URLSearchParams();
    for (const [name, value] of new FormData(event.currentTarget)) {
      if (typeof value !== "string" || !value) continue;
      query.set(name, name === "from" || name === "to" ? new Date(value).toISOString() : value);
    }
    setFilters(query.toString());
    reset();
  }

  function reset() {
    setCursors([null]);
    setIndex(0);
    setDenial(undefined);
    setRevision((previous) => previous + 1);
  }

  function next(cursor: string) {
    setCursors([...cursors.slice(0, index + 1), cursor]);
    setIndex(index + 1);
  }

  const query = new URLSearchParams(filters);
  const cursor = cursors[index];
  if (cursor) query.set("cursor", cursor);
  const path = applicationPath(applicationId, tab === "invocations" ? "invocation-history" : "operations-log") +
    (query.size ? "?" + query.toString() : "");
  return <>
    <form onSubmit={applyFilters} className="cloud-history-filters">
      {[...timeFilters, ...fields[tab]].map(({ name, label, options, type }) => <label key={name}>
        {label}
        {options ? <select name={name} defaultValue="">
          <option value="">Any</option>
          {options.map((option) => <option key={option}>{option}</option>)}
        </select> : <input name={name} type={type ?? "text"} />}
      </label>)}
      <button type="submit">Apply filters</button>
    </form>
    {denial ? <>
      <p role="alert">{denial}</p>
      <button type="button" onClick={reset}>Retry history</button>
    </> : <HistoryResults key={JSON.stringify([path, revision])} path={path} index={index} poll={poll}
      previous={() => setIndex(index - 1)} next={next} onDenial={(message) => {
        setDenial(message);
        setCursors([null]);
        setIndex(0);
      }} />}
  </>;
}

function HistoryResults({ path, index, poll, previous, next, onDenial }: {
  path: string;
  index: number;
  poll: boolean;
  previous(): void;
  next(cursor: string): void;
  onDenial(message: string): void;
}) {
  const { request, reloadDiscovery } = useCloudApplication();
  const [page, setPage] = useState<HistoryPage>();
  const [pageVersion, setPageVersion] = useState(0);
  const [problem, setProblem] = useState<{ message: string; refresh: boolean }>();
  const [retry, setRetry] = useState(0);
  const [pending, setPending] = useState<AbortController | null>(null);

  // Each keyed result owns the requests for exactly one application, filter set and page.
  useEffect(() => {
    const controller = new AbortController();
    setPending(controller);
    setProblem(undefined);
    void read(controller, false);
    return () => controller.abort();
  }, [request, path, retry]);

  useEffect(() => {
    if (!poll || index !== 0) return;
    let timer: ReturnType<typeof setInterval> | undefined;
    let active: AbortController | undefined;
    function visibilityChanged() {
      clearInterval(timer);
      active?.abort();
      active = undefined;
      if (document.hidden) return;
      timer = setInterval(() => {
        if (document.hidden || active || pending) return;
        const controller = new AbortController();
        active = controller;
        void read(controller, true).finally(() => {
          if (active === controller) active = undefined;
        });
      }, 5_000);
    }
    visibilityChanged();
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      clearInterval(timer);
      active?.abort();
      document.removeEventListener("visibilitychange", visibilityChanged);
    };
  }, [request, path, index, poll, pending]);

  async function read(controller: AbortController, refresh: boolean) {
    const { signal } = controller;
    try {
      const result = await applicationJSON<HistoryPage>(request, path, { signal });
      if (signal.aborted) return;
      setPage(result);
      setPageVersion((version) => version + 1);
      setProblem(undefined);
    } catch (error) {
      if (signal.aborted) return;
      const message = errorMessage(error);
      if ((error instanceof ApplicationProblem || error instanceof CloudAuthProblem) &&
          (error.status === 401 || error.status === 403 || error.status === 404)) {
        setPage(undefined);
        onDenial(message);
        reloadDiscovery();
      } else {
        setProblem({ message, refresh });
      }
    } finally {
      if (!refresh && !signal.aborted) setPending(null);
    }
  }

  return <>
    {pending && !page && <p role="status">Loading history…</p>}
    {problem && <div>
      <p role="alert">{problem.refresh ? "Auto-refresh failed. " : ""}{problem.message}</p>
      <button type="button" disabled={!!pending} onClick={() => setRetry(retry + 1)}>Retry history</button>
    </div>}
    {page && <>
      {!page.entries.length && <p>No matching history entries.</p>}
      <ol key={pageVersion} className="cloud-history-entries">
        {page.entries.map((entry, i) => <li key={i}>
          <strong>{"skill" in entry ? entry.skill : entry.action}</strong>
          {" · "}<time dateTime={entry.at}>{formatDateTime(entry.at, "milliseconds")}</time>
          {" · "}{"skill" in entry ? entry.email ?? entry.integrationId : entry.actor}
          <details>
            <summary>Details</summary>
            <pre className="cloud-application-json">{JSON.stringify(entry, null, 2)}</pre>
          </details>
        </li>)}
      </ol>
    </>}
    <div className="cloud-history-controls" aria-label="History pages">
      <button type="button" disabled={index === 0} onClick={previous}>Previous</button>
      <span>Page {index + 1}</span>
      <button type="button" disabled={!page?.nextCursor} onClick={() => {
        if (page?.nextCursor) next(page.nextCursor);
      }}>Next</button>
    </div>
  </>;
}

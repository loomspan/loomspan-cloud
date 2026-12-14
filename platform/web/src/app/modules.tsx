import type { ReactNode } from "react";
import { Navigate, type RouteObject } from "react-router";
import { Overview } from "../target/Overview";
import { ObservabilityOverview } from "../observability/Overview";
import { SkillCatalog } from "../observability/SkillCatalog";
import { SkillDetailView } from "../observability/SkillDetail";
import { ActiveExecutions } from "../observability/ActiveExecutions";
import { ActiveExecutionDetailView } from "../observability/ActiveExecutionDetail";
import { Traces } from "../observability/Traces";
import { TraceDetailView } from "../observability/TraceDetail";
import { CloudSavedUploadsRoute, LocalSavedUploadRoute, LocalTraceStorage } from "../observability/SavedUploadRoutes";
import { ImportedTraceView } from "../observability/ImportedTrace";
import { MCPIntegration } from "../settings/MCPIntegration";
import { CompanionConsentPage } from "../cloud/CompanionConsentPage";
import { CloudApplicationWorkspace } from "../cloud/CloudApplicationWorkspace";
import { InvocationDocumentationPage } from "../cloud/InvocationDocumentationPage";
import { ApplicationManagementPage } from "../cloud/ApplicationManagementPage";
import { ApplicationVariablesPage } from "../cloud/ApplicationVariablesPage";
import { ApplicationHistoryPage } from "../cloud/ApplicationHistoryPage";
import { CloudActiveExecutionDetail, CloudActiveExecutions, CloudLiveDiagnosticsRoute } from "../cloud/CloudLiveDiagnosticsRoute";
import { CloudRunHistoryRoute } from "../cloud/CloudRunHistoryRoute";
import { CloudApplicationQuotaRoute } from "../cloud/CloudApplicationQuotaRoute";

type NavigationItem = {
  to: string;
  label: string;
  icon: ReactNode;
  end?: boolean;
  activeExecutionContext?: boolean;
};

export type ConsoleModule = {
  id: string;
  section?: string;
  routes: RouteObject[];
  navigation: NavigationItem[];
};

const icons = {
  overview: <path d="M3 10.5 12 3l9 7.5V21h-6v-6H9v6H3z" />,
  target: (
    <>
      <circle cx="12" cy="12" r="8" />
      <circle cx="12" cy="12" r="3" />
      <path d="M12 2v3M12 19v3M2 12h3M19 12h3" />
    </>
  ),
  skills: (
    <>
      <path d="M12 3 2 8l10 5 10-5z" />
      <path d="m2 13 10 5 10-5" />
    </>
  ),
  activity: <path d="M3 12h4l3-8 4 16 3-8h4" />,
  traces: (
    <>
      <circle cx="5" cy="6" r="2" />
      <circle cx="5" cy="18" r="2" />
      <path d="M5 8v8M10 6h10M10 12h8M10 18h10M5 12h2" />
    </>
  ),
  storage: (
    <>
      <ellipse cx="12" cy="5" rx="8" ry="3" />
      <path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5" />
      <path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3" />
    </>
  ),
  settings: (
    <>
      <path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1" />
      <circle cx="15" cy="6" r="2" />
      <circle cx="9" cy="12" r="2" />
      <circle cx="17" cy="18" r="2" />
    </>
  ),
};

const home = { to: "/", label: "Overview", end: true, icon: icons.overview };
const target = { to: "/target", label: "Target", icon: icons.target };
const skills = { to: "/skills", label: "Skills", icon: icons.skills };
const activity = { to: "/active-executions", label: "Active Executions", icon: icons.activity, activeExecutionContext: true };
const traces = { to: "/traces", label: "Traces", icon: icons.traces };
const storage = { to: "/trace-storage", label: "Trace Storage", icon: icons.storage };
const settings = { to: "/settings/mcp", label: "Settings", icon: icons.settings };

export const consoleOnlyModules: readonly ConsoleModule[] = [
  {
    id: "standalone",
    navigation: [home, target],
    routes: [
      { index: true, element: <ObservabilityOverview /> },
      { path: target.to, element: <Overview /> },
    ],
  },
  {
    id: "observability",
    section: "Observability",
    navigation: [skills, activity, traces, storage],
    routes: [
      { path: skills.to, element: <SkillCatalog /> },
      { path: `${skills.to}/:registeredName`, element: <SkillDetailView /> },
      { path: activity.to, element: <ActiveExecutions /> },
      { path: `${activity.to}/:sessionId`, element: <ActiveExecutionDetailView /> },
      { path: traces.to, element: <Traces /> },
      { path: `${traces.to}/:traceId`, element: <TraceDetailView /> },
      { path: `${traces.to}/imported/:traceId`, element: <ImportedTraceView /> },
      { path: storage.to, element: <LocalTraceStorage /> },
      { path: `${storage.to}/:namespace/:uploadId`, element: <LocalSavedUploadRoute /> },
    ],
  },
  {
    id: "standalone-settings",
    section: "Configuration",
    navigation: [settings],
    routes: [{ path: settings.to, element: <MCPIntegration /> }],
  },
];

const applications = { to: "/applications", label: "Applications", icon: icons.skills };

export const cloudModules: readonly ConsoleModule[] = [
  {
    id: "cloud-account",
    navigation: [],
    routes: [{ path: "oauth/consent", element: <CompanionConsentPage /> }],
  },
  {
    id: "cloud-applications",
    navigation: [applications],
    routes: [
      { index: true, element: <Navigate to={applications.to} replace /> },
      {
        path: applications.to,
        element: <CloudApplicationWorkspace home={applications} />,
        children: [
          { path: ":applicationId/documentation", element: <InvocationDocumentationPage /> },
          { path: ":applicationId/management", element: <ApplicationManagementPage /> },
          { path: ":applicationId/variables", element: <ApplicationVariablesPage /> },
          { path: ":applicationId/history", element: <ApplicationHistoryPage /> },
          {
            path: ":applicationId/active-executions",
            element: <CloudLiveDiagnosticsRoute />,
            children: [
              { index: true, element: <CloudActiveExecutions /> },
              { path: ":sessionId", element: <CloudActiveExecutionDetail /> },
            ],
          },
          { path: ":applicationId/trace-storage", element: <CloudSavedUploadsRoute /> },
          { path: ":applicationId/trace-storage/:uploadId", element: <CloudSavedUploadsRoute /> },
          { path: ":applicationId/runs", element: <CloudRunHistoryRoute /> },
          { path: ":applicationId/runs/:sessionId", element: <CloudRunHistoryRoute /> },
          { path: ":applicationId/quotas", element: <CloudApplicationQuotaRoute /> },
        ],
      },
    ],
  },
];

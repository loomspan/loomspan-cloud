import { formatDateTime } from "../activity/activityPresentation";
import { useParams } from "react-router";
import { getApplicationQuotas, type ApplicationQuotaView } from "./applicationApi";
import { errorMessage, useCloudApplication } from "./CloudApplicationWorkspace";
import { useApplicationResource } from "./useApplicationResource";

export function CloudApplicationQuotaRoute() {
  const { applicationId } = useParams<"applicationId">();
  const { disconnected, recovery, discovered, discoveryAvailable, discoveryResolved } = useCloudApplication();
  if (!applicationId || disconnected) return null;
  return <section className="overview-card">
    <h2>Quota</h2>
    {discoveryAvailable && !discovered ? <p role="alert">Application not found.</p>
      : discovered?.role === "Caller" ? <p role="alert">You do not have permission for this application operation.</p>
      : discovered?.role === "Owner" || discovered?.role === "Manager"
        ? <QuotaRead key={JSON.stringify([applicationId, recovery])} applicationId={applicationId} />
        : <p role="status">{discoveryResolved ? "Application quotas are temporarily unavailable." : "Loading quotas…"}</p>}
  </section>;
}

function QuotaRead({ applicationId }: { applicationId: string }) {
  const { request, refresh, reload, reportLost } = useCloudApplication();
  const quotas = useApplicationResource(applicationId, refresh, true,
    (signal) => getApplicationQuotas(request, applicationId, signal), reportLost);
  return <>
    <div className="target-actions">
      <button type="button" onClick={reload}>{quotas.fresh && quotas.error !== undefined ? "Retry" : "Refresh quotas"}</button>
    </div>
    {!quotas.fresh ? <p role="status">Loading quotas…</p>
      : quotas.error !== undefined ? <p role="alert">{errorMessage(quotas.error)}</p>
      : quotas.data && <QuotaTable quotas={quotas.data} />}
  </>;
}

function QuotaTable({ quotas }: { quotas: ApplicationQuotaView }) {
  return <div className="observability-table-region" role="region" aria-label="Application quotas" tabIndex={0}>
    <table className="observability-table">
      <thead><tr>
        <th scope="col">Storage</th>
        <th scope="col">Usage</th>
        <th scope="col">Effective limit</th>
        <th scope="col">Last measured (local time)</th>
      </tr></thead>
      <tbody>
        <QuotaRow label="Manual uploads" {...quotas.manualUploads} />
        <QuotaRow label="Retained engine traces" {...quotas.retainedEngineTraces} />
        <QuotaRow label="Eligible pack history" {...quotas.eligiblePackHistory} />
      </tbody>
    </table>
  </div>;
}

const quotaNumber = new Intl.NumberFormat("en-US", { maximumFractionDigits: 2 });

function quotaSize(bytes: string) {
  const value = Number(bytes);
  if (value > 0 && value < 10_000) return "<0.01 MB";
  return value >= 1_000_000_000
    ? `${quotaNumber.format(value / 1_000_000_000)} GB`
    : `${quotaNumber.format(value / 1_000_000)} MB`;
}

function QuotaRow({ label, usedBytes, effectiveLimitBytes, measuredAt }: {
  label: string; usedBytes: string | null; effectiveLimitBytes: string; measuredAt?: string | null;
}) {
  return <tr>
    <th scope="row">{label}</th>
    <td title={usedBytes === null ? undefined : `${usedBytes} bytes`}>
      {usedBytes === null ? "Awaiting first measurement" : quotaSize(usedBytes)}
    </td>
    <td title={`${effectiveLimitBytes} bytes`}>{quotaSize(effectiveLimitBytes)}</td>
    <td>{measuredAt === undefined ? "On refresh" : measuredAt
      ? <time dateTime={measuredAt}>{formatDateTime(measuredAt)}</time>
      : "\u2014"}</td>
  </tr>;
}

import { useEffect } from "react";
import { useParams } from "react-router";
import { ApplicationProblem, readInvocationDocument } from "./applicationApi";
import { errorMessage, useCloudApplication } from "./CloudApplicationWorkspace";
import { useApplicationResource } from "./useApplicationResource";

export function InvocationDocumentationPage() {
  const { applicationId = "" } = useParams();
  const workspace = useCloudApplication();
  const { discovered, discoveryResolved, disconnected, refresh, reload, reloadDiscovery, request, reportLost } = workspace;
  const scope = JSON.stringify([applicationId, discovered?.role, discovered?.documentationUrl]);
  const { data, error } = useApplicationResource(scope, refresh, !disconnected && discoveryResolved,
    (signal) => readInvocationDocument(request, applicationId, discovered, signal), reportLost);
  const denied = error instanceof ApplicationProblem && error.accessDenied;
  useEffect(() => {
    if (denied) reloadDiscovery();
  }, [denied, reloadDiscovery]);

  const version = data?.["x-loomspan-publication-version"];
  return <section className="foundation-card cloud-application-page" aria-label="Invocation documentation">
    <h2>Invocation documentation</h2>
    <p className="cloud-application-identifier">{applicationId}</p>
    {error ? <>
      <p role="alert">{errorMessage(error)}</p>
      <button type="button" onClick={reload} disabled={disconnected}>Retry documentation</button>
    </> : data ? <>
      {Object.keys(data.paths).length === 0 && <>
        <p>No published skills</p>
        {data.info.description && <p>{data.info.description}</p>}
      </>}
      {version != null && <dl className="cloud-application-facts"><div><dt>Publication version</dt><dd>{version}</dd></div></dl>}
      <pre aria-label="OpenAPI document" className="cloud-application-json">{data.raw}</pre>
      <button type="button" onClick={reload} disabled={disconnected}>Refresh documentation</button>
    </> : !disconnected && <p role="status">Loading documentation…</p>}
  </section>;
}

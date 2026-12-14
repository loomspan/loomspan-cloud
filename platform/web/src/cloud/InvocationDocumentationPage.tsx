import { useEffect, useState } from "react";
import { useParams } from "react-router";
import { ApplicationProblem, readInvocationDocument } from "./applicationApi";
import { errorMessage, useCloudApplication } from "./CloudApplicationWorkspace";
import { useApplicationResource } from "./useApplicationResource";
import { at, describeSchema, object, strings, type JsonObject, type Schema } from "./invocationSchema";

const views = ["Skills", "API Reference", "Raw OpenAPI"] as const;

export function InvocationDocumentationPage() {
  const { applicationId = "" } = useParams();
  const workspace = useCloudApplication();
  const { discovered, discoveryResolved, disconnected, refresh, reload, reloadDiscovery, request, reportLost } = workspace;
  const scope = JSON.stringify([applicationId, discovered?.role, discovered?.documentationUrl]);
  const [view, setView] = useState<typeof views[number]>("Skills");
  const { data, error, fresh } = useApplicationResource(scope, refresh, !disconnected && discoveryResolved,
    (signal) => readInvocationDocument(request, applicationId, discovered, signal), reportLost);
  const denied = error instanceof ApplicationProblem && error.accessDenied;
  useEffect(() => {
    if (denied) reloadDiscovery();
  }, [denied, reloadDiscovery]);

  const version = data?.["x-loomspan-publication-version"];
  const paths = Object.entries(data?.paths ?? {});
  const [endpoint, path] = paths.find(([, path]) => object(at(path, "post"))) ?? [];
  const post = at(path, "post");
  const content = at(post, "requestBody", "content");
  const variants = at(content, "application/json", "schema", "oneOf");
  return <section className="foundation-card cloud-application-page cloud-docs" aria-label="Invocation documentation">
    <div className="cloud-docs-actions">
      <h2>Invocation documentation</h2>
      <span className="cloud-application-identifier">{discovered?.namespace ?? applicationId}</span>
      {fresh && typeof version === "string" &&
        <dl className="cloud-application-facts"><div><dt>Publication version</dt><dd>{version}</dd></div></dl>}
      {data && <button type="button" onClick={reload} disabled={!fresh}>Refresh documentation</button>}
    </div>
    {!fresh ? !disconnected && <p role="status">Loading documentation…</p> : error ? <>
      <p role="alert">{errorMessage(error)}</p>
      <button type="button" onClick={reload} disabled={disconnected}>Retry documentation</button>
    </> : data ? <>
      <div className="cloud-docs-actions" role="group" aria-label="Documentation views">
        {views.map((name) => <button key={name} type="button" aria-pressed={view === name}
          onClick={() => setView(name)}>{name}</button>)}
      </div>
      {view === "Raw OpenAPI" ? <DocumentText text={data.raw} raw /> :
        paths.length === 0 ? <>
          <h3>{version == null ? "No published skills" : "No callable skills"}</h3>
          {typeof data.info.description === "string" && <p>{data.info.description}</p>}
        </> : !endpoint || !object(post) || !Array.isArray(variants) || !variants.length ?
          <p>Inspect Raw OpenAPI for the full invocation schema.</p> :
          view === "API Reference" ? <ApiReference endpoint={endpoint} post={post} content={content} /> : <>
            <p>Invocation requires an authorized application caller. Skill roles are separate from Caller, Manager
              and Owner permissions. These policies describe requirements for every caller.</p>
            {variants.map((variant, index) => <Skill key={index} variant={variant} />)}
          </>}
    </> : null}
  </section>;
}

function Skill({ variant }: { variant: unknown }) {
  const name = at(variant, "properties", "skill", "const");
  if (!object(variant) || typeof name !== "string" || !name) return <p>Inspect Raw OpenAPI for this skill.</p>;
  const input = describeSchema(at(variant, "properties", "input"));
  const output = variant["x-loomspan-output-schema"];
  const clauses = at(variant, "x-loomspan-access-policy", "allOf");
  const example = !input.partial && input.type === "object" && strings(variant.required) &&
    variant.required.every((field) => field === "skill" || field === "input") &&
    variant.required.includes("skill") && variant.required.includes("input");
  return <article className="cloud-docs-skill">
    <h3>{name}</h3>
    {typeof variant.description === "string" && <p>{variant.description}</p>}
    <h4>Access policy</h4>
    {Array.isArray(clauses) && clauses.length ? <>
      {clauses.length > 1 && <p>All conditions must be met.</p>}
      {clauses.map((clause, index) => <p key={index}>{accessCondition(clause)}</p>)}
    </> : <p>See Raw OpenAPI for access details.</p>}
    <div className="cloud-docs-columns">
      <div>
        <h4>Input</h4>
        <Fields schema={input} />
        {output !== undefined && <>
          <h4>Output</h4>
          <Fields schema={describeSchema(output)} />
        </>}
      </div>
      <div>
        <h4>Signed-in JSON request</h4>
        {example ? <DocumentText text={JSON.stringify({ skill: name, input: input.example }, null, 2)} /> :
          <p>No reliable example is available. Inspect the request schema in Raw OpenAPI.</p>}
      </div>
    </div>
  </article>;
}

function accessCondition(clause: unknown) {
  if (object(clause) && strings(clause.roles)) {
    if (clause.kind === "UNRESTRICTED" && !clause.roles.length) return "Unrestricted. No skill role required.";
    if (clause.kind === "DENIED") return "Denied by skill policy.";
    if (clause.kind === "ROLES" && !clause.roles.length) return "No skill roles are listed. This condition cannot be met.";
    if (clause.kind === "ROLES" && clause.roles.length) return <>Requires any of these skill roles · {
      clause.roles.map((role, index) => <code key={index}>{role}</code>)}</>;
  }
  return "See Raw OpenAPI for this access condition.";
}

function Fields({ schema, root = true }: { schema: Schema; root?: boolean }) {
  return <>
    <span>{schema.type}</span>
    {schema.description && <p>{schema.description}</p>}
    {schema.note && <p>{schema.note}</p>}
    {schema.item && <div className="cloud-docs-field"><strong>Array item</strong> <Fields schema={schema.item} root={false} /></div>}
    {schema.fields?.map(({ name, required, schema }) => <div className="cloud-docs-field" key={name}>
      <code>{name}</code> {required !== undefined && <small>{required ? "Required" : "Optional"}</small>}{" "}
      <Fields schema={schema} root={false} />
    </div>)}
    {schema.additional && <div className="cloud-docs-field">
      <strong>Additional property value</strong> <Fields schema={schema.additional} root={false} />
    </div>}
    {root && schema.partial && <p>Partial summary. See Raw OpenAPI for all declarations and constraints.</p>}
  </>;
}

function ApiReference({ endpoint, post, content }: { endpoint: string; post: JsonObject; content: unknown }) {
  const multipart = at(content, "multipart/form-data", "schema");
  const files = at(multipart, "properties", "request", "properties", "files");
  const success = at(post, "responses", "200");
  const failure = at(post, "responses", "default", "description");
  return <div className="cloud-docs-reference">
    <h3>POST {endpoint}</h3>
    <h4>Authentication</h4>
    <p>Send a bearer credential in the Authorization header. With a signed-in user token, Cloud uses the
      user's identity and granted skill roles and ignores <code>caller</code>.</p>
    <p>With an integration key for this application, the calling backend must supply <code>caller.subject</code> (a
      nonempty end-user ID) and <code>caller.roles</code> (an array of skill role names).</p>
    <h4>application/json</h4>
    <p>Send the published name in <code>skill</code> and the arguments in <code>input</code>. See Skills for each input schema.</p>
    {object(multipart) && <>
      <h4>multipart/form-data</h4>
      {typeof multipart.description === "string" && <p>{multipart.description}</p>}
      <p>Put the JSON body in the <code>request</code> part with content type <code>application/json</code>.
        Give each binary part a filename and content type. Omit mapped values from input.</p>
      {object(files) && <><h4>request.files</h4>
        <p>Map each file to an input value using these fields.</p>
        <Fields schema={describeSchema(files)} /></>}
    </>}
    {object(success) && <>
      <h4>200 · Success</h4>
      {typeof success.description === "string" && <p>{success.description}</p>}
      <Fields schema={describeSchema(at(success, "content", "application/json", "schema"))} />
    </>}
    {typeof failure === "string" && <><h4>Errors</h4><p>{failure}</p></>}
  </div>;
}

function DocumentText({ text, raw = false }: { text: string; raw?: boolean }) {
  const [status, setStatus] = useState("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setStatus("Copied.");
    } catch {
      setStatus("Copy failed. Select and copy the text manually.");
    }
  }
  function download() {
    try {
      const url = URL.createObjectURL(new Blob([text], { type: "application/json" }));
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      const link = document.createElement("a");
      link.href = url;
      link.download = "openapi.json";
      link.click();
    } catch {
      setStatus("Download failed. Copy the document manually.");
    }
  }
  return <>
    <pre tabIndex={0} aria-label={raw ? "OpenAPI document" : "JSON request"} className="cloud-application-json">{text}</pre>
    <div className="cloud-docs-actions">
      <button type="button" onClick={() => void copy()}>{raw ? "Copy OpenAPI" : "Copy request"}</button>
      {raw && <button type="button" onClick={download}>Download OpenAPI</button>}
      <span role="status">{status}</span>
    </div>
  </>;
}

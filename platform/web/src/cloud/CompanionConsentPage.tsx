import { useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router";
import { CloudAuthProblem, companionAuthorizationId, connectCompanion, readCompanionName } from "./auth";
import { authNotice, CloudCard, EmailCodeForm } from "./CloudSignInPage";
import { useCloudSession, type CloudBrowserIdentity } from "./CloudSessionProvider";

export function CompanionConsentPage({ navigate = (url: string) => window.location.assign(url) }: {
  navigate?(url: string): void;
}) {
  const [search] = useSearchParams();
  const handle = companionAuthorizationId(search);
  return handle
    ? <PendingConsent key={handle} handle={handle} navigate={navigate} />
    : <CloudCard title="Connect a companion"><p role="alert">
      This connection request is invalid. Start the connection again in your companion.
    </p></CloudCard>;
}

function PendingConsent({ handle, navigate }: { handle: string; navigate(url: string): void }) {
  const { profile, state, retry } = useCloudSession();
  const [name, setName] = useState("");
  const [nameLoad, setNameLoad] = useState(0);
  const [nameError, setNameError] = useState<{ message: string; retry: boolean }>();
  const [notice, setNotice] = useState("");
  const [connecting, setConnecting] = useState(false);
  const scope = useRef<AbortController>(null);
  const active = useRef<{ controller: AbortController; signal: AbortSignal }>(null);

  useEffect(() => {
    const controller = new AbortController();
    scope.current = controller;
    void readCompanionName(profile, handle, controller.signal).then((label) => {
      if (!controller.signal.aborted) setName(label);
    }, (error: unknown) => {
      if (!controller.signal.aborted) {
        setNameError({ message: authNotice(error), retry: !(error instanceof CloudAuthProblem && error.status === 404) });
      }
    });
    return () => {
      controller.abort();
      active.current?.controller.abort();
    };
  }, [profile, handle, nameLoad]);

  useEffect(() => {
    const attempt = active.current;
    if (attempt?.signal.aborted) {
      active.current = null;
      setConnecting(false);
    }
  }, [state]);

  async function connect(identity: CloudBrowserIdentity) {
    if (!scope.current || scope.current.signal.aborted || identity.sessionSignal.aborted || active.current) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, identity.sessionSignal]);
    active.current = { controller, signal };
    setConnecting(true);
    setNotice("");
    let redirected = false;
    try {
      const callback = await connectCompanion(profile, handle, name, identity, signal);
      if (!signal.aborted) {
        redirected = true;
        navigate(callback);
      }
    } catch (error) {
      if (!signal.aborted) {
        if (error instanceof CloudAuthProblem && error.status === 404) {
          setName("");
          setNameError({ message: error.message, retry: false });
        } else {
          setNotice(authNotice(error));
        }
      }
    } finally {
      if (!signal.aborted && active.current?.controller === controller && !redirected) {
        active.current = null;
        setConnecting(false);
      }
    }
  }

  return <CloudCard title={name ? `Connect ${name}` : "Connect a companion"}>
    {nameError && <>
      <p role="alert">{nameError.message}</p>
      {nameError.retry && <button type="button" onClick={() => {
        setNameError(undefined);
        setNameLoad((attempt) => attempt + 1);
      }}>Retry</button>}
    </>}
    {!nameError && !name && <p role="status">Identifying the requesting companion…</p>}
    {name && <>
      <p>{name} will act with your current Loomspan Cloud permissions.</p>
      {state.status === "loading" && <p role="status">Checking your session…</p>}
      {state.status === "unavailable" && <>
        <p role="alert">Could not verify your session. Try again.</p>
        <button type="button" onClick={() => void retry()}>Retry</button>
      </>}
      {state.status === "signed-out" && <EmailCodeForm submitLabel="Sign in and connect" afterSignIn={connect} />}
      {state.status === "signed-in" && <>
        <p>Signed in as {state.identity.email}</p>
        <button type="button" disabled={connecting} onClick={() => void connect(state.identity)}>Connect {name}</button>
      </>}
      {notice && <p role="alert">{notice}</p>}
    </>}
  </CloudCard>;
}

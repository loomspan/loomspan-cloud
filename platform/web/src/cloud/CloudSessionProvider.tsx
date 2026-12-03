import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import {
  browserIdentity, CloudAuthProblem, isTemporaryAuthError, type AuthClient, type BrowserIdentity, type CloudProfile,
} from "./auth";

export type CloudBrowserIdentity = BrowserIdentity & { sessionSignal: AbortSignal };

type SessionState = { status: "loading" } | { status: "signed-out" } | { status: "unavailable" } |
  { status: "signed-in"; identity: CloudBrowserIdentity };

type CodeVerification = { controller: AbortController; token?: string; latestToken?: string | null };

type CloudSession = {
  state: SessionState;
  profile: CloudProfile;
  retry(): Promise<void>;
  requestCode(email: string): Promise<void>;
  verifyCode(email: string, code: string): Promise<CloudBrowserIdentity>;
  signOut(): Promise<void>;
  authenticatedFetch(path: string, init?: RequestInit): Promise<Response>;
};

const CloudSessionContext = createContext<CloudSession | undefined>(undefined);

export function useCloudSession(): CloudSession {
  const session = useContext(CloudSessionContext);
  if (!session) throw new Error("CloudSessionProvider is required");
  return session;
}

export function CloudSessionProvider({ profile, client, children }: {
  profile: CloudProfile;
  client: AuthClient;
  children: ReactNode;
}) {
  const [state, setState] = useState<SessionState>({ status: "loading" });
  const verification = useRef<AbortController>(null);
  const interactive = useRef<CodeVerification>(null);
  const renewing = useRef(false);
  const observedToken = useRef<string | null | undefined>(undefined);
  const sessionScope = useRef<{ email: string; controller: AbortController }>(null);

  const endSessionScope = useCallback(() => {
    sessionScope.current?.controller.abort();
    sessionScope.current = null;
  }, []);

  const verifiedIdentity = useCallback((identity: BrowserIdentity): CloudBrowserIdentity => {
    if (sessionScope.current?.email !== identity.email) {
      endSessionScope();
      sessionScope.current = { email: identity.email, controller: new AbortController() };
    }
    return { ...identity, sessionSignal: sessionScope.current.controller.signal };
  }, [endSessionScope]);

  const restore = useCallback(async () => {
    verification.current?.abort();
    const attempt = new AbortController();
    verification.current = attempt;
    const publish = (next: SessionState) => {
      if (attempt.signal.aborted) return;
      if (next.status !== "signed-in") endSessionScope();
      setState(next);
    };
    try {
      const result = await client.getSession();
      if (result.error) {
        observedToken.current ??= null;
        publish({ status: isTemporaryAuthError(result.error) ? "unavailable" : "signed-out" });
        return;
      }
      if (attempt.signal.aborted) return;
      observedToken.current = result.data.session?.access_token ?? null;
      if (!result.data.session) {
        publish({ status: "signed-out" });
        return;
      }
      try {
        const identity = await browserIdentity(result.data.session.access_token, attempt.signal);
        if (!attempt.signal.aborted) publish({ status: "signed-in", identity: verifiedIdentity(identity) });
      } catch (error) {
        if (attempt.signal.aborted) return;
        if (!(error instanceof CloudAuthProblem) || error.status !== 401) throw error;
        renewing.current = true;
        const refreshed = await client.refreshSession().finally(() => { renewing.current = false; });
        if (refreshed.error || !refreshed.data.session) {
          publish({ status: refreshed.error && isTemporaryAuthError(refreshed.error) ? "unavailable" : "signed-out" });
          return;
        }
        if (attempt.signal.aborted) return;
        observedToken.current = refreshed.data.session.access_token;
        const identity = await browserIdentity(refreshed.data.session.access_token, attempt.signal);
        if (!attempt.signal.aborted) publish({ status: "signed-in", identity: verifiedIdentity(identity) });
      }
    } catch (error) {
      publish({ status: error instanceof CloudAuthProblem && error.status === 401 ? "signed-out" : "unavailable" });
    }
  }, [client, endSessionScope, verifiedIdentity]);

  useEffect(() => {
    let active = true;
    const { data: { subscription } } = client.onAuthStateChange((event, session) => {
      const token = session?.access_token ?? null;
      const sessionChanged = event === "SIGNED_IN" || event === "SIGNED_OUT";
      const code = interactive.current;
      if (code) {
        if (sessionChanged) {
          code.latestToken = token;
          if (code.token !== undefined && code.token !== token) code.controller.abort();
        }
        return;
      }
      if (event === "INITIAL_SESSION" || (renewing.current && !sessionChanged) ||
          observedToken.current === undefined || observedToken.current === token) return;
      if (sessionChanged) {
        verification.current?.abort();
        endSessionScope();
        setState({ status: event === "SIGNED_OUT" ? "signed-out" : "loading" });
      }
      // Auth callbacks run inside the issuer client's session lock.
      queueMicrotask(() => {
        if (active && !interactive.current) {
          void restore();
        }
      });
    });
    void restore();
    return () => {
      active = false;
      verification.current?.abort();
      verification.current = null;
      endSessionScope();
      subscription.unsubscribe();
    };
  }, [client, endSessionScope, restore]);

  async function requestCode(email: string) {
    const { error } = await client.signInWithOtp({ email });
    if (error) {
      throw new CloudAuthProblem(isTemporaryAuthError(error)
        ? "Could not send a code right now. Try again shortly."
        : "Could not send a code to that address.", error.status);
    }
  }

  async function verifyCode(email: string, code: string): Promise<CloudBrowserIdentity> {
    verification.current?.abort();
    const attempt = new AbortController();
    const interactiveAttempt: CodeVerification = { controller: attempt };
    interactive.current = interactiveAttempt;
    verification.current = attempt;
    try {
      const { data, error } = await client.verifyOtp({ email, token: code, type: "email" });
      if (error || !data.session) {
        throw new CloudAuthProblem(error && isTemporaryAuthError(error)
          ? "Could not verify the code right now. Try again shortly."
          : "The code is invalid or expired. Try again or request a new code.", error?.status);
      }
      interactiveAttempt.token = data.session.access_token;
      if (interactiveAttempt.latestToken !== undefined && interactiveAttempt.latestToken !== interactiveAttempt.token) {
        attempt.abort();
      }
      if (attempt.signal.aborted) throw new CloudAuthProblem("Could not verify your session. Try again.");
      observedToken.current = data.session.access_token;
      try {
        const verified = await browserIdentity(data.session.access_token, attempt.signal);
        if (attempt.signal.aborted) throw new CloudAuthProblem("Could not verify your session. Try again.");
        const identity = verifiedIdentity(verified);
        setState({ status: "signed-in", identity });
        return identity;
      } catch (error) {
        if (!attempt.signal.aborted) {
          endSessionScope();
          setState({ status: error instanceof CloudAuthProblem && error.status === 401 ? "signed-out" : "unavailable" });
        }
        throw error;
      }
    } finally {
      if (interactive.current === interactiveAttempt) {
        interactive.current = null;
        if (attempt.signal.aborted && verification.current === attempt) {
          endSessionScope();
          setState({ status: "loading" });
          void restore();
        }
      }
    }
  }

  async function signOut() {
    const { error } = await client.signOut({ scope: "local" });
    if (error) throw new CloudAuthProblem("Could not sign out. Try again.", error.status);
  }

  async function authenticatedFetch(path: string, init?: RequestInit): Promise<Response> {
    const url = new URL(path, location.origin);
    if (!path.startsWith("/api/cloud/v1/") || !url.pathname.startsWith("/api/cloud/v1/") || url.origin !== location.origin) {
      throw new Error("Cloud browser requests must use the same-origin Cloud API");
    }
    if (state.status !== "signed-in" || state.identity.sessionSignal.aborted) {
      throw new CloudAuthProblem("Sign in to continue.", 401);
    }
    const headers = new Headers(init?.headers);
    headers.set("Authorization", `Bearer ${state.identity.accessToken}`);
    const signal = init?.signal
      ? AbortSignal.any([init.signal, state.identity.sessionSignal])
      : state.identity.sessionSignal;
    const response = await fetch(path, { ...init, headers, signal, cache: "no-store", redirect: "error" });
    if (response.status === 401) void restore();
    return response;
  }

  return <CloudSessionContext.Provider value={{
    state, profile, retry: restore, requestCode, verifyCode, signOut, authenticatedFetch,
  }}>{children}</CloudSessionContext.Provider>;
}

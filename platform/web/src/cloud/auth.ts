import { GoTrueClient, isAuthRetryableFetchError, type AuthError } from "@supabase/auth-js";

export type CloudProfile = {
  profile: "cloud";
  issuer: string;
  publishableKey: string;
  companionNameUrl: string;
};

export class CloudAuthProblem extends Error {
  constructor(message: string, readonly status?: number) {
    super(message);
  }
}

export type BrowserIdentity = { email: string; accessToken: string };
export type AuthClient = Pick<GoTrueClient,
  "getSession" | "refreshSession" | "onAuthStateChange" | "signInWithOtp" | "verifyOtp" | "signOut"
>;

export function cloudAuthClient(profile: CloudProfile): GoTrueClient {
  return new GoTrueClient({
    url: profile.issuer,
    headers: { apikey: profile.publishableKey },
    persistSession: true,
    autoRefreshToken: true,
    detectSessionInUrl: false,
    storageKey: `loomspan-cloud-session:${profile.issuer}`,
  });
}

export function isTemporaryAuthError(error: AuthError): boolean {
  return isAuthRetryableFetchError(error) || error.status === 429 || (error.status ?? 0) >= 500;
}

export async function browserIdentity(token: string, signal?: AbortSignal): Promise<BrowserIdentity> {
  const response = await fetch("/api/cloud/v1/browser/session", {
    headers: { Authorization: `Bearer ${token}` },
    cache: "no-store",
    redirect: "error",
    signal,
  });
  if (response.status === 401) {
    throw new CloudAuthProblem("Your session expired. Sign in again.", 401);
  }
  if (!response.ok) {
    throw new CloudAuthProblem("Could not verify your session. Try again.", response.status);
  }
  const identity: unknown = await response.json();
  if (typeof identity !== "object" || identity === null || !("email" in identity) ||
      typeof identity.email !== "string" || identity.email === "") {
    throw new CloudAuthProblem("Could not verify your session. Try again.");
  }
  return { email: identity.email, accessToken: token };
}

const authorizationHandle = /^[a-z2-7]{32}$/;

export function companionAuthorizationId(search: URLSearchParams): string | undefined {
  const handles = search.getAll("authorization_id");
  return handles.length === 1 && authorizationHandle.test(handles[0]) ? handles[0] : undefined;
}

function companionName(name: unknown): string {
  if (typeof name === "string" && name.trim()) return name;
  return "Unnamed companion";
}

export async function readCompanionName(profile: CloudProfile, handle: string, signal: AbortSignal): Promise<string> {
  const response = await fetch(profile.companionNameUrl, {
    method: "POST",
    headers: { apikey: profile.publishableKey, "Content-Type": "application/json" },
    body: JSON.stringify({ requested_authorization_id: handle }),
    credentials: "omit",
    cache: "no-store",
    redirect: "error",
    signal,
  });
  if (!response.ok) throw new CloudAuthProblem("Could not identify the requesting companion. Try again.", response.status);
  const rows: unknown = await response.json();
  if (Array.isArray(rows) && rows.length === 0) throw expiredAuthorization();
  if (!Array.isArray(rows) || rows.length !== 1 || !rows[0] || typeof rows[0] !== "object" ||
      !(typeof rows[0].client_name === "string" || rows[0].client_name === null)) {
    throw new CloudAuthProblem("Could not identify the requesting companion. Try again.");
  }
  return companionName(rows[0].client_name);
}

function expiredAuthorization(): CloudAuthProblem {
  return new CloudAuthProblem("This request is no longer pending. Start the connection again in your companion.", 404);
}

type AuthorizationDetails = { authorization_id?: unknown; client?: { name?: unknown }; redirect_url?: unknown };

async function nativeConsent(
  profile: CloudProfile, identity: BrowserIdentity, path: string, signal: AbortSignal, approve = false,
): Promise<AuthorizationDetails> {
  const headers = new Headers({ apikey: profile.publishableKey, Authorization: `Bearer ${identity.accessToken}` });
  if (approve) headers.set("Content-Type", "application/json");
  const response = await fetch(profile.issuer.replace(/\/$/, "") + path, {
    method: approve ? "POST" : "GET",
    headers,
    body: approve ? JSON.stringify({ action: "approve" }) : undefined,
    credentials: "omit",
    cache: "no-store",
    redirect: "error",
    signal,
  });
  if (response.status === 404 || response.status === 410) throw expiredAuthorization();
  if (!response.ok) throw new CloudAuthProblem("Could not connect the companion. Try again.", response.status);
  return await response.json() as AuthorizationDetails;
}

export async function connectCompanion(
  profile: CloudProfile, handle: string, name: string, identity: BrowserIdentity, signal: AbortSignal,
): Promise<string> {
  const currentName = await readCompanionName(profile, handle, signal);
  if (currentName !== name) {
    throw new CloudAuthProblem("The companion name changed. Reload this request before connecting.", 409);
  }
  const path = `/oauth/authorizations/${handle}`;
  // Both issuer calls use the same verified browser token even if another tab changes its session.
  const details = await nativeConsent(profile, identity, path, signal);
  if (details.redirect_url !== undefined) return issuerCallback(details.redirect_url);
  if (details.authorization_id !== handle || companionName(details.client?.name) !== name) {
    throw new CloudAuthProblem("The companion request changed. Reload the request before connecting.", 409);
  }
  const approval = await nativeConsent(profile, identity, path + "/consent", signal, true);
  return issuerCallback(approval.redirect_url);
}

function issuerCallback(value: unknown): string {
  if (typeof value === "string") {
    try {
      const url = new URL(value);
      const loopback = url.hostname === "127.0.0.1" || url.hostname === "[::1]" || url.hostname === "localhost";
      if (!url.username && !url.password && (url.protocol === "https:" || (loopback && url.protocol === "http:"))) {
        return url.href;
      }
    } catch {
      // Use the same message for any invalid issuer callback.
    }
  }
  throw new CloudAuthProblem("The issuer returned an invalid companion callback.");
}

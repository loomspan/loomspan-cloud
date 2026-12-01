import type { GoTrueClient } from "@supabase/auth-js";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { cloudAuthClient, type CloudProfile } from "./auth";
import { CloudSessionProvider } from "./CloudSessionProvider";
import { CloudSignInPage } from "./CloudSignInPage";
import { CompanionConsentPage } from "./CompanionConsentPage";

const profile: CloudProfile = {
  profile: "cloud",
  issuer: "https://issuer.example.test/auth/v1",
  publishableKey: "sb_publishable_fixture",
  companionNameUrl: "https://issuer.example.test/rest/v1/rpc/loomspan_pending_companion_name",
};
const handle = "abcdefghijklmnopqrstuvwxyz234567";
const registeredName = "Test <strong>companion</strong>";
const callback = "http://127.0.0.1:5195/callback?code=fixture&state=original";
const identityURL = "/api/cloud/v1/browser/session";
const nativeURL = `${profile.issuer}/oauth/authorizations/${handle}`;
const storageKey = `loomspan-cloud-session:${profile.issuer}`;
const activeClients: GoTrueClient[] = [];

afterEach(async () => {
  cleanup();
  await Promise.all(activeClients.splice(0).map((client) => client.dispose()));
  localStorage.clear();
  vi.unstubAllGlobals();
});

function session(accessToken = "ordinary-session") {
  return {
    access_token: accessToken,
    token_type: "bearer",
    refresh_token: "ordinary-refresh",
    expires_in: 3600,
    expires_at: Math.floor(Date.now() / 1000) + 3600,
    user: { id: "issuer-user", email: "unverified-sdk-value@example.test", app_metadata: {}, user_metadata: {} },
  };
}

type FetchOverride = (url: string, init?: RequestInit) => Response | Promise<Response> | undefined;

function issuerFixture(override?: FetchOverride) {
  const mocked = vi.fn(async (url: string, init?: RequestInit) => {
    const value = override?.(url, init);
    if (value) return await value;
    const headers = new Headers(init?.headers);
    if (url === identityURL) {
      expect(headers.get("Authorization")).toBe("Bearer ordinary-session");
      return Response.json({ email: "member@example.test" });
    }
    if (url === profile.companionNameUrl) {
      expect(headers.get("apikey")).toBe(profile.publishableKey);
      expect(headers.has("Authorization")).toBe(false);
      expect(JSON.parse(String(init?.body))).toEqual({ requested_authorization_id: handle });
      return Response.json([{ client_name: registeredName }]);
    }
    if (url === `${profile.issuer}/otp`) {
      expect(JSON.parse(String(init?.body)).email).toBe("Member@example.test");
      return Response.json({});
    }
    if (url === `${profile.issuer}/verify`) {
      expect(JSON.parse(String(init?.body))).toMatchObject({
        email: "Member@example.test", token: "012345", type: "email",
      });
      return Response.json(session());
    }
    if (url === nativeURL) {
      expect(headers.get("Authorization")).toBe("Bearer ordinary-session");
      return Response.json({ authorization_id: handle, client: { name: registeredName } });
    }
    if (url === nativeURL + "/consent") {
      expect(headers.get("Authorization")).toBe("Bearer ordinary-session");
      expect(JSON.parse(String(init?.body))).toEqual({ action: "approve" });
      return Response.json({ redirect_url: callback });
    }
    throw new Error(`Unexpected fixture request: ${url}`);
  });
  vi.stubGlobal("fetch", mocked);
  return mocked;
}

function mount(path?: string, navigate = vi.fn()) {
  const client = cloudAuthClient(profile);
  activeClients.push(client);
  render(<CloudSessionProvider profile={profile} client={client}>
    {path ? <MemoryRouter initialEntries={[path]}><CompanionConsentPage navigate={navigate} /></MemoryRouter>
      : <CloudSignInPage />}
  </CloudSessionProvider>);
  return navigate;
}

async function enterEmailCode(submitLabel: string) {
  fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "Member@example.test" } });
  fireEvent.click(screen.getByRole("button", { name: "Send code" }));
  fireEvent.change(await screen.findByLabelText("Email code"), { target: { value: "012345" } });
  fireEvent.click(screen.getByRole("button", { name: submitLabel }));
}

test("ordinary email sign-in only displays the identity verified by Cloud", async () => {
  const requests = issuerFixture();
  mount();
  await enterEmailCode("Sign in");
  await screen.findByText("Signed in as member@example.test");
  expect(requests.mock.calls.map(([url]) => url)).toEqual([
    `${profile.issuer}/otp`, `${profile.issuer}/verify`, identityURL,
  ]);
  expect(document.body).not.toHaveTextContent("ordinary-session");
  expect(document.body).not.toHaveTextContent("unverified-sdk-value");
});

test("signed-out consent displays the registered client, verifies the code, and performs one same-tab callback", async () => {
  const requests = issuerFixture();
  const navigate = mount(`/oauth/consent?authorization_id=${handle}&client_name=spoofed&redirect_url=https://wrong.example.test`);
  await screen.findByRole("heading", { name: `Connect ${registeredName}` });
  expect(document.querySelector("strong")).toBeNull();
  expect(screen.queryByText(/spoofed/)).not.toBeInTheDocument();
  expect(requests.mock.calls.map(([url]) => url)).toEqual([profile.companionNameUrl]);
  await enterEmailCode("Sign in and connect");
  await waitFor(() => expect(navigate).toHaveBeenCalledExactlyOnceWith(callback));
  expect(requests.mock.calls.map(([url]) => url)).toEqual([
    profile.companionNameUrl, `${profile.issuer}/otp`, `${profile.issuer}/verify`, identityURL,
    profile.companionNameUrl, nativeURL, nativeURL + "/consent",
  ]);
});

test("signed-in consent uses a single click and follows a prior-grant redirect only after submission", async () => {
  localStorage.setItem(storageKey, JSON.stringify(session()));
  const requests = issuerFixture((url) => url === nativeURL ? Response.json({ redirect_url: callback }) : undefined);
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  await screen.findByText("Signed in as member@example.test");
  const button = screen.getByRole("button", { name: `Connect ${registeredName}` });
  expect(requests.mock.calls.map(([url]) => url).sort()).toEqual([profile.companionNameUrl, identityURL].sort());
  fireEvent.click(button);
  fireEvent.click(button);
  await waitFor(() => expect(navigate).toHaveBeenCalledExactlyOnceWith(callback));
  expect(requests.mock.calls.filter(([url]) => url === nativeURL)).toHaveLength(1);
  expect(requests.mock.calls.some(([url]) => url.endsWith("/consent") || url.endsWith("/otp"))).toBe(false);
});

test.each([handle.toUpperCase(), handle[0].toUpperCase() + handle.slice(1), "short", `${handle}&authorization_id=${handle}`])(
  "invalid consent parameters never reach the issuer",
  async (invalid) => {
    const requests = issuerFixture();
    mount(`/oauth/consent?authorization_id=${invalid}`);
    await screen.findByRole("alert");
    expect(requests).not.toHaveBeenCalled();
  },
);

test("an expired authorization asks for a new connection and offers no approval", async () => {
  issuerFixture((url) => url === profile.companionNameUrl ? Response.json([]) : undefined);
  mount(`/oauth/consent?authorization_id=${handle}`);
  await screen.findByText("This request is no longer pending. Start the connection again in your companion.");
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
});

test("a refusal after a valid code keeps the ordinary session for an explicit consent retry", async () => {
  let attempts = 0;
  const requests = issuerFixture((url) => {
    if (url === nativeURL + "/consent" && attempts++ === 0) return Response.json({}, { status: 503 });
  });
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  await screen.findByRole("heading", { name: `Connect ${registeredName}` });
  await enterEmailCode("Sign in and connect");
  await screen.findByText("Could not connect the companion. Try again.");
  expect(navigate).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: `Connect ${registeredName}` }));
  await waitFor(() => expect(navigate).toHaveBeenCalledExactlyOnceWith(callback));
  expect(requests.mock.calls.filter(([url]) => url.endsWith("/otp"))).toHaveLength(1);
  expect(requests.mock.calls.filter(([url]) => url.endsWith("/verify"))).toHaveLength(1);
});

test("changed client identity or an invalid issuer callback cannot redirect", async () => {
  localStorage.setItem(storageKey, JSON.stringify(session()));
  let names = 0;
  const requests = issuerFixture((url) => {
    if (url === profile.companionNameUrl && names++ === 1) return Response.json([{ client_name: "Changed" }]);
    if (url === nativeURL + "/consent") return Response.json({ redirect_url: "javascript:invalid" });
  });
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  const button = await screen.findByRole("button", { name: `Connect ${registeredName}` });
  fireEvent.click(button);
  await screen.findByText("The companion name changed. Reload this request before connecting.");
  expect(requests.mock.calls.some(([url]) => url === nativeURL)).toBe(false);
  fireEvent.click(button);
  await screen.findByText("The issuer returned an invalid companion callback.");
  expect(navigate).not.toHaveBeenCalled();
});

test("signing out while consent is pending cancels the previous identity's callback", async () => {
  localStorage.setItem(storageKey, JSON.stringify(session()));
  let completeApproval: ((response: Response) => void) | undefined;
  let approvalSignal: AbortSignal | null | undefined;
  issuerFixture((url, init) => {
    if (url === nativeURL + "/consent") {
      approvalSignal = init?.signal;
      return new Promise((resolve) => { completeApproval = resolve; });
    }
    if (url === `${profile.issuer}/logout?scope=local`) return new Response(null, { status: 204 });
  });
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  fireEvent.click(await screen.findByRole("button", { name: `Connect ${registeredName}` }));
  await waitFor(() => expect(approvalSignal).toBeDefined());
  await act(async () => { await activeClients.at(-1)?.signOut({ scope: "local" }); });
  await screen.findByLabelText("Email");
  expect(approvalSignal?.aborted).toBe(true);
  await act(async () => { completeApproval?.(Response.json({ redirect_url: callback })); });
  expect(navigate).not.toHaveBeenCalled();
});

test("a replacement sign-in cancels consent before the replacement identity is verified", async () => {
  localStorage.setItem(storageKey, JSON.stringify(session()));
  let completeApproval: ((response: Response) => void) | undefined;
  let approvalSignal: AbortSignal | null | undefined;
  let completeIdentity: ((response: Response) => void) | undefined;
  issuerFixture((url, init) => {
    if (url === nativeURL + "/consent") {
      approvalSignal = init?.signal;
      return new Promise((resolve) => { completeApproval = resolve; });
    }
    if (url === `${profile.issuer}/verify`) return Response.json(session("replacement-session"));
    if (url === identityURL && new Headers(init?.headers).get("Authorization") === "Bearer replacement-session") {
      return new Promise((resolve) => { completeIdentity = resolve; });
    }
  });
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  fireEvent.click(await screen.findByRole("button", { name: `Connect ${registeredName}` }));
  await waitFor(() => expect(approvalSignal).toBeDefined());
  await act(async () => {
    await activeClients.at(-1)?.verifyOtp({ email: "other@example.test", token: "012345", type: "email" });
  });
  await waitFor(() => expect(completeIdentity).toBeDefined());
  expect(screen.queryByText("Signed in as member@example.test")).not.toBeInTheDocument();
  expect(approvalSignal?.aborted).toBe(true);
  await act(async () => { completeApproval?.(Response.json({ redirect_url: callback })); });
  expect(navigate).not.toHaveBeenCalled();
  await act(async () => { completeIdentity?.(Response.json({ email: "other@example.test" })); });
  await screen.findByText("Signed in as other@example.test");
});

test("a replacement during email code verification never approves for the displaced session", async () => {
  let completeIdentity: ((response: Response) => void) | undefined;
  const requests = issuerFixture((url, init) => {
    if (url === `${profile.issuer}/verify` && JSON.parse(String(init?.body)).email === "other@example.test") {
      return Response.json(session("replacement-session"));
    }
    if (url === identityURL) {
      if (new Headers(init?.headers).get("Authorization") === "Bearer replacement-session") {
        return Response.json({ email: "other@example.test" });
      }
      return new Promise((resolve) => { completeIdentity = resolve; });
    }
  });
  const navigate = mount(`/oauth/consent?authorization_id=${handle}`);
  await enterEmailCode("Sign in and connect");
  await waitFor(() => expect(completeIdentity).toBeDefined());
  await act(async () => {
    await activeClients.at(-1)?.verifyOtp({ email: "other@example.test", token: "012345", type: "email" });
    completeIdentity?.(Response.json({ email: "member@example.test" }));
  });
  await screen.findByText("Signed in as other@example.test");
  expect(requests.mock.calls.some(([url]) => url === nativeURL)).toBe(false);
  expect(navigate).not.toHaveBeenCalled();
});

test("a temporary Cloud verification failure retries silently without discarding the issuer session", async () => {
  localStorage.setItem(storageKey, JSON.stringify(session()));
  let checks = 0;
  issuerFixture((url) => {
    if (url === identityURL && checks++ === 0) return Response.json({}, { status: 503 });
  });
  mount();
  await screen.findByText("Could not verify your session. Try again.");
  expect(screen.queryByRole("button", { name: "Send code" })).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  await screen.findByText("Signed in as member@example.test");
});

test.each([true, false])("issuer renewal decides whether a rejected session restores or needs a code (renewal succeeds: %s)", async (renews) => {
  localStorage.setItem(storageKey, JSON.stringify(session("old-session")));
  const requests = issuerFixture((url, init) => {
    if (url === identityURL && new Headers(init?.headers).get("Authorization") === "Bearer old-session") {
      return Response.json({}, { status: 401 });
    }
    if (url === `${profile.issuer}/token?grant_type=refresh_token`) {
      return renews ? Response.json(session()) : Response.json({ code: "refresh_token_not_found" }, { status: 401 });
    }
  });
  mount();
  if (renews) await screen.findByText("Signed in as member@example.test");
  else await screen.findByRole("button", { name: "Send code" });
  expect(requests.mock.calls.filter(([url]) => url.includes("grant_type=refresh_token"))).toHaveLength(1);
});

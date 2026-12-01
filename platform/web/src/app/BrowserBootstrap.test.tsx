import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { BrowserBootstrap } from "./BrowserBootstrap";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("only the explicit standalone profile starts local browser pairing", async () => {
  const requests = vi.fn(async (url: string) => {
    if (url === "/api/browser/profile") return Response.json({ profile: "console-only" });
    if (url === "/api/console/v1/bootstrap") {
      return Response.json({ error: { code: "SESSION_REQUIRED", message: "Pairing is required." } }, { status: 401 });
    }
    throw new Error("Unexpected request");
  });
  vi.stubGlobal("fetch", requests);
  render(<BrowserBootstrap />);
  await screen.findByRole("heading", { name: "Pair this browser" });
  expect(requests.mock.calls.map(([url]) => url)).toEqual(["/api/browser/profile", "/api/console/v1/bootstrap"]);
});

test("retrying a failed bootstrap uses the Cloud profile without local pairing", async () => {
  const requests = vi.fn()
    .mockResolvedValueOnce(Response.json({}, { status: 503 }))
    .mockResolvedValueOnce(Response.json({
      profile: "cloud",
      issuer: "https://test-bootstrap-issuer.example.test/auth/v1",
      publishableKey: "sb_publishable_test",
      companionNameUrl: "https://test-bootstrap-issuer.example.test/rest/v1/rpc/loomspan_pending_companion_name",
    }));
  vi.stubGlobal("fetch", requests);
  render(<BrowserBootstrap />);
  const retry = await screen.findByRole("button", { name: "Retry" });
  expect(screen.queryByRole("heading", { name: "Pair this browser" })).not.toBeInTheDocument();
  fireEvent.click(retry);
  await screen.findByRole("heading", { name: "Sign in to Loomspan Cloud" });
  expect(requests.mock.calls.map(([url]) => url)).toEqual(["/api/browser/profile", "/api/browser/profile"]);
});

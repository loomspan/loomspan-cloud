import { useEffect, useState } from "react";
import { RouterProvider } from "react-router";
import { browserRouter } from "./routes";
import { BrowserSessionProvider } from "../security/BrowserSessionProvider";
import { consumePairingFragment } from "../security/pairingFragment";
import { CloudSessionProvider } from "../cloud/CloudSessionProvider";
import { CloudCard } from "../cloud/CloudSignInPage";
import { cloudAuthClient, type CloudProfile } from "../cloud/auth";

type BrowserProfile = CloudProfile | { profile: "console-only" };

async function loadProfile(signal: AbortSignal): Promise<BrowserProfile> {
  const response = await fetch("/api/browser/profile", { cache: "no-store", redirect: "error", signal });
  if (!response.ok) throw new Error("Cannot load the browser profile");
  const result: unknown = await response.json();
  if (!result || typeof result !== "object" || !("profile" in result)) throw new Error("Invalid browser profile");
  if (result.profile === "console-only") return { profile: "console-only" };
  if (result.profile === "cloud" && "issuer" in result && typeof result.issuer === "string" &&
      "publishableKey" in result && typeof result.publishableKey === "string" &&
      "companionNameUrl" in result && typeof result.companionNameUrl === "string") {
    return { profile: "cloud", issuer: result.issuer, publishableKey: result.publishableKey, companionNameUrl: result.companionNameUrl };
  }
  throw new Error("Invalid browser profile");
}

export function BrowserBootstrap() {
  const [view, setView] = useState<React.ReactNode>();
  const [unavailable, setUnavailable] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    let client: ReturnType<typeof cloudAuthClient> | undefined;
    void loadProfile(controller.signal).then((profile) => {
      if (controller.signal.aborted) return;
      if (profile.profile === "cloud") {
        client = cloudAuthClient(profile);
        setView(<CloudSessionProvider profile={profile} client={client}>
          <RouterProvider router={browserRouter("cloud")} />
        </CloudSessionProvider>);
      } else {
        setView(<BrowserSessionProvider initialPairingSecret={consumePairingFragment()}>
          <RouterProvider router={browserRouter("console-only")} />
        </BrowserSessionProvider>);
      }
    }).catch(() => {
      if (!controller.signal.aborted) setUnavailable(true);
    });
    return () => {
      controller.abort();
      void client?.dispose();
    };
  }, [attempt]);

  if (view) return view;
  return <CloudCard title="Loomspan">
    {unavailable ? <>
      <p role="alert">Could not open Loomspan. Try again.</p>
      <button type="button" onClick={() => {
        setUnavailable(false);
        setAttempt((previous) => previous + 1);
      }}>Retry</button>
    </> : <p role="status">Opening Loomspan…</p>}
  </CloudCard>;
}

import { useRef, useState, type FormEvent, type ReactNode } from "react";
import logo from "../assets/loomspan-logo.png";
import { CloudAuthProblem } from "./auth";
import { useCloudSession, type CloudBrowserIdentity } from "./CloudSessionProvider";

export function CloudSignInPage() {
  const { state, retry } = useCloudSession();
  if (state.status === "loading" || state.status === "unavailable") {
    return <SessionCheck status={state.status} retry={retry} />;
  }
  if (state.status === "signed-out") {
    return <CloudCard title="Sign in to Loomspan Cloud"><EmailCodeForm submitLabel="Sign in" /></CloudCard>;
  }
  return (
    <CloudCard title="Loomspan Cloud">
      <p>Signed in as {state.identity.email}</p>
      <CloudSignOut />
    </CloudCard>
  );
}

export function CloudSignOut() {
  const { signOut } = useCloudSession();
  const [notice, setNotice] = useState("");
  const [pending, setPending] = useState(false);
  return <div>
    <button type="button" disabled={pending} onClick={() => {
      setNotice("");
      setPending(true);
      void signOut().catch((error: unknown) => setNotice(authNotice(error))).finally(() => setPending(false));
    }}>Sign out</button>
    {notice && <p role="alert">{notice}</p>}
  </div>;
}

export function CloudCard({ title, children }: { title: string; children: ReactNode }) {
  return <div className="auth-shell">
    <section className="auth-card" aria-label={title}>
      <div className="brand"><img src={logo} alt="" width={520} height={134} /></div>
      <h1>{title}</h1>
      {children}
    </section>
  </div>;
}

export function SessionCheck({ status, retry }: { status: "loading" | "unavailable"; retry(): Promise<void> }) {
  const [retrying, setRetrying] = useState(false);
  return <CloudCard title="Loomspan Cloud">
    {status === "loading" ? <p role="status">Checking your session…</p> : <>
      <p role="alert">Could not verify your session. Try again.</p>
      <button type="button" disabled={retrying} onClick={() => {
        setRetrying(true);
        void retry().finally(() => setRetrying(false));
      }}>Retry</button>
    </>}
  </CloudCard>;
}

export function authNotice(error: unknown): string {
  return error instanceof CloudAuthProblem ? error.message : "The request could not be completed. Try again.";
}

export function EmailCodeForm({ submitLabel, afterSignIn }: {
  submitLabel: string;
  afterSignIn?(identity: CloudBrowserIdentity): Promise<void>;
}) {
  const session = useCloudSession();
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState("");
  const active = useRef(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (active.current) return;
    active.current = true;
    setPending(true);
    setNotice("");
    try {
      if (sent) {
        if (!/^[0-9]{6}$/.test(code)) throw new CloudAuthProblem("Enter the six-digit code.");
        const identity = await session.verifyCode(email, code);
        await afterSignIn?.(identity);
      } else {
        await session.requestCode(email);
        setSent(true);
      }
    } catch (error) {
      setNotice(authNotice(error));
    } finally {
      active.current = false;
      setPending(false);
    }
  }

  return <form className="cloud-auth-form" onSubmit={(event) => void submit(event)}>
    {sent ? <>
      <p role="status">Enter the code sent to {email}.</p>
      <label>Email code <input type="text" autoComplete="one-time-code" inputMode="numeric"
        value={code} onChange={(event) => setCode(event.target.value)} maxLength={6} required disabled={pending} /></label>
    </> : (
      <label>Email <input type="email" autoComplete="email" required disabled={pending}
        value={email} onChange={(event) => setEmail(event.target.value)} /></label>
    )}
    <button type="submit" disabled={pending}>{sent ? submitLabel : "Send code"}</button>
    {sent && <button type="button" disabled={pending} onClick={() => {
      setSent(false);
      setCode("");
      setNotice("");
    }}>Change email or send another code</button>}
    {notice && <p role="alert">{notice}</p>}
  </form>;
}

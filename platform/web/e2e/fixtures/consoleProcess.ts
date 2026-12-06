import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test as base } from "@playwright/test";

export type ConsoleProcess = {
  origin: string;
  pairingUrl: string;
  profileDirectory: string;
  stop(): Promise<void>;
  restart(): Promise<void>;
};

const currentDirectory = path.dirname(fileURLToPath(import.meta.url));
const executable = process.platform === "win32" ? "loomspan-console.exe" : "loomspan-console";
const binary = path.resolve(currentDirectory, "../../../build", executable);
export const consoleProductVersion = fs.readFileSync(path.resolve(currentDirectory, "../../../VERSION"), "utf8").trim();

async function waitForPairing(child: ChildProcessWithoutNullStreams): Promise<string> {
  return new Promise((resolve, reject) => {
    let buffered = "";
    let stderr = "";
    const timeout = setTimeout(() => reject(new Error("Console pairing URL was not available")), 15_000);
    child.stdout.on("data", (chunk: Buffer) => {
      buffered += chunk.toString("utf8");
      for (const line of buffered.split(/\r?\n/)) {
        if (line.startsWith("Pairing URL: ")) {
          clearTimeout(timeout);
          resolve(line.slice("Pairing URL: ".length));
          return;
        }
      }
    });
    child.stderr.on("data", (chunk: Buffer) => {
      stderr = (stderr + chunk.toString("utf8")).slice(-4096);
    });
    child.once("exit", (code) => {
      clearTimeout(timeout);
      const detail = stderr.trim() || "no stderr output";
      reject(new Error(`Console exited before pairing (code ${code ?? "unknown"}): ${detail}`));
    });
    child.once("error", (error) => {
      clearTimeout(timeout);
      reject(error);
    });
  });
}

export const test = base.extend<{ consoleProcess: ConsoleProcess }>({
  consoleProcess: async ({}, use) => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "loomspan-console-e2e-"));
    const profileDirectory = path.join(root, "profile");
    let running: { child: ChildProcessWithoutNullStreams; closed: Promise<void> } | undefined;
    async function stop() {
      if (!running) return;
      running.child.kill();
      await running.closed;
      running = undefined;
    }
    const fixture: ConsoleProcess = {
      origin: "",
      pairingUrl: "",
      profileDirectory,
      stop,
      async restart() {
        await stop();
        const child = spawn(binary, [
          "--config", path.join(profileDirectory, "config.yaml"), "--work-dir", path.join(root, "work"),
          "--listen", "127.0.0.1:0", "--no-open-browser",
        ], { cwd: root, stdio: ["pipe", "pipe", "pipe"], windowsHide: true });
        running = { child, closed: new Promise<void>((resolve) => child.once("close", resolve)) };
        fixture.pairingUrl = await waitForPairing(child);
        fixture.origin = new URL(fixture.pairingUrl).origin;
      },
    };
    try {
      await fixture.restart();
      await use(fixture);
    } finally {
      await stop();
      fs.rmSync(root, { recursive: true, force: true });
    }
  },
});

export { expect } from "@playwright/test";

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test } from "./fixtures/consoleProcess";

const currentDirectory = path.dirname(fileURLToPath(import.meta.url));
const portableTrace = path.resolve(
  currentDirectory,
  "../../../.framework-inputs/loomspan-console-fixtures/traces/single-attempt-success.ndjson",
);

test("opens a same-version trace file without a configured target", async ({ page, consoleProcess }) => {
  await page.goto(consoleProcess.pairingUrl);
  await expect(page.getByRole("navigation", { name: "Console" })).toBeVisible();
  await page.goto(`${consoleProcess.origin}/trace-storage`);
  await expect(page.getByRole("heading", { name: "Trace Storage" })).toBeVisible();

  const fileChooserPromise = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Open Trace File" }).click();
  await (await fileChooserPromise).setFiles(portableTrace);

  await expect(page).toHaveURL(/\/traces\/imported\/trace-single-attempt-success$/);
  await expect(page.getByRole("heading", { name: "Imported trace" })).toBeVisible();
  await expect(page.getByText("Imported evidence", { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
  await expect(page.getByText(/does not establish authenticity or provenance/i)).toBeVisible();
});

test("rejects a different-version trace without installing it", async ({ page, consoleProcess }) => {
  const original = fs.readFileSync(portableTrace, "utf8");
  const version = JSON.parse(original.split("\n", 1)[0]).metadata.consoleCompatibilityVersion;
  const mismatched = original.replace(`"consoleCompatibilityVersion":"${version}"`, '"consoleCompatibilityVersion":"9.9.9"');
  await page.goto(consoleProcess.pairingUrl);
  await expect(page.getByRole("navigation", { name: "Console" })).toBeVisible();
  await page.goto(`${consoleProcess.origin}/trace-storage`);

  await page.getByLabel("Trace files", { exact: true }).setInputFiles({
    name: "mismatched.ndjson",
    mimeType: "application/x-ndjson",
    buffer: Buffer.from(mismatched),
  });
  const results = page.getByRole("region", { name: "Trace file results" });
  await expect(results).toContainText("incompatible Loomspan version");
  await expect(results).toContainText(version);
  await expect(results).toContainText("9.9.9");
  await expect(page.getByText("No artifacts are currently stored.")).toBeVisible();
});

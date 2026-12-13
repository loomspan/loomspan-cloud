import { expect, test } from "./fixtures/consoleProcess";

test("pairs, authenticates to the pinned JVM, and opens its completed run", async ({ page, request, consoleProcess }) => {
  const address = process.env.LOOMSPAN_CONSOLE_SMOKE_TARGET;
  const key = process.env.LOOMSPAN_CONSOLE_SMOKE_TARGET_KEY;
  if (!address || !key) {
    throw new Error("From platform/ run python3 ../execution-engine/build-pinned.py --verify-console-target to start the pinned Framework JVM");
  }
  const anonymous = await request.get(new URL("/_loomspan/observability/v1/instance", address).href);
  expect(anonymous.status()).toBe(401);

  await page.goto(consoleProcess.pairingUrl);
  const navigation = page.getByRole("navigation", { name: "Console" });
  await expect(navigation).toBeVisible();
  await navigation.getByRole("link", { name: "Target" }).click();
  await page.getByLabel("Target address").fill(address);
  await page.getByLabel("Application key").fill(key);
  await page.getByRole("button", { name: "Connect" }).click();

  const context = page.getByRole("complementary", { name: "Current target and live context" });
  await expect(context).toContainText("AuthenticationESTABLISHED");
  await expect(context).toContainText("CompatibilityCOMPATIBLE");
  await navigation.getByRole("link", { name: "Traces" }).click();
  const row = page.getByRole("row").filter({ hasText: "session-single-attempt-success" });
  await expect(row).toContainText("default");
  await row.getByRole("link", { name: "trace-single-attempt-success" }).click();
  await expect(page.getByRole("heading", { name: "Trace Detail" })).toBeVisible();
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });
  await page.getByRole("tab", { name: "Records", exact: true }).click();
  const responseRecord = page.getByRole("row", { name: /MODEL_RESPONSE_RECEIVED/ });
  await responseRecord.getByRole("button", { name: "Response", exact: true }).click();
  await expect(page.getByRole("region", { name: "Model response for record 4", exact: true })).toContainText("fixture response");
});

import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  testIgnore: "framework-target.spec.ts",
  outputDir: "./test-results",
  use: {
    browserName: "chromium",
    trace: "retain-on-failure"
  },
});

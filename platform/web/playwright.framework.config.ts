import { defineConfig } from "@playwright/test";
import base from "./playwright.config";

export default defineConfig(base, {
  testIgnore: [],
  testMatch: "framework-target.spec.ts",
  outputDir: "./framework-target-test-results",
  use: { trace: "off" },
});

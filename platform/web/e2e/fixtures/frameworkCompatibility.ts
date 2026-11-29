import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const fixture = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../../.framework-inputs/loomspan-console-fixtures/application-rest/instance-status.json",
);
const version = JSON.parse(fs.readFileSync(fixture, "utf8")).consoleCompatibilityVersion;
if (typeof version !== "string" || version.length === 0) {
  throw new Error("Pinned Framework instance fixture has no compatibility version");
}
export const frameworkCompatibilityVersion: string = version;

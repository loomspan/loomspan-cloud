import { expect, test } from "vitest";
import { describeSchema } from "./invocationSchema";

test("builds only the declared required tree, including literal property names", () => {
  const schema = describeSchema({
    type: "object", additionalProperties: false, required: ["__proto__", "count", "nested"],
    properties: {
      ["__proto__"]: { type: "boolean" }, count: { type: "integer" }, optional: { type: "string" },
      nested: { type: "object", properties: { list: { type: "array", items: { type: "number" } } }, required: ["list"] },
    },
  });
  expect(JSON.stringify(schema.example)).toBe('{"__proto__":false,"count":0,"nested":{"list":[]}}');
  expect(describeSchema({ type: "object", additionalProperties: false }).note).toContain("Empty object only");
  expect(describeSchema({ type: "object", properties: {} }).note).toContain("Open object");
});

test.each([
  { type: "object", properties: { value: { type: "string", pattern: "^ABC" } }, required: ["value"] },
  { type: "object", properties: { value: { type: "array", items: { $ref: "#/$defs/thing" } } } },
  { type: "object", required: "unknown" },
  { type: "object", properties: { child: false } },
  { type: "object", minProperties: 1 },
  { type: "object", anyOf: [] },
  { type: "object", properties: { amount: { type: "integer", minimum: 1 } } },
])("omits examples for unsupported constraints or incomplete declarations %j", (value) => {
  const schema = describeSchema(value);
  expect(schema.partial).toBe(true);
  expect(schema.example).toBeUndefined();
});

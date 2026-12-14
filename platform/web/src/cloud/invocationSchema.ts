export type JsonObject = Record<string, unknown>;

export function object(value: unknown): value is JsonObject {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

export function at(value: unknown, ...keys: string[]) {
  for (const key of keys) value = object(value) ? value[key] : undefined;
  return value;
}

export function strings(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === "string");
}

export type Schema = {
  type: string;
  description?: string;
  fields?: { name: string; required?: boolean; schema: Schema }[];
  item?: Schema;
  additional?: Schema;
  note?: string;
  partial?: boolean;
  example?: unknown;
};

const annotations = ["type", "description", "title", "$schema", "$id", "examples", "default"];

// Interpret only the simple declarations emitted in skill schemas. Any unhandled
// constraint suppresses the example for the whole tree, even on optional fields.
export function describeSchema(value: unknown, depth = 0): Schema {
  if (!object(value) || depth > 16) return { type: "See Raw OpenAPI", partial: true };
  const { type, properties, required = [], additionalProperties = true, description } = value;
  const schema: Schema = {
    type: typeof type === "string" ? type : strings(type) ? type.join(" or ") : "Type unspecified",
    description: typeof description === "string" ? description : undefined,
  };
  const simple = (...keys: string[]) => Object.keys(value).every((key) => annotations.includes(key) || keys.includes(key));
  const nullable = strings(type) && type.length === 2 && type.includes("null");
  const shape = nullable ? type.find((name) => name !== "null") : type;
  if (shape === "object" || object(properties)) {
    const fields = properties === undefined ? {} : properties;
    if (!object(fields)) return { ...schema, partial: true };
    if (object(additionalProperties)) schema.additional = describeSchema(additionalProperties, depth + 1);
    const validRequired = strings(required) && new Set(required).size === required.length;
    schema.fields = Object.entries(fields).map(([name, field]) => ({
      name, required: validRequired ? required.includes(name) : undefined, schema: describeSchema(field, depth + 1),
    }));
    if (type !== "object" || !validRequired || required.some((key) => !Object.hasOwn(fields, key)) ||
        typeof additionalProperties !== "boolean" || !simple("properties", "required", "additionalProperties") ||
        schema.fields.some((field) => field.schema.partial)) {
      return { ...schema, partial: true };
    }
    if (!schema.fields.length) schema.note = additionalProperties
      ? "Open object. No fields are declared."
      : "Empty object only. No fields are accepted.";
    schema.example = Object.fromEntries(schema.fields.filter((field) => field.required)
      .map(({ name, schema }) => [name, schema.example]));
  } else if (shape === "array") {
    if (value.items !== undefined) schema.item = describeSchema(value.items, depth + 1);
    if (nullable || !simple("items") || schema.item?.partial) return { ...schema, partial: true };
    schema.example = [];
  } else if (simple()) {
    switch (type) {
      case "string": schema.example = "example"; break;
      case "boolean": schema.example = false; break;
      case "number": case "integer": schema.example = 0; break;
      case "null": schema.example = null; break;
      default: schema.partial = true;
    }
  } else schema.partial = true;
  return schema;
}

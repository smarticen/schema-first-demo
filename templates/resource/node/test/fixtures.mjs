import { fromJson, getOption } from "@bufbuild/protobuf";
import { TimestampSchema } from "@bufbuild/protobuf/wkt";
import { field as validation } from "@bufbuild/protovalidate/gen/buf/validate/validate_pb.js";
import { resources } from "../.build/src/gen/resource.js";

// Required-reference cycles are rejected by generation. At least one resource
// can therefore be saved without creating dependent records.
export const standalone =
  resources.find((r) => !r.fields.some((f) => f.reference)) ??
  resources.find((r) => !r.fields.some((f) => f.reference && f.required));

export const instant = "2024-06-12T00:00:00.123456789Z";

// Prefer the schema's Protovalidate examples. Customize these fixtures for
// application-specific rules such as CEL expressions spanning several fields.
export function sample(resource, field, fallback, edit = false) {
  const descriptor = resource.schema.fields.find((f) => f.name === field.name);
  const rules = getOption(descriptor, validation).type.value;
  if (!rules) return fallback;
  const index = edit ? 1 : 0;
  if (rules.example?.length) return rules.example[index] ?? rules.example[0];
  if (Object.hasOwn(rules, "const")) return rules.const;
  if (rules.in?.length) return rules.in[index] ?? rules.in[0];
  if (rules.wellKnown?.value === true) {
    switch (rules.wellKnown.case) {
      case "email":
        return edit ? "updated@example.com" : "sample@example.com";
      case "uuid":
        return edit ? "72cf6150-9e33-4813-923a-489df349f889" : "33315018-c16d-4d85-86d8-3cceae0259c5";
      case "uri":
        return edit ? "https://example.org/update" : "https://example.org/";
    }
  }
  return fallback;
}

const defaults = {
  string: "Sample",
  bool: true,
  int32: 1,
  int64: 1n,
  uint32: 1,
  uint64: 1n,
  float: 1.5,
  double: 1.5,
  timestamp: fromJson(TimestampSchema, instant),
};

export function example(resource, boundaryValues) {
  return Object.fromEntries(
    resource.fields.map((f) => {
      if (f.reference) return [f.localName, ""];
      if (boundaryValues) return [f.localName, boundaryValues[f.kind]];
      return [f.localName, sample(resource, f, defaults[f.kind])];
    }),
  );
}

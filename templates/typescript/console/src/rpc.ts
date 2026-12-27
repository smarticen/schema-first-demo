import {
  create,
  createRegistry,
  type DescField,
  type DescMessage,
  type DescMethodServerStreaming,
  type DescMethodUnary,
  fromJsonString,
  type Message,
  ScalarType,
  toJsonString,
} from "@bufbuild/protobuf";
import { FeatureSet_FieldPresence } from "@bufbuild/protobuf/wkt";
import type { Transport } from "@connectrpc/connect";
import { hostedServices, policies, supportsBrowser } from "./gen/sdk.js";

export type Method = DescMethodUnary | DescMethodServerStreaming;

export const catalog = hostedServices
  .map((service) => ({ service, methods: service.methods.filter(supportsBrowser) }))
  .filter(({ methods }) => methods.length > 0);

// Include imported messages so Any can resolve its @type using the app's own descriptors.
const files = new Set(hostedServices.map((service) => service.file));
for (const file of files) {
  for (const dependency of file.dependencies) files.add(dependency);
}
const registry = createRegistry(...files);

export function operation(method: Method) {
  return `/${method.parent.typeName}/${method.name}`;
}

export function fieldType(field: DescField) {
  const value =
    field.scalar !== undefined
      ? ScalarType[field.scalar].toLowerCase()
      : (field.message?.typeName ?? field.enum?.typeName ?? field.proto.typeName);
  if (field.fieldKind === "map") return `map<${ScalarType[field.mapKey].toLowerCase()}, ${value}>`;
  if (field.fieldKind === "list") return `repeated ${value}`;
  if (field.presence === FeatureSet_FieldPresence.LEGACY_REQUIRED) return `required ${value}`;
  if (field.proto.proto3Optional) return `optional ${value}`;
  return value;
}

export function initialJSON(input: DescMessage) {
  // Unlike Empty, Value requires an active oneof even for JSON null.
  if (input.typeName === "google.protobuf.Value") return "null";
  // An uninitialized proto2 message with required fields cannot be encoded.
  if (input.fields.some((field) => field.presence === FeatureSet_FieldPresence.LEGACY_REQUIRED)) return "{}";
  return toJsonString(input, create(input), { registry, alwaysEmitImplicit: true, prettySpaces: 2 });
}

export class InputError extends Error {}

async function* single(message: Message) {
  yield message;
}

// Parse once, retaining both the request and idempotency key across a sign-in retry.
export function prepare(method: Method, source: string) {
  let request: Message;
  try {
    request = fromJsonString(method.input, source, { registry });
  } catch (error) {
    throw new InputError(error instanceof Error ? error.message : "请求 JSON 无效");
  }
  const policy = policies[operation(method)];
  const headers = new Headers();
  if (policy?.idempotent) headers.set("Idempotency-Key", crypto.randomUUID());
  const timeout = policy?.timeoutMs || undefined;

  return async (transport: Transport, signal: AbortSignal, receive: (json: string) => void) => {
    let length = 0;
    let count = 0;
    function emit(message: Message) {
      signal.throwIfAborted();
      const body = toJsonString(method.output, message, { registry, prettySpaces: 2 });
      length += body.length;
      if (++count > 100 || length > 1_000_000) throw new Error("响应超过显示上限，已停止接收。");
      receive(body);
    }
    signal.throwIfAborted();
    if (method.methodKind === "unary") {
      const result = await transport.unary(method, signal, timeout, headers, request);
      emit(result.message);
    } else {
      const result = await transport.stream(method, signal, timeout, headers, single(request));
      for await (const frame of result.message) emit(frame);
    }
  };
}

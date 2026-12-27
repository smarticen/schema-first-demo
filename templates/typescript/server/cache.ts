import { createHash } from "node:crypto";
import { type DescMessage, fromBinary, toBinary } from "@bufbuild/protobuf";
import { isReflectMessage, type ReflectMessage, reflect } from "@bufbuild/protobuf/reflect";
import {
  Code,
  ConnectError,
  createContextKey,
  type UnaryRequest,
  type UnaryResponse,
} from "@connectrpc/connect";
import { LRUCache } from "lru-cache";
import type { Policy } from "../src/gen/sdk.js";

type Result = { hash: string; bytes: Uint8Array };
type Pending = { hash: string; result: Promise<UnaryResponse> };
export const responseHeaders = createContextKey<Pick<UnaryResponse, "header" | "trailer"> | undefined>(
  undefined,
);

// Protobuf-ES writes maps in object iteration order. Only project schemas
// that contain maps, and never reorder the request received by the handler.
const mapSchemas = new WeakMap<DescMessage, boolean>();

function containsMaps(schema: DescMessage, seen = new Set<DescMessage>()): boolean {
  if (seen.has(schema)) return false;
  seen.add(schema);
  return schema.fields.some(
    (field) => field.fieldKind === "map" || (!!field.message && containsMaps(field.message, seen)),
  );
}

function ordered(input: ReflectMessage): ReflectMessage {
  let hasMaps = mapSchemas.get(input.desc);
  if (hasMaps === undefined) {
    hasMaps = containsMaps(input.desc);
    mapSchemas.set(input.desc, hasMaps);
  }
  if (!hasMaps) return input;

  const out = reflect(input.desc);
  const unknown = input.getUnknown();
  if (unknown) out.setUnknown(unknown);
  for (const field of input.fields) {
    if (!input.isSet(field)) continue;
    if (field.fieldKind === "map") {
      const map = out.get(field);
      const pairs = Array.from(input.get(field));
      pairs.sort(([a], [b]) => (String(a) < String(b) ? -1 : String(a) > String(b) ? 1 : 0));
      for (const [key, value] of pairs) map.set(key, isReflectMessage(value) ? ordered(value) : value);
    } else if (field.fieldKind === "list" && field.message) {
      const list = out.get(field);
      for (const value of input.get(field)) list.add(isReflectMessage(value) ? ordered(value) : value);
    } else {
      const value = input.get(field);
      out.set(field, isReflectMessage(value) ? ordered(value) : value);
    }
  }
  return out;
}

function fingerprint(req: UnaryRequest, fields: readonly string[]) {
  const input = reflect(req.method.input, req.message);
  const key = fields.length ? reflect(req.method.input) : ordered(input);
  for (const name of fields) {
    const field = input.fields.find((f) => f.name === name);
    if (!field) throw new ConnectError("invalid cache key field", Code.Internal);
    if (input.isSet(field)) key.set(field, input.get(field));
  }
  return createHash("sha256").update(toBinary(req.method.input, key.message)).digest("base64url");
}

function entries(max: number) {
  return new LRUCache<string, Result>({
    max,
    maxSize: 16 << 20,
    sizeCalculation: (r, key) => r.bytes.byteLength + r.hash.length + key.length,
  });
}

// Request coalescing and replay are process-local. Use a transactional
// idempotency store if requests can move between replicas or survive restarts.
export class ResponseCache {
  private reads = entries(1024);
  private writes = entries(4096);
  private pendingReads = new Map<string, Pending>();
  private pendingWrites = new Map<string, Pending>();
  private generation = 0;
  private writers = 0;

  private invalidate() {
    this.generation++;
    this.reads.clear();
  }

  // Client streams can commit a prefix and fail before their first reply.
  // Bypass cached reads while user code runs and invalidate even on failure.
  async streamWrite<T>(work: () => Promise<T>) {
    this.writers++;
    try {
      return await work();
    } finally {
      this.writers--;
      this.invalidate();
    }
  }

  async call(req: UnaryRequest, policy: Policy, owner: string, next: () => Promise<UnaryResponse>) {
    if (this.writers && policy.cacheTtlSeconds) return next();
    const replay = policy.idempotent && req.header.get("Idempotency-Key");
    if (!replay && !policy.cacheTtlSeconds) {
      const res = await next();
      if (policy.invalidatesCache) this.invalidate();
      return res;
    }
    if (replay && Buffer.byteLength(replay) > 256)
      throw new ConnectError("idempotency key exceeds 256 bytes", Code.InvalidArgument, {
        "X-Error-Reason": "INVALID_IDEMPOTENCY_KEY",
      });

    const generation = this.generation;
    const hash = fingerprint(req, replay ? [] : policy.cacheKeyFields);
    const key = JSON.stringify([owner, replay ? "write" : generation, replay || hash]);
    const cache = replay ? this.writes : this.reads;
    const pending = replay ? this.pendingWrites : this.pendingReads;
    const hit = cache.get(key) ?? pending.get(key);
    if (hit) {
      if (hit.hash !== hash) {
        throw new ConnectError("idempotency key used for a different request", Code.AlreadyExists, {
          "X-Error-Reason": "IDEMPOTENCY_CONFLICT",
        });
      }
      const bytes = "bytes" in hit ? hit.bytes : toBinary(req.method.output, (await hit.result).message);
      req.signal.throwIfAborted();
      // Preserve the current call's negotiated content type and metadata.
      const headers = req.contextValues.get(responseHeaders);
      if (!headers) throw new ConnectError("missing response context", Code.Internal);
      const { header, trailer } = headers;
      if (replay) header.set("X-Idempotency-Replay", "true");
      else header.set("X-Cache", "bytes" in hit ? "HIT" : "MISS");
      return {
        stream: false as const,
        service: req.service,
        method: req.method,
        header,
        trailer,
        message: fromBinary(req.method.output, bytes),
      };
    }
    if (pending.size >= 1024)
      throw new ConnectError("server busy", Code.ResourceExhausted, { "X-Error-Reason": "SERVER_BUSY" });
    // Reserve the key before user code, including synchronous re-entry.
    const result = Promise.resolve().then(next);
    pending.set(key, { hash, result });
    try {
      const res = await result;
      if (replay && policy.invalidatesCache) this.invalidate();
      if (!replay) res.header.set("X-Cache", "MISS");
      // A read issued before a write must never repopulate the new generation.
      if (replay || generation === this.generation) {
        const ttl = replay ? 86_400_000 : policy.cacheTtlSeconds * 1000;
        cache.set(key, { hash, bytes: toBinary(req.method.output, res.message) }, { ttl });
      }
      return res;
    } finally {
      pending.delete(key);
    }
  }
}

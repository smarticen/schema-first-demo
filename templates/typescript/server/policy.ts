import { type DescService, type Message, ScalarType } from "@bufbuild/protobuf";
import { isReflectMessage, type ReflectMessage, reflect } from "@bufbuild/protobuf/reflect";
import { FeatureSet_FieldPresence } from "@bufbuild/protobuf/wkt";
import {
  Code,
  ConnectError,
  createContextKey,
  type HandlerContext,
  type Interceptor,
  type StreamRequest,
  type UnaryRequest,
} from "@connectrpc/connect";
import { TokenBucket } from "limiter";
import { LRUCache } from "lru-cache";
import { type Policy, policies } from "../src/gen/sdk.js";
import { type AuthOptions, authorize, peerKey, principalKey } from "./auth.js";
import { ResponseCache, responseHeaders } from "./cache.js";
import { validate } from "./gen/validation.js";

type Request = StreamRequest | UnaryRequest;
export type AuditEvent = {
  operation: string;
  principal: string;
  ok: boolean;
  code: Code | 0;
  durationMs: number;
  replayed: boolean;
  cacheHit: boolean;
};
export type PolicyOptions = AuthOptions & { audit?: (event: AuditEvent) => void };
export const deadlineKey = createContextKey<number | undefined>(undefined);

export function scopeValue(input: ReflectMessage, path: string) {
  let value: unknown = input;
  for (const name of path.split(".")) {
    if (!isReflectMessage(value)) return "";
    const field = value.fields.find((f) => f.name === name);
    // Match Go's HasPresence/Has: an explicitly absent field is denied,
    // but implicit proto3 zero and false have canonical scalar values.
    if (!field || (field.presence !== FeatureSet_FieldPresence.IMPLICIT && !value.isSet(field))) return "";
    if (
      field.fieldKind === "scalar" &&
      (field.scalar === ScalarType.FLOAT || field.scalar === ScalarType.DOUBLE)
    )
      return "";
    value = value.get(field);
  }
  switch (typeof value) {
    case "string":
    case "bigint":
    case "boolean":
    case "number":
      return String(value);
    default:
      return "";
  }
}

function check(req: Request, message: Message, policy: Policy) {
  req.signal.throwIfAborted();
  validate(req.method.input, message);

  if (!policy.scopeField) return "";
  const scope = scopeValue(reflect(req.method.input, message), policy.scopeField);
  const user = req.contextValues.get(principalKey);
  if (!scope || !Array.isArray(user?.scopes) || !user.scopes.includes(scope)) {
    throw new ConnectError("scope not authorized", Code.PermissionDenied, {
      "X-Error-Reason": "SCOPE_DENIED",
    });
  }
  return scope;
}

function safeError(error: unknown) {
  if (error instanceof ConnectError) return error;
  if (error instanceof Error && error.name === "TimeoutError") {
    return new ConnectError("deadline exceeded", Code.DeadlineExceeded);
  }
  if (error instanceof Error && error.name === "AbortError")
    return new ConnectError("canceled", Code.Canceled);
  return new ConnectError("internal server error", Code.Internal, undefined, undefined, error);
}

function operationOf({ service, method }: HandlerContext) {
  const operation = `/${service.typeName}/${method.name}`;
  const policy = policies[operation];
  if (!policy) throw new ConnectError("missing RPC policy", Code.Internal);
  return { operation, policy };
}

// Use one budget from the first auth check through the final stream message.
// The adapter also aborts its context on decoding errors before interception.
function beginCall(ctx: HandlerContext, audit: (event: AuditEvent) => void) {
  const { operation, policy } = operationOf(ctx);
  const started = performance.now();
  const clientTimeout = ctx.timeoutMs() ?? Infinity;
  const timeout = Math.min(clientTimeout, policy.timeoutMs || Infinity);
  const deadline = Date.now() + timeout;
  const timedOut = () => new ConnectError("deadline exceeded", Code.DeadlineExceeded);
  let signal = ctx.signal;
  let timer: ReturnType<typeof setTimeout> | undefined;
  if (Number.isFinite(deadline)) ctx.values.set(deadlineKey, deadline);
  // Connect already owns the client timer. Only arm an earlier schema deadline.
  if (timeout < clientTimeout) {
    const controller = new AbortController();
    signal = AbortSignal.any([ctx.signal, controller.signal]);
    const arm = () => {
      const remaining = deadline - Date.now();
      if (remaining <= 0) controller.abort(timedOut());
      else timer = setTimeout(arm, Math.min(remaining, 0x7fffffff));
    };
    arm();
  }
  const timeoutMs = () => (Number.isFinite(deadline) ? Math.max(0, deadline - Date.now()) : undefined);

  let finished = false;
  function finish(code: Code | 0 = 0) {
    if (finished) return;
    finished = true;
    clearTimeout(timer);
    signal.removeEventListener("abort", onAbort);
    if (!policy.auditLog) return;
    // Never log request values, headers, idempotency keys or exception text.
    audit({
      operation,
      principal: ctx.values.get(principalKey)?.id ?? "",
      ok: code === 0,
      code,
      durationMs: Math.floor(performance.now() - started),
      replayed: ctx.responseHeader.get("X-Idempotency-Replay") === "true",
      cacheHit: ctx.responseHeader.get("X-Cache") === "HIT",
    });
  }
  function fail(cause: unknown) {
    const error = safeError(signal.aborted ? signal.reason : Date.now() >= deadline ? timedOut() : cause);
    finish(error.code);
    return error;
  }
  function onAbort() {
    finish(safeError(signal.reason).code);
  }
  if (signal.aborted) onAbort();
  else signal.addEventListener("abort", onAbort, { once: true });

  // AbortSignal alone cannot bound a callback that ignores cancellation.
  // Remove the waiter after each result, including long-lived streams.
  async function wait<T>(work: () => Promise<T>) {
    signal.throwIfAborted();
    if (Date.now() >= deadline) throw timedOut();
    let abort!: () => void;
    const interrupted = new Promise<never>((_, reject) => {
      abort = () => reject(signal.reason);
      signal.addEventListener("abort", abort, { once: true });
    });
    try {
      const result = await Promise.race([interrupted, work()]);
      signal.throwIfAborted();
      if (Date.now() >= deadline) throw timedOut();
      return result;
    } finally {
      signal.removeEventListener("abort", abort);
    }
  }
  return { operation, policy, signal, timeoutMs, finish, fail, wait };
}

export function createPolicy(options: PolicyOptions) {
  const caches = new WeakMap<DescService, ResponseCache>();
  function cacheFor(service: DescService) {
    let cache = caches.get(service);
    if (!cache) {
      cache = new ResponseCache();
      caches.set(service, cache);
    }
    return cache;
  }
  const sink = options.audit ?? ((event: AuditEvent) => console.info(JSON.stringify(event)));
  async function audit(event: AuditEvent) {
    try {
      await sink(event);
    } catch {
      console.error("RPC audit sink failed");
    }
  }
  const limits = new Map<string, LRUCache<string, TokenBucket>>();
  const callKey = createContextKey<ReturnType<typeof beginCall> | undefined>(undefined);

  function limit(ctx: HandlerContext, operation: string, policy: Policy) {
    const rpm = policy.requestsPerMinute;
    if (!rpm) return;
    let buckets = limits.get(ctx.service.typeName);
    if (!buckets) {
      buckets = new LRUCache({ max: 4096 });
      limits.set(ctx.service.typeName, buckets);
    }
    const scope =
      policy.rateScope === "ip"
        ? ctx.values.get(peerKey)
        : policy.rateScope === "user"
          ? ctx.values.get(principalKey)?.id
          : undefined;
    const key = `${operation}:${scope || "global"}`;
    let bucket = buckets.get(key);
    if (!bucket) {
      bucket = new TokenBucket({ bucketSize: rpm, tokensPerInterval: rpm, interval: "minute" });
      // Match rate.NewLimiter: allow the full initial burst, then refill continuously.
      bucket.content = rpm;
      buckets.set(key, bucket);
    }
    if (!bucket.tryRemoveTokens(1)) {
      throw new ConnectError("rate limit exceeded", Code.ResourceExhausted, {
        "X-Error-Reason": "RATE_LIMIT_EXCEEDED",
        "Retry-After": String(Math.max(1, Math.ceil(bucket.getWaitTime(1) / 1000))),
      });
    }
  }

  // Connect runs this gate before reading or decompressing the request body.
  async function requestGate(ctx: HandlerContext) {
    ctx.values.set(responseHeaders, { header: ctx.responseHeader, trailer: ctx.responseTrailer });
    const call = beginCall(ctx, audit);
    ctx.values.set(callKey, call);
    const { operation, policy, signal, timeoutMs } = call;
    try {
      await call.wait(() => authorize({ ...ctx, signal, timeoutMs }, policy, options));
      // One admission per RPC, including client and bidirectional streams.
      limit(ctx, operation, policy);
    } catch (error) {
      throw call.fail(error);
    }
  }

  const interceptor: Interceptor = (next) => async (req) => {
    const call = req.contextValues.get(callKey);
    if (!call) throw new ConnectError("missing request gate", Code.Internal);
    const { operation, policy, signal, wait, finish, fail } = call;
    req = { ...req, signal };
    const cache = cacheFor(req.service);
    const principal = req.contextValues.get(principalKey)?.id ?? "";
    try {
      if (req.stream) {
        const stream = req;
        const run = <T>(work: () => Promise<T>) =>
          policy.invalidatesCache ? cache.streamWrite(work) : work();
        async function* checked() {
          for await (const input of stream.message) {
            check(stream, input, policy);
            yield input;
          }
        }
        const output = await wait(() => run(() => next({ ...stream, message: checked() })));
        if (!output.stream) throw new ConnectError("expected stream", Code.Internal);
        const messages = output.message;
        async function* respond() {
          const iterator = messages[Symbol.asyncIterator]();
          let complete = false;
          try {
            while (true) {
              const item = await wait(() => run(() => iterator.next()));
              if (item.done) {
                complete = true;
                finish();
                return;
              }
              yield item.value;
            }
          } catch (error) {
            throw fail(error);
          } finally {
            if (!complete) {
              finish(Code.Canceled);
              // A pending next() can block return() if user code ignores the signal.
              void run(async () => iterator.return?.()).catch(() => {});
            }
          }
        }
        return { ...output, message: respond() };
      }

      const unary = req;
      const scope = check(unary, unary.message, policy);
      // Scope partitions reads. For writes the full input already includes
      // scope, so a changed scope must conflict under the same principal/key.
      const owner = JSON.stringify([operation, principal, policy.idempotent ? "" : scope]);
      // Bound each caller independently. Keep the underlying write in flight
      // until it settles, even if the first caller has already timed out.
      const response = await wait(() =>
        cache.call(unary, policy, owner, async () => {
          const res = await next(unary);
          if (res.stream) throw new ConnectError("expected unary response", Code.Internal);
          return res;
        }),
      );
      finish();
      return response;
    } catch (error) {
      throw fail(error);
    }
  };
  return { requestGate, interceptors: [interceptor] };
}

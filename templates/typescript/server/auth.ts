import { timingSafeEqual } from "node:crypto";
import {
  Code,
  ConnectError,
  createContextKey,
  createContextValues,
  type HandlerContext,
} from "@connectrpc/connect";
import type { ConnectNodeAdapterOptions } from "@connectrpc/connect-node";
import { grantsMatch, type Policy, type Principal, resolvePrincipal } from "../src/gen/sdk.js";

export type { Principal };

export interface AuthOptions {
  local?: boolean;
  token?: string;
  // Limit both configured identities to the selected fully qualified RPC services.
  credentialService?: string | ReadonlyMap<string, readonly string[]>;
  permissions?: readonly string[];
  roles?: readonly string[];
  scopes?: readonly string[];
  authenticate?: (ctx: HandlerContext) => Principal | undefined | Promise<Principal | undefined>;
}

export const peerKey = createContextKey("");
export const principalKey = createContextKey<Required<Principal> | undefined>(undefined);
const isLocal = createContextKey(false);

export const contextValues: ConnectNodeAdapterOptions["contextValues"] = (req) => {
  const peer = req.socket.remoteAddress ?? "";
  // Even an empty Authorization header must not fall back to the local identity.
  const disallowed = Object.keys(req.headers).some((key) => {
    const k = key.toLowerCase();
    return (
      k === "authorization" ||
      k === "forwarded" ||
      k.startsWith("x-forwarded-") ||
      k === "x-real-ip" ||
      k === "via"
    );
  });
  const host = req.headers.host ?? req.headers[":authority"];
  const site = req.headers["sec-fetch-site"];
  const origin = req.headers.origin;
  const local =
    ["127.0.0.1", "::1", "::ffff:127.0.0.1"].includes(peer) &&
    typeof host === "string" &&
    /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d{1,5})?$/.test(host) &&
    (!origin || origin === `http://${host}`) &&
    (!site || site === "same-origin") &&
    !disallowed &&
    req.headers["x-sf-local"] === "1";
  return createContextValues().set(peerKey, peer).set(isLocal, local);
};

function configuredPrincipal(ctx: HandlerContext, options: AuthOptions): Required<Principal> | undefined {
  const service = options.credentialService;
  const authorization = ctx.requestHeader.get("Authorization");
  let id: string;
  if (authorization !== null) {
    if (!options.token) return;
    const token = Buffer.from(`Bearer ${options.token}`);
    const value = Buffer.from(authorization);
    if (value.length !== token.length || !timingSafeEqual(value, token)) return;
    id = "token";
  } else if (options.local && ctx.values.get(isLocal)) {
    id = "local";
  } else return;
  const { roles, scopes, permissions } = options;
  const user = resolvePrincipal({ id, roles, scopes, permissions });
  if (typeof service === "string") return service === ctx.service.typeName ? user : undefined;
  if (service === undefined) return user;
  // A starter token's service allowlist also caps inherited permissions.
  const grants = service.get(ctx.service.typeName);
  if (!grants) return;
  return { ...user, permissions: grants.filter((p) => user.permissions.includes(p)) };
}

export async function authorize(ctx: HandlerContext, policy: Policy, options: AuthOptions) {
  if (policy.public) return;
  let user: Required<Principal> | undefined;
  try {
    if (options.authenticate) {
      const identity = await options.authenticate(ctx);
      if (identity) user = resolvePrincipal(identity);
    } else user = configuredPrincipal(ctx, options);
  } catch {
    // An authentication backend failure must not disclose credentials or exception text.
  }
  ctx.signal.throwIfAborted();
  if (typeof user?.id !== "string" || !user.id)
    throw new ConnectError("authentication required", Code.Unauthenticated, {
      "X-Error-Reason": "UNAUTHENTICATED",
    });
  // The identity is authenticated even when permission checks below deny it.
  ctx.values.set(principalKey, user);
  if (!policy.permissions.length && !policy.roles.length) return;
  if (grantsMatch(ctx.method, user)) return;

  // Preserve the original error reason and first missing grant on denials.
  const missing = policy.permissions.find((p) => !user.permissions.includes(p));
  if (missing !== undefined) {
    throw new ConnectError(`missing permission: ${missing}`, Code.PermissionDenied, {
      "X-Error-Reason": "PERMISSION_DENIED",
    });
  }
  throw new ConnectError("missing required role", Code.PermissionDenied, {
    "X-Error-Reason": "ROLE_DENIED",
  });
}

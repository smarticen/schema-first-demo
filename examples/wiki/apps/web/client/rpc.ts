import type { DescField, DescMethod, DescMethodServerStreaming, DescMethodUnary, DescService } from "@bufbuild/protobuf";
import { createMongoAbility, subject } from "@casl/ability";
import { createClient, type Client, Code, ConnectError, type Interceptor, type Transport } from "@connectrpc/connect";

export type ErrorContract = Readonly<{
  enum: string;
  name: string;
  reason: string;
  number: number;
  status: number;
  grpcCode: number;
  message: string;
  i18nKey: string;
  retryable: boolean;
  faultClass: number;
}>;

export function rpcError(contract: ErrorContract): ConnectError {
  const code = contract.status === 409 && contract.reason === "IDEMPOTENCY_CONFLICT" ? Code.AlreadyExists : contract.grpcCode as Code;
  const message = code === Code.Internal || code === Code.Unknown ? "internal server error" : contract.message;
  const error = new ConnectError(message, code);
  error.metadata.set("X-Error-Reason", contract.reason);
  if (/^[\x20-\x7e]+$/.test(contract.i18nKey) && contract.i18nKey.trim() === contract.i18nKey) {
    error.metadata.set("X-I18n-Key", contract.i18nKey);
  }
  if (contract.retryable) error.metadata.set("X-Retryable", "true");
  if (contract.faultClass) error.metadata.set("X-Fault-Class", String(contract.faultClass));
  return error;
}

// Top-level Protobuf enum values live in the surrounding package.
function packageOf(name: string) {
  return name.slice(0, name.lastIndexOf(".") + 1);
}

export function errorReason(error: unknown): string {
  return error instanceof ConnectError ? (error.metadata.get("X-Error-Reason") ?? "") : "";
}

export function isAccessLostError(error: unknown): boolean {
  if (!error) return false;
  const code = ConnectError.from(error).code;
  return code === Code.Unauthenticated || code === Code.PermissionDenied || code === Code.NotFound;
}

export function createErrors(contracts: readonly ErrorContract[]) {
  const faultsByName = new Map(contracts.map((c) => [packageOf(c.enum) + c.name, c]));
  function serviceError(service: string, reason: string, message: string, code: Code): ConnectError {
    const fault = faultsByName.get(packageOf(service) + reason);
    // A declared error keeps its public message, including an empty one.
    // The caller's fallback is only for undeclared reasons.
    if (fault) return rpcError(fault);
    const safe = /^[\x20-\x7e]+$/.test(reason) && reason === reason.trim();
    const publicMessage = code === Code.Internal || code === Code.Unknown ? "internal server error" : message;
    return new ConnectError(publicMessage, code, safe ? { "X-Error-Reason": reason } : undefined);
  }

  const i18nKeysByReason = new Map(contracts.filter((c) => c.i18nKey).map((c) => [c.reason, c.i18nKey]));
  const retryableByReason = new Map(contracts.filter((c) => c.retryable).map((c) => [c.reason, true]));

  function errorI18nKey(error: unknown): string {
    if (!(error instanceof ConnectError)) return "";
    return error.metadata.get("X-I18n-Key") || (i18nKeysByReason.get(errorReason(error)) ?? "");
  }

  function isRetryableError(error: unknown): boolean {
    return error instanceof ConnectError
      && (error.metadata.get("X-Retryable") === "true" || retryableByReason.has(errorReason(error)));
  }

  function formatContractError(
    error: unknown,
    labels?: ReadonlyMap<string, string> | Readonly<Record<string, string>>,
    fallback?: (err: ConnectError) => string,
  ): string {
    if (!(error instanceof ConnectError)) {
      return error instanceof Error ? error.message : String(error);
    }
    const key = errorI18nKey(error);
    const label = key
      ? labels instanceof Map
        ? labels.get(key)
        : labels && Object.hasOwn(labels, key)
          ? (labels as Readonly<Record<string, string>>)[key]
          : undefined
      : undefined;
    if (label !== undefined) return label;
    return fallback ? fallback(error) : error.rawMessage || error.message;
  }

  return { serviceError, errorI18nKey, isRetryableError, formatContractError };
}

// Fetch cannot upload a client or bidirectional stream. Keep these methods
// off both the browser type and the returned object.
type BrowserClient<S extends DescService> = Pick<Client<S>, {
  [K in keyof S["method"]]: S["method"][K]["methodKind"] extends "unary" | "server_streaming" ? K : never;
}[keyof S["method"]]>;

export function supportsBrowser(method: DescMethod): method is DescMethodUnary | DescMethodServerStreaming {
  return method.methodKind === "unary" || method.methodKind === "server_streaming";
}

export function browserClient<S extends DescService>(service: S, transport: Transport): BrowserClient<S> {
  const client = createClient(service, transport);
  for (const method of service.methods) {
    if (!supportsBrowser(method)) {
      Reflect.deleteProperty(client, method.localName);
    }
  }
  return client;
}

export interface Policy {
  public: boolean;
  permissions: readonly string[];
  roles: readonly string[];
  scopeField: string;
  timeoutMs: number;
  idempotent: boolean;
  requestsPerMinute: number;
  rateScope: string;
  auditLog: boolean;
  cacheTtlSeconds: number;
  cacheKeyFields: readonly string[];
  invalidatesCache: boolean;
  // Workflow declarations for application code. No automatic retries.
  transaction?: string;
  retryMaxAttempts?: number;
  retryInitialBackoffMs?: number;
  retryMaxBackoffMs?: number;
  compensationMethod?: string;
}

export type Principal = Readonly<{
  id: string;
  permissions?: readonly string[];
  roles?: readonly string[];
  scopes?: readonly string[];
}>;

export type Grants = Required<Pick<Principal, "roles" | "permissions">>;

export function operationOf(method: DescMethod | string) {
  return typeof method === "string" ? method : "/" + method.parent.typeName + "/" + method.name;
}

export function createAccess(policies: Readonly<Record<string, Policy>>, roleGrants: ReadonlyMap<string, Grants>) {
  const hasRoleModel = roleGrants.size > 0;

  // Identity providers can return untyped data. A string is never a grant list.
  function strings(values?: readonly string[]): readonly string[] {
    return Array.isArray(values) && values.every(value => typeof value === "string") ? values : [];
  }

  function expandGrants(identity: Pick<Principal, "roles" | "permissions">): Grants {
    const assigned = strings(identity.roles);
    const explicit = strings(identity.permissions);
    if (!hasRoleModel) return { roles: assigned, permissions: explicit };
    const roles = new Set(assigned);
    const permissions = new Set(explicit);
    for (const name of assigned) {
      const grants = roleGrants.get(name);
      if (!grants) continue;
      for (const inherited of grants.roles) roles.add(inherited);
      for (const grant of grants.permissions) permissions.add(grant);
    }
    return { roles: [...roles], permissions: [...permissions] };
  }

  function permissionsForRoles(roles: readonly string[]): readonly string[] {
    return expandGrants({ roles }).permissions;
  }

  function resolvePrincipal(identity: Principal): Required<Principal> {
    return { id: identity.id, ...expandGrants(identity), scopes: strings(identity.scopes) };
  }

  // One CASL rule per RPC. Compile the policy index once and evaluate the
  // current grants on each call, so switching workspaces never reuses a grant.
  const ability = createMongoAbility(Object.entries(policies).map(([action, { permissions, roles }]) => ({
    action,
    subject: "Principal",
    conditions: {
      ...(permissions.length ? { permissions: { $all: [...permissions] } } : {}),
      ...(roles.length ? { roles: { $in: [...roles] } } : {}),
    },
  })));

  // Apply CASL to resolved grants. Node may have further limited them for the
  // selected service, so never re-expand roles after this point.
  function grantsMatch(method: DescMethod | string, user: Grants): boolean {
    return ability.can(operationOf(method), subject("Principal", {
      permissions: user.permissions,
      roles: user.roles,
    }));
  }

  function can(method: DescMethod | string, principal?: Principal | null, scope?: string): boolean {
    const key = operationOf(method);
    const rule = policies[key];
    if (!Object.hasOwn(policies, key) || !rule) return false;
    if (rule.public) return true;
    if (typeof principal?.id !== "string" || !principal.id) return false;
    const user = resolvePrincipal(principal);
    return grantsMatch(key, user) && (!rule.scopeField || (!!scope && user.scopes.includes(scope)));
  }

  // Only for navigation and controls. Without a session projection (undefined),
  // let the server challenge a caller. An explicit null means known anonymous.
  function mayAccess(method: DescMethod | string, principal?: Principal | null, scope?: string): boolean {
    if (principal !== undefined) return can(method, principal, scope);
    const key = operationOf(method);
    return Object.hasOwn(policies, key) && (!policies[key]?.scopeField || !!scope);
  }

  // One key per logical call. A caller can reuse its own key when retrying.
  const idempotency: Interceptor = (next) => (request) => {
    const operation = "/" + request.service.typeName + "/" + request.method.name;
    if (policies[operation]?.idempotent && !request.header.has("Idempotency-Key")) {
      request.header.set("Idempotency-Key", crypto.randomUUID());
    }
    return next(request);
  };

  return { hasRoleModel, permissionsForRoles, resolvePrincipal, grantsMatch, can, mayAccess, idempotency };
}

export function createAuthInterceptor(options: {
  onUnauthorized?: (error: ConnectError) => void;
  headers?: () => Record<string, string> | undefined;
}): Interceptor {
  return (next) => async (request) => {
    const extra = options.headers?.();
    if (extra) {
      for (const [key, value] of Object.entries(extra)) {
        if (!request.header.has(key)) request.header.set(key, value);
      }
    }
    try {
      return await next(request);
    } catch (error) {
      if (error instanceof ConnectError && error.code === Code.Unauthenticated) {
        options.onUnauthorized?.(error);
      }
      throw error;
    }
  };
}

export const activeReadOptions = {
  gcTime: 0,
  retry: false,
  refetchOnWindowFocus: "always",
  refetchOnReconnect: "always",
} as const;

export function visibleQueryData<T>(
  result: { data: T | undefined; isSuccess: boolean; isPlaceholderData?: boolean },
  matches = true,
): T | undefined {
  return matches && result.isSuccess && !result.isPlaceholderData ? result.data : undefined;
}

// FieldMask paths use the proto field name on the wire; omitted fields stay untouched.
export function buildFieldMask(input: object, ...fields: DescField[]): { paths: string[] } {
  const paths = fields
    .filter((field) => Reflect.get(input, field.localName) !== undefined)
    .map((field) => field.name);
  return { paths };
}

// Collect all pages of an AIP-132 paginated endpoint until nextPageToken is empty.
export async function collectPages<PageSet extends { nextPageToken: string }, Item>(
  fetchPage: (pageToken: string) => Promise<PageSet>,
  items: (page: PageSet) => readonly Item[],
  maxPages = 1000,
): Promise<Item[]> {
  const rows: Item[] = [];
  let token = "";
  const seen = new Set<string>();
  do {
    if (seen.has(token)) throw new Error("repeated page token");
    if (seen.size >= maxPages) {
      throw new Error("pagination limit exceeded");
    }
    seen.add(token);
    const page = await fetchPage(token);
    rows.push(...items(page));
    token = page.nextPageToken;
  } while (token);
  return rows;
}

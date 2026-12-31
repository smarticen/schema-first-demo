import type { DescService } from "@bufbuild/protobuf";
import { createClient, type ConnectRouter, type ServiceImpl, type Transport } from "@connectrpc/connect";
import { browserClient, createErrors, createAccess, type ErrorContract, type Grants, type Policy } from "./rpc.js";
import { createConnectTransport, type ConnectTransportOptions } from "@connectrpc/connect-web";
import { TodoService as service0 } from "./todo/v1/todo_pb.js";

export * from "./rpc.js";

export const errorContracts: readonly ErrorContract[] = [
  {
    "enum": "todo.v1.ErrorReason",
    "name": "TODO_INVALID_ARGUMENT",
    "reason": "TODO_INVALID_ARGUMENT",
    "number": 2,
    "status": 400,
    "grpcCode": 3,
    "message": "invalid todo argument",
    "i18nKey": "err.todo.invalid_argument",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "todo.v1.ErrorReason",
    "name": "TODO_NOT_FOUND",
    "reason": "TODO_NOT_FOUND",
    "number": 1,
    "status": 404,
    "grpcCode": 5,
    "message": "todo not found",
    "i18nKey": "err.todo.not_found",
    "retryable": false,
    "faultClass": 0
  }
];

export const { serviceError, errorI18nKey, isRetryableError, formatContractError } = createErrors(errorContracts);

export const services = {
  "todo.v1.TodoService": service0,
} as const;

// The SDK can also describe remote services. Only these declarations
// correspond to routes hosted by this application's backend.
export const hostedServices: readonly DescService[] = [
  service0,
];

export type Implementations = {
  [K in keyof typeof services]: ServiceImpl<(typeof services)[K]>;
};

// Empty slots get Connect's standard UNIMPLEMENTED response. Implementations
// remains available to enforce exhaustiveness in finished services.
export type ServiceHandlers = { [K in keyof Implementations]: Partial<Implementations[K]> };

export function registerServices(router: ConnectRouter, impl: Partial<ServiceHandlers>) {
  const impl0 = impl["todo.v1.TodoService"];
  if (impl0) router.service(service0, impl0);
}

export function createClients(transport: Transport) {
  return {
    "todo.v1.TodoService": createClient(service0, transport),
  };
}

export function createBrowserClients(options: ConnectTransportOptions) {
  const transport = createConnectTransport({ useBinaryFormat: true, ...options });
  return {
    "todo.v1.TodoService": browserClient(service0, transport),
  };
}


export const policies: Readonly<Record<string, Policy>> = {
  "/todo.v1.TodoService/CreateTodo": {
    "public": false,
    "permissions": [
      "todo:write"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 5000,
    "idempotent": true,
    "requestsPerMinute": 60,
    "rateScope": "user",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": true
  },
  "/todo.v1.TodoService/DeleteTodo": {
    "public": false,
    "permissions": [
      "todo:write"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": true
  },
  "/todo.v1.TodoService/GetTodo": {
    "public": false,
    "permissions": [
      "todo:read"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 30,
    "cacheKeyFields": [
      "id"
    ],
    "invalidatesCache": false
  },
  "/todo.v1.TodoService/ListTodos": {
    "public": true,
    "permissions": [],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/todo.v1.TodoService/UpdateTodo": {
    "public": false,
    "permissions": [
      "todo:write"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": true
  }
};

// Bind the active identity to roles in its current workspace. Explicit grants
// from existing identity providers can be supplied alongside those roles.
const roleGrants = new Map<string, Grants>([["reader",{"permissions":["todo:read"],"roles":["reader"]}],["writer",{"permissions":["todo:read","todo:write"],"roles":["reader","writer"]}]]);

export const {
  hasRoleModel, permissionsForRoles, resolvePrincipal, grantsMatch, can, mayAccess, idempotency,
} = createAccess(policies, roleGrants);

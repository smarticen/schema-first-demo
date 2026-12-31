import type { DescService } from "@bufbuild/protobuf";
import { createClient, type ConnectRouter, type ServiceImpl, type Transport } from "@connectrpc/connect";
import { browserClient, createErrors, createAccess, type ErrorContract, type Grants, type Policy } from "./rpc.js";
import { createConnectTransport, type ConnectTransportOptions } from "@connectrpc/connect-web";
import { MetaSchemaService as service0 } from "./metaschema/v1/metaschema_pb.js";
import { RefreshService as service1 } from "./refresh/v1/refresh_pb.js";
import { RetrievalService as service2 } from "./retrieval/v1/retrieval_pb.js";
import { SourceService as service3 } from "./source/v1/source_pb.js";
import { SpaceService as service4 } from "./space/v1/space_pb.js";
import { WikiService as service5 } from "./wiki/v1/wiki_pb.js";

export * from "./rpc.js";

export const errorContracts: readonly ErrorContract[] = [
  {
    "enum": "metaschema.v1.ErrorReason",
    "name": "META_SCHEMA_INVALID_ARGUMENT",
    "reason": "META_SCHEMA_INVALID_ARGUMENT",
    "number": 2,
    "status": 400,
    "grpcCode": 3,
    "message": "invalid meta schema argument",
    "i18nKey": "err.meta_schema.invalid_argument",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "metaschema.v1.ErrorReason",
    "name": "META_SCHEMA_NOT_FOUND",
    "reason": "META_SCHEMA_NOT_FOUND",
    "number": 1,
    "status": 404,
    "grpcCode": 5,
    "message": "meta schema not found",
    "i18nKey": "err.meta_schema.not_found",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "metaschema.v1.ErrorReason",
    "name": "META_SCHEMA_VERSION_CONFLICT",
    "reason": "META_SCHEMA_VERSION_CONFLICT",
    "number": 3,
    "status": 409,
    "grpcCode": 10,
    "message": "meta schema version conflict",
    "i18nKey": "err.meta_schema.version_conflict",
    "retryable": true,
    "faultClass": 0
  },
  {
    "enum": "source.v1.ErrorReason",
    "name": "SOURCE_INVALID_ARGUMENT",
    "reason": "SOURCE_INVALID_ARGUMENT",
    "number": 2,
    "status": 400,
    "grpcCode": 3,
    "message": "invalid source argument",
    "i18nKey": "err.source.invalid_argument",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "source.v1.ErrorReason",
    "name": "SOURCE_NOT_FOUND",
    "reason": "SOURCE_NOT_FOUND",
    "number": 1,
    "status": 404,
    "grpcCode": 5,
    "message": "source not found",
    "i18nKey": "err.source.not_found",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "space.v1.ErrorReason",
    "name": "SPACE_INVALID_ARGUMENT",
    "reason": "SPACE_INVALID_ARGUMENT",
    "number": 2,
    "status": 400,
    "grpcCode": 3,
    "message": "invalid space argument",
    "i18nKey": "err.space.invalid_argument",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "space.v1.ErrorReason",
    "name": "SPACE_NOT_FOUND",
    "reason": "SPACE_NOT_FOUND",
    "number": 1,
    "status": 404,
    "grpcCode": 5,
    "message": "space not found",
    "i18nKey": "err.space.not_found",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "space.v1.ErrorReason",
    "name": "SPACE_VERSION_CONFLICT",
    "reason": "SPACE_VERSION_CONFLICT",
    "number": 3,
    "status": 409,
    "grpcCode": 10,
    "message": "space version conflict",
    "i18nKey": "err.space.version_conflict",
    "retryable": true,
    "faultClass": 0
  },
  {
    "enum": "wiki.v1.ErrorReason",
    "name": "WIKI_PAGE_INVALID_ARGUMENT",
    "reason": "WIKI_PAGE_INVALID_ARGUMENT",
    "number": 2,
    "status": 400,
    "grpcCode": 3,
    "message": "invalid wiki page argument",
    "i18nKey": "err.wiki_page.invalid_argument",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "wiki.v1.ErrorReason",
    "name": "WIKI_PAGE_NOT_FOUND",
    "reason": "WIKI_PAGE_NOT_FOUND",
    "number": 1,
    "status": 404,
    "grpcCode": 5,
    "message": "wiki page not found",
    "i18nKey": "err.wiki_page.not_found",
    "retryable": false,
    "faultClass": 0
  },
  {
    "enum": "wiki.v1.ErrorReason",
    "name": "WIKI_PAGE_VERSION_CONFLICT",
    "reason": "WIKI_PAGE_VERSION_CONFLICT",
    "number": 3,
    "status": 409,
    "grpcCode": 10,
    "message": "wiki page version conflict",
    "i18nKey": "err.wiki_page.version_conflict",
    "retryable": true,
    "faultClass": 0
  }
];

export const { serviceError, errorI18nKey, isRetryableError, formatContractError } = createErrors(errorContracts);

export const services = {
  "metaschema.v1.MetaSchemaService": service0,
  "refresh.v1.RefreshService": service1,
  "retrieval.v1.RetrievalService": service2,
  "source.v1.SourceService": service3,
  "space.v1.SpaceService": service4,
  "wiki.v1.WikiService": service5,
} as const;

// The SDK can also describe remote services. Only these declarations
// correspond to routes hosted by this application's backend.
export const hostedServices: readonly DescService[] = [
  service0,
  service1,
  service2,
  service3,
  service4,
  service5,
];

export type Implementations = {
  [K in keyof typeof services]: ServiceImpl<(typeof services)[K]>;
};

// Empty slots get Connect's standard UNIMPLEMENTED response. Implementations
// remains available to enforce exhaustiveness in finished services.
export type ServiceHandlers = { [K in keyof Implementations]: Partial<Implementations[K]> };

export function registerServices(router: ConnectRouter, impl: Partial<ServiceHandlers>) {
  const impl0 = impl["metaschema.v1.MetaSchemaService"];
  if (impl0) router.service(service0, impl0);
  const impl1 = impl["refresh.v1.RefreshService"];
  if (impl1) router.service(service1, impl1);
  const impl2 = impl["retrieval.v1.RetrievalService"];
  if (impl2) router.service(service2, impl2);
  const impl3 = impl["source.v1.SourceService"];
  if (impl3) router.service(service3, impl3);
  const impl4 = impl["space.v1.SpaceService"];
  if (impl4) router.service(service4, impl4);
  const impl5 = impl["wiki.v1.WikiService"];
  if (impl5) router.service(service5, impl5);
}

export function createClients(transport: Transport) {
  return {
    "metaschema.v1.MetaSchemaService": createClient(service0, transport),
    "refresh.v1.RefreshService": createClient(service1, transport),
    "retrieval.v1.RetrievalService": createClient(service2, transport),
    "source.v1.SourceService": createClient(service3, transport),
    "space.v1.SpaceService": createClient(service4, transport),
    "wiki.v1.WikiService": createClient(service5, transport),
  };
}

export function createBrowserClients(options: ConnectTransportOptions) {
  const transport = createConnectTransport({ useBinaryFormat: true, ...options });
  return {
    "metaschema.v1.MetaSchemaService": browserClient(service0, transport),
    "refresh.v1.RefreshService": browserClient(service1, transport),
    "retrieval.v1.RetrievalService": browserClient(service2, transport),
    "source.v1.SourceService": browserClient(service3, transport),
    "space.v1.SpaceService": browserClient(service4, transport),
    "wiki.v1.WikiService": browserClient(service5, transport),
  };
}


export const policies: Readonly<Record<string, Policy>> = {
  "/metaschema.v1.MetaSchemaService/ComputeSchemaDiff": {
    "public": false,
    "permissions": [
      "schema:read"
    ],
    "roles": [
      "admin"
    ],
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
  "/metaschema.v1.MetaSchemaService/CreateMetaSchema": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "meta_schema.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/DeleteMetaSchema": {
    "public": false,
    "permissions": [
      "schema:write"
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
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/GetMetaSchema": {
    "public": false,
    "permissions": [
      "schema:read"
    ],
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
  "/metaschema.v1.MetaSchemaService/InspectGovernance": {
    "public": false,
    "permissions": [
      "schema:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/ListMetaSchemas": {
    "public": false,
    "permissions": [
      "schema:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/PreviewEvolution": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/RetireSchema": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/metaschema.v1.MetaSchemaService/UpdateMetaSchema": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "meta_schema.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/refresh.v1.RefreshService/ListRefreshRuns": {
    "public": false,
    "permissions": [
      "refresh:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/refresh.v1.RefreshService/RetryFailedItems": {
    "public": false,
    "permissions": [
      "refresh:trigger"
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
    "invalidatesCache": false
  },
  "/refresh.v1.RefreshService/TriggerRefresh": {
    "public": false,
    "permissions": [
      "refresh:trigger"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": true,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "tx"
  },
  "/retrieval.v1.RetrievalService/GetRawAsset": {
    "public": false,
    "permissions": [
      "retrieval:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/retrieval.v1.RetrievalService/GetRawFile": {
    "public": false,
    "permissions": [
      "retrieval:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/retrieval.v1.RetrievalService/ReadRawSource": {
    "public": false,
    "permissions": [
      "retrieval:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/retrieval.v1.RetrievalService/SearchKnowledge": {
    "public": false,
    "permissions": [
      "retrieval:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 120,
    "rateScope": "user",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/retrieval.v1.RetrievalService/ShareMedia": {
    "public": false,
    "permissions": [
      "source:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/source.v1.SourceService/ClassifyDocument": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/source.v1.SourceService/CreateSource": {
    "public": false,
    "permissions": [
      "source:write"
    ],
    "roles": [],
    "scopeField": "source.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/source.v1.SourceService/DeleteSource": {
    "public": false,
    "permissions": [
      "source:write"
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
    "invalidatesCache": false
  },
  "/source.v1.SourceService/DescribeConnector": {
    "public": false,
    "permissions": [
      "source:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/source.v1.SourceService/GetSource": {
    "public": false,
    "permissions": [
      "source:read"
    ],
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
  "/source.v1.SourceService/ListSources": {
    "public": false,
    "permissions": [
      "source:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/source.v1.SourceService/PreviewWithdrawal": {
    "public": false,
    "permissions": [
      "source:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/source.v1.SourceService/SyncSource": {
    "public": false,
    "permissions": [
      "source:sync"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 20,
    "rateScope": "user",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/source.v1.SourceService/UpdateSource": {
    "public": false,
    "permissions": [
      "source:write"
    ],
    "roles": [],
    "scopeField": "source.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/AcceptInvitation": {
    "public": false,
    "permissions": [
      "space:join"
    ],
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
  "/space.v1.SpaceService/ChangePassword": {
    "public": false,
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
  "/space.v1.SpaceService/CreateSpace": {
    "public": false,
    "permissions": [
      "space:create"
    ],
    "roles": [],
    "scopeField": "",
    "timeoutMs": 0,
    "idempotent": true,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "tx"
  },
  "/space.v1.SpaceService/CurrentAccount": {
    "public": false,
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
  "/space.v1.SpaceService/DeleteSpace": {
    "public": false,
    "permissions": [
      "space:delete"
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
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/ForgotPassword": {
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
  "/space.v1.SpaceService/GetSpace": {
    "public": false,
    "permissions": [
      "space:read"
    ],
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
  "/space.v1.SpaceService/InviteMember": {
    "public": false,
    "permissions": [
      "space:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/IssueAgentToken": {
    "public": false,
    "permissions": [
      "space:token"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/ListAgentTokens": {
    "public": false,
    "permissions": [
      "space:token"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/ListDevLetters": {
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
  "/space.v1.SpaceService/ListMembers": {
    "public": false,
    "permissions": [
      "space:read"
    ],
    "roles": [
      "viewer"
    ],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/ListSpaces": {
    "public": false,
    "permissions": [
      "space:read"
    ],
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
  "/space.v1.SpaceService/LoginAccount": {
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
  "/space.v1.SpaceService/LogoutAccount": {
    "public": false,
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
  "/space.v1.SpaceService/ManageMember": {
    "public": false,
    "permissions": [
      "space:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/space.v1.SpaceService/MySpaces": {
    "public": false,
    "permissions": [
      "space:read"
    ],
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
  "/space.v1.SpaceService/RegisterAccount": {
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
  "/space.v1.SpaceService/ResetPassword": {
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
  "/space.v1.SpaceService/RevokeAgentToken": {
    "public": false,
    "permissions": [
      "space:token"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/space.v1.SpaceService/UpdateSpace": {
    "public": false,
    "permissions": [
      "space:write"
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
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/BrowseDirectory": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/CreateWikiPage": {
    "public": false,
    "permissions": [
      "wiki:publish"
    ],
    "roles": [],
    "scopeField": "wiki_page.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/DeleteWikiPage": {
    "public": false,
    "permissions": [
      "wiki:publish"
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
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/DocumentStatus": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/GetPageGraph": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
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
  "/wiki.v1.WikiService/GetWikiPage": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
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
  "/wiki.v1.WikiService/ListCaseReviews": {
    "public": false,
    "permissions": [
      "space:token"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false,
    "transaction": "atomic"
  },
  "/wiki.v1.WikiService/ListLibrary": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [
      "viewer"
    ],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/ListWikiPages": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/ReadPublishedPage": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/ReviewCase": {
    "public": false,
    "permissions": [
      "space:token"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/ReviewEntry": {
    "public": false,
    "permissions": [
      "schema:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/SaveCompleteDocument": {
    "public": false,
    "permissions": [
      "wiki:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/SaveLibraryItem": {
    "public": false,
    "permissions": [
      "wiki:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/SpaceGraph": {
    "public": false,
    "permissions": [
      "wiki:read"
    ],
    "roles": [
      "viewer"
    ],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/SyncDocument": {
    "public": false,
    "permissions": [
      "wiki:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/UpdateWikiPage": {
    "public": false,
    "permissions": [
      "wiki:publish"
    ],
    "roles": [],
    "scopeField": "wiki_page.space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/UploadDocument": {
    "public": false,
    "permissions": [
      "wiki:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": false,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  },
  "/wiki.v1.WikiService/WriteCase": {
    "public": false,
    "permissions": [
      "case:write"
    ],
    "roles": [],
    "scopeField": "space_id",
    "timeoutMs": 0,
    "idempotent": false,
    "requestsPerMinute": 0,
    "rateScope": "",
    "auditLog": true,
    "cacheTtlSeconds": 0,
    "cacheKeyFields": [],
    "invalidatesCache": false
  }
};

// Bind the active identity to roles in its current workspace. Explicit grants
// from existing identity providers can be supplied alongside those roles.
const roleGrants = new Map<string, Grants>([["account",{"permissions":["space:create","space:join","space:read"],"roles":["account"]}],["admin",{"permissions":["refresh:read","refresh:trigger","retrieval:read","schema:read","schema:write","source:read","source:sync","source:write","space:read","space:token","space:write","wiki:read","wiki:write"],"roles":["admin","editor","viewer"]}],["compiler",{"permissions":["wiki:publish"],"roles":["compiler"]}],["editor",{"permissions":["refresh:read","retrieval:read","schema:read","space:read","wiki:read","wiki:write"],"roles":["editor","viewer"]}],["owner",{"permissions":["refresh:read","refresh:trigger","retrieval:read","schema:read","schema:write","source:read","source:sync","source:write","space:delete","space:read","space:token","space:write","wiki:read","wiki:write"],"roles":["admin","editor","owner","viewer"]}],["viewer",{"permissions":["refresh:read","retrieval:read","schema:read","space:read","wiki:read"],"roles":["viewer"]}]]);

export const {
  hasRoleModel, permissionsForRoles, resolvePrincipal, grantsMatch, can, mayAccess, idempotency,
} = createAccess(policies, roleGrants);

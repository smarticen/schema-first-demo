import { services, collectPages } from "./sdk.js";
import {
  create,
  type DescMessage,
  type DescMethodUnary,
  type Message,
  type MessageShape,
  type MessageInitShape,
} from "@bufbuild/protobuf";
import type { Transport } from "@connectrpc/connect";
import { callUnaryMethod } from "@connectrpc/connect-query";

export const views = {
  ["governance"]: {
    method: services["metaschema.v1.MetaSchemaService"].method.inspectGovernance,
    select(value: MessageShape<typeof services["metaschema.v1.MetaSchemaService"]["method"]["inspectGovernance"]["output"]>) {
      return {
        "issues": value.issues,
        "pending": value.pending,
        "published": value.published,
        "recentChanges": value.recentChanges,
      };
    },
  },
  ["schemas"]: {
    method: services["metaschema.v1.MetaSchemaService"].method.listMetaSchemas,
    select(value: MessageShape<typeof services["metaschema.v1.MetaSchemaService"]["method"]["listMetaSchemas"]["output"]>) {
      return {
        "metaSchemas": value.metaSchemas,
      };
    },
  },
  ["history"]: {
    method: services["refresh.v1.RefreshService"].method.listRefreshRuns,
    select(value: MessageShape<typeof services["refresh.v1.RefreshService"]["method"]["listRefreshRuns"]["output"]>) {
      return {
        "runs": value.runs,
      };
    },
  },
  ["sources"]: {
    method: services["source.v1.SourceService"].method.listSources,
    select(value: MessageShape<typeof services["source.v1.SourceService"]["method"]["listSources"]["output"]>) {
      return {
        "sources": value.sources,
      };
    },
  },
  ["roster"]: {
    method: services["space.v1.SpaceService"].method.listMembers,
    select(value: MessageShape<typeof services["space.v1.SpaceService"]["method"]["listMembers"]["output"]>) {
      return {
        "members": value.members,
        "role": value.role,
      };
    },
  },
  ["spaces"]: {
    method: services["space.v1.SpaceService"].method.listSpaces,
    select(value: MessageShape<typeof services["space.v1.SpaceService"]["method"]["listSpaces"]["output"]>) {
      return {
        "spaces": value.spaces,
      };
    },
  },
  ["home"]: {
    method: services["space.v1.SpaceService"].method.mySpaces,
    select(value: MessageShape<typeof services["space.v1.SpaceService"]["method"]["mySpaces"]["output"]>) {
      return {
        "invitations": value.invitations,
        "spaces": value.spaces,
      };
    },
  },
  ["directory"]: {
    method: services["wiki.v1.WikiService"].method.browseDirectory,
    select(value: MessageShape<typeof services["wiki.v1.WikiService"]["method"]["browseDirectory"]["output"]>) {
      return {
        "frequentEntities": value.frequentEntities,
        "groups": value.groups,
        "total": value.total,
      };
    },
  },
  ["library"]: {
    method: services["wiki.v1.WikiService"].method.listLibrary,
    select(value: MessageShape<typeof services["wiki.v1.WikiService"]["method"]["listLibrary"]["output"]>) {
      return {
        "items": value.items,
      };
    },
  },
} as const;
export type ViewId = keyof typeof views;

// MessageInitShape accepts both initializers and complete messages. Omit must
// exclude the message metadata too, or $typeName becomes an optional literal.
type PageInput<D extends DescMessage> = Omit<MessageInitShape<D>, keyof Message | "pageToken">;

// The application chooses which reads to enable. A disabled read returns
// a fresh empty projection and performs no network request.
type ReadOptions = { enabled?: boolean; signal?: AbortSignal };
export const readers = {
  async ["governance"](
    transport: Transport,
    input: MessageInitShape<typeof views["governance"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["governance"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
  async ["schemas"](
    transport: Transport,
    input: PageInput<typeof views["schemas"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["schemas"];
    if (!enabled) return [];
    return collectPages(
      (pageToken) => callUnaryMethod(transport, view.method, { ...input, pageToken }, { signal }),
      (page) => view.select(page).metaSchemas,
    );
  },
  async ["history"](
    transport: Transport,
    input: MessageInitShape<typeof views["history"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["history"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
  async ["sources"](
    transport: Transport,
    input: PageInput<typeof views["sources"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["sources"];
    if (!enabled) return [];
    return collectPages(
      (pageToken) => callUnaryMethod(transport, view.method, { ...input, pageToken }, { signal }),
      (page) => view.select(page).sources,
    );
  },
  async ["roster"](
    transport: Transport,
    input: MessageInitShape<typeof views["roster"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["roster"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
  async ["spaces"](
    transport: Transport,
    input: PageInput<typeof views["spaces"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["spaces"];
    if (!enabled) return [];
    return collectPages(
      (pageToken) => callUnaryMethod(transport, view.method, { ...input, pageToken }, { signal }),
      (page) => view.select(page).spaces,
    );
  },
  async ["home"](
    transport: Transport,
    input: MessageInitShape<typeof views["home"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["home"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
  async ["directory"](
    transport: Transport,
    input: MessageInitShape<typeof views["directory"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["directory"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
  async ["library"](
    transport: Transport,
    input: MessageInitShape<typeof views["library"]["method"]["input"]>,
    { enabled = true, signal }: ReadOptions = {},
  ) {
    const view = views["library"];
    if (!enabled) return view.select(create(view.method.output));
    return view.select(await callUnaryMethod(transport, view.method, input, { signal }));
  },
} as const;


// Enqueue refreshes in the caller's scope. A failed refresh must never
// turn a committed write into a retryable command failure.
function command<I extends DescMessage, O extends DescMessage>(method: DescMethodUnary<I, O>, invalidates: readonly ViewId[]) {
  return {
    method,
    invalidates,
    async run(transport: Transport, input: MessageInitShape<I>, invalidate: (view: ViewId) => void, options?: Parameters<typeof callUnaryMethod>[3]) {
      const output = await callUnaryMethod(transport, method, input, options);
      for (const view of invalidates) {
        void Promise.resolve().then(() => invalidate(view)).catch(error => console.error("View invalidation failed", view, error));
      }
      return output;
    },
  } as const;
}

export const commands = {
  "/metaschema.v1.MetaSchemaService/CreateMetaSchema": command(services["metaschema.v1.MetaSchemaService"].method.createMetaSchema, ["schemas", ]),
  "/metaschema.v1.MetaSchemaService/UpdateMetaSchema": command(services["metaschema.v1.MetaSchemaService"].method.updateMetaSchema, ["schemas", ]),
  "/source.v1.SourceService/CreateSource": command(services["source.v1.SourceService"].method.createSource, ["sources", ]),
  "/source.v1.SourceService/UpdateSource": command(services["source.v1.SourceService"].method.updateSource, ["sources", ]),
  "/space.v1.SpaceService/AcceptInvitation": command(services["space.v1.SpaceService"].method.acceptInvitation, []),
  "/space.v1.SpaceService/IssueAgentToken": command(services["space.v1.SpaceService"].method.issueAgentToken, []),
  "/wiki.v1.WikiService/ReviewCase": command(services["wiki.v1.WikiService"].method.reviewCase, []),
  "/wiki.v1.WikiService/SaveCompleteDocument": command(services["wiki.v1.WikiService"].method.saveCompleteDocument, []),
  "/wiki.v1.WikiService/SyncDocument": command(services["wiki.v1.WikiService"].method.syncDocument, []),
  "/wiki.v1.WikiService/WriteCase": command(services["wiki.v1.WikiService"].method.writeCase, []),
} as const;

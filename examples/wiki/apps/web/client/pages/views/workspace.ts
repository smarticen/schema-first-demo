import type { ReactNode } from "react";
import type { Transport } from "@connectrpc/connect";
import type { MessageInitShape } from "@bufbuild/protobuf";
import { buildFieldMask, can, services, type Principal } from "@client/sdk";
import { commands, readers, views, type ViewId } from "@client/views";

export const settings = [
  "Source",
  "blueprints",
  "governance",
  "refresh",
  "tokens",
  "members",
  "Space",
];

export function extensions(elements: {
  settings: ReactNode;
  overview: ReactNode;
  library: ReactNode;
  graph: ReactNode;
  ask: ReactNode;
  reading: ReactNode;
}) {
  return [
    {
      name: "overview",
      title: "Wiki 总览",
      method: services["wiki.v1.WikiService"].method.listWikiPages,
      element: elements.overview,
    },
    {
      name: "library",
      title: "文档库",
      method: views.library.method,
      element: elements.library,
    },
    {
      name: "reading-lists",
      title: "阅读清单",
      method: services["wiki.v1.WikiService"].method.listReadingLists,
      element: elements.reading,
    },
    {
      name: "graph",
      title: "关系图",
      method: services["wiki.v1.WikiService"].method.spaceGraph,
      element: elements.graph,
    },
    {
      name: "ask",
      title: "搜索",
      method: services["retrieval.v1.RetrievalService"].method.searchKnowledge,
      element: elements.ask,
    },
    {
      name: "blueprints",
      title: "页面蓝图",
      method: services["metaschema.v1.MetaSchemaService"].method.createMetaSchema,
      element: elements.settings,
    },
    {
      name: "governance",
      title: "知识治理",
      method: services["metaschema.v1.MetaSchemaService"].method.createMetaSchema,
      element: elements.settings,
    },
    {
      name: "refresh",
      title: "自动更新",
      method: services["refresh.v1.RefreshService"].method.triggerRefresh,
      element: elements.settings,
    },
    {
      name: "tokens",
      title: "Agent 接入",
      method: services["space.v1.SpaceService"].method.issueAgentToken,
      element: elements.settings,
    },
    {
      name: "members",
      title: "空间成员",
      method: services["space.v1.SpaceService"].method.listMembers,
      element: elements.settings,
    },
    ];
}

// Call only after the roster has established this workspace's scoped principal.
export async function readWorkspace(
  transport: Transport,
  principal: Principal,
  spaceId: string,
  enabled: (view: ViewId) => boolean,
  signal?: AbortSignal,
) {
  const [directory, governance, history, library, schemas, sources, ] = await Promise.all([
    readers.directory(transport, { spaceId, "includeRecent": true }, {
      signal, enabled: can(views.directory.method, principal, spaceId) && enabled("directory"),
    }),
    readers.governance(transport, { spaceId }, {
      signal, enabled: can(views.governance.method, principal, spaceId) && enabled("governance"),
    }),
    readers.history(transport, { spaceId }, {
      signal, enabled: can(views.history.method, principal, spaceId) && enabled("history"),
    }),
    readers.library(transport, { spaceId }, {
      signal, enabled: can(views.library.method, principal, spaceId) && enabled("library"),
    }),
    readers.schemas(transport, { spaceId, "pageSize": 50 }, {
      signal, enabled: can(views.schemas.method, principal, spaceId) && enabled("schemas"),
    }),
    readers.sources(transport, { spaceId, "pageSize": 50 }, {
      signal, enabled: can(views.sources.method, principal, spaceId) && enabled("sources"),
    }),
  ]);
  return { directory, governance, history, library, schemas, sources,  };
}


const createMetaSchema = commands["/metaschema.v1.MetaSchemaService/CreateMetaSchema"];
const updateMetaSchema = commands["/metaschema.v1.MetaSchemaService/UpdateMetaSchema"];

export function saveMetaSchema(
  transport: Transport,
  metaSchema: MessageInitShape<typeof createMetaSchema.method.output>,
  invalidate: (view: ViewId) => void,
) {
  if (!metaSchema.id)
    return createMetaSchema.run(transport, { metaSchema }, invalidate);
  const fields = updateMetaSchema.method.output.field;
  return updateMetaSchema.run(transport, {
    metaSchema,
    updateMask: buildFieldMask(
      metaSchema,
      fields.title,
      fields.properties,
      fields.blocks,
      fields.kind,
      fields.instancePolicy,
      fields.instanceList,
      fields.hint,
      fields.backfill,
      fields.questions,
      fields.orderedSets,
      fields.coverageReview,
      ),
  }, invalidate);
}

const createSource = commands["/source.v1.SourceService/CreateSource"];
const updateSource = commands["/source.v1.SourceService/UpdateSource"];

export function saveSource(
  transport: Transport,
  source: MessageInitShape<typeof createSource.method.output>,
  invalidate: (view: ViewId) => void,
) {
  if (!source.id)
    return createSource.run(transport, { source }, invalidate);
  const fields = updateSource.method.output.field;
  return updateSource.run(transport, {
    source,
    updateMask: buildFieldMask(
      source,
      fields.name,
      fields.config,
      ),
  }, invalidate);
}

import type {
  DescField,
  DescMethod,
  MessageInitShape,
  MessageShape,
} from "@bufbuild/protobuf";
import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { can, idempotency, type Principal } from "@gen/sdk";
import type { Account } from "@gen/space/v1/space_pb";
import * as space from "@gen/space/v1/space-SpaceService_connectquery";
import * as wiki from "@gen/wiki/v1/wiki-WikiService_connectquery";
import * as source from "@gen/source/v1/source-SourceService_connectquery";
import * as schema from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { listRefreshRuns } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import type { SearchKnowledgeRequest } from "@gen/retrieval/v1/retrieval_pb";
import { updateWikiPageInput } from "@gen/pages/WikiPage";
import { WikiPageSchema as Page } from "@gen/wiki/v1/wiki_pb";
import { SourceSchema as Source } from "@gen/source/v1/source_pb";
import { MetaSchemaSchema as Blueprint } from "@gen/metaschema/v1/metaschema_pb";

const session: Interceptor = (next) => async (request) => {
  if (request.method === space.listDevLetters) {
    request.header.set("X-Wiki-Dev", "local");
  }
  try {
    return await next(request);
  } catch (error) {
    if (ConnectError.from(error).code === Code.Unauthenticated) {
      window.dispatchEvent(new Event("expired"));
    }
    throw error;
  }
};

export const transport = createConnectTransport({
  baseUrl: "/rpc",
  useBinaryFormat: true,
  interceptors: [idempotency, session],
});

// FieldMask paths and AIP filters use the proto field name on the wire.
function mask(input: object, ...fields: DescField[]) {
  // Omitted fields stay untouched. Empty strings, false and [] are updates.
  const paths = fields
    .filter((field) => Reflect.get(input, field.localName) !== undefined)
    .map((field) => field.name);
  return { paths };
}

async function all<PageSet extends { nextPageToken: string }, Item>(
  fetchPage: (pageToken: string) => Promise<PageSet>,
  items: (page: PageSet) => Item[],
) {
  const rows: Item[] = [];
  let token = "";
  do {
    const page = await fetchPage(token);
    rows.push(...items(page));
    token = page.nextPageToken;
  } while (token);
  return rows;
}

function listPages(spaceId: string, filter = "", signal?: AbortSignal) {
  return all(
    (pageToken) =>
      callUnaryMethod(
        transport,
        wiki.listWikiPages,
        { spaceId, filter, pageSize: 50, pageToken },
        { signal },
      ),
    (page) => page.wikiPages,
  );
}

export function accountAccess(account: Account): Principal {
  return { id: account.email, permissions: account.permissions };
}

export async function load(account: Account, id: string, signal?: AbortSignal) {
  const actor = accountAccess(account);
  if (!can(space.listSpaces, actor)) throw new Error("无权访问知识空间");
  const spaces = await all(
    (pageToken) =>
      callUnaryMethod(
        transport,
        space.listSpaces,
        { pageSize: 50, pageToken },
        { signal },
      ),
    (page) => page.spaces,
  );
  if (!spaces.some((entry) => entry.id === id))
    return { spaces, empty: !spaces.length };
  const roster = await callUnaryMethod(
    transport,
    space.listMembers,
    { spaceId: id },
    { signal },
  );
  // Member grants only apply to this workspace. Changing the scope refetches
  // the roster before starting any scoped queries.
  const principal: Principal = {
    id: actor.id,
    permissions: [...account.permissions, ...roster.permissions],
    roles: [roster.role],
    scopes: [id],
  };
  const allowed = (method: DescMethod) => can(method, principal, id);
  const [pages, sources, schemas, history, library] = await Promise.all([
    allowed(wiki.listWikiPages) ? listPages(id, "", signal) : [],
    allowed(source.listSources)
      ? all(
          (pageToken) =>
            callUnaryMethod(
              transport,
              source.listSources,
              { spaceId: id, pageSize: 50, pageToken },
              { signal },
            ),
          (page) => page.sources,
        )
      : [],
    allowed(schema.listMetaSchemas)
      ? all(
          (pageToken) =>
            callUnaryMethod(
              transport,
              schema.listMetaSchemas,
              { spaceId: id, pageSize: 50, pageToken },
              { signal },
            ),
          (page) => page.metaSchemas,
        )
      : [],
    allowed(listRefreshRuns)
      ? callUnaryMethod(transport, listRefreshRuns, { spaceId: id }, { signal })
      : { runs: [] },
    allowed(wiki.listLibrary)
      ? callUnaryMethod(
          transport,
          wiki.listLibrary,
          { spaceId: id },
          { signal },
        )
      : { items: [] },
  ]);
  const types = new Map(
    sources.map((entry) => ["sources/" + entry.id, entry.config.schema_id]),
  );
  return {
    spaces,
    role: roster.role,
    members: roster.members,
    principal,
    id,
    pages: pages.map((page) => ({
      ...page,
      typeId:
        types.get(page.pageKey) ||
        schemas.find((entry) => page.pageKey.startsWith(entry.schemaKey + "/"))
          ?.id ||
        "pages",
    })),
    sources,
    schemas,
    libraryDocs: library.items,
    runs: history.runs,
  };
}

function text(form: FormData, key: string) {
  const value = form.get(key);
  return typeof value === "string" ? value : "";
}

function image(file: FormDataEntryValue | null): Promise<string> {
  if (!file || typeof file === "string" || !file.size)
    return Promise.resolve("");
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () =>
      resolve(typeof reader.result === "string" ? reader.result : "");
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}

function attributes(value: string) {
  const fields: unknown = JSON.parse(value || "{}");
  if (!fields || typeof fields !== "object" || Array.isArray(fields))
    throw Error("属性 JSON 应为键值对象");
  const result: Record<string, string> = {};
  for (const [key, field] of Object.entries(fields)) {
    if (typeof field !== "string") throw Error("属性值应为字符串");
    result[key] = field;
  }
  return result;
}

function saveSource(value: MessageInitShape<typeof Source>) {
  return value.id
    ? callUnaryMethod(transport, source.updateSource, {
        source: value,
        updateMask: mask(value, Source.field.name, Source.field.config),
      })
    : callUnaryMethod(transport, source.createSource, { source: value });
}

export const api = {
  saveBlueprint(metaSchema: MessageInitShape<typeof Blueprint>) {
    if (!metaSchema.id)
      return callUnaryMethod(transport, schema.createMetaSchema, {
        metaSchema,
      });
    const { title, properties, blocks, kind, instancePolicy, instanceList } =
      Blueprint.field;
    return callUnaryMethod(transport, schema.updateMetaSchema, {
      metaSchema,
      updateMask: mask(
        metaSchema,
        title,
        properties,
        blocks,
        kind,
        instancePolicy,
        instanceList,
      ),
    });
  },
  async publish(
    spaceId: string,
    documentId: string,
    title: string,
    content: string,
    previousId: string,
  ) {
    const saved = await saveSource({
      id: previousId,
      spaceId,
      name: title,
      sourceType: "reference",
      config: { content, document_id: documentId },
    });
    const synced = await callUnaryMethod(transport, source.syncSource, {
      id: saved.id,
    });
    const pageKey = "library/" + documentId;
    const pages = await listPages(
      spaceId,
      Page.field.pageKey.name + " = " + JSON.stringify(pageKey),
    );
    const page = pages.find((entry) => entry.pageKey === pageKey);
    const patch = {
      title,
      markdownBody: content,
      sourceRefs: [saved.id + "@" + synced.syncCursor],
    };
    return page
      ? callUnaryMethod(
          transport,
          wiki.updateWikiPage,
          updateWikiPageInput(page, patch),
        )
      : callUnaryMethod(transport, wiki.createWikiPage, {
          wikiPage: { ...patch, pageKey, spaceId },
        });
  },
  async editSource(
    spaceId: string,
    form: FormData,
    current?: MessageShape<typeof Source>,
  ) {
    const config = {
      ...attributes(text(form, "fields")),
      content: text(form, "content"),
      schema_id: text(form, "schemaId"),
      url: text(form, "url"),
      version: text(form, "version"),
      asset: (await image(form.get("asset"))) || current?.config.asset || "",
    };
    return saveSource({
      id: current?.id ?? "",
      name: text(form, "name"),
      spaceId,
      sourceType: current?.sourceType || "markdown",
      config,
    });
  },
};

export async function searchInput(spaceId: string, form: FormData) {
  return {
    spaceId,
    query: text(form, "query").trim(),
    productVersion: text(form, "version"),
    imageData: await image(form.get("image")),
    topK: 30,
  } satisfies Partial<SearchKnowledgeRequest>;
}

export const stamp = (time?: Timestamp) =>
  time ? timestampDate(time).toLocaleString("zh-CN", { hour12: false }) : "";

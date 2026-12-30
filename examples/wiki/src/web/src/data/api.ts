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
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import type { Account } from "@gen/space/v1/space_pb";
import * as space from "@gen/space/v1/space-SpaceService_connectquery";
import * as wiki from "@gen/wiki/v1/wiki-WikiService_connectquery";
import * as source from "@gen/source/v1/source-SourceService_connectquery";
import * as schema from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { listRefreshRuns } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import { SourceSchema as Source } from "@gen/source/v1/source_pb";
import { MetaSchemaSchema as Blueprint } from "@gen/metaschema/v1/metaschema_pb";

// Notify other tabs that their shared browser session changed. Store only
// a random marker, never an email, token, role or document.
export const sessionChangeKey = "wiki-session-changed";
const changesSession = new Set<DescMethod>([
  space.registerAccount,
  space.loginAccount,
  space.logoutAccount,
  space.resetPassword,
  space.changePassword,
]);
function announceSessionChange() {
  try {
    localStorage.setItem(sessionChangeKey, crypto.randomUUID());
  } catch {
    // The editor also checks CurrentAccount before connecting and saving.
  }
}

const session: Interceptor = (next) => async (request) => {
  if (request.method === space.listDevLetters) {
    request.header.set("X-Wiki-Dev", "local");
  }
  try {
    const result = await next(request);
    if (changesSession.has(request.method)) announceSessionChange();
    return result;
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

// A shared HttpOnly cookie can change underneath an already open tab.
// Fetch the live identity instead of trusting the cached account's label.
export async function requireCurrentAccount(expected: string) {
  const { account } = await callUnaryMethod(
    transport,
    space.currentAccount,
    {},
  );
  if (!expected || account?.email !== expected) {
    window.dispatchEvent(new Event("expired"));
    throw new ConnectError("登录账号已变化，请重新登录", Code.Unauthenticated);
  }
}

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

export function directoryPage(page: PageListing) {
  return { ...page, typeId: page.schemaId || "sources" };
}
export async function readPage(
  spaceId: string,
  key: string,
  signal?: AbortSignal,
) {
  const req = { signal };
  if (/^[0-9a-f]{8}-[0-9a-f-]{27}$/i.test(key)) {
    const page = await callUnaryMethod(
      transport,
      wiki.getWikiPage,
      { id: key },
      req,
    );
    if (page.spaceId !== spaceId) throw Error("页面不属于此空间");
    key = page.pageKey;
  }
  return callUnaryMethod(
    transport,
    wiki.readPublishedPage,
    { spaceId, pageKey: key },
    req,
  );
}

export function accountAccess(account: Account): Principal {
  return { id: account.email, roles: [account.role] };
}

export async function load(
  account: Account,
  id: string,
  signal?: AbortSignal,
  section = "WikiPage",
) {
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
    roles: [account.role, roster.role],
    scopes: [id],
  };
  const allowed = (method: DescMethod) => can(method, principal, id);
  const [directory, sources, schemas, history, library, governance] =
    await Promise.all([
      allowed(wiki.browseDirectory)
        ? callUnaryMethod(
            transport,
            wiki.browseDirectory,
            { spaceId: id, includeRecent: true },
            { signal },
          )
        : { groups: [], total: 0, frequentEntities: [] },
      allowed(source.listSources) &&
      ["Source", "ask", "governance"].includes(section)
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
      section !== "graph" && allowed(schema.listMetaSchemas)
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
        ? callUnaryMethod(
            transport,
            listRefreshRuns,
            { spaceId: id },
            { signal },
          )
        : { runs: [] },
      section !== "graph" && allowed(wiki.listLibrary)
        ? callUnaryMethod(
            transport,
            wiki.listLibrary,
            { spaceId: id },
            { signal },
          )
        : { items: [] },
      section !== "graph" && allowed(schema.inspectGovernance)
        ? callUnaryMethod(
            transport,
            schema.inspectGovernance,
            { spaceId: id },
            { signal },
          )
        : { published: [], pending: [], issues: [], recentChanges: [] },
    ]);
  // The graph endpoint owns traversal, filtering and the selected window.
  // The sidebar still needs only the directory's recent leaves.
  const pages = directory.groups.flatMap((group) => group.recent);
  return {
    spaces,
    role: roster.role,
    members: roster.members,
    principal,
    id,
    pages: pages.map(directoryPage),
    directory,
    governance,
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

export function image(file: FormDataEntryValue | null): Promise<string> {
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
    const {
      title,
      properties,
      blocks,
      kind,
      instancePolicy,
      instanceList,
      hint,
      backfill,
      questions,
      orderedSets,
      coverageReview,
    } = Blueprint.field;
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
        hint,
        backfill,
        questions,
        orderedSets,
        coverageReview,
      ),
    });
  },
  async editSource(
    spaceId: string,
    form: FormData,
    current?: MessageShape<typeof Source>,
  ) {
    const sourceType = current?.sourceType || text(form, "type") || "markdown";
    const config: Record<string, string> = {
      ...current?.config,
      paused: form.has("paused") ? "true" : "false",
    };
    if (["help", "confluence", "feishu"].includes(sourceType)) {
      if (!current)
        for (const key of ["connection", "root", "prefix"])
          config[key] = text(form, key).trim();
    } else {
      if (!current && text(form, "boundType"))
        config.schema_id = text(form, "boundType");
      config.content = text(form, "content");
      config.url = text(form, "url");
      config.asset = form.has("removeAsset")
        ? ""
        : (await image(form.get("asset"))) || config.asset || "";
    }
    return saveSource({
      id: current?.id ?? "",
      name: text(form, "name"),
      spaceId,
      sourceType,
      config,
    });
  },
};

export const stamp = (time?: Timestamp) =>
  time ? timestampDate(time).toLocaleString("zh-CN", { hour12: false }) : "";

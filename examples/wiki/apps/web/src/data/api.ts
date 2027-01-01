import type { DescMethod, MessageShape } from "@bufbuild/protobuf";
import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { callUnaryMethod } from "@connectrpc/connect-query";
import { can, idempotency, type Principal } from "@client/sdk";
import { isExternalSourceType } from "@client/wiki/rules";
import { readers, views, type ViewId } from "@client/views";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import type { Account } from "@client/space/v1/space_pb";
import * as space from "@client/space/v1/space-SpaceService_connectquery";
import * as wiki from "@client/wiki/v1/wiki-WikiService_connectquery";
import {
  readWorkspace,
  saveSource,
  saveMetaSchema,
} from "@client/pages/views/workspace";
import { SourceSchema as Source } from "@client/source/v1/source_pb";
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

// A write prepared for one account must not resume under another tab's login.
export function memberWrite(principal: string) {
  return {
    networkMode: "always",
    retry: false,
    gcTime: 0,
    onMutate: () => requireCurrentAccount(principal),
  } as const;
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
  if (!can(views.spaces.method, actor)) throw new Error("无权访问知识空间");
  const spaces = await readers.spaces(transport, { pageSize: 50 }, { signal });
  if (!spaces.some((entry) => entry.id === id))
    return { spaces, empty: !spaces.length };
  const roster = await readers.roster(transport, { spaceId: id }, { signal });
  // Member grants only apply to this workspace. Changing the scope refetches
  // the roster before starting any scoped queries.
  const principal: Principal = {
    id: actor.id,
    roles: [account.role, roster.role],
    scopes: [id],
  };
  function enabled(view: ViewId) {
    if (view === "sources")
      return ["Source", "ask", "governance"].includes(section);
    if (view === "directory" || view === "history") return true;
    return section !== "graph";
  }
  const { directory, sources, schemas, history, library, governance } =
    await readWorkspace(transport, principal, id, enabled, signal);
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

export const api = {
  saveBlueprint(
    metaSchema: Parameters<typeof saveMetaSchema>[1],
    invalidate: (view: ViewId) => void,
  ) {
    return saveMetaSchema(transport, metaSchema, invalidate);
  },
  async editSource(
    spaceId: string,
    form: FormData,
    invalidate: (view: ViewId) => void,
    current?: MessageShape<typeof Source>,
  ) {
    const sourceType = current?.sourceType || text(form, "type") || "markdown";
    const config: Record<string, string> = {
      ...current?.config,
      paused: form.has("paused") ? "true" : "false",
    };
    if (isExternalSourceType(sourceType)) {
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
    return saveSource(
      transport,
      {
        id: current?.id ?? "",
        name: text(form, "name"),
        spaceId,
        sourceType,
        config,
      },
      invalidate,
    );
  },
};

export const stamp = (time?: Timestamp) =>
  time ? timestampDate(time).toLocaleString("zh-CN", { hour12: false }) : "";

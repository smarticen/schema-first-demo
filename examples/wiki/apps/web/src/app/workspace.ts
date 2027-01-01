import { groupByKey } from "../data/groupBy";
import { settings } from "@client/pages/views/workspace";
import { create, type DescMethod } from "@bufbuild/protobuf";
import type { NavigationEntry, ResourceName } from "@client/pages/App";
import { ConnectError } from "@connectrpc/connect";
import { contractMessage } from "../data/problemText";
import type { Account, Space } from "@client/space/v1/space_pb";
import type { Source } from "@client/source/v1/source_pb";
import {
  LibraryItemSchema,
  type LibraryItem,
  type WikiPage,
} from "@client/wiki/v1/wiki_pb";
import type { load } from "../data/api";

export type WorkspaceInfo = Extract<
  Awaited<ReturnType<typeof load>>,
  { id: string }
> & {
  user: Account;
  library: ReturnType<typeof libraryIndex>;
  progressError?: unknown;
  can(method: DescMethod): boolean;
};

// Keep domain-specific settings together. Visibility is decided by the
// generated router, so a denied entry never becomes a tab.
export function settingsTabs(navigation: readonly NavigationEntry[]) {
  return settings.flatMap((name) =>
    navigation.filter((entry) => entry.name === name),
  );
}
export type EditorDialog =
  | { kind: "编辑空间"; item: Space }
  | { kind: "编辑来源"; item: Source }
  | { kind: "来源"; docs: string[] }
  | { kind: "原稿归类"; item: Source }
  | { kind: "移除来源"; item: Source }
  | { kind: "添加数据源" | "邀请成员" | "接受邀请" | "创建接入凭证" };
export type WorkspaceDialog =
  | EditorDialog
  | { kind: "管理文档"; item: LibraryItem }
  | { kind: "加入阅读清单" }
  | { kind: "新建空间" }
  | { kind: "修改密码" };

export type WorkspaceProps = {
  user: Account;
  space: Space;
  spaces: Space[];
  info: WorkspaceInfo;
  page: WikiPage | undefined;
  groups: ReturnType<typeof directoryGroups>;
  selected: string;
  view: string;
  personal?: boolean;
  go(next: string, item?: string): void;
  edit(name: ResourceName, item?: string): void;
  open(next: WorkspaceDialog | null): void;
  refresh(): void;
  switchSpace(id: string, view?: string): void;
  notify(notice: string): void;
};

export function message(error: unknown) {
  return error instanceof ConnectError
    ? (contractMessage(error) ?? error.rawMessage)
    : error instanceof Error
      ? error.message
      : String(error);
}

export { groupByKey };

export function addLibraryEntry(
  { info, open }: WorkspaceProps,
  parent: string,
  kind: "doc" | "folder",
) {
  open({
    kind: "管理文档",
    item: create(LibraryItemSchema, { kind, parent, author: info.user.name }),
  });
}

export function directoryGroups({ groups }: WorkspaceInfo["directory"]) {
  return groups
    .map(({ schemaId, schemaKey, title, count, recent }) => ({
      id: schemaId || "sources",
      key: schemaKey,
      name: title,
      count,
      recent,
    }))
    .sort((a, b) => a.name.localeCompare(b.name, "zh-CN"));
}

// Build one index per inventory. Qualify homonyms before slicing any list
// so a search result, its menu and the sidebar name the same item.
export function libraryIndex(items: LibraryItem[] = []) {
  const byId = new Map(items.map((item) => [item.id, item]));
  const folders = groupByKey(items, (item) => item.parent);
  function paths(parent: string) {
    const path: LibraryItem[] = [];
    let node = byId.get(parent);
    const visited = new Set<string>();
    while (node && !visited.has(node.id)) {
      visited.add(node.id);
      path.push(node);
      node = byId.get(node.parent);
    }
    return path.reverse();
  }
  const titles = groupByKey(items, (item) => item.title);
  const nameById = new Map<string, string>();
  const counts = new Map<string, number>();
  for (const item of items) {
    if (titles.get(item.title)!.length === 1) continue;
    const suffix =
      paths(item.parent)
        .map((x) => x.title)
        .join(" / ") || "全部文档";
    const name = item.title + " · " + suffix;
    nameById.set(item.id, name);
    counts.set(name, (counts.get(name) || 0) + 1);
  }
  function label(item: LibraryItem) {
    const name = nameById.get(item.id);
    if (!name) return item.title;
    return counts.get(name) === 1 && !titles.has(name)
      ? name
      : name + " · " + item.id;
  }
  return { byId, folders, paths, label };
}

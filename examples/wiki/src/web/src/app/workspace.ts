import type { DescMethod } from "@bufbuild/protobuf";
import type { NavigationEntry, ResourceName } from "@gen/pages/App";
import { ConnectError } from "@connectrpc/connect";
import type { Account, Space } from "@gen/space/v1/space_pb";
import type { Source } from "@gen/source/v1/source_pb";
import type { WikiPage } from "@gen/wiki/v1/wiki_pb";
import type { load } from "../data/api";

export type WorkspaceInfo = Extract<
  Awaited<ReturnType<typeof load>>,
  { id: string }
> & { user: Account; can(method: DescMethod): boolean };

// Keep domain-specific settings together. Visibility is decided by the
// generated router, so a denied entry never becomes a tab.
const settings = [
  "Source",
  "blueprints",
  "refresh",
  "tokens",
  "members",
  "Space",
];
export function settingsTabs(navigation: readonly NavigationEntry[]) {
  return settings.flatMap((name) =>
    navigation.filter((entry) => entry.name === name),
  );
}
export type Group = { id: string; name: string; items: WorkspaceInfo["pages"] };
export type EditorDialog =
  | { kind: "新建页面" }
  | { kind: "编辑页面"; item: WikiPage }
  | { kind: "编辑空间"; item: Space }
  | { kind: "编辑来源"; item: Source }
  | { kind: "来源"; docs: string[] }
  | { kind: "添加数据源" | "邀请成员" | "接受邀请" | "创建只读凭证" };
export type WorkspaceDialog =
  EditorDialog | { kind: "新建空间" } | { kind: "修改密码" };

export type WorkspaceProps = {
  user: Account;
  space: Space;
  spaces: Space[];
  info: WorkspaceInfo;
  page: WorkspaceInfo["pages"][number] | undefined;
  groups: Group[];
  selected: string;
  view: string;
  go(next: string, item?: string): void;
  edit(name: ResourceName, item?: string): void;
  open(next: WorkspaceDialog | null): void;
  refresh(): void;
  switchSpace(id: string): void;
  notify(notice: string): void;
};

export function message(error: unknown) {
  return error instanceof ConnectError
    ? error.rawMessage
    : error instanceof Error
      ? error.message
      : String(error);
}

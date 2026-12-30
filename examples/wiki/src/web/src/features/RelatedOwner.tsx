import {
  useTransport,
  createConnectQueryKey,
  callUnaryMethod,
} from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import { readPublishedPage } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { WorkspaceInfo } from "../app/workspace";
import { linkedOwners, matchesLink, ownerCaption } from "../data/orderDraft";
import { useOrderPage } from "./OrderPage";

type RelationProps = {
  info: WorkspaceInfo;
  choices: string[];
  selected: string;
  choose: (value: string) => void;
  label: string;
  targetType: string;
};

export function RelatedOwner({
  info,
  choices,
  selected,
  choose,
  label,
  targetType,
}: RelationProps) {
  const page = useOrderPage(choices, "已关联对象");
  const visible = page.entries.map((e) => e.value);
  if (selected && !visible.includes(selected)) visible.unshift(selected);
  const { known, missing } = linkedOwners(
    choices,
    visible,
    info.pages,
    targetType,
  );
  const transport = useTransport();
  const lookups = useQueries({
    queries: missing.map((pageKey) => {
      const input = { spaceId: info.id, pageKey };
      return {
        queryKey: createConnectQueryKey({
          schema: readPublishedPage,
          input,
          transport,
          cardinality: "finite",
        }),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          callUnaryMethod(transport, readPublishedPage, input, { signal }),
        gcTime: 0,
        retry: false,
      };
    }),
  });
  const pending = new Set<string>();
  for (const [index, response] of lookups.entries()) {
    const key = missing[index]!;
    if (response.isPending) pending.add(key);
    else if (!response.isError && matchesLink(response.data, key, targetType))
      known.set(key, response.data);
  }
  const failed = lookups.filter((r) => r.isError);
  return (
    <>
      <label className="control">
        {label}
        <select
          className="input"
          value={selected}
          onChange={(e) => choose(e.target.value)}
        >
          <option value="">
            {choices.length ? "选择已关联对象" : "这个主题还没有对应关联"}
          </option>
          {visible.map((key) => {
            const item = known.get(key);
            const caption = item
              ? page.controls
                ? item.title + " · 编号 " + item.topicId
                : ownerCaption(item, known.values())
              : pending.has(key)
                ? "正在读取关联对象…"
                : "关联对象待核对";
            return (
              <option key={key} value={key} disabled={!item}>
                {caption}
              </option>
            );
          })}
        </select>
      </label>
      {page.controls}
      {!!failed.length && (
        <button
          type="button"
          className="plain-action"
          onClick={() => {
            for (const r of failed) void r.refetch();
          }}
        >
          重新读取关联对象
        </button>
      )}
    </>
  );
}

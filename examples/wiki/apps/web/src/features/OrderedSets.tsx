import { groupByKey } from "../data/groupBy";
import { ui } from "@client/pages/actions";
import { AddRow, PageTurns, RemoveRow, RowTools } from "../components/controls";
import { useState } from "react";
import {
  bind,
  editRows,
  fields,
  select,
  type Blueprint,
  type Row,
} from "./draftFields";
import "../styles/blueprint.css";
import type { pointOptions } from "../data/attributeValues";
import { useQuery } from "@connectrpc/connect-query";
import { Popover } from "radix-ui";
import { Check, ChevronDown, CopyPlus, GitBranch, Search } from "lucide-react";
import { browseDirectory } from "@client/wiki/v1/wiki-WikiService_connectquery";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import type {
  MetaSchema,
  OrderedSet,
  OrderedBranch,
} from "@client/metaschema/v1/metaschema_pb";
import type { Moves } from "../data/mergeDefinitions";
import { useDelayed } from "../app/QuickFind";
import { activeRead, visibleData, useLookups } from "../data/queryAccess";
import { useOrderPage } from "./OrderPage";
import {
  collections,
  draftBranch,
  draftMember,
  draftSet,
  duplicateLabels,
  ownerCaption,
  revise,
} from "../data/orderDraft";

type OwnerProps = { space: string; id: string; pages: PageListing[] };
// Only resolve selected identities. Poll active readers, while the
// paginated range editor refreshes on focus.
function useOwners(
  spaceId: string,
  pages: PageListing[],
  ids: string[],
  poll = true,
) {
  const owners = new Map(
    pages.filter((p) => p.topicId && !p.archived).map((p) => [p.topicId, p]),
  );
  const missing = [...new Set(ids)].filter((id) => id && !owners.has(id));
  const responses = useLookups(
    browseDirectory,
    missing.map((query) => ({ spaceId, nodeType: "*", query, limit: 1 })),
    {
      enabled: !!spaceId,
      refetchOnWindowFocus: "always",
      ...(poll ? activeRead : {}),
    },
  );
  for (const [i, response] of responses.entries()) {
    const page = visibleData(response)?.items.find(
      (p) => p.topicId === missing[i] && !p.archived,
    );
    if (page) owners.set(page.topicId, page);
  }
  return {
    owners,
    pending: responses.some((r) => r.isPending),
    failed: responses.some((r) => r.isError),
  };
}

export function useOwner({ space, id, pages }: OwnerProps) {
  return useOwners(space, pages, [id]).owners.get(id);
}
export function useSetOwners(
  space: string,
  pages: PageListing[],
  sets: OrderedSet[],
) {
  return useOwners(
    space,
    pages,
    sets.map((s) => s.ownerId),
    false,
  );
}
export function OwnerLabel(props: OwnerProps) {
  const current = useOwner(props);
  return (
    <>{props.id ? ownerCaption(current, props.pages) : "请选择所属对象"}</>
  );
}
export function useMemberTitles(
  space: string,
  pages: PageListing[],
  items: ReturnType<typeof pointOptions>,
  targetType: string,
) {
  const groups = groupByKey(items, (i) => i.row.owner || "");
  const { owners } = useOwners(space, pages, [...groups.keys()]);
  const titles = new Map<string, string>();
  for (const [id, group] of groups) {
    const page = owners.get(id);
    if (!page || page.schemaId !== targetType) continue;
    const title = ownerCaption(page, pages);
    for (const item of group) titles.set(item.key, title + " · " + item.label);
  }
  return titles;
}
type PickerProps = OwnerProps & {
  pick: (id: string) => void;
  locked?: boolean;
  types: MetaSchema[];
  targetType?: string;
  label?: string;
  placeholder?: string;
  identify?: boolean;
  assigned?: ReadonlySet<string>;
  allowed?: ReadonlySet<string>;
  moves?: Moves;
};

function effectiveType({ moves }: PickerProps, { schemaId }: PageListing) {
  return moves?.get(schemaId) || schemaId;
}
function typeName(props: PickerProps, page: PageListing) {
  return props.types.find((t) => t.id === effectiveType(props, page))?.title;
}
function OwnerResults(props: PickerProps) {
  const [term, setTerm] = useState("");
  const [kind, setKind] = useState("*");
  const [history, setHistory] = useState<string[]>([]);
  const query = useDelayed(term.trim());
  const typing = term.trim() !== query;
  const cursor = history.at(-1) || "";
  const target = props.targetType || kind;
  const receiving = [...(props.moves?.values() || [])].includes(target);
  const result = useQuery(
    browseDirectory,
    {
      spaceId: props.space,
      nodeType: receiving ? "*" : target,
      query,
      cursor,
      limit: 30,
    },
    { ...activeRead, enabled: !typing },
  );
  const data = visibleData(result, !typing);
  const rows = (data?.items || []).filter(
    (p) =>
      p.topicId &&
      !!p.schemaId &&
      !p.archived &&
      (target === "*" || target === effectiveType(props, p)),
  );
  const next = data?.nextCursor;
  const available = props.types.filter((t) => t.id);
  const filter = (change: (next: string) => void) => (next: string) => {
    change(next);
    setHistory([]);
  };
  function status() {
    if (typing || result.isPending) return "查找中…";
    if (result.isError) return cursor ? "目录可能已更新" : "暂时无法读取页面";
    if (next || cursor) return "本页没有可选对象";
    if (query || kind !== "*") return "没有匹配的对象";
    return "先添加原稿并刷新空间，登记所属对象。";
  }
  function retry() {
    if (cursor) setHistory([]);
    else void result.refetch();
  }
  return (
    <>
      <div className="bar">
        <Search size={14} />
        <input
          className="input"
          aria-label={"搜索" + (props.label || "所属对象")}
          placeholder="按页面名称查找"
          {...bind(term, filter(setTerm))}
        />
        {!props.targetType &&
          available.length > 1 &&
          select(
            "筛选对象类型",
            kind,
            filter(setKind),
            [{ id: "*", title: "全部类型" }, ...available],
            { inline: true },
          )}
      </div>
      <div className="owner-list" key={cursor}>
        {rows.map((p) => {
          const caption = ownerCaption(
            p,
            rows,
            props.identify || !!cursor || !!next,
          );
          const assigned =
            p.topicId !== props.id && props.assigned?.has(p.topicId);
          const unavailable = props.allowed && !props.allowed.has(p.topicId);
          const type = typeName(props, p);
          return (
            <Popover.Close
              key={p.topicId}
              type="button"
              className="nav-btn"
              disabled={assigned || unavailable}
              title={[caption, p.summary].filter(Boolean).join(" · ")}
              onClick={() => props.pick(p.topicId)}
            >
              <span className="truncate">{caption}</span>
              <small className="truncate">
                {assigned ? "已有清单" : unavailable ? "没有清单" : type}
              </small>
              {props.id === p.topicId && <Check size={14} />}
            </Popover.Close>
          );
        })}
        {!rows.length && (
          <small role="status">
            {status()}
            {result.isError &&
              !typing &&
              ui.plain(cursor ? "从首页重试" : "重试", retry)}
          </small>
        )}
      </div>
      {data && (cursor || next) && (
        <div className="owner-pagination">
          <small>
            第 {history.length + 1} 页
            {receiving ? " · 按合并后类型筛选" : " · 共 " + data.total + " 项"}
          </small>
          <PageTurns
            previous={
              cursor ? () => setHistory(history.slice(0, -1)) : undefined
            }
            next={next ? () => setHistory([...history, next]) : undefined}
          />
        </div>
      )}
    </>
  );
}

export function OwnerPicker(props: PickerProps) {
  const label = props.label || "所属对象";
  const current = useOwner(props);
  const name = props.id
    ? ownerCaption(current, props.pages, props.identify)
    : props.placeholder || "请选择" + label;
  const type = current && !props.targetType && typeName(props, current);
  return (
    <Popover.Root>
      <Popover.Trigger
        className="input owner-picker"
        aria-label={label}
        title={name}
        disabled={props.locked}
      >
        <span className="truncate">
          {name}
          {type ? " · " + type : ""}
        </span>
        {!props.locked && <ChevronDown size={13} />}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className="order-popover"
          align="start"
          sideOffset={5}
          collisionPadding={12}
        >
          <OwnerResults
            key={JSON.stringify([props.space, props.targetType])}
            {...props}
          />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
type BranchProps = Row<OrderedBranch> & {
  duplicate: boolean;
  live?: OrderedBranch;
};
function Branch({
  item: branch,
  live,
  replace,
  remove,
  duplicate,
}: BranchProps) {
  function edit(patch: Partial<OrderedBranch>) {
    replace(revise({ ...branch, ...patch }, live));
  }
  const members = branch.members;
  const rows = editRows(members, (members) => edit({ members }));
  const repeated = duplicateLabels(members);
  const changed = live && branch.revision !== live.revision;
  return (
    <section className="order-branch">
      <div className="bar">
        <GitBranch size={15} />
        <input
          className="input grow"
          aria-label="分支名称"
          aria-invalid={duplicate}
          placeholder="分支名称"
          {...bind(branch.label, (label) => edit({ label }))}
        />
        <small className={changed ? "revision-change" : "muted"}>
          {changed ? "待复核 · " : ""}顺序修订 {branch.revision}
        </small>
        <RemoveRow label="删除分支" onClick={remove} />
      </div>
      {duplicate && <small role="alert">同一清单里的分支名称不能重复。</small>}
      {live &&
        revise(branch, live).revision !== branch.revision &&
        ui.plain("按线上顺序重新计算修订", () => edit({}))}
      {changed && (
        <div className="order-previous">
          已生效　{live.members.map((m) => m.label).join(" → ")}
        </div>
      )}
      <ol className="order-members">
        {members.map((m, i) => {
          const row = rows.at(i);
          return (
            <li key={m.id}>
              <span className="position">{i + 1}</span>
              <input
                className="input"
                aria-label={"成员名称 " + (i + 1)}
                aria-invalid={repeated.has(m.label.trim())}
                placeholder="输入成员名称"
                {...bind(m.label, (label) => row.patch({ label }))}
              />
              <RowTools member {...row} />
            </li>
          );
        })}
      </ol>
      {!!repeated.size && (
        <small role="alert">
          本分支有重名成员，请修改「{[...repeated].join("」「")}」。
        </small>
      )}
      <AddRow size={14} onClick={() => rows.insert(draftMember())}>
        添加成员
      </AddRow>
    </section>
  );
}
export function OrderedSets(props: Blueprint) {
  const { moves, item, types, pages, published } = props;
  const sets = item.orderedSets;
  const page = useOrderPage(sets, "清单");
  const picker = { space: item.spaceId, pages, types, moves };
  const field = fields(props);
  const rows = editRows(...field("orderedSets"), page.reveal);
  const liveSets = new Map(
    published
      .flatMap((t) => t.orderedSets)
      .map((s) => [JSON.stringify([s.ownerId, s.id]), s]),
  );
  const positions = new Map<string, number>();
  for (const [index, set] of sets.entries()) {
    if (set.ownerId && !positions.has(set.ownerId))
      positions.set(set.ownerId, index);
  }
  const assigned = groupByKey(collections(item, types), (s) => s.id);
  return (
    <>
      <h3 className="field-title">有序清单</h3>
      <p className="field-help">
        只有明确列出的成员才有先后顺序。不同对象和分支分别维护。
      </p>
      {page.controls && (
        <OwnerPicker
          {...picker}
          label="定位已有清单"
          id=""
          allowed={new Set(positions.keys())}
          pick={(id) => page.reveal(positions.get(id) ?? 0)}
        />
      )}
      {page.controls}
      {page.entries.map(({ value: set, index: i }) => {
        const duplicateBranches = duplicateLabels(set.branches);
        const live = liveSets.get(JSON.stringify([set.ownerId, set.id]));
        const { patch: change, remove } = rows.at(i);
        const branches = editRows(set.branches, (branches) =>
          change({ branches }),
        );
        return (
          <section className="ordered-set" key={set.id + ":" + i}>
            <div className="bar">
              <input
                className="input grow"
                aria-label="清单名称"
                placeholder="清单名称，如会员等级"
                {...bind(set.label, (label) => change({ label }))}
              />
              <RemoveRow size={15} label="删除清单" onClick={remove} />
            </div>
            <div className="set-owner">
              <span>所属对象</span>
              <OwnerPicker
                {...picker}
                id={set.ownerId}
                locked={!!live}
                assigned={new Set(assigned.get(set.id)?.map((s) => s.ownerId))}
                pick={(ownerId) => change({ ownerId })}
              />
            </div>
            {set.branches.map((b, index) => (
              <Branch
                key={b.id}
                {...branches.at(index)}
                duplicate={duplicateBranches.has(b.label.trim())}
                live={live?.branches.find((v) => v.id === b.id)}
              />
            ))}
            <div className="row ml-tight">
              <AddRow
                icon={GitBranch}
                size={14}
                onClick={() => branches.insert(draftBranch())}
              >
                添加分支
              </AddRow>
              <AddRow
                icon={CopyPlus}
                size={14}
                onClick={() => rows.insert(draftSet(set))}
              >
                为另一对象单独排序
              </AddRow>
            </div>
          </section>
        );
      })}
      <AddRow onClick={() => rows.insert(draftSet())}>新建有序清单</AddRow>
    </>
  );
}

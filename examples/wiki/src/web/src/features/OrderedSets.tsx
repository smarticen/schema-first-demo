import { useState } from "react";
import "../styles/blueprint.css";
import type { pointOptions } from "../data/attributeValues";
import {
  callUnaryMethod,
  createConnectQueryKey,
  useQuery,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import { Popover } from "radix-ui";
import {
  ArrowDown,
  ArrowUp,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CopyPlus,
  GitBranch,
  Plus,
  Search,
  Trash2,
} from "lucide-react";
import { browseDirectory } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import type {
  MetaSchema,
  OrderedSet,
  OrderedBranch,
} from "@gen/metaschema/v1/metaschema_pb";
import type { Moves } from "../data/mergeDefinitions";
import { useDelayed } from "../app/QuickFind";
import { activeRead, visibleData } from "../data/queryAccess";
import { useOrderPage } from "./OrderPage";
import {
  collections,
  draftBranch,
  draftMember,
  draftSet,
  duplicateLabels,
  ownerCaption,
  reorder,
  revise,
  updateAt,
} from "../data/orderDraft";

type OwnerProps = { space: string; id: string; pages: PageListing[] };
function lookup(spaceId: string, query: string) {
  return { spaceId, nodeType: "*", query, limit: 1 };
}

export function useOwner({ space, id, pages }: OwnerProps) {
  const recent = pages.find((p) => id && p.topicId === id && !p.archived);
  const result = useQuery(browseDirectory, lookup(space, id), {
    ...activeRead,
    enabled: !!space && !!id && !recent,
  });
  const data = visibleData(result);
  return recent || data?.items.find((p) => p.topicId === id && !p.archived);
}

// Resolve just the actual owners referenced by the collections. An arbitrary
// page of directory results cannot stand in for every object of a type.
export function useSetOwners(
  space: string,
  pages: PageListing[],
  sets: OrderedSet[],
) {
  const transport = useTransport();
  const owners = new Map(
    pages.filter((p) => p.topicId && !p.archived).map((p) => [p.topicId, p]),
  );
  const missing = [...new Set(sets.map((s) => s.ownerId))].filter(
    (id) => id && !owners.has(id),
  );
  const responses = useQueries({
    queries: missing.map((id) => {
      const input = lookup(space, id);
      return {
        queryKey: createConnectQueryKey({
          schema: browseDirectory,
          input,
          transport,
          cardinality: "finite",
        }),
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          callUnaryMethod(transport, browseDirectory, input, { signal }),
        enabled: !!space,
        gcTime: 0,
        retry: false,
        refetchOnWindowFocus: "always" as const,
      };
    }),
  });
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

export function OwnerLabel(props: OwnerProps) {
  const current = useOwner(props);
  return (
    <>{props.id ? ownerCaption(current, props.pages) : "请选择所属对象"}</>
  );
}
type Choices = ReturnType<typeof pointOptions>;

// Resolve each owner once, irrespective of the number of members.
type ChoicesProps = { items: Choices; targetType: string; value: string };
function OwnerMembers(props: OwnerProps & ChoicesProps) {
  const page = useOwner(props);
  if (!page || page.schemaId !== props.targetType) {
    if (!props.items.some((i) => i.key === props.value)) return null;
    return (
      <option disabled value={props.value}>
        请核对所属对象与成员
      </option>
    );
  }
  const title = ownerCaption(page, props.pages);
  return props.items.map((item) => (
    <option key={item.key} value={item.key}>
      {title + " · " + item.label}
    </option>
  ));
}

export function MemberOptions({
  items,
  ...rest
}: Omit<OwnerProps, "id"> & ChoicesProps) {
  const groups = new Map<string, Choices>();
  for (const item of items) {
    if (!item.row.owner) continue;
    const group = groups.get(item.row.owner) || [];
    group.push(item);
    groups.set(item.row.owner, group);
  }
  return Array.from(groups, ([id, group]) => (
    <OwnerMembers key={id} {...rest} id={id} items={group} />
  ));
}

type PickerProps = OwnerProps & {
  pick: (id: string) => void;
  locked: boolean;
  types: MetaSchema[];
  targetType?: string;
  label?: string;
  placeholder?: string;
  identify?: boolean;
  assigned?: ReadonlySet<string>;
  allowed?: ReadonlySet<string>;
  moves?: Moves;
};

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
      (target === "*" ||
        target === (props.moves?.get(p.schemaId) || p.schemaId)),
  );
  const next = data?.nextCursor;
  const available = props.types.filter((t) => t.id);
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
          value={term}
          onChange={(e) => {
            setTerm(e.target.value);
            setHistory([]);
          }}
        />
        {!props.targetType && available.length > 1 && (
          <select
            className="input"
            aria-label="筛选对象类型"
            value={kind}
            onChange={(e) => {
              setKind(e.target.value);
              setHistory([]);
            }}
          >
            <option value="*">全部类型</option>
            {available.map((t) => (
              <option key={t.id} value={t.id}>
                {t.title}
              </option>
            ))}
          </select>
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
          const type = props.types.find(
            (t) => t.id === (props.moves?.get(p.schemaId) || p.schemaId),
          )?.title;
          return (
            <button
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
            </button>
          );
        })}
        {!rows.length && (
          <small role="status">
            {status()}
            {result.isError && !typing && (
              <button type="button" className="plain-action" onClick={retry}>
                {cursor ? "从首页重试" : "重试"}
              </button>
            )}
          </small>
        )}
      </div>
      {data && (cursor || next) && (
        <div className="owner-pagination">
          <small>
            第 {history.length + 1} 页
            {receiving ? " · 按合并后类型筛选" : " · 共 " + data.total + " 项"}
          </small>
          <button
            type="button"
            className="icon-btn"
            aria-label="上一页"
            disabled={!cursor}
            onClick={() => setHistory(history.slice(0, -1))}
          >
            <ChevronLeft size={16} />
          </button>
          <button
            type="button"
            className="icon-btn"
            aria-label="下一页"
            disabled={!next}
            onClick={() => next && setHistory([...history, next])}
          >
            <ChevronRight size={16} />
          </button>
        </div>
      )}
    </>
  );
}

export function OwnerPicker(props: PickerProps) {
  const label = props.label || "所属对象";
  const [open, setOpen] = useState(false);
  const current = useOwner(props);
  const name = props.id
    ? ownerCaption(current, props.pages, props.identify)
    : props.placeholder || "请选择" + label;
  const type =
    current && !props.targetType
      ? props.types.find(
          (t) =>
            t.id === (props.moves?.get(current.schemaId) || current.schemaId),
        )?.title
      : undefined;
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger asChild>
        <button
          type="button"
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
        </button>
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
            pick={(id) => {
              props.pick(id);
              setOpen(false);
            }}
          />
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
type BranchProps = {
  branch: OrderedBranch;
  duplicate: boolean;
  live?: OrderedBranch;
  set: (branch: OrderedBranch) => void;
  remove: () => void;
};
function Branch({ branch, live, set, remove, duplicate }: BranchProps) {
  function edit(patch: Partial<OrderedBranch>) {
    set(revise({ ...branch, ...patch }, live));
  }
  const members = branch.members;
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
          value={branch.label}
          onChange={(e) => edit({ label: e.target.value })}
        />
        <small className={changed ? "revision-change" : "muted"}>
          {changed ? "待复核 · " : ""}顺序修订 {branch.revision}
        </small>
        <button
          type="button"
          className="icon-btn"
          aria-label="删除分支"
          onClick={remove}
        >
          <Trash2 size={14} />
        </button>
      </div>
      {duplicate && <small role="alert">同一清单里的分支名称不能重复。</small>}
      {live && revise(branch, live).revision !== branch.revision && (
        <button type="button" className="plain-action" onClick={() => edit({})}>
          按线上顺序重新计算修订
        </button>
      )}
      {changed && (
        <div className="order-previous">
          已生效　{live.members.map((m) => m.label).join(" → ")}
        </div>
      )}
      <ol className="order-members">
        {members.map((m, i) => (
          <li key={m.id}>
            <span className="position">{i + 1}</span>
            <input
              className="input"
              aria-label={"成员名称 " + (i + 1)}
              aria-invalid={repeated.has(m.label.trim())}
              placeholder="输入成员名称"
              value={m.label}
              onChange={(e) =>
                edit({
                  members: updateAt(members, i, {
                    ...m,
                    label: e.target.value,
                  }),
                })
              }
            />
            <div className="member-tools">
              <button
                type="button"
                className="icon-btn"
                disabled={!i}
                aria-label={"上移成员 " + (i + 1)}
                onClick={() => edit({ members: reorder(members, i, -1) })}
              >
                <ArrowUp size={14} />
              </button>
              <button
                type="button"
                className="icon-btn"
                disabled={i === members.length - 1}
                aria-label={"下移成员 " + (i + 1)}
                onClick={() => edit({ members: reorder(members, i, 1) })}
              >
                <ArrowDown size={14} />
              </button>
              <button
                type="button"
                className="icon-btn"
                aria-label={"删除成员 " + (i + 1)}
                onClick={() => edit({ members: reorder(members, i) })}
              >
                <Trash2 size={14} />
              </button>
            </div>
          </li>
        ))}
      </ol>
      {!!repeated.size && (
        <small role="alert">
          本分支有重名成员，请修改「{[...repeated].join("」「")}」。
        </small>
      )}
      <button
        type="button"
        className="plain-action secondary"
        onClick={() => edit({ members: [...members, draftMember()] })}
      >
        <Plus size={14} />
        添加成员
      </button>
    </section>
  );
}
type SetProps = {
  moves?: Moves;
  item: MetaSchema;
  types: MetaSchema[];
  pages: PageListing[];
  published: MetaSchema[];
  patch: (v: Partial<MetaSchema>) => void;
};
export function OrderedSets({
  moves,
  item,
  types,
  pages,
  published,
  patch,
}: SetProps) {
  const sets = item.orderedSets;
  const page = useOrderPage(sets, "清单");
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
  const assigned = new Map<string, Set<string>>();
  for (const { id, ownerId } of collections(item, types)) {
    const family = assigned.get(id) || new Set<string>();
    family.add(ownerId);
    assigned.set(id, family);
  }
  function add(shared?: OrderedSet) {
    page.reveal(sets.length);
    patch({ orderedSets: [...sets, draftSet(shared)] });
  }
  return (
    <>
      <h3 className="field-title">有序清单</h3>
      <p className="field-help">
        只有明确列出的成员才有先后顺序。不同对象和分支分别维护。
      </p>
      {page.controls && (
        <OwnerPicker
          moves={moves}
          label="定位已有清单"
          space={item.spaceId}
          id=""
          pages={pages}
          types={types}
          locked={false}
          allowed={new Set(positions.keys())}
          pick={(id) => page.reveal(positions.get(id) ?? 0)}
        />
      )}
      {page.controls}
      {page.entries.map(({ value: set, index: i }) => {
        const duplicateBranches = duplicateLabels(set.branches);
        const live = liveSets.get(JSON.stringify([set.ownerId, set.id]));
        function change(v: Partial<OrderedSet>) {
          patch({ orderedSets: updateAt(sets, i, { ...set, ...v }) });
        }
        return (
          <section className="ordered-set" key={set.id + ":" + i}>
            <div className="bar">
              <input
                className="input grow"
                aria-label="清单名称"
                placeholder="清单名称，如会员等级"
                value={set.label}
                onChange={(e) => change({ label: e.target.value })}
              />
              <button
                type="button"
                className="icon-btn"
                aria-label="删除清单"
                onClick={() => patch({ orderedSets: reorder(sets, i) })}
              >
                <Trash2 size={15} />
              </button>
            </div>
            <div className="set-owner">
              <span>所属对象</span>
              <OwnerPicker
                moves={moves}
                space={item.spaceId}
                id={set.ownerId}
                pages={pages}
                types={types}
                locked={!!live}
                assigned={assigned.get(set.id)}
                pick={(ownerId) => change({ ownerId })}
              />
            </div>
            {set.branches.map((b, index) => (
              <Branch
                key={b.id}
                branch={b}
                duplicate={duplicateBranches.has(b.label.trim())}
                live={live?.branches.find((v) => v.id === b.id)}
                set={(next) =>
                  change({ branches: updateAt(set.branches, index, next) })
                }
                remove={() =>
                  change({ branches: reorder(set.branches, index) })
                }
              />
            ))}
            <div className="row order-actions">
              <button
                type="button"
                className="plain-action secondary"
                onClick={() =>
                  change({ branches: [...set.branches, draftBranch()] })
                }
              >
                <GitBranch size={14} />
                添加分支
              </button>
              <button
                type="button"
                className="plain-action secondary"
                onClick={() => add(set)}
              >
                <CopyPlus size={14} />
                为另一对象单独排序
              </button>
            </div>
          </section>
        );
      })}
      <button
        className="plain-action secondary"
        type="button"
        onClick={() => add()}
      >
        <Plus size={15} />
        新建有序清单
      </button>
    </>
  );
}

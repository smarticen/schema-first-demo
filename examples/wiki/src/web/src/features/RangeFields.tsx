import { useState } from "react";
import { Plus, Trash2, RefreshCw } from "lucide-react";
import type {
  MetaSchema,
  OrderedBranch,
  OrderedRange,
  OrderedSet,
  PropertyDef,
} from "@gen/metaschema/v1/metaschema_pb";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import {
  bound,
  collections,
  ownerCollections,
  ownerCaption,
  collectionTitles,
  ownerType,
  visibleCollections,
  draftRange,
  reorder,
  revisit,
  updateAt,
} from "../data/orderDraft";
import type { Moves } from "../data/mergeDefinitions";
import { rangeMembers } from "../data/attributeValues";
import { OwnerPicker, useSetOwners } from "./OrderedSets";
import { useOrderPage } from "./OrderPage";
import { RangeProbe } from "./RangeProbe";
import { choiceTitles } from "../data/questionTitle";

type EndpointProps = {
  branch: OrderedBranch;
  range: OrderedRange;
  side: "lower" | "upper";
  patch: (range: OrderedRange) => void;
};
export function Endpoint({ range, side, branch, patch }: EndpointProps) {
  const start = side === "lower";
  const name = start ? "起点" : "终点";
  const current = range[side];
  const selected = current?.memberId || "";
  const present = branch.members.some((m) => m.id === selected);
  function change(mode: string, id: string) {
    patch({ ...range, [side]: bound(range, mode, id) });
  }
  return (
    <div className="range-endpoint">
      <span>{name}</span>
      <select
        aria-label={name + "边界"}
        className="input"
        value={current?.mode || ""}
        onChange={(e) => change(e.target.value, selected)}
      >
        {!current?.mode && <option value="">请选择</option>}
        <option value="closed">包含</option>
        <option value="open">不包含</option>
        <option value="unbounded">{start ? "无下限" : "无上限"}</option>
      </select>
      {current?.mode !== "unbounded" && (
        <select
          aria-label={name + "成员"}
          className="input"
          value={present ? selected : ""}
          onChange={(e) => change(current?.mode || "closed", e.target.value)}
        >
          {!present && <option value="">重新选择成员</option>}
          {branch.members.map((m) => (
            <option key={m.id} value={m.id}>
              {m.label}
            </option>
          ))}
        </select>
      )}
    </div>
  );
}
type SegmentProps = {
  range: OrderedRange;
  sets: OrderedSet[];
  owners: Map<string, PageListing>;
  patch: (r: OrderedRange) => void;
  remove: () => void;
};
function Segment({ range, sets, owners, patch, remove }: SegmentProps) {
  const paths = sets.flatMap((set) =>
    set.branches.map((branch) => ({ set, branch })),
  );
  const current = paths.findIndex(
    ({ set, branch }) =>
      set.ownerId === range.ownerId &&
      set.id === range.setId &&
      branch.id === range.branchId,
  );
  const chosen = paths[current];
  const changed = chosen && range.revision !== chosen.branch.revision;
  const covered = rangeMembers(chosen?.set, range);
  return (
    <div className="range-segment">
      <div className="bar">
        <select
          aria-label="区间所属对象与分支"
          className="input grow"
          value={current}
          onChange={(e) => {
            const next = paths[Number(e.target.value)];
            if (next) patch(draftRange(next.set, next.branch));
          }}
        >
          {!chosen && <option value={-1}>请选择有效分支</option>}
          {paths.map(({ set, branch }, i) => (
            <option key={i} value={i}>
              {ownerCaption(owners.get(set.ownerId), owners.values()) +
                " · " +
                branch.label}
            </option>
          ))}
        </select>
        <button
          type="button"
          aria-label="删除区间"
          className="icon-btn"
          onClick={remove}
        >
          <Trash2 size={14} />
        </button>
      </div>
      {chosen && changed && (
        <button
          type="button"
          className="plain-action"
          onClick={() => patch(revisit(range, chosen.branch))}
        >
          <RefreshCw size={14} />
          按新的顺序重新核对
        </button>
      )}
      {chosen && !changed && (
        <>
          <Endpoint
            range={range}
            branch={chosen.branch}
            side="lower"
            patch={patch}
          />
          <Endpoint
            range={range}
            branch={chosen.branch}
            side="upper"
            patch={patch}
          />
          {covered.length > 0 ? (
            <>
              <div className="range-preview" aria-live="polite">
                <small>当前覆盖 {covered.length} 项</small>
                <div>
                  {covered.map((m) => (
                    <span key={m.id}>{m.label}</span>
                  ))}
                </div>
              </div>
              <RangeProbe
                key={JSON.stringify([
                  range.ownerId,
                  range.setId,
                  range.branchId,
                  range.revision,
                ])}
                set={chosen.set}
                range={range}
              />
            </>
          ) : (
            <small role="alert">
              此区间没有覆盖任何成员。请检查端点和是否包含。
            </small>
          )}
        </>
      )}
    </div>
  );
}

type RangeProps = {
  moves?: Moves;
  item: PropertyDef;
  patch: (v: Partial<PropertyDef>) => void;
  model: MetaSchema;
  types: MetaSchema[];
  pages: PageListing[];
};
export function RangeFields({
  item,
  patch,
  model,
  types,
  pages,
  moves,
}: RangeProps) {
  const [requested, pick] = useState("");
  const page = useOrderPage(item.ranges, "区间");
  const registered = collections(model, types);
  const boundOwners = page.entries.map(({ value }) => value.ownerId);
  const selected = registered.find((s) => s.id === item.orderedSetId);
  const { visible, allowed, owner, many } = visibleCollections(
    registered,
    boundOwners,
    requested || boundOwners[0] || selected?.ownerId || "",
  );
  const { owners, pending, failed } = useSetOwners(
    model.spaceId,
    pages,
    visible,
  );
  const all = ownerCollections(item, model, visible, owners, moves);
  const ids = collectionTitles(all, owners);
  const sets = all.filter((s) => s.id === item.orderedSetId);
  const titles = choiceTitles(model.properties);
  const refs = model.properties.filter(
    (f) => f.valueType === "relation" && f.targetType,
  );
  const first = sets.find(
    (s) => s.branches.length && (!many || s.ownerId === owner),
  );
  const branch = first?.branches[0];
  return (
    <>
      <div className="row">
        <label className="control">
          所属对象来自
          <select
            className="input"
            value={item.ownerRelation}
            onChange={(e) => patch({ ownerRelation: e.target.value })}
          >
            <option value="">页面主题自身</option>
            {refs.map((r) => (
              <option key={r.key} value={r.key}>
                {titles.get(r.key)}
              </option>
            ))}
            {item.ownerRelation &&
              !refs.some((r) => r.key === item.ownerRelation) && (
                <option value={item.ownerRelation}>重新选择关联</option>
              )}
          </select>
        </label>
        {many && (
          <div className="control">
            定位所属对象
            <OwnerPicker
              space={model.spaceId}
              pages={pages}
              label="定位所属对象"
              targetType={ownerType(item, model)}
              moves={moves}
              id={owner}
              allowed={allowed}
              types={types}
              locked={false}
              pick={pick}
            />
          </div>
        )}
        <label className="control">
          使用清单
          <select
            className="input"
            value={item.orderedSetId}
            onChange={(e) =>
              patch({ orderedSetId: e.target.value, ranges: [] })
            }
          >
            <option value="">
              {ids.size
                ? "选择清单"
                : pending
                  ? "正在核对清单"
                  : many && !owner
                    ? "请先定位所属对象"
                    : "请为该类型添加清单"}
            </option>
            {Array.from(ids, ([id, title]) => (
              <option key={id} value={id}>
                {title}
              </option>
            ))}
            {item.orderedSetId && !ids.has(item.orderedSetId) && (
              <option value={item.orderedSetId}>
                {pending ? "正在核对清单" : "请核对清单或所属类型"}
              </option>
            )}
          </select>
        </label>
      </div>
      {failed && <small role="alert">部分对象暂时无法读取，请稍后重试。</small>}
      {item.valueType === "range" && (
        <>
          {page.controls}
          {page.entries.map(({ value: r, index: i }) => (
            <Segment
              key={i}
              range={r}
              sets={sets}
              owners={owners}
              patch={(next) =>
                patch({ ranges: updateAt(item.ranges, i, next) })
              }
              remove={() => patch({ ranges: reorder(item.ranges, i) })}
            />
          ))}
          <button
            type="button"
            className="plain-action secondary"
            disabled={!branch}
            onClick={() => {
              if (first && branch) {
                page.reveal(item.ranges.length);
                patch({ ranges: [...item.ranges, draftRange(first, branch)] });
              }
            }}
          >
            <Plus size={14} />
            添加区间
          </button>
          <small className="muted">
            合并各段覆盖的成员。具体结论仍需原文明确声明。
          </small>
        </>
      )}
    </>
  );
}

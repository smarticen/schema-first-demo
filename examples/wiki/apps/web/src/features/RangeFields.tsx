import { ui } from "@client/pages/actions";
import { AddRow, RemoveRow } from "../components/controls";
import {
  fields,
  editRows,
  select,
  type Row,
  type PropertyEditor,
} from "./draftFields";
import { propertyControl } from "@client/wiki/rules";
import { useState } from "react";
import { RefreshCw } from "lucide-react";
import type {
  OrderedBranch,
  OrderedRange,
  OrderedSet,
} from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import {
  bound,
  collections,
  ownerCollections,
  ownerCaption,
  collectionTitles,
  ownerType,
  visibleCollections,
  draftRange,
  revisit,
} from "../data/orderDraft";
import { rangeMembers } from "../data/attributeValues";
import { OwnerPicker, useSetOwners } from "./OrderedSets";
import { useOrderPage } from "./OrderPage";
import { RangeProbe } from "./RangeProbe";
import { relationTitles } from "../data/questionTitle";

type Bounds = {
  branch: OrderedBranch;
  range: OrderedRange;
  patch(range: OrderedRange): void;
};
export function RangeBounds({ range, branch, patch }: Bounds) {
  function endpoint(side: "lower" | "upper", name: string, unbounded: string) {
    const current = range[side];
    const selected = current?.memberId || "";
    const present = branch.members.some((m) => m.id === selected);
    const modes = new Map([
      ["closed", "包含"],
      ["open", "不包含"],
      ["unbounded", unbounded],
    ]);
    const change = (mode: string, id: string) =>
      patch({ ...range, [side]: bound(range, mode, id) });
    return (
      <div className="range-endpoint">
        <span>{name}</span>
        {select(
          name + "边界",
          current?.mode || "",
          (mode) => change(mode, selected),
          modes,
          { inline: true, empty: current?.mode ? undefined : "请选择" },
        )}
        {current?.mode !== "unbounded" &&
          select(
            name + "成员",
            present ? selected : "",
            (id) => change(current?.mode || "closed", id),
            branch.members,
            { inline: true, empty: present ? undefined : "重新选择成员" },
          )}
      </div>
    );
  }
  return (
    <>
      {endpoint("lower", "起点", "无下限")}
      {endpoint("upper", "终点", "无上限")}
    </>
  );
}
type SegmentProps = Row<OrderedRange> & {
  sets: OrderedSet[];
  owners: Map<string, PageListing>;
};
function Segment({
  item: range,
  sets,
  owners,
  replace: patch,
  remove,
}: SegmentProps) {
  const paths = sets.flatMap((set) =>
    set.branches.map((branch) => ({ set, branch })),
  );
  const current = paths.findIndex(
    ({ set, branch }) =>
      set.ownerId === range.ownerId &&
      set.id === range.setId &&
      branch.id === range.branchId,
  );
  const choices = new Map(
    paths.map(({ set, branch }, i) => [
      String(i),
      ownerCaption(owners.get(set.ownerId), owners.values()) +
        " · " +
        branch.label,
    ]),
  );
  function choose(id: string) {
    const next = paths[Number(id)];
    if (next) patch(draftRange(next.set, next.branch));
  }
  const chosen = paths[current];
  const changed = chosen && range.revision !== chosen.branch.revision;
  const covered = rangeMembers(chosen?.set, range);
  return (
    <div className="range-segment">
      <div className="bar">
        {select("区间所属对象与分支", String(current), choose, choices, {
          inline: "grow",
          missing: "请选择有效分支",
        })}
        <RemoveRow label="删除区间" onClick={remove} />
      </div>
      {chosen &&
        changed &&
        ui.plain(
          "按新的顺序重新核对",
          () => patch(revisit(range, chosen.branch)),
          { icon: RefreshCw, size: 14 },
        )}
      {chosen && !changed && (
        <>
          <RangeBounds range={range} branch={chosen.branch} patch={patch} />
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

export function RangeFields(props: PropertyEditor) {
  const { item, patch, blueprint } = props;
  const field = fields(props);
  const { item: model, pages, types, moves } = blueprint;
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
  const ranges = editRows(...field("ranges"), page.reveal);
  const first = sets.find(
    (s) => s.branches.length && (!many || s.ownerId === owner),
  );
  const branch = first?.branches[0];
  return (
    <>
      <div className="row">
        {select(
          "所属对象来自",
          ...field("ownerRelation"),
          relationTitles(model),
          { empty: "页面主题自身", missing: "重新选择关联" },
        )}
        {many && (
          <div className="control">
            定位所属对象
            <OwnerPicker
              space={model.spaceId}
              {...{ pages, moves, types, allowed, pick }}
              label="定位所属对象"
              targetType={ownerType(item, model)}
              id={owner}
            />
          </div>
        )}
        {select(
          "使用清单",
          item.orderedSetId,
          (orderedSetId) => patch({ orderedSetId, ranges: [] }),
          ids,
          {
            empty: ids.size
              ? "选择清单"
              : pending
                ? "正在核对清单"
                : many && !owner
                  ? "请先定位所属对象"
                  : "请为该类型添加清单",
            missing: pending ? "正在核对清单" : "请核对清单或所属类型",
          },
        )}
      </div>
      {failed && <small role="alert">部分对象暂时无法读取，请稍后重试。</small>}
      {propertyControl(item.valueType) === "range" && (
        <>
          {page.controls}
          {page.entries.map(({ index }) => (
            <Segment key={index} {...{ sets, owners }} {...ranges.at(index)} />
          ))}
          <AddRow
            size={14}
            disabled={!branch}
            onClick={() => {
              if (first && branch) ranges.insert(draftRange(first, branch));
            }}
          >
            添加区间
          </AddRow>
          <small className="muted">
            合并各段覆盖的成员。具体结论仍需原文明确声明。
          </small>
        </>
      )}
    </>
  );
}

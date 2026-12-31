import type { MetaSchema } from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import { reviewGroups, type Scope } from "../data/orderReview";
import { OwnerLabel } from "./OrderedSets";
import { useOrderPage } from "./OrderPage";

function MemberList({ group, other }: { group?: Scope; other?: Scope }) {
  if (!group) return <small>无绑定</small>;
  return (
    <div>
      {!!group.source && (
        <small>{[group.source, ...group.bounds].join(" · ")}</small>
      )}
      {!!group.members.size && (
        <div className="review-members">
          {group.order
            .filter((id) => group.members.has(id))
            .map((id) => (
              <span key={id} data-change={!other?.members.has(id) || undefined}>
                {group.members.get(id)}
              </span>
            ))}
        </div>
      )}
    </div>
  );
}

type Props = {
  live?: MetaSchema;
  incoming?: MetaSchema[];
  current: MetaSchema;
  published: MetaSchema[];
  types: MetaSchema[];
  pages: PageListing[];
};
export function RangeReview({
  live,
  current,
  published,
  types,
  pages,
  incoming,
}: Props) {
  const groups = reviewGroups(live, current, published, types, incoming);
  const page = useOrderPage(groups, "复核项");
  if (!groups.length) return null;
  return (
    <section
      className="my-section-sm field-grid gap-control"
      aria-label="范围复核"
    >
      <h3>复核覆盖范围</h3>
      {page.controls}
      {page.entries.map(({ value: { key, a, b, group, from } }) => {
        const order = !!group.branch && !group.source;
        return (
          <div key={key} className="review-pair">
            <strong>
              {from && "从「" + from + "」并入 · "}
              {group.label} ·{" "}
              {group.owner && (
                <>
                  <OwnerLabel
                    id={group.owner}
                    space={current.spaceId}
                    pages={pages}
                  />{" "}
                  ·{" "}
                </>
              )}
              {group.collection}
              {group.branch && " · " + group.branch}
            </strong>
            <div>
              <small>{order ? "原顺序" : "原范围"}</small>
              <MemberList group={a} other={b} />
            </div>
            <div>
              <small>{order ? "新顺序" : "新范围"}</small>
              <MemberList group={b} other={a} />
            </div>
          </div>
        );
      })}
      <small>
        高亮项只出现在一侧。旧声明失去覆盖时，请核对原文并明确去向。
      </small>
    </section>
  );
}

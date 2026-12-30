import { propertyControl, orderedProperty } from "@gen/wiki/rules";
import { PageTurns } from "../components/controls";
import { useState } from "react";
import { Link } from "react-router";
import { useQuery } from "@connectrpc/connect-query";
import {
  ChevronRight,
  FileText,
  Library,
  List,
  Network,
  PanelsTopLeft,
  Search,
} from "lucide-react";
import { pageLink } from "@gen/pages/App";
import {
  browseDirectory,
  spaceGraph,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { createMetaSchema } from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import type { MetaSchema, PropertyDef } from "@gen/metaschema/v1/metaschema_pb";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import {
  message,
  type WorkspaceProps,
  type WorkspaceInfo,
} from "../app/workspace";
import { useDelayed } from "../app/QuickFind";
import { activeRead, visibleData } from "../data/queryAccess";
import { stamp } from "../data/api";
import { formatSummary } from "../data/summary";
import { usePageTitleLookup } from "../data/pageTitles";
import { attributeRows } from "../data/attributeValues";
import { MemberField } from "./MemberField";
import { OwnerLabel, OwnerPicker } from "./OrderedSets";
import { ownerCaption } from "../data/orderDraft";
import { completeChoices, linkedTopic } from "../data/relationKeys";

export const states: Record<string, string> = {
  quoted: "据原文整理",
  current: "当前发布",
  verified: "当前发布",
  conflict: "有冲突",
  pending: "原稿有更新",
  questioned: "有异议",
  limited: "需核对适用条件与证据",
  raw: "原文",
};
export function Quality({ status }: { status: string }) {
  return (
    <span className={"status-label status-" + status}>
      {states[status] || status}
    </span>
  );
}

type FacetsProps = {
  info: WorkspaceInfo;
  schema: MetaSchema;
  value: Record<string, string>;
  onChange: (fields: Record<string, string>) => void;
};
type FilterProps = {
  info: WorkspaceInfo;
  field: PropertyDef;
  value: string;
  onChange: (value: string) => void;
  buttons: boolean;
};
function Relation({ info, field, value, onChange, buttons }: FilterProps) {
  const group = info.directory.groups.find(
    (g) => g.schemaId === field.targetType,
  );
  const recent = group?.recent || [];
  const selected = linkedTopic(value, field.targetType, recent);
  const complete = completeChoices(field.targetType, group?.count || 0, recent);
  if (
    buttons &&
    complete &&
    (!value || recent.some((page) => page.topicId === selected))
  ) {
    return (
      <div className="chips" aria-label={field.label} role="group">
        <span>{field.label}</span>
        <button
          type="button"
          aria-pressed={!value}
          onClick={() => onChange("")}
        >
          全部
        </button>
        {recent.map((page) => (
          <button
            key={page.topicId}
            type="button"
            aria-pressed={selected === page.topicId}
            onClick={() =>
              onChange(selected === page.topicId ? "" : page.topicId)
            }
          >
            {ownerCaption(page, recent)}
          </button>
        ))}
      </div>
    );
  }
  return (
    <div className="control">
      {field.label}
      <div className="relation-filter">
        <OwnerPicker
          label={field.label}
          placeholder={value || "全部"}
          space={info.id}
          id={selected}
          pages={recent}
          types={info.governance.published}
          targetType={field.targetType}
          identify={!complete}
          pick={onChange}
          locked={false}
        />
        {value && (
          <button
            type="button"
            className="plain-action muted"
            aria-label={"清除" + field.label}
            onClick={() => onChange("")}
          >
            清除
          </button>
        )}
      </div>
    </div>
  );
}
export function Facets({ info, schema, value, onChange }: FacetsProps) {
  function patch(key: string, field: string) {
    const fields = { ...value };
    if (field) fields[key] = field;
    else delete fields[key];
    onChange(fields);
  }
  const only =
    schema.properties.filter((p) => propertyControl(p.valueType) === "relation")
      .length === 1;
  return schema.properties.map((p) => {
    const control = propertyControl(p.valueType);
    const raw = value[p.key] || "";
    const change = (v: string) => patch(p.key, v);
    return control === "relation" ? (
      <Relation
        key={p.key}
        info={info}
        value={raw}
        field={p}
        onChange={change}
        buttons={only}
      />
    ) : orderedProperty(control) ? (
      <div key={p.key} className="control">
        {p.label}
        <MemberField
          field={p}
          model={schema}
          types={info.governance.published}
          pages={info.pages}
          label={p.label}
          placeholder="全部成员"
          value={raw}
          pick={(next) => change(next?.key || "")}
        />
      </div>
    ) : (
      <label key={p.key} className="control">
        {p.label}
        <input
          type={control === "date" ? "date" : "search"}
          className="input"
          placeholder={p.applicability ? "适用条件" : "筛选"}
          list={"opts-" + p.key}
          value={raw}
          onChange={(e) => change(e.target.value)}
        />
        <datalist id={"opts-" + p.key}>
          {p.options
            .split("\n")
            .filter(Boolean)
            .map((v) => (
              <option key={v} value={v} />
            ))}
        </datalist>
      </label>
    );
  });
}
// Keep the owner and branch visible even when two members have identical display names.
export function AttributeDisplay({
  raw,
  info,
}: {
  raw: string;
  info: WorkspaceInfo;
}) {
  const rows = attributeRows(raw);
  return rows.map(({ owner, value, point }, i) => {
    const set = point
      ? info.governance.published
          .flatMap((t) => t.orderedSets)
          .find((s) => s.ownerId === owner && s.id === point.set_id)
      : undefined;
    const branch = set?.branches.find(
      (b) => b.id === point?.branch_id && b.revision === point?.revision,
    );
    const member = branch?.members.find((m) => m.id === point?.member_id);
    const source = owner
      ? info.pages.find((p) => p.pageKey === owner)
      : undefined;
    return (
      <span key={i} className="attribute-display">
        {owner && (
          <>
            {source?.title || (
              <OwnerLabel id={owner} space={info.id} pages={info.pages} />
            )}{" "}
            ·{" "}
          </>
        )}
        {point && <>{branch?.label || "分支待核对"} · </>}
        <strong>{member?.label || value}</strong>
      </span>
    );
  });
}

function ScopedSummary({
  info,
  page,
}: {
  info?: WorkspaceInfo;
  page: PageListing;
}) {
  if (!info) return <>{formatSummary(page.summary)}</>;
  const type = info.governance.published.find((t) => t.id === page.schemaId);
  const fields = type?.properties.filter(
    (f) => page.attributes[f.key] && (f.orderedSetId || f.refRelationProp),
  );
  return (
    <>
      {fields?.map((f) => (
        <span key={f.key} className="summary-attribute">
          {f.label}　
          <AttributeDisplay raw={page.attributes[f.key]!} info={info} />
        </span>
      ))}
      {formatSummary(page.summary)}
    </>
  );
}

export function PageLinks({
  pages,
  spaceId,
  info,
}: {
  info?: WorkspaceInfo;
  pages: PageListing[];
  spaceId: string;
}) {
  return (
    <div className="page-links">
      {pages.map((p) => (
        <Link
          className="page-row"
          to={pageLink("WikiPage", p.pageKey, spaceId)}
          key={p.id}
        >
          <FileText size={17} />
          <span className="truncate">{p.title}</span>
          <small className="truncate">
            <ScopedSummary page={p} info={info} />
          </small>
          {p.quality && p.quality !== "current" && p.quality !== "verified" && (
            <Quality status={p.quality} />
          )}
          <time>{stamp(p.updatedAt).split(" ")[0]}</time>
        </Link>
      ))}
    </div>
  );
}

function Collection({ info, selected, groups, go }: WorkspaceProps) {
  const archived = selected === "~archive";
  const [type = "", link = ""] = selected.split("|", 2);
  const outgoing = link.startsWith("from:");
  const target = outgoing ? link.slice(5) : link;
  const titles = usePageTitleLookup(info.id, [target]);
  const linked = titles.pages.get(target);
  const group = groups.find((t) => t.id === type || t.key === type);
  const schema = info.governance.published.find((t) => t.id === group?.id);
  const [text, setText] = useState("");
  const [fields, set] = useState<Record<string, string>>({});
  const [cursors, turn] = useState<string[]>([]);
  const [composing, compose] = useState(false);
  const query = useDelayed(text.trim());
  const serialized = JSON.stringify(fields);
  const stable = useDelayed(serialized);
  const typing = composing || text.trim() !== query || serialized !== stable;
  const filters: Record<string, string> = JSON.parse(stable);
  const result = useQuery(
    browseDirectory,
    {
      spaceId: info.id,
      nodeType: group?.key || (archived || type === "~all" ? "*" : type),
      archived,
      linkedTo: outgoing ? "" : target,
      linkedFrom: outgoing ? target : "",
      query,
      filters,
      cursor: cursors.at(-1) || "",
      limit: 40,
    },
    { ...activeRead, enabled: !typing },
  );
  const data = visibleData(result, !typing && (!target || !!linked));
  const isFetching = typing || result.isFetching;
  const error = typing ? null : result.error;
  return (
    <article className="wide-container collection">
      <h1 className="doc-title">
        {archived ? "归档" : group?.name || "全部页面"}
      </h1>
      {target && !linked && (
        <p role="status" className="muted">
          {titles.pending
            ? "正在读取关联页面…"
            : titles.failed
              ? "暂时无法核对关联页面，请稍后重试。"
              : "关联页面当前不可见。"}
        </p>
      )}
      {target && linked && (
        <p>
          {!outgoing && "引用 "}
          <button
            className="text-link"
            onClick={() => go("WikiPage", linked.pageKey)}
          >
            {linked.title}
          </button>
          {outgoing ? " 引用的页面" : " 的页面"}
        </p>
      )}
      <div
        className="facets"
        onCompositionStartCapture={() => compose(true)}
        onCompositionEndCapture={() => compose(false)}
      >
        <label className="control">
          查找
          <input
            type="search"
            className="input"
            placeholder="标题或摘要"
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              turn([]);
            }}
          />
        </label>
        {schema && (
          <Facets
            key={schema.id}
            info={info}
            schema={schema}
            value={fields}
            onChange={(v) => {
              set(v);
              turn([]);
            }}
          />
        )}
      </div>
      <div className="bar list-header">
        <span role="status">
          {data ? data.total + " 篇页面" : isFetching ? "正在查找…" : ""}
        </span>
        <span>最近更新</span>
      </div>
      {data && <PageLinks info={info} pages={data.items} spaceId={info.id} />}
      {data && !data.items.length && (
        <p className="empty-box">
          {archived ? "暂时没有归档页面" : "暂无匹配页面"}
        </p>
      )}
      {error && <p role="alert">{message(error)}</p>}
      {(!!cursors.length || data?.nextCursor) && (
        <div className="row pager">
          <PageTurns
            mode="text"
            previous={
              cursors.length && !isFetching
                ? () => turn(cursors.slice(0, -1))
                : undefined
            }
            next={
              data?.nextCursor && !isFetching
                ? () => turn([...cursors, data.nextCursor])
                : undefined
            }
          >
            {cursors.length + 1}
          </PageTurns>
        </div>
      )}
    </article>
  );
}
export function Overview(props: WorkspaceProps) {
  const { info, space, go, groups, selected } = props;
  if (selected) return <Collection key={selected} {...props} />;
  const total = info.directory.total;
  const recent = [...info.pages]
    .sort((a, b) =>
      Number((b.updatedAt?.seconds ?? 0n) - (a.updatedAt?.seconds ?? 0n)),
    )
    .slice(0, 8);
  return (
    <article className="wide-container overview">
      <header className="workspace-title">
        <div className="title-mark">
          <Library size={36} strokeWidth={1.45} />
        </div>
        <h1 className="doc-title">{space.name}</h1>
        {space.description && <p>{space.description}</p>}
      </header>
      <div className="bar view-tabs">
        <button className="plain-action" aria-pressed>
          <List size={16} />
          页面目录
        </button>
        {info.can(spaceGraph) && (
          <button className="plain-action" onClick={() => go("graph")}>
            <Network size={16} />
            关系图谱
          </button>
        )}
        <button className="plain-action push" onClick={() => go("ask")}>
          <Search size={16} />
          检索知识
        </button>
      </div>
      {!total && (
        <div className="intro">
          <h2>这里将展示整理好的知识</h2>
          <p>在文档库准备原稿，设置页面类型并刷新后，内容会按类型归入目录。</p>
          <div className="row">
            <button className="btn btn-outline" onClick={() => go("library")}>
              打开文档库
            </button>
            {info.can(createMetaSchema) && (
              <button
                className="btn btn-primary"
                onClick={() =>
                  go(info.schemas.length ? "refresh" : "blueprints")
                }
              >
                {info.schemas.length ? "查看刷新设置" : "设置页面类型"}
              </button>
            )}
          </div>
        </div>
      )}
      {!!groups.length && (
        <div className="directory-grid">
          {groups.map((t) => (
            <Link
              key={t.id}
              className="category"
              to={pageLink("overview", t.key, space.id)}
            >
              <PanelsTopLeft size={17} />
              <span className="truncate">{t.name}</span>
              <span>{t.count}</span>
              <ChevronRight size={14} />
            </Link>
          ))}
        </div>
      )}
      {!!info.directory.frequentEntities.length && (
        <section className="popular-links" aria-label="常被引用的页面">
          <h2>常被引用</h2>
          {info.directory.frequentEntities.map((entity) => (
            <Link
              className="plain-action"
              key={entity.topicId}
              to={pageLink("WikiPage", entity.pageKey, space.id)}
              title={
                entity.title + " · " + entity.referringPages + " 篇页面引用"
              }
            >
              <span className="truncate">{entity.title}</span>
              <small>{entity.referringPages}</small>
            </Link>
          ))}
        </section>
      )}
      {!!recent.length && (
        <>
          <div className="bar section-title">
            <h2>最近更新</h2>
            <button
              className="plain-action secondary"
              onClick={() => go("overview", "~all")}
            >
              全部 {total} 篇 <ChevronRight size={14} />
            </button>
          </div>
          <PageLinks info={props.info} pages={recent} spaceId={space.id} />
        </>
      )}
    </article>
  );
}

import { PageTypeIcon } from "../components/PageType";
import { ui } from "@client/pages/actions";
import { catalog, propertyControl, orderedProperty } from "@client/wiki/rules";
import { InputField, PageTurns } from "../components/controls";
import { useState } from "react";
import { Link } from "react-router";
import { useQuery } from "@connectrpc/connect-query";
import {
  ChevronRight,
  FileText,
  BookOpenText,
  Clock3,
  Link2,
  ListFilter,
  List,
  Network,
  Files,
  Search,
} from "lucide-react";
import { pageLink } from "@client/pages/App";
import {
  browseDirectory,
  spaceGraph,
} from "@client/wiki/v1/wiki-WikiService_connectquery";
import { createMetaSchema } from "@client/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import type {
  MetaSchema,
  PropertyDef,
} from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import {
  message,
  type WorkspaceProps,
  type WorkspaceInfo,
} from "../app/workspace";
import { useDelayed } from "../data/useDirectorySearch";
import { activeRead, visibleData } from "../data/queryAccess";
import { stamp } from "../data/api";
import { formatSummary } from "../data/summary";
import { usePageTitleLookup } from "../data/pageTitles";
import { attributeRows } from "../data/attributeValues";
import { bind, suggestions } from "./draftFields";
import { MemberField } from "./MemberField";
import { OwnerLabel, OwnerPicker } from "./OrderedSets";
import { ownerCaption } from "../data/orderDraft";
import { completeChoices, linkedTopic } from "../data/relationKeys";

export const states = catalog.quality;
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
    function chip(id: string, label: string) {
      const active = id ? selected === id : !value;
      return (
        <button
          key={id}
          type="button"
          aria-pressed={active}
          onClick={() => onChange(active ? "" : id)}
        >
          {label}
        </button>
      );
    }
    return (
      <div className="chips" aria-label={field.label} role="group">
        <span>{field.label}</span>
        {chip("", "全部")}
        {recent.map((page) => chip(page.topicId, ownerCaption(page, recent)))}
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
        {value &&
          ui.muted("清除", () => onChange(""), {
            "aria-label": "清除" + field.label,
          })}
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
      <InputField
        key={p.key}
        label={p.label}
        type={control === "date" ? "date" : "search"}
        placeholder={p.applicability ? "适用条件" : "筛选"}
        list={"opts-" + p.key}
        {...bind(raw, change)}
      >
        {suggestions("opts-" + p.key, p.options.split("\n").filter(Boolean))}
      </InputField>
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
  const types = info.governance.published;
  return attributeRows(raw).map(({ owner, value, point }, i) => {
    const set = point
      ? types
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

function scopedSummary(page: PageListing, info: WorkspaceInfo) {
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
  info,
}: {
  info: WorkspaceInfo;
  pages: PageListing[];
}) {
  return (
    <div className="page-links">
      {pages.map((p) => (
        <Link
          className="page-row"
          to={pageLink("WikiPage", p.pageKey, info.id)}
          key={p.id}
        >
          <FileText size={17} />
          <span className="truncate">{p.title}</span>
          <small className="truncate">{scopedSummary(p, info)}</small>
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
  const [expanded, expand] = useState(false);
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
  function resetPage<T>(change: (value: T) => void) {
    return (next: T) => {
      change(next);
      turn([]);
    };
  }
  const [composing, compose] = useState(false);
  const query = useDelayed(text.trim());
  const filters = useDelayed(fields);
  const count = Object.keys(fields).length;
  const typing = composing || text.trim() !== query || fields !== filters;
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
      <Link className="back-directory" to={pageLink("overview", "", info.id)}>
        <List size={16} /> 页面目录 <ChevronRight size={14} />
      </Link>
      <h1 className="doc-title">
        {group && <PageTypeIcon type={group.key} size={34} />}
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
          {ui.link(linked.title, () => go("WikiPage", linked.pageKey))}
          {outgoing ? " 引用的页面" : " 的页面"}
        </p>
      )}
      <div
        className="collection-tools"
        onCompositionStartCapture={() => compose(true)}
        onCompositionEndCapture={() => compose(false)}
      >
        <div className="bar">
          <label className="shelf-find">
            <Search size={16} />
            <input
              type="search"
              aria-label="查找"
              placeholder="查找标题或摘要"
              {...bind(text, resetPage(setText))}
            />
          </label>
          {!!schema?.properties.length && (
            <button
              type="button"
              className="plain-action"
              aria-expanded={expanded}
              aria-controls="page-filters"
              onClick={() => expand(!expanded)}
            >
              <ListFilter size={16} /> 筛选
              {count > 0 && <span aria-label={count + " 个条件"}>{count}</span>}
            </button>
          )}
          {count > 0 && ui.link("清除筛选", () => resetPage(set)({}))}
        </div>
        <div id="page-filters" hidden={!expanded}>
          {schema && expanded && (
            <div className="facets">
              <Facets
                key={schema.id}
                {...{ info, schema }}
                value={fields}
                onChange={resetPage(set)}
              />
            </div>
          )}
        </div>
      </div>
      <div className="bar list-header">
        <span role="status">
          {data ? data.total + " 篇页面" : isFetching ? "正在查找…" : ""}
        </span>
        <span>最近更新</span>
      </div>
      {data && <PageLinks info={info} pages={data.items} />}
      {data && !data.items.length && (
        <p className="empty-box">
          {archived ? "暂时没有归档页面" : "暂无匹配页面"}
        </p>
      )}
      {error && <p role="alert">{message(error)}</p>}
      {(!!cursors.length || data?.nextCursor) && (
        <div className="row justify-center mt-paper">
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
    <>
      <div className="space-cover" aria-hidden="true" />
      <article className="wide-container overview">
        <header>
          <div className="title-mark" aria-hidden="true">
            <BookOpenText size={39} strokeWidth={1.65} />
          </div>
          <h1 className="doc-title">{space.name}</h1>
          {space.description && (
            <p className="text-section text-quiet mt-group leading-[1.7]">
              {space.description}
            </p>
          )}
        </header>
        <div className="bar view-tabs">
          <span aria-current="page">
            <List size={16} /> 页面目录
          </span>
          {!!total &&
            ui.plain("全部页面", () => go("overview", "~all"), {
              icon: Files,
              size: 16,
            })}
          {info.can(spaceGraph) &&
            ui.plain("关系图谱", () => go("graph"), {
              icon: Network,
              size: 16,
            })}
          {ui.plain(
            <span className="search-label">检索知识</span>,
            () => go("ask"),
            {
              "aria-label": "检索知识",
              title: "检索知识",
              icon: Search,
              size: 16,
              className: "plain-action push",
            },
          )}
        </div>
        {!total && (
          <div className="py-[38px] px-zero control-stack gap-section-sm">
            <h2>这里将展示整理好的知识</h2>
            <p className="text-quiet">
              在文档库准备原稿，设置页面类型并刷新后，内容会按类型归入目录。
            </p>
            <div className="row">
              {ui.outline("打开文档库", () => go("library"))}
              {info.can(createMetaSchema) &&
                ui.primary(
                  info.schemas.length ? "查看刷新设置" : "设置页面类型",
                  () => go(info.schemas.length ? "refresh" : "blueprints"),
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
                <PageTypeIcon type={t.key} size={19} />
                <span className="truncate">{t.name}</span>
                <span className="category-count">
                  {t.count}
                  <span className="sr-only"> 篇</span>
                </span>
              </Link>
            ))}
          </div>
        )}
        <div className="overview-pages">
          {!!recent.length && (
            <section aria-label="最近更新">
              <div className="bar section-title">
                <h2>
                  <Clock3 size={17} /> 最近更新
                </h2>
                {ui.secondary(
                  <>
                    全部 {total} 篇 <ChevronRight size={14} />
                  </>,
                  () => go("overview", "~all"),
                )}
              </div>
              <PageLinks info={info} pages={recent} />
            </section>
          )}
          {!!info.directory.frequentEntities.length && (
            <section aria-label="常被引用的页面" className="frequent-pages">
              <div className="bar section-title">
                <h2>
                  <Link2 size={18} /> 常被引用
                </h2>
                <span className="quiet-caption">引用页数</span>
              </div>
              {info.directory.frequentEntities.map((entity) => (
                <Link
                  key={entity.topicId}
                  to={pageLink("WikiPage", entity.pageKey, space.id)}
                  title={
                    entity.title + " · " + entity.referringPages + " 篇页面引用"
                  }
                >
                  <FileText size={16} />
                  <span className="truncate">{entity.title}</span>
                  <small>{entity.referringPages}</small>
                </Link>
              ))}
            </section>
          )}
        </div>
      </article>
    </>
  );
}

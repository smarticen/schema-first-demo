import { useId, useState } from "react";
import { create, equals } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useMutation as useAction } from "@tanstack/react-query";
import { useBlocker, useBeforeUnload } from "react-router";
import { AlertDialog } from "radix-ui";
import {
  Archive,
  Check,
  CircleAlert,
  CornerUpLeft,
  Eye,
  Pencil,
  PanelsTopLeft,
  Plus,
} from "lucide-react";
import {
  previewEvolution,
  retireSchema,
} from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import {
  type MetaSchema,
  MetaSchemaSchema,
  type SchemaChange,
} from "@gen/metaschema/v1/metaschema_pb";
import { Confirmation } from "../components/ConfirmDelete";
import type { WorkspaceProps } from "../app/workspace";
import { historicalDetail, problemText } from "../data/problemText";
import { api } from "../data/api";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import { useOrderPage } from "./OrderPage";
import { pendingMerges } from "../data/mergeDefinitions";
import { choiceTitles } from "../data/questionTitle";
import { MergeDefinitions } from "./MergeDefinitions";
import { RangeReview } from "./RangeReview";
import { BlueprintFields, Published } from "./BlueprintFields";

const actions: Record<string, string> = {
  add: "新增类型",
  lazy: "后续更新时补充",
  migrate: "迁移已有内容",
  rebuild: "重新核验内容",
  unchanged: "与线上一致",
  archive: "归档页面",
  unresolved: "待确认处理方式",
  merge: "合并类型",
  delete: "移除页面",
  obsolete: "移除过期目标",
  restore: "移除过期目标",
};
export function pendingStatus(change: SchemaChange) {
  if (change.blockedBy.length) return "待调整";
  if (change.reviewRequired) return "待复核";
  return "待生效";
}
export function pendingSummary(changes: SchemaChange[]) {
  return ["待调整", "待复核", "待生效"]
    .map((label) => {
      const count = changes.filter((c) => pendingStatus(c) === label).length;
      return count ? count + " 项" + label : "";
    })
    .filter(Boolean)
    .join(" · ");
}
function ChangeIndicator({ change }: { change?: SchemaChange }) {
  if (!change) return null;
  const state = pendingStatus(change);
  if (state === "待生效") return <span className="change-dot" title={state} />;
  return <small className="revision-change">{state}</small>;
}
function ImpactPages({
  title,
  keys,
  pages,
  types,
}: {
  title: string;
  keys: string[];
  pages?: PageListing[];
  types: MetaSchema[];
}) {
  const [query, search] = useState("");
  const names = choiceTitles(
    (pages || []).map((p) => ({ key: p.pageKey, label: p.title })),
    "",
  );
  const folders = new Map(types.map((t) => [t.schemaKey, t.title] as const));
  const label = (key: string) => {
    const folder = folders.get(key.split("/")[0] || "");
    const name =
      names.get(key) || key.split("/").at(-1)?.replace(/\.md$/, "") || key;
    return (folder ? folder + " / " : "") + name;
  };
  const needle = query.trim().toLocaleLowerCase();
  const shown = needle
    ? keys.filter(
        (k) =>
          label(k).toLocaleLowerCase().includes(needle) ||
          k.toLocaleLowerCase().includes(needle),
      )
    : keys;
  const page = useOrderPage(shown, title);
  if (!keys.length) return null;
  return (
    <details className="impact-pages">
      <summary>
        {title} · {keys.length} 页
      </summary>
      {keys.length > 8 && (
        <input
          className="input"
          type="search"
          aria-label={"搜索" + title}
          placeholder="按页面名称筛选"
          value={query}
          onChange={(e) => {
            search(e.target.value);
            page.reveal(0);
          }}
        />
      )}
      {page.controls}
      {!shown.length && <small>未找到匹配的页面</small>}
      <ul>
        {page.entries.map(({ value: key }) => (
          <li key={key} title={key}>
            {label(key)}
          </li>
        ))}
      </ul>
    </details>
  );
}

export function Impact({
  report,
  types,
  pages,
}: {
  pages?: PageListing[];
  report: SchemaChange;
  types: MetaSchema[];
}) {
  return (
    <div className="impact">
      <strong>
        {report.blockedBy.length && report.strategy === "unchanged"
          ? "待调整"
          : actions[report.strategy]}{" "}
        · 直接影响 {report.pageCount} 页
        {report.indirectPageCount
          ? "，间接涉及 " + report.indirectPageCount + " 页"
          : ""}
      </strong>
      {report.affectedTypes.length > 0 && (
        <p>
          关联类型　
          {report.affectedTypes
            .map((v) => types.find((t) => t.id === v)?.title || v)
            .join("、")}
        </p>
      )}
      {report.warnings.map((warning, i) => (
        <p key={i}>{warning}</p>
      ))}
      {report.blockedBy.map((reason, i) => (
        <p role="alert" key={i}>
          <CircleAlert size={14} />
          {historicalDetail(reason)}
        </p>
      ))}
      <ImpactPages
        title="需复核的候选页"
        keys={report.reviewPageKeys || []}
        pages={pages}
        types={types}
      />
      <ImpactPages
        title="退出当前发布的旧页"
        keys={report.exitingPageKeys || []}
        pages={pages}
        types={types}
      />
      {!!report.exitingPageKeys?.length && report.strategy === "merge" && (
        <small>
          原类型下的页面会退出。保留主题，在目标类型重新生成，按当前页面名称列入复核。
        </small>
      )}
      {!report.exitingPageKeys?.length && !report.reviewPageKeys?.length && (
        <ImpactPages
          title={
            report.pageCount > report.impactedPageKeys.length
              ? "直接影响的页面（部分）"
              : "直接影响的页面"
          }
          keys={report.impactedPageKeys}
          pages={pages}
          types={types}
        />
      )}
    </div>
  );
}
function createDraft(spaceId: string) {
  return create(MetaSchemaSchema, {
    spaceId,
    schemaKey: "type_" + crypto.randomUUID().slice(0, 10),
    kind: "entity",
    instancePolicy: "free",
    blocks: [{ key: "summary", title: "概述", rule: "summary" }],
  });
}

export default function Blueprints(workspace: WorkspaceProps) {
  const { info, refresh, notify, go, selected } = workspace;
  const {
    schemas,
    governance: { published, pending },
    id: spaceId,
  } = info;
  // Keep live types in the same order as the Wiki sidebar, including
  // pending renames. New types have no live location until publication.
  const targets = new Map(schemas.map((s) => [s.id, s]));
  const liveIds = new Set(published.map((s) => s.id));
  const items = [
    ...[...published]
      .sort((a, b) => a.title.localeCompare(b.title, "zh-CN"))
      .map((s) => targets.get(s.id) ?? s),
    ...schemas.filter((s) => !liveIds.has(s.id)),
  ];
  const [key, setKey] = useState(selected || items[0]?.id || "");
  const [draft, set] = useState<MetaSchema | null>(null);
  const previewId = useId();
  const [fullPage, showPage] = useState(false);
  const [next, ask] = useState<string | null>(null);
  const [strategy, retire] = useState("");
  const [approval, confirm] = useState("");
  const [target, setTarget] = useState("");
  const saved = schemas.find((s) => s.id === key);
  const live = published.find((s) => s.id === key);
  const current = draft ?? saved;
  const change = pending.find((c) => c.schemaId === key);
  const obsolete = change?.strategy === "obsolete";
  const dirty = !!draft && (!saved || !equals(MetaSchemaSchema, draft, saved));
  const blocker = useBlocker(dirty);
  useBeforeUnload((e) => {
    if (dirty) {
      e.preventDefault();
      e.returnValue = true;
    }
  });
  const [failure, showFailure] = useState<{
    title: string;
    detail: string;
  } | null>(null);
  const diff = useMutation(previewEvolution, {
    onError(e) {
      fail("暂时无法预览影响", e);
    },
  });
  function fail(title: string, error: unknown) {
    clearPreview();
    showFailure({ title, detail: problemText(error, "blueprint") });
  }
  function clearPreview() {
    diff.reset();
    showFailure(null);
    confirm("");
  }
  function reset() {
    clearPreview();
    showPage(false);
    set(null);
    retire("");
    setTarget("");
    ask(null);
  }
  function choose(id: string) {
    reset();
    setKey(id);
    if (!id) set(createDraft(spaceId));
  }
  function select(id: string) {
    if (id && id === key) return;
    if (dirty) ask(id);
    else choose(id);
  }
  const save = useAction({
    mutationFn: api.saveBlueprint,
    onError(e) {
      fail(key ? "未能确认蓝图修改" : "未能确认新页面类型", e);
    },
    onSuccess(updated) {
      const match = diff.data?.strategy === "unchanged";
      const review = diff.data?.reviewRequired && !updated.coverageReview;
      reset();
      setKey(updated.id);
      refresh();
      notify(
        match
          ? "已与线上结构一致，待生效变更已抵消"
          : review
            ? "已保存。请先复核覆盖范围，再刷新空间。"
            : "蓝图已保存，将在下次全局刷新时生效",
      );
    },
  });
  const remove = useMutation(retireSchema, {
    onError(e, request) {
      fail(
        request.strategy === "restore"
          ? obsolete
            ? "未能移除过期目标"
            : "未能撤销停用"
          : request.strategy === "merge"
            ? "未能合并页面类型"
            : "未能停用页面类型",
        e,
      );
    },
    onSuccess(result) {
      reset();
      if (!live) setKey(items.find((t) => t.id !== key)?.id || "");
      refresh();
      if (result.strategy === "obsolete")
        notify("已移除过期目标，线上发布保持不变");
      else if (result.strategy !== "unchanged")
        notify("已保存，请在刷新前核对变更");
      else notify("已撤销变更");
    },
  });
  const busy = save.isPending || remove.isPending || diff.isPending;
  function patch(fields: Partial<MetaSchema>) {
    if (!current) return;
    clearPreview();
    // The receipt belongs to the saved target. Restoring every edited field
    // should return to that target without discarding its existing receipt.
    const updated = {
      ...current,
      ...fields,
      coverageReview: saved?.coverageReview || "",
    };
    if (saved && equals(MetaSchemaSchema, updated, saved)) {
      set(null);
      return;
    }
    set({ ...updated, coverageReview: "" });
  }
  function revert() {
    reset();
    if (!saved) setKey(items[0]?.id || "");
  }
  // A background update can replace the saved target while this editor
  // keeps a private draft, or after previewing an unchanged target.
  const stale = !!draft?.id && draft.version !== saved?.version;
  const expired =
    !!diff.data?.targetVersion && diff.data.targetVersion !== current?.version;
  const report = stale || expired ? undefined : diff.data;
  function preview() {
    if (!current || stale) return;
    clearPreview();
    diff.mutate({
      spaceId,
      proposed: { ...current, coverageReview: "" },
      retirement: strategy,
      targetId: target,
    });
  }
  function apply() {
    if (
      !current ||
      !report ||
      report.blockedBy.length > 0 ||
      (inboundReview && !approved)
    )
      return;
    if (strategy)
      remove.mutate({
        spaceId,
        id: current.id,
        version: current.version,
        strategy,
        targetId: target,
        mergeReview: inboundReview ? approval : "",
      });
    else
      save.mutate({
        ...current,
        title: current.title.trim(),
        coverageReview: approval === report.coverageToken ? approval : "",
      });
  }
  function restore() {
    clearPreview();
    if (change)
      remove.mutate({
        spaceId,
        id: key,
        version: change.targetVersion,
        strategy: "restore",
      });
  }
  const moves = pendingMerges(pending);
  const incoming = published.filter(
    (t) => current?.id && moves.get(t.id) === current.id,
  );
  const retired = !!live && !saved;
  const intent = dirty || !!strategy || !!change?.reviewRequired;
  const approved = !!report?.coverageToken && report.coverageToken === approval;
  const inboundReview =
    (strategy === "merge" || strategy === "restore") && !!report?.coverageToken;
  const issue = failure && (
    <div role="alert" className="blueprint-issue">
      <strong>{failure.title}</strong>
      <p>{failure.detail}</p>
      {dirty && <small>本地草稿仍在。重新加载不会覆盖你的修改。</small>}
      <button
        className="plain-action"
        disabled={busy}
        onClick={() => {
          clearPreview();
          refresh();
        }}
      >
        重新加载已保存的蓝图
      </button>
    </div>
  );
  return (
    <div className="blueprints">
      <aside>
        <h3>页面类型</h3>
        {items.map((t) => (
          <button
            key={t.id}
            className="nav-btn"
            aria-current={t.id === key ? "page" : undefined}
            disabled={busy}
            onClick={() => select(t.id)}
          >
            <PanelsTopLeft size={16} />
            <span className="truncate">{t.title}</span>
            <ChangeIndicator
              change={pending.find((c) => c.schemaId === t.id)}
            />
          </button>
        ))}
        <button
          className="nav-btn secondary"
          onClick={() => select("")}
          disabled={busy}
        >
          <Plus size={16} />
          新增页面类型
        </button>
        {!!pending.length && (
          <button className="nav-btn secondary" onClick={() => go("refresh")}>
            {pendingSummary(pending)} →
          </button>
        )}
      </aside>
      <section className="draft">
        {live && (
          <details className="live-summary" open={retired || undefined}>
            <summary>线上生效 · {live.title}</summary>
            <Published schema={live} pages={info.pages} />
            {saved && change && (
              <button
                className="plain-action"
                disabled={busy || dirty}
                onClick={() =>
                  patch({
                    ...live,
                    id: saved.id,
                    version: saved.version,
                    updatedAt: saved.updatedAt,
                  })
                }
              >
                用线上结构填入草稿
              </button>
            )}
          </details>
        )}
        {dirty && saved && (
          <details className="saved-summary" open={stale || undefined}>
            <summary>已保存目标 · {saved.title}</summary>
            <Published schema={saved} pages={info.pages} source="已保存清单" />
          </details>
        )}
        {change && (
          <details className="queued" open={retired || undefined}>
            <summary>
              {pendingStatus(change)} · {actions[change.strategy]}
            </summary>
            <Impact report={change} types={items} pages={info.pages} />
          </details>
        )}
        {!current && issue}
        {retired && !dirty && (
          <button className="btn btn-outline" onClick={restore} disabled={busy}>
            <CornerUpLeft size={14} />
            撤销退役
          </button>
        )}
        {!current && !retired && (
          <div className="empty-box">
            <h2>从一个页面类型开始</h2>
            <p>描述同类页面的属性和板块，再选择原稿如何归类。</p>
            <button className="btn btn-primary" onClick={() => choose("")}>
              <Plus size={15} />
              新增页面类型
            </button>
          </div>
        )}
        {current && (
          <>
            <div className="draft-bar bar">
              <span className="muted">
                {dirty
                  ? "未保存的本地草稿"
                  : change
                    ? "已保存的蓝图"
                    : "编辑蓝图"}
              </span>
              {!strategy && !obsolete && (
                <button
                  type="button"
                  className="plain-action blueprint-switch"
                  aria-controls={previewId}
                  aria-expanded={fullPage}
                  onClick={() => showPage(!fullPage)}
                >
                  {fullPage ? <Pencil size={15} /> : <Eye size={15} />}
                  {fullPage ? "返回编辑" : "整页预览"}
                </button>
              )}
              {!dirty && saved && !strategy && (
                <button
                  className="plain-action"
                  onClick={() => {
                    clearPreview();
                    showPage(false);
                    retire(obsolete ? "restore" : "archive");
                  }}
                >
                  <Archive size={14} />
                  {obsolete ? "移除过期目标" : "停用此类型"}
                </button>
              )}
            </div>
            {obsolete && (
              <p role="status">
                此类型在上一轮更新时已退役。下面保留了后来保存的目标供核对。移除前请先预览，确认哪些关联需要跟随已生效的处置。
              </p>
            )}
            <fieldset
              disabled={busy || !!strategy || obsolete}
              className="blueprint-form"
            >
              {!fullPage &&
                incoming.map((source) => (
                  <MergeDefinitions
                    key={source.id}
                    {...{ source, current, patch }}
                  />
                ))}
              <BlueprintFields
                key={key}
                previewId={previewId}
                fullPage={fullPage && !obsolete && !strategy}
                edit={() => showPage(false)}
                moves={moves}
                item={current}
                types={schemas}
                published={published}
                workspace={workspace}
                patch={patch}
              />
            </fieldset>
            {strategy && !obsolete && (
              <section className="retire">
                <h3>刷新时如何处理原页面？</h3>
                <select
                  className="input"
                  aria-label="停用方式"
                  value={strategy}
                  onChange={(e) => {
                    clearPreview();
                    retire(e.target.value);
                    setTarget("");
                  }}
                >
                  <option value="archive">归档 · 仍可在归档中查阅</option>
                  {current.kind === "entity" && (
                    <option value="merge">合并到其他主题类型</option>
                  )}
                  <option value="delete">删除页面 · 保留原稿</option>
                </select>
                {strategy === "merge" && (
                  <select
                    className="input"
                    aria-label="目标类型"
                    value={target}
                    onChange={(e) => {
                      clearPreview();
                      setTarget(e.target.value);
                    }}
                  >
                    <option value="">选择目标</option>
                    {schemas
                      .filter((t) => t.id !== key && t.kind === "entity")
                      .map((t) => (
                        <option value={t.id} key={t.id}>
                          {t.title}
                        </option>
                      ))}
                  </select>
                )}
              </section>
            )}
            {report && (
              <Impact report={report} types={items} pages={info.pages} />
            )}
            {report?.reviewRequired &&
              (live || incoming.length > 0) &&
              !report.blockedBy.length && (
                <RangeReview
                  {...{ live, current, published, incoming }}
                  types={schemas}
                  pages={info.pages}
                />
              )}
            {report &&
              (report.reviewRequired || inboundReview) &&
              !!report.coverageToken &&
              !report.blockedBy.length && (
                <label className="check review-coverage">
                  <input
                    type="checkbox"
                    checked={approved}
                    disabled={busy}
                    onChange={(e) =>
                      confirm(e.target.checked ? report.coverageToken : "")
                    }
                  />
                  {inboundReview
                    ? "已核对上述关联改向及随同转移的清单和属性。"
                    : "已核对原有范围与新范围。新增成员仍需原文支撑。"}
                </label>
              )}
            {issue}
            {stale ? (
              <p role="alert">
                {saved
                  ? "其他成员已保存新的蓝图。请先对照上方的已保存目标，保留需要的内容，再还原修改并重新编辑。"
                  : "当前页面类型已停用。请先保留需要的内容，再取消本地草稿。"}
              </p>
            ) : expired ? (
              <p role="status">蓝图已有变化，请重新预览影响。</p>
            ) : null}
            {(intent || !current.id) && (
              <div className="save-bar">
                <button
                  className="btn btn-outline"
                  onClick={revert}
                  disabled={busy}
                >
                  {dirty && saved ? "还原修改" : "取消"}
                </button>
                {!report ? (
                  <button
                    className="btn btn-primary"
                    disabled={
                      busy ||
                      stale ||
                      !current.title.trim() ||
                      (strategy === "merge" && !target)
                    }
                    onClick={preview}
                  >
                    预览影响
                  </button>
                ) : (
                  <button
                    className={
                      "btn " +
                      (strategy === "delete" ? "btn-danger" : "btn-primary")
                    }
                    disabled={
                      busy ||
                      !!report.blockedBy.length ||
                      (inboundReview && !approved)
                    }
                    onClick={apply}
                  >
                    <Check size={15} />
                    {strategy
                      ? "确认" + actions[strategy]
                      : report.reviewRequired
                        ? approved
                          ? "确认范围并保存"
                          : "保存待复核"
                        : key
                          ? "保存更改"
                          : "保存新类型"}
                  </button>
                )}
              </div>
            )}
          </>
        )}
      </section>
      <AlertDialog.Root
        open={next !== null || blocker.state === "blocked"}
        onOpenChange={(v) => {
          if (!v) {
            ask(null);
            blocker.reset?.();
          }
        }}
      >
        <Confirmation
          title="放弃未保存的蓝图修改？"
          name={draft?.title || "未命名类型"}
          action="放弃并离开"
          onConfirm={() => {
            if (blocker.state === "blocked") {
              reset();
              blocker.proceed();
            } else if (next !== null) choose(next);
          }}
        />
      </AlertDialog.Root>
    </div>
  );
}

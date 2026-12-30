import { FactForm } from "./FactForm";
import { Decision } from "./FactDecision";
import { SearchSnippet } from "./SearchSnippet";
import { useState, useRef, useEffect, useEffectEvent } from "react";
import { OriginalLink, editableOriginals, originalFor } from "./OriginalLink";
import type { LibraryItem } from "@gen/wiki/v1/wiki_pb";
import { ReferenceCards } from "./ReferenceCards";
import { callUnaryMethod, useTransport } from "@connectrpc/connect-query";
import { skipToken, useQuery } from "@tanstack/react-query";
import { visibleData } from "../data/queryAccess";
import {
  ImagePlus,
  ArrowUpRight,
  Search,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { Link } from "react-router";
import { pageLink } from "@gen/pages/App";
import { searchKnowledge } from "@gen/retrieval/v1/retrieval-RetrievalService_connectquery";
import type {
  SearchHit,
  SearchKnowledgeResponse,
  SearchKnowledgeRequest,
} from "@gen/retrieval/v1/retrieval_pb";
import type { MetaSchema } from "@gen/metaschema/v1/metaschema_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { Asset, locate, splitRef } from "./Raw";
import { Quality, Facets } from "./Directory";
import { image } from "../data/api";

import { classifyFilters } from "../data/conditionFilters";
export { classifyFilters };
type Request = Partial<Omit<SearchKnowledgeRequest, "$typeName" | "$unknown">>;
function newSearch(input: Request) {
  return { id: crypto.randomUUID(), input };
}

function Details({
  original,
  hit,
  data,
  props,
  schema,
}: {
  original?: LibraryItem;
  hit: SearchHit;
  data: SearchKnowledgeResponse;
  props: WorkspaceProps;
  schema?: MetaSchema;
}) {
  const { info, open, notify } = props;
  const raw = !hit.pageKey;
  const source = data.resolvedSources[hit.sourceId + "@" + hit.version];
  const display = (key: string) =>
    info.pages.find((p) => p.pageKey === key)?.title || key;
  const evidence = (docs: string[]) => open({ kind: "来源", docs });
  return (
    <article className="result-item">
      <div className="result-status">
        <span className="muted">{raw ? "原始资料" : "知识页"}</span>
        {hit.stepNo > 0 && <span>步骤 {hit.stepNo}</span>}
        {!raw && <Quality status={hit.quality} />}
        {hit.fresh && raw && <span>尚未编入知识页</span>}
        {hit.coverage === "unknown" && <span>适用范围未明</span>}
        {hit.coverage === "partial" && <span>仅部分适用</span>}
        <OriginalLink doc={original} spaceId={info.id} />
      </div>
      <h3>
        {raw ? (
          <button onClick={() => evidence(hit.citationIds)}>
            {source?.title || hit.title}
          </button>
        ) : (
          <Link to={pageLink("WikiPage", hit.pageKey, info.id)}>
            {hit.title}
            <ArrowUpRight size={16} />
          </Link>
        )}
      </h3>
      <div className="scopes">
        {hit.subject && <span>{display(hit.subject)}</span>}
        {Object.entries(hit.conditions)
          .filter(([, v]) => !!v)
          .map(([k, v]) => (
            <span key={k}>
              {schema?.properties.find((f) => f.key === k)?.label || k} {v}
            </span>
          ))}
      </div>
      {hit.stepNo > 1 && (
        <p className="muted">请打开知识页，先核对前面的步骤和适用条件。</p>
      )}
      <SearchSnippet text={hit.snippet} />
      {hit.assetIds.map((item) => (
        <Asset
          key={item}
          {...{ item, info, notify }}
          compact
          asset={data.resolvedAssets[splitRef(item).key]}
        />
      ))}
      <div className="result-citations">
        {hit.citationIds.map((ref) => {
          const { key, anchor } = splitRef(ref);
          return (
            <button key={ref} onClick={() => evidence([ref])}>
              {data.resolvedSources[key]?.title} ·{" "}
              {locate((ref === hit.citationIds[0] && hit.locator) || anchor)}
            </button>
          );
        })}
      </div>
      {!!hit.linkedPages.length && (
        <details>
          <summary>相关页面</summary>
          {hit.linkedPages.map((key) => (
            <Link
              key={key}
              className="tree-link"
              to={pageLink("WikiPage", key, info.id)}
            >
              {display(key)}
            </Link>
          ))}
        </details>
      )}
    </article>
  );
}
function Results({
  tab,
  select,
  data,
  props,
  schema,
}: {
  tab: string;
  select: (name: string) => void;
  data: SearchKnowledgeResponse;
  props: WorkspaceProps;
  schema?: MetaSchema;
}) {
  const { wikiHits: wiki, rawHits: raw, retrievalMode: mode } = data;
  const rows =
    tab === "知识页" ? wiki : tab === "原始资料" ? raw : [...wiki, ...raw];
  const tabs: Record<string, number> = {
    全部: wiki.length + raw.length,
    知识页: wiki.length,
    原始资料: raw.length,
  };
  const groups = new Map<string, SearchHit[]>();
  for (const hit of rows) {
    const key = hit.pageId || hit.sourceId + "@" + hit.version;
    const current = groups.get(key);
    if (current) current.push(hit);
    else groups.set(key, [hit]);
  }
  // Place a single shortcut next to the visible hit for this exact
  // revision. Expanding other hits must not duplicate the same action.
  const originals = editableOriginals(props.info);
  const links = new Map<SearchHit, LibraryItem>();
  for (const hits of groups.values()) {
    const primary = hits[0]!;
    const doc = originalFor(
      originals,
      primary.citationIds,
      data.resolvedSources,
    );
    if (doc) {
      links.set(primary, doc);
      originals.delete(doc.id + "@" + doc.version);
    }
  }
  const index = mode.includes("multimodal-rrf")
    ? "图文向量融合"
    : mode.includes("image-similarity")
      ? "图像相似度与全文"
      : "全文匹配";
  return (
    <>
      {data.decision && (
        <Decision
          info={props.info}
          open={props.open}
          decision={data.decision}
        />
      )}
      {data.decision?.status === "certain" && (
        <ReferenceCards data={data} open={props.open} />
      )}
      {data.decision && !wiki.length && !raw.length ? null : (
        <>
          {data.decision && <h2 className="references-title">相关文档</h2>}
          <div className="sr-only" role="status">
            {tab}匹配 {rows.length} 个片段，来自 {groups.size} 个条目
          </div>
          <div className="view-tabs bar">
            {Object.entries(tabs).map(([name, count]) => (
              <button
                className="plain-action"
                key={name}
                aria-pressed={tab === name}
                onClick={() => select(name)}
              >
                {name} {count}
              </button>
            ))}
            <span className="push muted">{index}</span>
          </div>
          {(mode.includes("encoder-offline") ||
            mode.includes("encoder-mismatch")) && (
            <p className="notice">
              图文模型暂不可用，结果仅来自全文或图片相似度匹配。
            </p>
          )}
          {mode.includes("pg-offline") && (
            <p className="notice">
              检索服务暂不可用，本次使用空间内的本地索引。
            </p>
          )}
          {(mode.includes("pg-stale") || mode.includes("pg-model-changed")) && (
            <p className="notice">
              检索服务仍在同步，本次使用已更新的本地索引。
            </p>
          )}
          {mode.includes("partial") && (
            <p className="notice">部分素材仍缺少向量，结果可能不完整。</p>
          )}
          {!data.decision && !!rows.length && (
            <p className="notice">
              以下是原文和知识页中的匹配片段。请结合出处和适用范围阅读。
            </p>
          )}
          {!rows.length && (
            <div className="empty-box">
              没有匹配结果，请更换关键词或筛选条件。
            </div>
          )}
          {Array.from(groups, ([key, hits]) => (
            <section key={key} className="hit-group">
              <Details
                original={links.get(hits[0]!)}
                {...{ hit: hits[0]!, data, props, schema }}
              />
              {hits.length > 1 && (
                <details>
                  <summary>
                    同一{hits[0]?.pageKey ? "页面" : "原稿"}的其他命中 ·{" "}
                    {hits.length - 1}
                  </summary>
                  {hits.slice(1).map((hit) => (
                    <Details
                      key={hit.entryId}
                      {...{ hit, data, props, schema }}
                    />
                  ))}
                </details>
              )}
            </section>
          ))}
        </>
      )}
    </>
  );
}
export function Ask(props: WorkspaceProps) {
  const { info, selected, groups, notify } = props;
  const first = selected.startsWith("q-") ? selected.slice(2) : "";
  const [text, change] = useState(first);
  const [guided, guide] = useState(false);
  const questionButton = useRef<HTMLButtonElement>(null);
  const pendingPhoto = useRef(0);
  const [attaching, setAttaching] = useState(false);
  const hasQuestions = info.governance.published.some(
    (t) => t.questions.length > 0,
  );
  const asking = guided && hasQuestions;
  const [type, choose] = useState("");
  const [sourceId, source] = useState("");
  const [fields, set] = useState<Record<string, string>>({});
  const [photo, picture] = useState("");
  const [tab, select] = useState("全部");
  const [submitted, submit] = useState(() =>
    first ? newSearch({ spaceId: info.id, query: first, topK: 30 }) : undefined,
  );
  // New attachments and fact questions always require an explicit search.
  // Once submitted, a document search follows the visible controls.
  const [live, follow] = useState(!!first);
  const [composing, compose] = useState(false);
  const [delay, wait] = useState(0);
  const schema = info.governance.published.find((t) => t.id === type);
  const transport = useTransport();
  // Give each submission its own lifetime. In A → B → A, a late A must not
  // refill the new visit. The query key also never contains an uploaded image.
  const result = useQuery({
    queryKey: ["knowledge-search", info.id, submitted?.id],
    queryFn: submitted
      ? ({ signal }) =>
          callUnaryMethod(transport, searchKnowledge, submitted.input, {
            signal,
          })
      : skipToken,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: "always",
    refetchOnReconnect: "always",
  });
  const { isFetching, error } = result;
  const data = visibleData(
    result,
    !!submitted && result.fetchStatus === "idle",
  );
  const invalid = Object.values(fields).some((v) => v && !v.trim());
  const ready = !!text.trim() || !!photo;
  const updating =
    !submitted &&
    live &&
    !asking &&
    ready &&
    !invalid &&
    !attaching &&
    !composing;
  function invalidate(ms = 0) {
    submit(undefined);
    wait(ms);
  }
  function run(fact?: SearchKnowledgeRequest["fact"]) {
    if (attaching || isFetching || composing) return;
    if (invalid) {
      notify("请填写完整的筛选值或清空输入框");
      return;
    }
    if (!fact && !ready) {
      notify("请输入关键词或选择截图");
      return;
    }
    follow(!fact);
    submit(
      newSearch({
        spaceId: info.id,
        query: text.trim(),
        topK: 30,
        nodeType: type,
        sourceId,
        imageData: photo,
        ...classifyFilters(schema, fields),
        fact,
      }),
    );
  }
  const update = useEffectEvent(() => {
    if (updating) run();
  });
  useEffect(() => {
    if (!updating) return;
    const timer = setTimeout(update, delay);
    return () => clearTimeout(timer);
  }, [updating, delay, text, type, sourceId, fields, photo]);
  async function attach(file?: File) {
    if (!file) return;
    if (
      !/^image\/(gif|png|jpe?g|webp)$/i.test(file.type) ||
      file.size > 8 * 1024 * 1024
    ) {
      notify("请选择 8 MB 以内的 PNG、JPEG、WebP 或 GIF");
      return;
    }
    const attempt = ++pendingPhoto.current;
    setAttaching(true);
    follow(false);
    submit(undefined);
    try {
      const payload = await image(file);
      if (attempt === pendingPhoto.current) picture(payload);
    } catch (e) {
      if (attempt === pendingPhoto.current) notify(message(e));
    } finally {
      if (attempt === pendingPhoto.current) setAttaching(false);
    }
  }
  return (
    <article
      className="wide-container search-page"
      onCompositionStartCapture={() => compose(true)}
      onCompositionEndCapture={() => compose(false)}
    >
      <h1 className="doc-title">知识检索</h1>
      {hasQuestions && (
        <div className="view-tabs bar fact-tabs">
          {["搜索资料", "按问题查询"].map((name, i) => (
            <button
              type="button"
              key={name}
              aria-pressed={guided === (i === 1)}
              className="plain-action"
              onClick={() => {
                if (guided === (i === 1)) return;
                guide(i === 1);
                select("全部");
                follow(false);
                submit(undefined);
              }}
            >
              {name}
            </button>
          ))}
        </div>
      )}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (composing) return;
          if (asking) questionButton.current?.click();
          else run();
        }}
        onPaste={(e) => {
          const file = e.clipboardData.files.item(0);
          if (file) {
            e.preventDefault();
            void attach(file);
          }
        }}
      >
        <div className="search-field">
          <Search size={19} />
          <input
            type="search"
            autoFocus
            value={text}
            maxLength={512}
            aria-label="检索词"
            placeholder={
              asking
                ? "可加关键词、错误码或截图查找相关步骤"
                : "输入关键词、错误码，或粘贴截图"
            }
            onChange={(e) => {
              change(e.target.value);
              invalidate(320);
            }}
          />
          <label className="icon-btn file-chooser" title="添加截图">
            <ImagePlus size={18} />
            <input
              type="file"
              aria-label="添加截图"
              accept="image/png,image/jpeg,image/gif,image/webp"
              onChange={(e) => {
                void attach(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
          </label>
          {!asking && (
            <button
              className="btn btn-primary"
              disabled={isFetching || attaching}
            >
              搜索
            </button>
          )}
        </div>
        {attaching && <p role="status">正在读取截图…</p>}
        {photo && (
          <div className="row attachment">
            <img src={photo} alt="用于检索的截图" />
            <button
              type="button"
              aria-label="移除图片"
              className="icon-btn"
              onClick={() => {
                ++pendingPhoto.current;
                setAttaching(false);
                picture("");
                invalidate();
              }}
            >
              <X size={15} />
            </button>
          </div>
        )}
      </form>
      <div className="facets search-facets">
        <SlidersHorizontal size={16} />
        <label className="control">
          页面类型
          <select
            className="input"
            value={type}
            onChange={(e) => {
              choose(e.target.value);
              set({});
              invalidate();
            }}
          >
            <option value="">所有类型</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
          </select>
        </label>
        {info.sources.length > 0 && (
          <label className="control">
            来源
            <select
              className="input"
              value={sourceId}
              onChange={(e) => {
                source(e.target.value);
                invalidate();
              }}
            >
              <option value="">所有来源</option>
              {info.sources.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
        )}
        {schema && (
          <Facets
            key={type}
            {...{ info, schema }}
            value={fields}
            onChange={(v) => {
              set(v);
              invalidate(320);
            }}
          />
        )}
        {(type || sourceId) && (
          <button
            type="button"
            className="plain-action clear-search-filters"
            onClick={() => {
              choose("");
              source("");
              set({});
              invalidate();
            }}
          >
            <X size={13} aria-hidden="true" />
            清除筛选
          </button>
        )}
      </div>
      {asking &&
        (schema?.questions.length === 0 || (type && !schema) ? (
          <p className="notice">
            这个类型还没有已发布的问题。
            <button
              type="button"
              className="plain-action"
              onClick={() => {
                choose("");
                set({});
                submit(undefined);
              }}
            >
              查看全部类型
            </button>
          </p>
        ) : (
          <>
            <p className="search-guidance">
              按原件核对下列问题。关键词和截图用于查找相关内容，来源和属性筛选会限制本次可采用的依据。
            </p>
            <FactForm
              info={info}
              schemaId={type}
              reset={() => submit(undefined)}
              choose={(fact) => run(fact)}
              submitButton={questionButton}
              busy={attaching || isFetching}
            />
          </>
        ))}
      {submitted && error && <p role="alert">{message(error)}</p>}
      {invalid && !composing && (
        <p className="notice">请填写完整的筛选值或清空输入框</p>
      )}
      {(updating || isFetching) && <p role="status">正在检索知识页和原文…</p>}
      {submitted && result.fetchStatus === "paused" && (
        <p role="status">联网后将重新检索</p>
      )}
      {data && <Results {...{ data, props, schema, tab, select }} />}
      {!submitted &&
        !asking &&
        !updating &&
        !invalid &&
        !attaching &&
        !composing && (
          <p className="search-instructions">
            同时查找当前空间的知识页、原文片段和图片。选择页面类型后，可按该类型的属性和适用条件缩小范围。
          </p>
        )}
    </article>
  );
}

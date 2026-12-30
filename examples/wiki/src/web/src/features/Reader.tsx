import { useMemo, useState } from "react";
import { Link } from "react-router";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  ChevronRight,
  CircleAlert,
  FileText,
  ListChecks,
  Quote,
} from "lucide-react";
import { Popover } from "radix-ui";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import "../styles/liveTable.css";
import { pageLink } from "@gen/pages/App";
import {
  browseDirectory,
  reviewEntry,
} from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type {
  KnowledgeEntry,
  WikiPage,
  LibraryItem,
} from "@gen/wiki/v1/wiki_pb";
import type { MetaSchema } from "@gen/metaschema/v1/metaschema_pb";
import { message, type WorkspaceProps } from "../app/workspace";
import { stamp } from "../data/api";
import { Asset } from "./Raw";
import {
  markdownHeadings,
  ReaderSections,
  SectionHeading,
} from "./ReaderSections";
import { OriginalLink, editableOriginals, originalFor } from "./OriginalLink";
import { usePageTitles } from "../data/pageTitles";
import { ownerCaption } from "../data/orderDraft";
import { mediaEvidence } from "../data/mediaEvidence";
import { Decision } from "./FactDecision";
import { isSourceBlock } from "../data/facts";
import { attributeValues } from "../data/attributeValues";
import { scopeText } from "../data/scopeText";
import { AttributeDisplay, Quality } from "./Directory";

type Reading = WorkspaceProps & { page: WikiPage };
type Resolved = Reading & { titles: ReturnType<typeof usePageTitles> };
import { trustedIllustration as illustrations } from "../data/liveIllustration";
export function RichText({
  text,
  spaceId,
  entryId = "",
}: {
  text: string;
  spaceId: string;
  entryId?: string;
}) {
  const headings = useMemo(() => markdownHeadings(entryId), [entryId]);
  // Resolve internal links in this space. Only the seeded illustrations are
  // static. Embedded evidence is rendered separately through the media API.
  const body = text.replace(
    /\[\[wiki:([^|\]\n]+)\|([^\]\n]+)\]\]/g,
    (_, key: string, label: string) =>
      "[" +
      label.replace(/[[\\]/g, "\\$&") +
      "]( #page-" +
      encodeURIComponent(key) +
      " )",
  );
  return (
    <Markdown
      remarkPlugins={[remarkGfm]}
      components={{
        ...headings,
        p: ({ node, children }) => {
          const child =
            node?.children.length === 1 ? node.children[0] : undefined;
          const photo =
            child?.type === "element" && child.tagName === "img"
              ? child.properties
              : undefined;
          const caption =
            typeof photo?.src === "string" &&
            illustrations.test(photo.src) &&
            typeof photo.alt === "string"
              ? photo.alt
              : "";
          return (
            <p>
              {children}
              {caption && (
                <span className="illustration-label" aria-hidden="true">
                  {caption}
                </span>
              )}
            </p>
          );
        },
        img: ({ src, alt }) =>
          typeof src === "string" && illustrations.test(src) ? (
            <img className="illustration" src={src} alt={alt || ""} />
          ) : (
            <>{alt}</>
          ),
        a: ({ href, children }) => {
          if (href?.startsWith("#page-")) {
            try {
              return (
                <Link
                  className="internal-link"
                  to={pageLink(
                    "WikiPage",
                    decodeURIComponent(href.slice(6)),
                    spaceId,
                  )}
                >
                  {children}
                </Link>
              );
            } catch {
              return <>{children}</>;
            }
          }
          return href && /^(?:https?:|mailto:)/i.test(href) ? (
            <a href={href} target="_blank" rel="noreferrer">
              {children}
            </a>
          ) : (
            <>{children}</>
          );
        },
        table: ({ children }) => (
          <div className="sheet rich-table">
            <table>{children}</table>
          </div>
        ),
      }}
    >
      {body}
    </Markdown>
  );
}

function Review({
  entry,
  page,
  info,
  refresh,
  notify,
}: Reading & { entry: KnowledgeEntry }) {
  const [show, set] = useState(false);
  const review = useMutation(reviewEntry, {
    onSuccess() {
      set(false);
      notify("反馈已保存");
      refresh();
    },
    onError: (e) => notify(message(e)),
  });
  return (
    <Popover.Root open={show} onOpenChange={set}>
      <Popover.Trigger
        className="icon-btn review"
        title="反馈原文问题"
        aria-label="反馈原文问题"
      >
        <ListChecks size={15} />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          className="popup review-form"
          sideOffset={6}
          collisionPadding={12}
        >
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              review.mutate({
                spaceId: info.id,
                pageKey: page.pageKey,
                pageVersion: page.version,
                entryId: entry.id,
                decision: String(form.get("decision")),
                reason: String(form.get("reason")),
              });
            }}
          >
            <strong>反馈原文问题</strong>
            <select
              className="input"
              name="decision"
              aria-label="反馈类型"
              defaultValue=""
              required
            >
              <option value="" disabled>
                选择反馈
              </option>
              <option value="questioned">标记疑问</option>
              <option value="clear">清除疑问</option>
            </select>
            <textarea
              className="input"
              name="reason"
              aria-label="疑问或处理说明"
              placeholder="写下需核对的地方或处理结果"
              required
              maxLength={1000}
            />
            <button className="btn btn-primary" disabled={review.isPending}>
              提交反馈
            </button>
          </form>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
function relationTitle({ titles }: Resolved, key: string) {
  return ownerCaption(titles.get(key), titles.values());
}
function PageProperties({
  schema,
  props,
  original,
}: {
  original?: LibraryItem;
  schema?: MetaSchema;
  props: Resolved;
}) {
  const { page, open, space } = props;
  return (
    <div className="page-metadata" role="group" aria-label="页面属性">
      {schema && (
        <button onClick={() => props.go("overview", schema.schemaKey)}>
          {schema.title}
        </button>
      )}
      <OriginalLink doc={original} spaceId={space.id} />
      {schema?.properties.map((f) => {
        const value = page.attributes[f.key];
        if (!value) return null;
        const proof = page.attributeFacts
          .filter((a) => a.key === f.key)
          .flatMap((a) => a.evidence);
        return (
          <span key={f.key}>
            {f.label}　
            {f.valueType === "relation" ? (
              attributeValues(value).map((key) =>
                props.titles.get(key)?.schemaId === f.targetType ? (
                  <Link
                    key={key}
                    className="internal-link"
                    to={pageLink("WikiPage", key, space.id)}
                  >
                    {relationTitle(props, key)}
                  </Link>
                ) : (
                  <span key={key}>对象待核对</span>
                ),
              )
            ) : (
              <AttributeDisplay raw={value} info={props.info} />
            )}
            {!!proof.length && (
              <button
                title="核对属性出处"
                aria-label={f.label + "的来源"}
                onClick={() => open({ kind: "来源", docs: proof })}
              >
                <Quote size={12} />
              </button>
            )}
          </span>
        );
      })}
      <span>更新于 {stamp(page.updatedAt)}</span>
    </div>
  );
}

export function Statement({
  entry,
  schema,
  props,
  citations,
  original,
  preview,
}: {
  preview?: { rule: string; index: number };
  original?: LibraryItem;
  entry: KnowledgeEntry;
  schema?: MetaSchema;
  props: Resolved;
  citations: Map<string, number>;
}) {
  const { info, open, notify, page } = props;
  const fields =
    schema?.properties.filter(
      (p) => p.applicability && p.valueType !== "relation",
    ) || [];
  const mode = preview?.rule ?? entry.rule;
  const step = preview
    ? mode === "procedure"
      ? preview.index + 1
      : 0
    : entry.stepNo;
  const supported =
    !preview &&
    info.can(reviewEntry) &&
    !page.archived &&
    page.quality === "current" &&
    entry.quality !== "conflict";
  const scope = entry.scopes
    .map((row) =>
      [
        row.subject && relationTitle(props, row.subject),
        ...fields.map((p) => p.label + " " + scopeText(p, row)),
      ]
        .filter(Boolean)
        .join(" · "),
    )
    .filter(Boolean);
  const rules = Array.from(
    new Set(entry.scopes.flatMap((row) => row.contextEvidence)),
  );
  return (
    <section className="statement" id={"statement-" + entry.id}>
      {step > 0 ? (
        <span className="step">{step}.</span>
      ) : mode === "items" ? (
        <span className="step">•</span>
      ) : null}
      <div className="statement-content">
        {scope.length > 0 && (
          <div className="scopes">
            {scope.map((text, i) => (
              <span key={i}>{text}</span>
            ))}
          </div>
        )}
        {rules.length > 0 && (
          <button
            className="plain-action muted"
            onClick={() => open({ kind: "来源", docs: rules })}
          >
            <Quote size={12} />
            适用条件的依据
          </button>
        )}
        <div className="prose">
          {isSourceBlock(entry.text) ? (
            <button
              className="plain-action muted"
              onClick={() => open({ kind: "来源", docs: entry.evidence })}
            >
              <FileText size={15} /> 查看结构化声明原文
            </button>
          ) : (
            <RichText text={entry.text} spaceId={info.id} entryId={entry.id} />
          )}
          <sup className="refs">
            {entry.evidence.map((ref) => (
              <button
                key={ref}
                onClick={() => open({ kind: "来源", docs: [ref] })}
                aria-label={"打开引用 " + citations.get(ref)}
              >
                [{citations.get(ref)}]
              </button>
            ))}
          </sup>
          <OriginalLink doc={original} spaceId={info.id} />
          {supported && <Review {...props} entry={entry} />}
        </div>
        {entry.facts.map((decision, i) => (
          <Decision key={i} {...{ decision, info, open }} />
        ))}
        {entry.mediaRefs.map((item) => {
          const evidence = mediaEvidence(item, entry.evidence);
          return evidence ? (
            <Asset
              key={item}
              {...{ item, info, notify }}
              onSource={() => open({ kind: "来源", docs: [evidence] })}
            />
          ) : null;
        })}
        {(entry.quality !== "quoted" || entry.reviewNote) && (
          <div className="bar statement-note">
            <Quality status={entry.quality} />
            <span>{entry.reviewNote}</span>
          </div>
        )}
        {(entry.support.length > 1 ||
          entry.support.some((g) => g.required.length > 1)) && (
          <details className="proofs">
            <summary>{entry.support.length} 组原文依据</summary>
            {entry.support.map((g, i) => (
              <button
                className="plain-action"
                key={i}
                onClick={() => open({ kind: "来源", docs: g.required })}
              >
                第 {i + 1} 组 · 需同时满足 {g.required.length} 处引用
              </button>
            ))}
          </details>
        )}
      </div>
    </section>
  );
}
function Referencing({
  spaceId,
  target,
  outgoing = false,
}: {
  spaceId: string;
  target: string;
  outgoing?: boolean;
}) {
  const { data, error } = useQuery(
    browseDirectory,
    {
      spaceId,
      groupLinks: true,
      linkedTo: outgoing ? "" : target,
      linkedFrom: outgoing ? target : "",
    },
    { gcTime: 0, retry: false, refetchInterval: 30_000 },
  );
  if (error || !data?.total) return null;
  const link = (outgoing ? "from:" : "") + target;
  return (
    <section aria-label={outgoing ? "相关页面" : "反向引用"}>
      <h2>{outgoing ? "相关页面" : "反向引用"}</h2>
      {data.groups.map((group) => (
        <div className="incoming" key={group.schemaId}>
          <h3>
            {group.title} <small>{group.count}</small>
          </h3>
          {group.recent.map((p) => (
            <Link
              key={p.id}
              className="tree-link"
              to={pageLink("WikiPage", p.pageKey, spaceId)}
            >
              <FileText size={15} />
              {ownerCaption(p, group.recent)}
            </Link>
          ))}
          <Link
            className="plain-action secondary"
            to={pageLink("overview", group.schemaKey + "|" + link, spaceId)}
          >
            查看全部 <ChevronRight size={14} />
          </Link>
        </div>
      ))}
    </section>
  );
}
export function Reader(input: Reading) {
  const { page, info, open } = input;
  const schema = info.governance.published.find((s) => s.id === page.schemaId);
  const keys = [
    ...(schema?.properties ?? []).flatMap((field) =>
      field.valueType === "relation"
        ? attributeValues(page.attributes[field.key])
        : [],
    ),
    ...page.entries.flatMap((entry) => entry.scopes.map((row) => row.subject)),
  ];
  const titles = usePageTitles(info.id, keys);
  const props = { ...input, titles };
  const citations = new Map(
    Array.from(new Set(page.sourceRefs)).map((v, i) => [v, i + 1]),
  );
  const originals = editableOriginals(info);
  const original = !page.archived
    ? originalFor(originals, page.sourceRefs)
    : undefined;
  // A page assembled from several documents links each editable original
  // next to its first unambiguous quotation, never once per paragraph.
  const statementLinks = new Map<string, LibraryItem>();
  if (!page.archived && !original && originals.size) {
    for (const entry of page.entries) {
      const doc = originalFor(originals, entry.evidence);
      if (doc) {
        statementLinks.set(entry.id, doc);
        originals.delete(doc.id + "@" + doc.version);
      }
    }
  }
  const issues = info.governance.issues.filter(
    (issue) => issue.pageKey === page.pageKey,
  );
  return (
    <article className="reading">
      <h1 className="doc-title">{page.title}</h1>
      <PageProperties {...{ schema, props, original }} />
      {page.quality === "current" &&
        page.entries.some((e) => e.quality === "quoted") && (
          <p className="muted text-sm">
            原文摘录保留了出处和适用条件。确定答案会单独标注。
          </p>
        )}
      {page.archived && <div className="notice">此页已归档，不参与检索。</div>}
      {page.quality === "pending" && (
        <div className="notice">来源已更新，下次刷新前请先核对原文。</div>
      )}
      {page.quality === "conflict" && (
        <div className="notice">
          <CircleAlert size={17} />
          来源存在冲突，暂不作为确定结论。
        </div>
      )}
      {issues.map((issue, i) => (
        <div key={i} className="notice">
          {issue.detail}
          {!!issue.evidence.length && (
            <button
              className="text-link"
              onClick={() => open({ kind: "来源", docs: issue.evidence })}
            >
              查看依据
            </button>
          )}
        </div>
      ))}
      <ReaderSections page={page} notify={input.notify}>
        {page.entries.map((entry, i) => (
          <div key={entry.id}>
            {entry.sectionTitle &&
              page.entries[i - 1]?.blockKey !== entry.blockKey && (
                <SectionHeading entryId={entry.id}>
                  {entry.sectionTitle}
                </SectionHeading>
              )}
            <Statement
              original={statementLinks.get(entry.id)}
              {...{ entry, schema, props, citations }}
            />
          </div>
        ))}
        {!page.entries.length && (
          <div className="prose">
            <RichText text={page.markdownBody} spaceId={info.id} />
          </div>
        )}
      </ReaderSections>
      {!page.archived && (
        <footer className="backlinks">
          <Referencing spaceId={info.id} target={page.pageKey} outgoing />
          <Referencing spaceId={info.id} target={page.pageKey} />
        </footer>
      )}
    </article>
  );
}

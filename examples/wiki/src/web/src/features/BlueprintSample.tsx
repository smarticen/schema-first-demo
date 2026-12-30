import { lazy, Suspense, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { readPublishedPage } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { KnowledgeEntry } from "@gen/wiki/v1/wiki_pb";
import type {
  ContentBlockDef,
  MetaSchema,
} from "@gen/metaschema/v1/metaschema_pb";
import type { WorkspaceProps } from "../app/workspace";
import { readPage } from "../data/api";
import { usePageTitles } from "../data/pageTitles";
import { activeRead, visibleData, workspaceKey } from "../data/queryAccess";

const Statement = lazy(async () => ({
  default: (await import("./Reader")).Statement,
}));

// A directory row suggests a page, but does not grant access to its content.
// The sample never enters the draft or the evolution request.
export function useBlueprintSample(
  workspace: WorkspaceProps,
  draft: MetaSchema,
  fullPage: boolean,
) {
  const { info, user } = workspace;
  const schema = info.governance.published.find((s) => s.id === draft.id);
  const choices =
    schema && info.can(readPublishedPage)
      ? info.pages.filter((p) => !p.archived && p.schemaId === schema.id)
      : [];
  const [selected, select] = useState<string>();
  const source =
    selected === undefined
      ? choices[0]
      : choices.find((p) => p.pageKey === selected);
  const [visit] = useState(() => workspaceKey(user.email, info.id));
  const result = useQuery({
    ...activeRead,
    queryKey: [...visit, "blueprint-sample", draft.id, source?.pageKey],
    enabled: !!source,
    queryFn: ({ signal }) => readPage(info.id, source!.pageKey, signal),
  });
  const read = visibleData(result, !!source);
  const page =
    read &&
    !read.archived &&
    read.spaceId === info.id &&
    read.pageKey === source?.pageKey &&
    read.schemaId === schema?.id
      ? read
      : undefined;

  const entries = new Map<string, KnowledgeEntry[]>();
  const subjects: string[] = [];
  for (const entry of page?.entries ?? []) {
    const list = entries.get(entry.blockKey) ?? [];
    list.push(entry);
    entries.set(entry.blockKey, list);
    for (const row of entry.scopes) if (row.subject) subjects.push(row.subject);
  }
  const titles = usePageTitles(info.id, subjects);
  const citations = new Map(
    [...new Set(page?.sourceRefs)].map((ref, i) => [ref, i + 1]),
  );

  function content(block: ContentBlockDef) {
    if (!page) return null;
    const rows = entries.get(block.key);
    if (!rows?.length)
      return <p className="sample-empty">参考页中暂无此板块的内容</p>;
    // Link by the stable block key even when the draft title or order changes.
    // Only presentation follows the draft. Evidence and scope stay published.
    const visible = fullPage ? rows : rows.slice(0, 3);
    return (
      <div className="sample-content">
        <Suspense fallback={<small role="status">正在排版…</small>}>
          {visible.map((entry, index) => (
            <Statement
              key={entry.id}
              entry={entry}
              schema={schema}
              props={{ ...workspace, page, titles }}
              citations={citations}
              preview={{ rule: block.rule, index }}
            />
          ))}
        </Suspense>
        {visible.length < rows.length && (
          <small className="muted">
            另有 {rows.length - visible.length} 条，整页预览可见
          </small>
        )}
      </div>
    );
  }
  const picker = choices.length > 0 && (
    <div className="sample-picker">
      <label>
        参考页
        <select
          aria-label="预览参考页"
          value={source?.pageKey ?? ""}
          onChange={(e) => select(e.target.value)}
        >
          <option value="">仅看结构</option>
          {choices.map((p) => (
            <option key={p.pageKey} value={p.pageKey}>
              {p.title}
            </option>
          ))}
        </select>
      </label>
      {source &&
        (page ? (
          <span>仅预览，原页不变</span>
        ) : (
          <span role="status">
            {result.isPending ? "正在读取…" : "暂时无法读取，已隐藏参考内容"}
          </span>
        ))}
    </div>
  );
  return { picker, content };
}

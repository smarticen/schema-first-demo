import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { pipeTables } from "../data/pipeTable";
import { illustration } from "../data/liveIllustration";
import { isSourceBlock } from "../data/facts";
import { formatSummary, wikiLabels } from "../data/summary";

export function SearchSnippet({ text }: { text: string }) {
  if (isSourceBlock(text))
    return (
      <p className="snippet">原文包含结构化声明，可按问题查询完整依据。</p>
    );
  if (!text.trimStart().startsWith("|")) {
    const photo = illustration(text);
    if (photo?.src)
      return (
        <figure className="snippet-photo">
          <img loading="lazy" src={photo.src} alt={photo.alt} />
          {photo.alt && <figcaption>{photo.alt}</figcaption>}
        </figure>
      );
    const summary = photo?.alt ?? formatSummary(text);
    // Give prose its inline formatting, but keep all navigation on the
    // verified citation. Never infer links or load arbitrary images.
    if (!photo && !summary.includes("|") && /[*_~`]/.test(summary))
      return (
        <div className="snippet">
          <Markdown
            remarkPlugins={[remarkGfm]}
            allowedElements={[
              "p",
              "em",
              "strong",
              "del",
              "code",
              "pre",
              "br",
              "ol",
              "ul",
              "li",
              "blockquote",
            ]}
            unwrapDisallowed
          >
            {summary}
          </Markdown>
        </div>
      );
    return (
      <p className="snippet">
        {photo && !summary ? "图片 · 打开引用查看出处" : summary}
      </p>
    );
  }
  // Only complete tables are safe to render. In a search window the
  // snippet length already bounds the cells, independently of editor limits.
  const label = wikiLabels(text);
  const lines = label
    .trim()
    .split(/\r?\n/)
    .map((text) => ({ kind: "段落", text }));
  const table = pipeTables(lines, label.length).get(0);
  if (!table || table.length !== lines.length)
    return <p className="snippet">{label}</p>;
  return (
    <div className="sheet">
      <table aria-label="匹配片段">
        <thead>
          <tr>
            {table.rows[0]!.cells.map((cell, i) => (
              <th key={i} scope="col">
                {cell.value.trim()}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {table.rows.slice(2).map((row, i) => (
            <tr key={i}>
              {row.cells.map((cell, j) => (
                <td key={j}>{cell.value.trim()}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

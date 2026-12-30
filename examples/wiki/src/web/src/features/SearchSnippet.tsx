import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { illustration } from "../data/liveIllustration";
import { isSourceBlock } from "../data/facts";
import { formatSummary, wikiLabels } from "../data/summary";

// Search windows can end mid-row. Only lay out complete rectangular pipe
// tables. GFM would silently discard excess cells and invent missing ones.
// Keep cell content literal, including product labels, operators and URLs.
function tablePreview(text: string) {
  if (text.includes("\\") || text.includes("`")) return;
  const lines = text.trim().split(/\r?\n/);
  if (lines.length < 3 || lines.some((line) => !/^\|.*\|$/.test(line))) return;
  const [header, divider, ...rows] = lines.map((line) =>
    line
      .slice(1, -1)
      .split("|")
      .map((cell) => cell.trim()),
  );
  if (
    !header ||
    !divider ||
    header.length !== divider.length ||
    !divider.every((cell) => /^:?-{3,}:?$/.test(cell)) ||
    rows.some((row) => row.length !== header.length)
  )
    return;
  return { header, rows };
}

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
  const label = wikiLabels(text);
  const table = tablePreview(label);
  if (!table) return <p className="snippet">{label}</p>;
  return (
    <div className="sheet">
      <table aria-label="匹配片段">
        <thead>
          <tr>
            {table.header.map((cell, i) => (
              <th key={i} scope="col">
                {cell}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {table.rows.map((row, i) => (
            <tr key={i}>
              {row.map((cell, j) => (
                <td key={j}>{cell}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

import { parser } from "@lezer/markdown";
import { illustration } from "./liveIllustration";
import { pipeTables, type PipeTable } from "./pipeTable";

type Line = { from: number; text: string; kind: string };
type Part = {
  from: number;
  to: number;
  prefix?: string;
  suffix?: string;
  table?: PipeTable<Line>;
  image?: { alt: string; src: string };
};

// Use ranges in the original prose, so editing one cell never rewrites
// other spacing, line endings, alignments, destinations or fact cards.
export function sourceMedia(value: string) {
  const all: Part[] = [];
  if (!/(?:^|\n)(?:\|| {0,3}!\[)/.test(value)) return all;
  const lines: Line[] = [];
  let from = 0;
  for (const text of value.split(/\r?\n/)) {
    lines.push({ from, text, kind: "段落" });
    from += text.length;
    from += value[from] === "\r" ? 2 : 1;
  }
  // A literal example in a code block, quote, HTML or nested list must not
  // turn into an editable object. Project only top-level prose.
  let i = 0;
  for (let n = parser.parse(value).topNode.firstChild; n; n = n.nextSibling) {
    while (i < lines.length && lines[i]!.from < n.to) {
      if (n.name !== "Paragraph") lines[i]!.kind = "原文";
      i++;
    }
  }
  const tables = pipeTables(lines);
  const newline = value.includes("\r\n") ? "\r\n" : "\n";
  let offset = 0;
  function gap(end: number, next: boolean) {
    const text = value.slice(offset, end);
    const left = offset ? (/^\r?\n/.exec(text)?.[0] ?? "") : "";
    const right = next
      ? (/\r?\n$/.exec(text.slice(left.length))?.[0] ?? "")
      : "";
    all.push({
      from: offset + left.length,
      to: end - right.length,
      prefix: offset && !left ? newline : "",
      suffix: next && !right ? newline : "",
    });
  }
  for (const [index, line] of lines.entries()) {
    if (line.kind !== "段落") continue;
    const table = tables.get(index);
    const image = illustration(line.text);
    if (!table && !image?.src) continue;
    gap(line.from, true);
    const last = table?.rows.at(-1) ?? line;
    offset = last.from + last.text.length;
    all.push({
      from: line.from,
      to: offset,
      table,
      image: image?.src ? { src: image.src, alt: image.alt } : undefined,
    });
  }
  if (offset) gap(value.length, false);
  return all;
}

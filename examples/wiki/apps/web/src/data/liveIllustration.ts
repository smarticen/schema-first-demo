import type * as Y from "yjs";
import type { Block } from "./blockEditing";

// The reader, the editor and the Go publication check allow only the
// illustrations bundled with the application. Assets use the media API.
export const trustedIllustration =
  /^\/field\/(sky|plants|water|birds|notes)-[1-3]\.svg$/;

// Consume exactly one image. Never hide other text, even a second image.
const imageLine =
  /^( {0,3}!\[)((?:\\[^\r\n]|[^\\[\]\r\n])*)\]\(\s*([^()\s]+)(?:[ \t]+(?:"[^"\r\n]*"|'[^'\r\n]*'))?[ \t]*\)[ \t]*$/;

export function illustration(value: string) {
  if (/[\r\n]/.test(value)) return;
  const match = imageLine.exec(value);
  if (!match) return;
  const alt = match[2]!.replace(
    /\\([\\[\]])|&#(38|91|92|93);|&amp;/g,
    (_, escaped: string, code: string) =>
      escaped ?? (code ? String.fromCharCode(Number(code)) : "&"),
  );
  const src = match[3]!;
  return trustedIllustration.test(src) ? { alt, src } : { alt };
}

export type IllustrationProps = {
  text: Y.Text;
  node: Block;
  blocks: Y.Array<Block>;
  writable: boolean;
  undo: Y.UndoManager;
};

export function captionUpdate(
  { blocks, text, node, writable }: IllustrationProps,
  original: string,
  caption: string,
) {
  // A delayed input event must not overwrite a replacement image or a
  // collaborator's caption, even when the block kept the same ID.
  if (
    !writable ||
    text.toString() !== original ||
    !blocks.doc ||
    node.get("type") !== "段落" ||
    node.get("text") !== text ||
    !blocks.toArray().includes(node)
  )
    return;
  return replaceCaption(original, caption);
}

export function replaceCaption(original: string, caption: string) {
  if (/[\r\n]/.test(caption)) return;
  const match = imageLine.exec(original);
  if (!match || illustration(original)?.alt === caption) return;
  // Keep delimiters literal for both CommonMark and the server link check.
  // No change to the destination, optional title or surrounding spacing.
  const escaped = caption.replace(
    /[&\\[\]]/g,
    (c) => "&#" + c.charCodeAt(0) + ";",
  );
  return (
    match[1]! + escaped + original.slice(match[1]!.length + match[2]!.length)
  );
}

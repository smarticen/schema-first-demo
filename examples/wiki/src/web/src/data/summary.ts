export function wikiLabels(
  text: string,
  render: (label: string, key: string) => string = (label) => label,
) {
  return text.replace(
    /\[\[wiki:([^|\]\n]+)\|([^\]\n]+)\]\]/g,
    (_, key: string, label: string) => render(label, key),
  );
}

// Remove headings and link destinations in prose. Do not strip individual
// '*' or backtick characters: they may be part of an identifier or formula.
export function formatSummary(text: string) {
  return wikiLabels(text)
    .replace(/^#{1,6}[ \t]+/gm, "")
    .replace(/!?\[([^\]\n]*)\]\([^)]+\)/g, "$1");
}

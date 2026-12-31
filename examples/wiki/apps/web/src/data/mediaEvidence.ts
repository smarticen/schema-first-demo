// Match the compiler's attachment binding exactly. A reference to another
// anchor in the same original or a previous revision does not qualify.
export function mediaEvidence(item: string, evidence: readonly string[]) {
  const at = item.indexOf("@");
  const hash = item.indexOf("#", at + 1);
  if (at <= 0 || hash <= at + 1 || hash === item.length - 1) return;
  const id = item.slice(0, at).split("~", 1)[0];
  if (!id) return;
  const ref = id + item.slice(at);
  return evidence.includes(ref) ? ref : undefined;
}

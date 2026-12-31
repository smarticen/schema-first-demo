import { ArrowUpRight, FileText } from "lucide-react";
import type { SearchKnowledgeResponse } from "@client/retrieval/v1/retrieval_pb";
import { groupByKey, type WorkspaceProps } from "../app/workspace";
import { locate, splitRef } from "./Raw";

// Only the selected evidence group is authoritative. Search ranking, reverse
// links and a matching image must never add an extra member to this list.
export function ReferenceCards({
  data,
  open,
}: Pick<WorkspaceProps, "open"> & { data: SearchKnowledgeResponse }) {
  const decision = data.decision;
  if (
    decision?.status !== "certain" ||
    !decision.value ||
    !decision.evidence.length
  )
    return null;
  const cards = groupByKey(
    new Set(decision.evidence),
    (ref) => splitRef(ref).key,
  );
  for (const key of cards.keys()) if (!data.resolvedSources[key]) return null;
  return (
    <section aria-label="采用的原文">
      <h2 className="references-title">采用的原文 · {cards.size} 份</h2>
      <div className="reference-cards">
        {Array.from(cards, ([key, docs]) => {
          const source = data.resolvedSources[key]!;
          const places = docs.map((ref) => locate(splitRef(ref).anchor));
          return (
            <button
              key={key}
              type="button"
              onClick={() => open({ kind: "来源", docs })}
            >
              <FileText size={17} />
              <span>
                <strong>{source.title || "查看原文"}</strong>
                <small>
                  {places.slice(0, 2).join("、")}
                  {places.length > 2 ? " 等 " + places.length + " 处" : ""}
                </small>
              </span>
              <ArrowUpRight size={14} />
            </button>
          );
        })}
      </div>
    </section>
  );
}

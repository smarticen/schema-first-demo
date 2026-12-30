import type { FactDecision } from "@gen/metaschema/v1/facts_pb";
import { choiceTitles, questionHints } from "../data/questionTitle";
import type { WorkspaceProps } from "../app/workspace";
import { BadgeCheck, CircleAlert, Files } from "lucide-react";

const labels: Record<string, string> = {
  certain: "有确定值",
  conflict: "原件说法不一",
  incomplete: "条件不完整",
  unavailable: "依据不足",
  pending: "等待核对",
  unknown: "未找到对应声明",
};

type Props = Pick<WorkspaceProps, "info" | "open"> & { decision: FactDecision };
export function Decision({ decision: d, info, open }: Props) {
  const { key, status } = d;
  const certain = status === "certain" && !!d.evidence.length && !!d.value;
  const type = info.governance.published.find((t) =>
    t.questions.some((q) => q.id === key?.questionId),
  );
  const question = type?.questions.find((q) => q.id === key?.questionId);
  const hint = type && question && questionHints(type).get(question.id);
  const titles = choiceTitles(type?.properties || []);
  const name = (id?: string) => id && (titles.get(id) || id);
  const primary = key?.primary;
  const meaning = d.questionMeaning || question?.meaning || d.questionLabel;
  const proof = (docs: string[]) => (
    <button
      type="button"
      className="plain-action"
      onClick={() => open({ kind: "来源", docs })}
    >
      <Files size={14} />{" "}
      {docs.length === 1 ? "查看原件" : "查看全部依据 · " + docs.length}
    </button>
  );
  const Icon = certain ? BadgeCheck : CircleAlert;
  return (
    <section
      className={"fact-response fact-" + status}
      aria-label={d.questionLabel || "查询结果"}
    >
      <div className="fact-heading">
        <Icon size={17} />
        <strong>{meaning || "问题"}</strong>
        <span className="muted">{labels[status] || "待核对"}</span>
      </div>
      {d.questionLabel && meaning !== d.questionLabel && (
        <small>问题名称　{d.questionLabel}</small>
      )}
      {hint && <small>{hint}</small>}
      {key && (
        <div className="scopes">
          <span>{d.topicTitle}</span>
          {key.topicId !== key.ownerId && <span>{d.ownerTitle}</span>}
          {primary?.kind === "text" && (
            <span>
              {name(question?.primaryField)} {primary.text}
            </span>
          )}
          {primary?.kind === "member" && (
            <span>
              {d.branchLabel} · {d.memberLabel}
            </span>
          )}
          {key.axes.map((a) => (
            <span key={a.id}>
              {name(a.id)} {a.value}
            </span>
          ))}
        </div>
      )}
      {certain ? (
        <div className="fact-value">
          <strong>{d.value}</strong>
          {proof(d.evidence)}
        </div>
      ) : (
        <p>{d.reason || "当前不能确定，请核对原始材料。"}</p>
      )}
      {status === "conflict" &&
        d.alternatives.map((a) => (
          <div className="fact-value" key={a.value}>
            <span>{a.value}</span>
            {proof(a.evidence)}
          </div>
        ))}
      {status === "conflict" && d.alternatives.length < 2 && (
        <small>部分依据不在本次展示范围内，冲突仍然存在。</small>
      )}
    </section>
  );
}

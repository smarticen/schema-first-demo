import { orderedProperty } from "@gen/wiki/rules";
import type { MetaSchema } from "@gen/metaschema/v1/metaschema_pb";
import { ArrowDownToLine } from "lucide-react";
import { carryDefinitions } from "../data/mergeDefinitions";

type Props = {
  source: MetaSchema;
  current: MetaSchema;
  patch: (v: Partial<MetaSchema>) => void;
};

export function MergeDefinitions({ source, current, patch }: Props) {
  const bindings = source.properties.some((f) => orderedProperty(f.valueType));
  if (!bindings && !source.questions.length && !source.orderedSets.length)
    return null;
  const plan = carryDefinitions(source, current);
  return (
    <section className="impact incoming-definitions">
      <strong>从「{source.title}」并入</strong>
      {plan.conflicts.length > 0 ? (
        <p role="alert">
          目标类型中的「{plan.conflicts.join("」、「")}
          」用途不同，请先核对属性和原文声明。
        </p>
      ) : plan.patch ? (
        <>
          <p>
            可沿用 {plan.questions} 个问题、{plan.sets}{" "}
            份清单和相关条件。加入草稿后仍需预览并保存。
          </p>
          <button
            type="button"
            className="plain-action"
            onClick={() => plan.patch && patch(plan.patch)}
          >
            <ArrowDownToLine size={15} /> 沿用问题与清单
          </button>
        </>
      ) : (
        <p>原有问题和清单已在当前蓝图中，请核对合并后的条件。</p>
      )}
    </section>
  );
}

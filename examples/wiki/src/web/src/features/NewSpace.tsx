import { useState } from "react";
import { useMutation } from "@connectrpc/connect-query";
import { SpaceForm } from "@gen/pages/Space";
import type { Space } from "@gen/space/v1/space_pb";
import { createMetaSchema } from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";

const templates = [
  { title: "空白空间", schemas: [] },
  {
    title: "自然观察",
    schemas: ["天空观察", "植物物候", "鸟类观察", "溪流与湿地", "野外笔记"],
  },
  {
    title: "读书笔记",
    schemas: ["阅读计划", "章节摘记", "主题讨论", "阅读心得"],
  },
];

export default function NewSpace({
  switchSpace,
  refresh,
  open,
  notify,
}: Pick<WorkspaceProps, "switchSpace" | "refresh" | "open" | "notify">) {
  const [slug] = useState(() => "space-" + crypto.randomUUID());
  const [template, select] = useState(templates[0]!);
  const blueprint = useMutation(createMetaSchema);

  async function seed(created: Space) {
    try {
      for (const [index, title] of template.schemas.entries()) {
        await blueprint.mutateAsync({
          metaSchema: {
            title,
            spaceId: created.id,
            schemaKey: "type_" + index,
            properties: [
              { key: "owner", label: "负责人", valueType: "string" },
            ],
            blocks: [
              { key: "summary", title: "概览", rule: "summary" },
              { key: "detail", title: "操作步骤", rule: "procedure" },
            ],
          },
        });
      }
    } catch (reason) {
      notify("空间已创建，模板初始化失败。" + message(reason));
    }
    refresh();
    switchSpace(created.id);
  }
  return (
    <SpaceForm
      className="stack"
      fields={["name"]}
      defaults={{ slug, refreshSchedule: "manual" }}
      labels={{ name: "给空间起个名字" }}
      placeholders={{ name: "例如：数据中台、客服知识库" }}
      submitLabel="创建空间"
      onCancel={() => open(null)}
      onSaved={seed}
    >
      <fieldset className="grid gap-2 border-0 p-0">
        <legend className="mb-2">选择起始方式</legend>
        {templates.map((option) => (
          <label className="radio-card" key={option.title}>
            <input
              type="radio"
              name="template"
              value={option.title}
              checked={template === option}
              onChange={() => select(option)}
            />
            <span>
              <strong>{option.title}</strong>
              {option.schemas.length > 0 && (
                <small className="muted block">
                  {option.schemas.join("、")}
                </small>
              )}
            </span>
          </label>
        ))}
      </fieldset>
    </SpaceForm>
  );
}

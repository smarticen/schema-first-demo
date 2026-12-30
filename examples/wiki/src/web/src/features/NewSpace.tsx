import { useState } from "react";
import { useMutation } from "@connectrpc/connect-query";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Tabs } from "radix-ui";
import {
  BookOpen,
  CodeXml,
  File,
  Headphones,
  Trees,
  type LucideIcon,
} from "lucide-react";
import {
  MetaSchemaSchema,
  type MetaSchema,
} from "@gen/metaschema/v1/metaschema_pb";
import { Published } from "./BlueprintFields";
import "../styles/new-space.css";
import { SpaceForm } from "@gen/pages/Space";
import type { Space } from "@gen/space/v1/space_pb";
import { createMetaSchema } from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import { triggerRefresh } from "@gen/refresh/v1/refresh-RefreshService_connectquery";
import { message, type WorkspaceProps } from "../app/workspace";
import { useViewDelivery } from "../app/useViewDelivery";

type Example = NonNullable<
  MessageInitShape<typeof createMetaSchema.input>["metaSchema"]
>;
function procedure(summary: string, steps: string, items: string) {
  return [
    { key: "summary", title: summary, rule: "summary" },
    { key: "steps", title: steps, rule: "procedure" },
    { key: "notes", title: items, rule: "items" },
  ];
}
function support(index: number, targetType: string): Example {
  if (!index)
    return {
      properties: [
        {
          key: "catalog",
          label: "适用标签清单",
          valueType: "text",
          multiple: true,
        },
      ],
      blocks: [
        { key: "profile", title: "产品介绍", rule: "summary" },
        { key: "notes", title: "适用范围说明", rule: "items" },
      ],
    };
  const product = {
    key: "product",
    label: "相关产品",
    valueType: "relation",
    targetType,
    required: true,
    applicability: true,
    multiple: index !== 1 && index !== 3,
  };
  const scope = {
    key: "edition",
    label: "适用标签",
    valueType: "text",
    refRelationProp: "product.catalog",
    valuePolicy: "strict",
    applicability: true,
  };
  if (index === 3)
    return {
      kind: "record",
      properties: [
        product,
        scope,
        { key: "issued", label: "发布日期", valueType: "date" },
      ],
      blocks: procedure("变更概述", "升级步骤", "注意事项"),
    };
  return {
    properties: [product, scope],
    blocks:
      index === 2
        ? procedure("问题现象", "排查步骤", "解决方案")
        : procedure("功能简介", "操作步骤", "常见问题"),
  };
}
function engineering(index: number, targetType: string): Example {
  if (!index)
    return {
      properties: [{ key: "owner", label: "负责人", valueType: "text" }],
      blocks: procedure("服务介绍", "部署流程", "注意事项"),
    };
  const service = {
    key: "service",
    label: "关联服务",
    valueType: "relation",
    targetType,
    multiple: true,
  };
  if (index === 2)
    return {
      kind: "record",
      properties: [
        service,
        { key: "happened", label: "发生日期", valueType: "date" },
      ],
      blocks: procedure("影响与原因", "恢复过程", "改进项"),
    };
  return {
    properties: [service],
    blocks: procedure("适用场景", "操作步骤", "验证与回退"),
  };
}
// A template is an ordered list of the exact page definitions shown in
// the picker. Relation targets refer to earlier pages by their local key
// until the server assigns those pages their real identifiers.
function templateFor(
  title: string,
  icon: LucideIcon,
  names: string[],
  configure: (index: number, root: string) => Example = () => ({
    properties: [{ key: "owner", label: "负责人", valueType: "text" }],
    blocks: procedure("概览", "操作步骤", "笔记"),
  }),
) {
  const key = (index: number) => "type_" + index;
  const pages = names.map((name, index) =>
    create(MetaSchemaSchema, {
      ...configure(index, key(0)),
      title: name,
      schemaKey: key(index),
    }),
  );
  return { title, icon, pages };
}
const templates = [
  templateFor("空白空间", File, []),
  templateFor(
    "产品与客户支持",
    Headphones,
    ["产品", "功能指南", "排障方案", "发版说明", "跨产品集成"],
    support,
  ),
  templateFor(
    "研发与运维团队",
    CodeXml,
    ["服务", "操作手册", "故障复盘"],
    engineering,
  ),
  templateFor("自然观察", Trees, [
    "天空观察",
    "植物物候",
    "鸟类观察",
    "溪流与湿地",
    "野外笔记",
  ]),
  templateFor("读书笔记", BookOpen, [
    "阅读计划",
    "章节摘记",
    "主题讨论",
    "阅读心得",
  ]),
];

function TemplatePages({ pages }: { pages: MetaSchema[] }) {
  if (!pages[0])
    return (
      <p className="empty-template">从空白页开始，创建后再添加页面类型。</p>
    );
  return (
    <Tabs.Root className="template-pages" defaultValue={pages[0].schemaKey}>
      <Tabs.List aria-label="预览页面类型">
        {pages.map((page) => (
          <Tabs.Trigger
            type="button"
            value={page.schemaKey}
            key={page.schemaKey}
          >
            {page.title}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      {pages.map((page) => (
        <Tabs.Content key={page.schemaKey} value={page.schemaKey}>
          <Published schema={page} pages={[]} />
        </Tabs.Content>
      ))}
    </Tabs.Root>
  );
}

export default function NewSpace({
  switchSpace,
  refresh,
  open,
  notify,
}: Pick<WorkspaceProps, "switchSpace" | "refresh" | "open" | "notify">) {
  // Template creation may finish after this dialog closed or after
  // navigation from the account home, which has no workspace parent.
  const visit = useViewDelivery();
  const [slug] = useState(() => "space-" + crypto.randomUUID());
  const [template, select] = useState(templates[0]!);
  const blueprint = useMutation(createMetaSchema),
    publish = useMutation(triggerRefresh);
  async function seed(created: Space) {
    const createdTypes = new Map<string, string>();
    let view = template.pages.length ? "WikiPage" : "blueprints";
    try {
      for (const page of template.pages) {
        const properties = page.properties.map((p) => {
          if (!p.targetType) return p;
          const targetType = createdTypes.get(p.targetType);
          if (!targetType) throw new Error("关联的页面类型尚未创建");
          return { ...p, targetType };
        });
        const next = await blueprint.mutateAsync({
          metaSchema: { ...page, spaceId: created.id, properties },
        });
        createdTypes.set(page.schemaKey, next.id);
      }
      if (createdTypes.size) await publish.mutateAsync({ spaceId: created.id });
    } catch (e) {
      if (!visit.current()) return;
      notify("空间已创建，模板尚未完成。" + message(e));
      view = "blueprints";
    }
    if (!visit.current()) return;
    refresh();
    switchSpace(created.id, view);
  }
  return (
    <SpaceForm
      className="stack new-space"
      fields={["name"]}
      defaults={{ slug, refreshSchedule: "manual" }}
      labels={{ name: "给空间起个名字" }}
      placeholders={{ name: "未命名空间" }}
      submitLabel="创建空间"
      onCancel={() => open(null)}
      onSaved={seed}
    >
      <div className="template-picker">
        <fieldset>
          <legend>选择起始方式</legend>
          {templates.map((option) => (
            <label key={option.title}>
              <input
                type="radio"
                name="template"
                value={option.title}
                aria-label={option.title}
                checked={template === option}
                onChange={() => select(option)}
              />
              <option.icon size={16} aria-hidden />
              <span>{option.title}</span>
              {!!option.pages.length && (
                <small aria-hidden>{option.pages.length}</small>
              )}
            </label>
          ))}
        </fieldset>
        <TemplatePages key={template.title} pages={template.pages} />
      </div>
    </SpaceForm>
  );
}

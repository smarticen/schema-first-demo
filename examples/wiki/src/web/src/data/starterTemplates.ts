import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
  BookOpen,
  CodeXml,
  File,
  Headphones,
  Trees,
  type LucideIcon,
} from "lucide-react";
import { MetaSchemaSchema } from "@gen/metaschema/v1/metaschema_pb";

type Page = MessageInitShape<typeof MetaSchemaSchema>;

function procedure(summary: string, steps: string, items: string) {
  return [
    { key: "summary", title: summary, rule: "summary" },
    { key: "steps", title: steps, rule: "procedure" },
    { key: "notes", title: items, rule: "items" },
  ];
}

function template(
  title: string,
  icon: LucideIcon,
  definitions: (Page | string)[],
) {
  const pages = definitions.map((page, index) =>
    create(MetaSchemaSchema, {
      properties: [{ key: "owner", label: "负责人", valueType: "text" }],
      blocks: procedure("概览", "操作步骤", "笔记"),
      ...(typeof page === "string" ? { title: page } : page),
      schemaKey: "type_" + index,
    }),
  );
  return { title, icon, pages };
}

// Relations use the first page's local key until the server assigns IDs.
function productScope(multiple: boolean) {
  return [
    {
      key: "product",
      label: "相关产品",
      valueType: "relation",
      targetType: "type_0",
      required: true,
      applicability: true,
      multiple,
    },
    {
      key: "edition",
      label: "适用标签",
      valueType: "text",
      refRelationProp: "product.catalog",
      valuePolicy: "strict",
      applicability: true,
    },
  ];
}

function guide(title: string, multiple: boolean): Page {
  return {
    title,
    properties: productScope(multiple),
    blocks: procedure("功能简介", "操作步骤", "常见问题"),
  };
}

const service = {
  key: "service",
  label: "关联服务",
  valueType: "relation",
  targetType: "type_0",
  multiple: true,
};

export const starterTemplates = [
  template("空白空间", File, []),
  template("产品与客户支持", Headphones, [
    {
      title: "产品",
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
    },
    guide("功能指南", false),
    {
      title: "排障方案",
      properties: productScope(true),
      blocks: procedure("问题现象", "排查步骤", "解决方案"),
    },
    {
      title: "发版说明",
      kind: "record",
      properties: [
        ...productScope(false),
        { key: "issued", label: "发布日期", valueType: "date" },
      ],
      blocks: procedure("变更概述", "升级步骤", "注意事项"),
    },
    guide("跨产品集成", true),
  ]),
  template("研发与运维团队", CodeXml, [
    { title: "服务", blocks: procedure("服务介绍", "部署流程", "注意事项") },
    {
      title: "操作手册",
      properties: [service],
      blocks: procedure("适用场景", "操作步骤", "验证与回退"),
    },
    {
      title: "故障复盘",
      kind: "record",
      properties: [
        service,
        { key: "happened", label: "发生日期", valueType: "date" },
      ],
      blocks: procedure("影响与原因", "恢复过程", "改进项"),
    },
  ]),
  template("自然观察", Trees, [
    "天空观察",
    "植物物候",
    "鸟类观察",
    "溪流与湿地",
    "野外笔记",
  ]),
  template("读书笔记", BookOpen, [
    "阅读计划",
    "章节摘记",
    "主题讨论",
    "阅读心得",
  ]),
];

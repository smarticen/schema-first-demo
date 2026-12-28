import { useState } from "react";
import { create } from "@bufbuild/protobuf";
import { useMutation } from "@connectrpc/connect-query";
import { useMutation as useAction } from "@tanstack/react-query";
import {
  computeSchemaDiff,
  deleteMetaSchema,
} from "@gen/metaschema/v1/metaschema-MetaSchemaService_connectquery";
import {
  type ContentBlockDef,
  ContentBlockDefSchema,
  type MetaSchema,
  MetaSchemaSchema,
  type PropertyDef,
  PropertyDefSchema,
} from "@gen/metaschema/v1/metaschema_pb";
import { ChevronDown, ChevronUp, Plus } from "lucide-react";
import { AlertDialog } from "radix-ui";
import { Confirmation, ConfirmDelete } from "../components/ConfirmDelete";
import { message, type WorkspaceProps } from "../app/workspace";
import { api } from "../data/api";
const types = {
  string: "文本 / 标签",
  number: "数字",
  boolean: "布尔",
  version: "版本 / 版本范围",
  relation: "关联实体类型",
  date: "日期",
  enum: "枚举",
};
const rules = {
  summary: "概述",
  procedure: "操作步骤",
  items: "条目列表",
  text: "文本",
  code: "代码",
  media: "图片或动图",
  table: "表格",
};
type Field = PropertyDef | ContentBlockDef;
const sections: ("properties" | "blocks")[] = ["properties", "blocks"];

function invalid(fields: Field[]) {
  return (
    new Set(fields.map((field) => field.key)).size !== fields.length ||
    fields.some(
      (field) =>
        !field.key ||
        ("valueType" in field
          ? !field.label ||
            (field.valueType === "relation" && !field.targetType)
          : !field.title),
    )
  );
}

function rearrange<T>(fields: T[], index: number, delta?: number) {
  const next = fields.slice();
  const removed = next.splice(index, 1);
  if (delta !== undefined) next.splice(index + delta, 0, ...removed);
  return next;
}

export default function Blueprints({
  info,
  refresh,
  notify,
}: Pick<WorkspaceProps, "info" | "refresh" | "notify">) {
  const [id, select] = useState(info.schemas[0]?.id || "");
  const [draft, change] = useState<MetaSchema | null>(null);
  const [pending, warn] = useState<string | null>(null);
  const current = info.schemas.find((item) => item.id === id);
  const model = draft ?? current;
  const onError = (error: unknown) => notify(message(error));
  const diff = useMutation(computeSchemaDiff, { onError });
  const report = diff.data;

  function choose(key: string) {
    if (draft && pending === null) return warn(key);
    diff.reset();
    select(key);
    change(
      key
        ? null
        : create(MetaSchemaSchema, {
            schemaKey: "type_" + crypto.randomUUID().slice(0, 8),
          }),
    );
  }

  function patch(fields: Partial<MetaSchema>) {
    if (!model) return;
    diff.reset();
    change({ ...model, ...fields });
  }

  const save = useAction({
    mutationFn: api.saveBlueprint,
    onError,
    onSuccess(saved) {
      select(saved.id);
      change(null);
      diff.reset();
      refresh();
      notify("蓝图已保存");
    },
  });
  const remove = useMutation(deleteMetaSchema, {
    onError,
    onSuccess() {
      select("");
      change(null);
      diff.reset();
      refresh();
    },
  });
  const busy = diff.isPending || save.isPending || remove.isPending;

  function submit() {
    if (!model) return;
    const { schemaKey, properties, blocks } = model;
    const title = model.title.trim();
    if (!title || !schemaKey) return notify("请填写类型名称和标识");
    if (invalid(properties) || invalid(blocks))
      return notify("请补齐名称、唯一标识和关联类型");
    if (current && !report) {
      diff.mutate({
        id,
        proposedProperties: properties,
        proposedBlocks: blocks,
      });
      return;
    }
    save.mutate({
      id: current?.id,
      version: current?.version,
      kind: model.kind || "entity",
      instancePolicy:
        model.kind === "record" ? "free" : model.instancePolicy || "free",
      instanceList: model.kind === "record" ? "" : model.instanceList,
      title,
      spaceId: info.id,
      schemaKey,
      properties,
      blocks,
    });
  }
  return (
    <div className="blueprint-grid">
      <AlertDialog.Root open={pending !== null} onOpenChange={() => warn(null)}>
        <Confirmation
          title="放弃未保存的修改？"
          name={draft?.title || "新建类型"}
          action="放弃"
          onConfirm={() => pending !== null && choose(pending)}
        />
      </AlertDialog.Root>
      <fieldset className="type-tree-box min-w-0" disabled={busy}>
        {info.schemas.map((schema) => (
          <button
            key={schema.id}
            className={"type-tree-btn " + (schema.id === id ? "active" : "")}
            onClick={() => choose(schema.id)}
          >
            {schema.title}
            <small className="tag">
              {schema.kind === "record" ? "记录" : "实体"}
            </small>
          </button>
        ))}
        <button className="type-tree-add" onClick={() => choose("")}>
          ＋ 新建类型
        </button>
      </fieldset>
      {model ? (
        <fieldset disabled={busy} className="blueprint-paper min-w-0">
          <input
            className="bp-title-input"
            placeholder="页面类型"
            value={model.title}
            onChange={(event) => patch({ title: event.target.value })}
          />
          <input
            className="input"
            aria-label="类型标识"
            disabled={!!current}
            value={model.schemaKey}
            onChange={(event) => patch({ schemaKey: event.target.value })}
          />
          <div className="row bp-options">
            <label>
              类型定位{" "}
              <select
                className="bp-inline-sel"
                value={model.kind || "entity"}
                onChange={(event) => patch({ kind: event.target.value })}
              >
                <option value="entity">实体（同主题持续演进）</option>
                <option value="record">记录（按事件独立固化）</option>
              </select>
            </label>
            {model.kind !== "record" && (
              <label>
                实体范围{" "}
                <select
                  className="bp-inline-sel"
                  value={model.instancePolicy || "free"}
                  onChange={(event) =>
                    patch({ instancePolicy: event.target.value })
                  }
                >
                  <option value="free">自动发现新建</option>
                  <option value="suggested">推荐清单</option>
                  <option value="strict">仅限固定清单</option>
                </select>
              </label>
            )}
          </div>
          {model.kind !== "record" &&
            ["suggested", "strict"].includes(model.instancePolicy) && (
              <label>
                {model.instancePolicy === "strict"
                  ? "固定实体清单"
                  : "推荐实体清单"}
                <input
                  className="input"
                  value={model.instanceList || ""}
                  placeholder="用逗号分隔"
                  onChange={(event) =>
                    patch({ instanceList: event.target.value })
                  }
                />
              </label>
            )}
          {sections.map((key) => {
            const property = key === "properties",
              items = model[key];
            return (
              <section className="flex min-w-0 flex-col gap-3" key={key}>
                <h3>{property ? "属性与关联" : "内容区块"}</h3>
                {items.map((item, index) => {
                  const isProperty = "valueType" in item;
                  const update = (next: Field) => {
                    if ("valueType" in next) {
                      patch({
                        properties: model.properties.map((entry, position) =>
                          index === position ? next : entry,
                        ),
                      });
                    } else {
                      patch({
                        blocks: model.blocks.map((entry, position) =>
                          index === position ? next : entry,
                        ),
                      });
                    }
                  };
                  const move = (delta?: number) => {
                    if (isProperty)
                      patch({
                        properties: rearrange(model.properties, index, delta),
                      });
                    else
                      patch({ blocks: rearrange(model.blocks, index, delta) });
                  };
                  return (
                    <div
                      className="bp-block-card flex min-w-0 flex-col gap-2.5"
                      key={index}
                    >
                      <div className="row">
                        <input
                          className="bp-block-name"
                          placeholder={property ? "属性名称" : "章节标题"}
                          value={isProperty ? item.label : item.title}
                          onChange={(event) =>
                            isProperty
                              ? update({ ...item, label: event.target.value })
                              : update({ ...item, title: event.target.value })
                          }
                        />
                        <select
                          className="bp-inline-sel"
                          aria-label={isProperty ? "属性类型" : "内容规则"}
                          value={isProperty ? item.valueType : item.rule}
                          onChange={(event) =>
                            isProperty
                              ? update({
                                  ...item,
                                  valueType: event.target.value,
                                })
                              : update({ ...item, rule: event.target.value })
                          }
                        >
                          {Object.entries(isProperty ? types : rules).map(
                            ([value, name]) => (
                              <option key={value} value={value}>
                                {name}
                              </option>
                            ),
                          )}
                        </select>
                        <label>
                          <input
                            type="checkbox"
                            checked={!!item.required}
                            onChange={(event) =>
                              update({
                                ...item,
                                required: event.target.checked,
                              })
                            }
                          />{" "}
                          必填
                        </label>
                        <button
                          aria-label="上移"
                          className="icon-btn disabled:opacity-30"
                          disabled={!index}
                          onClick={() => move(-1)}
                        >
                          <ChevronUp size={16} />
                        </button>
                        <button
                          aria-label="下移"
                          className="icon-btn disabled:opacity-30"
                          disabled={index === items.length - 1}
                          onClick={() => move(1)}
                        >
                          <ChevronDown size={16} />
                        </button>
                        <button onClick={() => move()}>移除</button>
                      </div>
                      <input
                        className="input"
                        aria-label="字段标识"
                        value={item.key}
                        onChange={(event) =>
                          update({ ...item, key: event.target.value })
                        }
                      />
                      {isProperty &&
                        ["string", "enum"].includes(item.valueType) && (
                          <div className="row">
                            <select
                              aria-label="取值规范"
                              className="bp-inline-sel"
                              value={item.valuePolicy || "free"}
                              onChange={(event) =>
                                update({
                                  ...item,
                                  valuePolicy: event.target.value,
                                })
                              }
                            >
                              <option value="free">自由填写</option>
                              <option value="suggested">推荐取值</option>
                              <option value="strict">固定取值</option>
                            </select>
                            {["suggested", "strict"].includes(
                              item.valuePolicy,
                            ) && (
                              <input
                                className="input"
                                placeholder="取值用逗号分隔"
                                value={item.options || ""}
                                onChange={(event) =>
                                  update({
                                    ...item,
                                    options: event.target.value,
                                  })
                                }
                              />
                            )}
                          </div>
                        )}
                      {isProperty && item.valueType === "relation" && (
                        <div className="row">
                          <select
                            className="input"
                            aria-label="关联目标实体"
                            value={item.targetType || ""}
                            onChange={(event) =>
                              update({
                                ...item,
                                targetType: event.target.value,
                              })
                            }
                          >
                            <option value="">关联类型</option>
                            {info.schemas
                              .filter(
                                (entry) =>
                                  entry.kind !== "record" && entry.id !== id,
                              )
                              .map((entry) => (
                                <option value={entry.id} key={entry.id}>
                                  {entry.title}
                                </option>
                              ))}
                          </select>
                          <label>
                            <input
                              type="checkbox"
                              checked={!!item.multiple}
                              onChange={(event) =>
                                update({
                                  ...item,
                                  multiple: event.target.checked,
                                })
                              }
                            />{" "}
                            允许多选
                          </label>
                        </div>
                      )}
                      {!isProperty && (
                        <>
                          <textarea
                            className="input"
                            placeholder="编译要求"
                            value={item.instructions || ""}
                            onChange={(event) =>
                              update({
                                ...item,
                                instructions: event.target.value,
                              })
                            }
                          />
                          <div className="bp-skeleton">
                            {item.rule === "procedure"
                              ? "① ━━━━━　② ━━━━"
                              : item.rule === "media"
                                ? "▧ 图片或动图"
                                : "━━━━━━━　━━━━"}
                          </div>
                        </>
                      )}
                    </div>
                  );
                })}
                <div className="flex gap-2">
                  <button
                    className="bp-add-block-btn inline-flex items-center justify-center gap-1"
                    onClick={() => {
                      const key = "field_" + crypto.randomUUID().slice(0, 6);
                      if (property)
                        patch({
                          properties: [
                            ...model.properties,
                            create(PropertyDefSchema, {
                              key,
                              valueType: "string",
                            }),
                          ],
                        });
                      else
                        patch({
                          blocks: [
                            ...model.blocks,
                            create(ContentBlockDefSchema, {
                              key,
                              rule: "summary",
                            }),
                          ],
                        });
                    }}
                  >
                    <Plus size={15} /> {property ? "添加属性" : "添加区块"}
                  </button>
                  {property && (
                    <button
                      className="bp-add-block-btn inline-flex items-center justify-center gap-1"
                      onClick={() =>
                        patch({
                          properties: [
                            ...model.properties,
                            create(PropertyDefSchema, {
                              key:
                                "relation_" + crypto.randomUUID().slice(0, 6),
                              valueType: "relation",
                            }),
                          ],
                        })
                      }
                    >
                      <Plus size={15} /> 添加关联
                    </button>
                  )}
                </div>
              </section>
            );
          })}
          {report && (
            <div role="status">
              {report.warnings.join("、") || "未发现破坏性变更"}
              {report.impactedPageKeys.length > 0 && (
                <p>影响页面 {report.impactedPageKeys.join("、")}</p>
              )}
            </div>
          )}
          <div className="row">
            <button
              className="btn btn-primary"
              disabled={busy || !draft || !!report?.impactedPageKeys.length}
              onClick={submit}
            >
              {current && !report ? "检查变更" : "保存蓝图"}
            </button>
            <button
              onClick={() => {
                change(null);
                diff.reset();
              }}
            >
              放弃修改
            </button>
            {current && (
              <ConfirmDelete
                name={current.title}
                label="删除类型"
                className="btn btn-danger"
                onDelete={() => remove.mutate({ id })}
              />
            )}
          </div>
        </fieldset>
      ) : (
        <div className="empty-box">请选择或新建页面类型</div>
      )}
    </div>
  );
}

import { Plus, X } from "lucide-react";
import type { MetaSchema, PropertyDef } from "@gen/metaschema/v1/metaschema_pb";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import type { Classification } from "@gen/source/v1/source_pb";
import {
  attributeRows,
  attributeValues,
  packValues,
  selectedPoint,
  type AttributeRow,
} from "../data/attributeValues";
import { reorder, updateAt } from "../data/orderDraft";
import { choiceTitles } from "../data/questionTitle";
import { OwnerPicker } from "./OrderedSets";
import { linkedTopic } from "../data/relationKeys";
import { MemberField } from "./MemberField";
import "../styles/blueprint.css";

type Props = {
  item: Classification;
  schema: MetaSchema;
  types: MetaSchema[];
  pages: PageListing[];
  set: (key: string, value: string) => void;
};

function suggestions(field: PropertyDef, types: MetaSchema[]) {
  if (field.valueType === "relation") {
    const target = types.find((t) => t.id === field.targetType);
    return (target?.instanceList || "")
      .split("\n")
      .map((v) => v.split("|")[0] || "")
      .filter(Boolean);
  }
  return field.options.split("\n").filter(Boolean);
}

function Attribute({
  item,
  schema,
  types,
  pages,
  set,
  field,
  title,
}: Props & { field: PropertyDef; title: string }) {
  const source = item.values[field.key];
  const values = attributeRows(source);
  const rows = values.length ? values : [{ value: "" }];
  const ordered =
    field.valueType === "ordered_set" || field.valueType === "range";
  const relation = schema.properties.find(
    (p) => p.key === field.refRelationProp.split(".")[0],
  );
  const sources = relation ? attributeValues(item.values[relation.key]) : [];
  const listId = "choices-" + item.key + field.key;
  const choices = suggestions(field, types);
  const store = (next: AttributeRow[]) => set(field.key, packValues(next));
  return (
    <section className="attribute-input" aria-label={title}>
      <span>
        {title}
        {field.required ? " *" : ""}
      </span>
      {rows.map((row, i) => {
        const selected = row.point ? selectedPoint(row) : "";
        const linked =
          field.valueType === "relation"
            ? linkedTopic(row.value, field.targetType, pages)
            : "";
        const edit = (next: AttributeRow) => store(updateAt(rows, i, next));
        const paired = relation && (sources.length > 1 || !!row.owner);
        const label = title + (rows.length > 1 ? " " + (i + 1) : "");
        return (
          <div className="attribute-pair" key={i}>
            {paired && (
              <OwnerPicker
                space={schema.spaceId}
                id={row.owner || ""}
                pages={pages}
                pick={(owner) => edit({ ...row, owner })}
                locked={false}
                types={types}
                targetType={relation.targetType}
              />
            )}
            {field.valueType === "relation" && (
              <OwnerPicker
                space={schema.spaceId}
                label={label + " · 从目录选择"}
                placeholder="从目录选择"
                id={linked}
                pages={pages}
                types={types}
                targetType={field.targetType}
                pick={(value) => edit({ value })}
                locked={false}
                identify={true}
              />
            )}
            {ordered ? (
              <MemberField
                field={field}
                model={schema}
                types={types}
                pages={pages}
                label={label}
                value={selected}
                placeholder="选择对象、分支和成员"
                original={row.value}
                pick={(choice) => edit(choice?.row || { value: "" })}
              />
            ) : (
              !linked && (
                <input
                  aria-label={label}
                  className="input grow"
                  type={field.valueType === "date" ? "date" : "text"}
                  list={choices.length ? listId : undefined}
                  value={row.value}
                  placeholder={
                    field.valueType === "relation"
                      ? "页面名称或别名"
                      : field.multiple
                        ? "每项单独填写"
                        : "填写原值"
                  }
                  onChange={(e) => edit({ ...row, value: e.target.value })}
                />
              )
            )}
            {(rows.length > 1 || row.owner || row.point || linked) && (
              <button
                type="button"
                className="icon-btn"
                aria-label={"移除" + label}
                onClick={() => store(reorder(rows, i))}
              >
                <X size={14} />
              </button>
            )}
          </div>
        );
      })}
      {!!choices.length && (
        <datalist id={listId}>
          {choices.map((v) => (
            <option key={v} value={v} />
          ))}
        </datalist>
      )}
      {field.multiple && (
        <button
          type="button"
          className="plain-action secondary"
          disabled={rows.some((row) => !row.value.trim())}
          onClick={() => store([...rows, { value: "" }])}
        >
          <Plus size={14} />
          添加一项
        </button>
      )}
    </section>
  );
}
export function AttributeFields(props: Props) {
  const titles = choiceTitles(props.schema.properties);
  return props.schema.properties.map((f) => (
    <Attribute
      key={f.key}
      field={f}
      title={titles.get(f.key) || f.key}
      {...props}
    />
  ));
}

import { propertyControl, orderedProperty } from "@client/wiki/rules";
import { RemoveRow, AddRow } from "../components/controls";
import { X } from "lucide-react";
import type { MetaSchema, PropertyDef } from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import type { Classification } from "@client/source/v1/source_pb";
import {
  attributeRows,
  attributeValues,
  packValues,
  selectedPoint,
  type AttributeRow,
} from "../data/attributeValues";
import { bind, editRows, suggestions, topicNames } from "./draftFields";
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
  const ordered = orderedProperty(field.valueType);
  const control = propertyControl(field.valueType);
  const relation = schema.properties.find(
    (p) => p.key === field.refRelationProp.split(".")[0],
  );
  const sources = relation ? attributeValues(item.values[relation.key]) : [];
  const listId = "choices-" + item.key + field.key;
  const choices =
    control === "relation"
      ? topicNames(types.find((t) => t.id === field.targetType))
      : field.options.split("\n").filter(Boolean);
  const edits = editRows<AttributeRow>(rows, (next) =>
    set(field.key, packValues(next)),
  );
  const picker = { space: schema.spaceId, pages, types };
  return (
    <section className="attribute-input" aria-label={title}>
      <span>
        {title}
        {field.required ? " *" : ""}
      </span>
      {rows.map((row, i) => {
        const selected = row.point ? selectedPoint(row) : "";
        const linked =
          control === "relation"
            ? linkedTopic(row.value, field.targetType, pages)
            : "";
        const { replace: edit, remove, patch } = edits.at(i);
        const paired = relation && (sources.length > 1 || !!row.owner);
        const label = title + (rows.length > 1 ? " " + (i + 1) : "");
        return (
          <div className="attribute-pair" key={i}>
            {paired && (
              <OwnerPicker
                {...picker}
                id={row.owner || ""}
                pick={(owner) => patch({ owner })}
                targetType={relation.targetType}
              />
            )}
            {control === "relation" && (
              <OwnerPicker
                {...picker}
                label={label + " · 从目录选择"}
                placeholder="从目录选择"
                id={linked}
                targetType={field.targetType}
                pick={(value) => edit({ value })}
                identify
              />
            )}
            {ordered ? (
              <MemberField
                {...{ field, types, pages, label }}
                model={schema}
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
                  type={control === "date" ? "date" : "text"}
                  list={choices.length ? listId : undefined}
                  placeholder={
                    control === "relation"
                      ? "页面名称或别名"
                      : field.multiple
                        ? "每项单独填写"
                        : "填写原值"
                  }
                  {...bind(row.value, (value) => patch({ value }))}
                />
              )
            )}
            {(rows.length > 1 || row.owner || row.point || linked) && (
              <RemoveRow icon={X} label={"移除" + label} onClick={remove} />
            )}
          </div>
        );
      })}
      {!!choices.length && suggestions(listId, choices)}
      {field.multiple && (
        <AddRow
          size={14}
          disabled={rows.some((row) => !row.value.trim())}
          onClick={() => edits.insert({ value: "" })}
        >
          添加一项
        </AddRow>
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

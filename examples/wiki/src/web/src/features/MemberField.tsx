import { useState } from "react";
import type { MetaSchema, PropertyDef } from "@gen/metaschema/v1/metaschema_pb";
import type { PageListing } from "@gen/wiki/v1/wiki_pb";
import { pointOptions } from "../data/attributeValues";
import { collections, ownerType, visibleCollections } from "../data/orderDraft";
import { MemberOptions, OwnerPicker } from "./OrderedSets";

type Choice = ReturnType<typeof pointOptions>[number];
type Props = {
  field: PropertyDef;
  model: MetaSchema;
  types: MetaSchema[];
  pages: PageListing[];
  label: string;
  placeholder: string;
  value: string;
  original?: string;
  pick: (choice?: Choice) => void;
};

function selectedOwner(value: string): string {
  if (!value) return "";
  try {
    const selected: unknown = JSON.parse(value);
    if (
      selected &&
      typeof selected === "object" &&
      "owner" in selected &&
      typeof selected.owner === "string"
    )
      return selected.owner;
  } catch {
    // Stale display text cannot select an object by name.
  }
  return "";
}

export function MemberField({
  field,
  model,
  types,
  pages,
  label,
  placeholder,
  value,
  original,
  pick,
}: Props) {
  const [focused, focus] = useState("");
  const sets = collections(model, types).filter(
    (s) => s.id === field.orderedSetId,
  );
  const target = ownerType(field, model);
  const { many, allowed, owner } = visibleCollections(
    sets,
    [],
    selectedOwner(value) || focused,
  );
  const options = pointOptions(field, types, many ? owner : undefined);
  const valid = options.some((option) => option.key === value);
  return (
    <>
      {many && (
        <OwnerPicker
          space={model.spaceId}
          pages={pages}
          label={label + "所属对象"}
          types={types}
          targetType={target}
          allowed={allowed}
          id={owner}
          locked={false}
          pick={(id) => {
            focus(id);
            if (value && id !== owner) pick();
          }}
        />
      )}
      <select
        className="input grow"
        aria-label={label}
        value={value}
        disabled={many && !owner && !value}
        onChange={(e) => pick(options.find((v) => v.key === e.target.value))}
      >
        <option value="">
          {many && !owner ? "请先选择所属对象" : placeholder}
        </option>
        {value && !valid && (
          <option disabled value={value}>
            {original ? "请重新核对 · " + original : "原成员已变化，请重新选择"}
          </option>
        )}
        <MemberOptions
          items={options}
          value={value}
          targetType={target}
          space={model.spaceId}
          pages={pages}
        />
      </select>
    </>
  );
}

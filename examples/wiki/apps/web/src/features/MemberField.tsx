import { useState } from "react";
import type { MetaSchema, PropertyDef } from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import { pointOptions } from "../data/attributeValues";
import { collections, ownerType, visibleCollections } from "../data/orderDraft";
import { select } from "./draftFields";
import { useMemberTitles, OwnerPicker } from "./OrderedSets";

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

export function MemberField(props: Props) {
  const { field, model, types, pages, label, value, pick } = props;
  const space = model.spaceId;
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
  const titles = useMemberTitles(space, pages, options, target);
  const missing = options.some((o) => o.key === value)
    ? "请核对所属对象与成员"
    : props.original
      ? "请重新核对 · " + props.original
      : "原成员已变化，请重新选择";
  const choose = (id: string) => pick(options.find((o) => o.key === id));
  return (
    <>
      {many && (
        <OwnerPicker
          {...{ space, pages, types, allowed }}
          label={label + "所属对象"}
          targetType={target}
          id={owner}
          pick={(id) => {
            focus(id);
            if (value && id !== owner) pick();
          }}
        />
      )}
      {select(label, value, choose, titles, {
        inline: "grow",
        empty: many && !owner ? "请先选择所属对象" : props.placeholder,
        disabled: many && !owner && !value,
        missing,
        disableMissing: true,
      })}
    </>
  );
}

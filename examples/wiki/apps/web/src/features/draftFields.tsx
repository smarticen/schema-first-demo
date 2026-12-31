import type { ComponentProps } from "react";
import { CheckField, NamedOptions, SelectField } from "../components/controls";
import type { MetaSchema, PropertyDef } from "@client/metaschema/v1/metaschema_pb";
import type { PageListing } from "@client/wiki/v1/wiki_pb";
import type { Moves } from "../data/mergeDefinitions";
import { reorder, updateAt } from "../data/orderDraft";

export type Blueprint = Binding<MetaSchema> & {
  types: MetaSchema[];
  pages: PageListing[];
  published: MetaSchema[];
  moves?: Moves;
};
export type PropertyEditor = Binding<PropertyDef> & { blueprint: Blueprint };

export type Binding<T> = { item: T; patch(values: Partial<T>): void };
export type Row<T> = Binding<T> & { remove(): void; replace(next: T): void };

// Keep the full immutable draft behind each row, even for paginated editors.
export function editRows<T>(
  items: T[],
  write: (next: T[]) => void,
  focus?: (index: number) => void,
) {
  const size = items.length;
  function insert(value: T, index = size) {
    focus?.(index);
    const next = items.slice();
    next.splice(index, 0, value);
    write(next);
  }
  function at(index: number) {
    const item = items[index]!;
    const replace = (next: T) => write(updateAt(items, index, next));
    function move(delta?: number) {
      const next = reorder(items, index, delta);
      focus?.(
        delta === undefined ? Math.min(index, next.length - 1) : index + delta,
      );
      write(next);
    }
    return {
      item,
      replace,
      patch: (fields: Partial<T>) => replace({ ...item, ...fields }),
      remove: () => move(),
      move,
      index,
      size,
    };
  }
  return { insert, at };
}

export function bind(value: string, change: (v: string) => void) {
  return {
    value,
    onChange: (e: { target: { value: string } }) => change(e.target.value),
  };
}

export function check(
  label: string,
  checked: boolean,
  change: (value: boolean) => void,
  disabled = false,
  key?: string,
) {
  return (
    <CheckField
      key={key}
      {...{ checked, disabled }}
      onChange={(e) => change(e.target.checked)}
    >
      {label}
    </CheckField>
  );
}

type Choices =
  ComponentProps<typeof NamedOptions>["items"] | Map<string, string>;
type SelectOptions = {
  empty?: string;
  missing?: string;
  disabled?: boolean;
  inline?: true | "grow";
  name?: string;
  key?: string;
  disableMissing?: boolean;
};

// Keep a stale identity visible until the user explicitly chooses a replacement.
export function select(
  label: string,
  value: string,
  change: (v: string) => void,
  items: Choices,
  opts: SelectOptions = {},
) {
  const { empty, missing, disableMissing } = opts;
  const props = { ...bind(value, change), disabled: opts.disabled };
  const choices =
    items instanceof Map
      ? Array.from(items, ([id, label]) => ({ id, label }))
      : items;
  const known = choices?.some((item) => item.id === value);
  const options = (
    <>
      {empty !== undefined && <option value="">{empty}</option>}
      <NamedOptions items={choices} />
      {value && missing && !known && (
        <option value={value} disabled={disableMissing}>
          {missing}
        </option>
      )}
    </>
  );
  const className = opts.inline === "grow" ? "input grow" : "input";
  return opts.inline ? (
    <select {...props} className={className} aria-label={label}>
      {options}
    </select>
  ) : (
    <SelectField key={opts.key} label={label} aria-label={opts.name} {...props}>
      {options}
    </SelectField>
  );
}
export function topicNames(schema?: MetaSchema) {
  return (schema?.instanceList || "")
    .split("\n")
    .map((line) => line.split("|")[0] || "")
    .filter(Boolean);
}
export function suggestions(id: string, options: string[]) {
  return (
    <datalist id={id}>
      {options.map((v) => (
        <option key={v} value={v} />
      ))}
    </datalist>
  );
}
// Individual keys and the controlled value must come from the same field.
export function fields<T>({ item, patch }: Binding<T>) {
  return <K extends keyof T>(key: K) => {
    function write(value: T[K]) {
      const delta: Partial<T> = {};
      delta[key] = value;
      patch(delta);
    }
    return [item[key], write] as const;
  };
}

export function checklist(
  ids: Iterable<string>,
  write: (next: string[]) => void,
  disabled = false,
) {
  const selected = new Set(ids);
  return (id: string, label: string) =>
    check(
      label,
      selected.has(id),
      (on) => {
        const next = new Set(selected);
        if (on) next.add(id);
        else next.delete(id);
        write([...next]);
      },
      disabled,
      id,
    );
}

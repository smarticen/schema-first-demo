/** @jsxRuntime automatic */
import { createContext, useRef, useState, type ReactNode, type SubmitEvent } from "react";
import { create, type DescField, type DescMessage, type DescMethodUnary, type JsonObject, type MessageShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, type UseMutationOptions } from "@connectrpc/connect-query";
import type { Validator } from "@bufbuild/protovalidate";
import { FeatureSet_FieldPresence } from "@bufbuild/protobuf/wkt";

import type { Principal } from "../rpc.js";

export const Identity = createContext<Principal | null | undefined>(undefined);
export type Mode = "list" | "detail" | "create" | "edit";
export type PageRoute = {
  id: string; scope: string; mode: Mode;
  open: (next: Mode, id?: string) => void;
  related: (id: string) => ReactNode;
};

let validator: Validator | undefined;
export async function validate<D extends DescMessage>(schema: D, message: MessageShape<D>) {
  validator ??= (await import("@bufbuild/protovalidate")).createValidator();
  const result = validator.validate(schema, message);
  if (result.kind !== "valid") throw result.error;
}

// Validate the complete request (including fields supplied outside the form)
// before Connect sends it. Leave cache and session policy to the caller.
export function useValidatedMutation<I extends DescMessage, O extends DescMessage>(
  method: DescMethodUnary<I, O>,
  options: Omit<UseMutationOptions<I, O>, "onMutate" | "mutationFn"> = {},
) {
  return useMutation(method, {
    ...options,
    async onMutate(input) {
      try {
        await validate(method.input, create(method.input, input));
      } catch (error) {
        throw ConnectError.from(error, Code.InvalidArgument);
      }
    },
  });
}

export type Choice = { value: string; label: string };
export type Column<K extends string = string> = {
  key: K;
  descriptor: DescField;
  label: string;
  kind: string;
  required?: boolean;
  presenceOnly?: boolean;
  immutable?: boolean;
  output?: boolean;
  multiline?: boolean;
  multiple?: boolean;
  optionalBoolean?: boolean;
  min?: number;
  max?: number;
};

export function display(value: unknown): string {
  if (typeof value === "boolean") return value ? "是" : "否";
  if (Array.isArray(value)) return value.join("、");
  return String(value ?? "");
}

// The browser returns selected options in DOM order. Keep the stored order and
// retain references which are no longer in the visible set (e.g. old revisions).
function options(current: string[], choices: readonly Choice[]) {
  const all = new Map(current.map(id => [id, id]));
  for (const choice of choices) all.set(choice.value, choice.label);
  return Array.from(all, ([id, label]) => <option key={id} value={id}>{label}</option>);
}

function Input({ field, value, label, placeholder, choices, report, editing }: {
  field: Column; editing: boolean; value: unknown; label: string; placeholder?: string;
  choices?: readonly Choice[]; report: (message: string) => void;
}) {
  // An untouched control is outside the update mask. An explicitly present
  // scalar may have the default value even when presence is required.
  const nonZero = field.required && !field.presenceOnly;
  const common = { name: field.key, "aria-label": label, required: !editing && nonZero,
    className: "input w-full rounded-md border border-neutral-300 bg-white px-3 py-2" };
  if (field.optionalBoolean) {
    return <select {...common} defaultValue={String(value ?? "")}>
      <option value="">请选择</option><option value="true">是</option><option value="false">否</option>
    </select>;
  }
  if (choices) {
    const current = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
    return <select {...common} multiple={field.multiple} defaultValue={field.multiple ? current : current[0] ?? ""}>
      {!field.multiple && <option value="">请选择</option>}
      {options(current, choices)}
    </select>;
  }
  if (field.kind === "bool") {
    return <input name={field.key} aria-label={label} required={common.required} type="checkbox" className="-order-1 size-4" defaultChecked={value === true} />;
  }
  const props = { ...common, defaultValue: String(value ?? ""), placeholder };
  if (field.kind !== "string") {
    return <input {...props} type="number" step={field.kind === "float" || field.kind === "double" ? "any" : 1} />;
  }
  function check(text: string) {
    const n = Array.from(field.multiline ? text : text.trim()).length;
    report(nonZero && !n ? label + "不能为空"
      : field.max !== undefined && n > field.max ? "最多 " + field.max + " 字"
      : field.min !== undefined && n > 0 && n < field.min ? "至少 " + field.min + " 字" : "");
  }
  return field.multiline
    ? <textarea {...props} rows={5} onChange={e => check(e.currentTarget.value)} />
    : <input {...props} onChange={e => check(e.currentTarget.value)} />;
}

function changed(a: unknown, b: unknown) {
  if (Array.isArray(a) && Array.isArray(b)) return a.length !== b.length || a.some((v, i) => v !== b[i]);
  return a !== b;
}

// Only allow listed resource fields. Even a structurally compatible object
// with extra server-owned properties cannot add those properties to a request.
export function assign<T, K extends keyof T & string>(
  target: T, fields: readonly Column<K>[], input: Partial<Pick<T, K>>, except?: JsonObject,
) {
  const paths: string[] = [];
  for (const { key, descriptor } of fields) {
    const value = input[key];
    if (value === undefined || (except && descriptor.jsonName in except)) continue;
    target[key] = value;
    paths.push(descriptor.name);
  }
  return paths;
}

export function changes<T, K extends keyof T & string>(
  fields: readonly Column<K>[], value: T, draft: T, raw: JsonObject,
) {
  const patch: Partial<Pick<T, K>> = {};
  for (const { key, descriptor } of fields) {
    if (descriptor.jsonName in raw && changed(value[key], draft[key])) patch[key] = draft[key];
  }
  return patch;
}

export function Fields<K extends string>({ columns, current, initial, labels, placeholders, choices, submitLabel,
  className, children, save, onCancel }: {
  columns: readonly Column<K>[];
  current?: Partial<Record<K, unknown>>;
  // Complete submissions can also have a typed draft. The caller merges
  // untouched initial values, avoiding normalization by the browser.
  initial?: Partial<Record<K, unknown>>;
  labels?: Partial<Record<K, string>>;
  placeholders?: Partial<Record<K, string>>;
  choices?: Partial<Record<K, readonly Choice[]>>;
  submitLabel?: ReactNode;
  className?: string;
  children?: ReactNode;
  save: (raw: JsonObject) => Promise<void>;
  onCancel?: () => void;
}) {
  // Avoid sending untouched controls normalized by the browser (CRLF, defaults, selections).
  const touched = useRef(new Set<string>());
  const [issues, setIssues] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (submitting.current || Object.values(issues).some(Boolean)) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    const raw: JsonObject = Object.create(null);
    submitting.current = true;
    setError("");
    setBusy(true);
    try {
      for (const field of columns) {
        if ((current || initial) && !touched.current.has(field.key)) continue;
        const text = String(data.get(field.key) ?? "");
        const value = field.multiline ? text : text.trim();
        if (field.required && !field.presenceOnly && !value) throw new Error((labels?.[field.key] ?? field.label) + "不能为空");
        if (initial && !value && field.kind !== "string" && (field.kind !== "bool" || field.optionalBoolean)) {
          // Clearing an explicitly present number or tri-state boolean unsets it.
          raw[field.descriptor.jsonName] = null;
          continue;
        }
        if (!initial && !field.required && field.descriptor.presence === FeatureSet_FieldPresence.EXPLICIT && current?.[field.key] == null && !value && !field.multiple) continue;
        raw[field.descriptor.jsonName] = field.multiple ? data.getAll(field.key).map(String)
          : field.optionalBoolean ? value === "true"
          : field.kind === "bool" ? data.has(field.key)
          : field.kind === "string" ? value : value || "0";
      }
      await save(raw);
      if (!current) {
        form.reset();
        touched.current.clear();
      }
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }
  return (
    <form className={className ?? "grid gap-4"} onSubmit={submit} aria-busy={busy} inert={busy}
      onChange={e => touched.current.add(e.target.name)}
      onKeyDown={e => { if (!busy && e.key === "Escape") onCancel?.(); }}>
      {columns.map(field => {
        const key = field.key;
        const label = labels?.[key] ?? field.label;
        return <label key={key} data-field={key} className={field.kind === "bool" ? "field flex items-center gap-2 text-sm" : "field grid gap-1 text-sm"}>
          <span data-label="">{label}</span>
          <Input field={field} editing={!!current} value={(current ?? initial)?.[key]} label={label} placeholder={placeholders?.[key]}
            choices={choices?.[key]} report={message => setIssues(old => ({ ...old, [key]: message }))} />
          {issues[key] && <span role="alert" className="text-sm text-red-700">{issues[key]}</span>}
        </label>;
      })}
      {children}
      {error && <p role="alert" className="text-sm text-red-700">{error}</p>}
      <div className="flex items-center justify-end gap-3">
        {onCancel && <button type="button" disabled={busy} onClick={onCancel}>取消</button>}
        <button type="submit" className="btn btn-primary rounded-md bg-neutral-900 px-4 py-2 text-white disabled:opacity-50"
          disabled={busy || Object.values(issues).some(Boolean)}>{submitLabel ?? (current ? "保存" : "新建")}</button>
      </div>
    </form>
  );
}

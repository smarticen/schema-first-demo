import { create, type Message, toJsonString } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { ArrowUpRight, Pencil, Plus, X } from "lucide-react";
import { AlertDialog, Dialog, Switch } from "radix-ui";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { Button } from "@/components/ui/button.js";
import {
  childrenOf,
  dateFormat,
  type Field,
  InvalidField,
  type Model,
  models,
  nameFor,
  readForm,
  referenced,
  textFor,
} from "./fields.js";
import type { ResourceRecord } from "./gen/resource.js";
import { Picker } from "./picker.js";
import { ReferenceName, useClient } from "./records.js";
import { href, type Panel as RoutePanel, type Scope } from "./routes.js";

export type Panel = RoutePanel | { kind: "delete"; record: ResourceRecord };

export type Change =
  | { kind: "create"; value: Message; key: string }
  | { kind: "update"; value: Message; paths: string[] }
  | { kind: "delete"; id: string };

type Actions = {
  model: Model;
  scope?: Scope;
  submit: (change: Change) => void;
  close: () => void;
  pending: boolean;
  error: string;
};

function Input({
  field,
  value,
  prefilled,
  error,
  changed,
}: {
  field: Field;
  value: string;
  prefilled: boolean;
  error?: string;
  changed: () => void;
}) {
  const id = `field-${field.name}`;
  const label = (
    <label className="font-medium wrap-anywhere" htmlFor={id}>
      {field.label}
      {field.required && (
        <span aria-hidden="true" className="ml-1 text-destructive">
          *
        </span>
      )}
    </label>
  );
  if (field.kind === "bool") {
    return (
      <div className="flex min-h-12 items-center justify-between gap-4">
        {label}
        <Switch.Root
          id={id}
          name={field.name}
          required={field.required}
          defaultChecked={value === "true"}
          className="relative h-7 w-12 shrink-0 cursor-pointer rounded-full bg-input p-1
            after:absolute after:-inset-y-2 after:inset-x-0 data-[state=checked]:bg-primary"
        >
          <Switch.Thumb className="block size-5 rounded-full bg-card motion-safe:transition-transform data-[state=checked]:translate-x-5" />
        </Switch.Root>
      </div>
    );
  }

  const control = {
    id,
    name: field.name,
    required: field.required,
    defaultValue: value,
    className: "task-input",
    "aria-invalid": Boolean(error),
    "aria-describedby": error ? `${id}-error` : undefined,
  };
  const integer64 = field.kind === "int64" || field.kind === "uint64";
  const date = field.kind === "timestamp";
  return (
    <div className="grid min-w-0 gap-1.5">
      {label}
      {field.reference ? (
        <Picker field={field} initial={value} error={error} changed={changed} prefilled={prefilled} />
      ) : field.kind === "string" &&
        (value.includes("\n") || /^(description|content|notes|body)$/.test(field.name)) ? (
        <textarea {...control} rows={3} />
      ) : (
        <input
          {...control}
          type={date ? "datetime-local" : integer64 || field.kind === "string" ? "text" : "number"}
          inputMode={field.kind === "uint64" ? "numeric" : undefined}
          step={date ? "0.001" : field.kind === "float" || field.kind === "double" ? "any" : undefined}
        />
      )}
      {error && (
        <p role="alert" id={`${id}-error`} className="text-sm text-destructive">
          {error}
        </p>
      )}
    </div>
  );
}

function Form({
  model,
  scope,
  original,
  submit,
  close,
  pending,
  error,
}: Actions & { original?: ResourceRecord }) {
  const [invalid, setInvalid] = useState<InvalidField>();
  const [initial] = useState(() => original ?? create(model.schema));
  const request = useRef<{ payload: string; key: string } | undefined>(undefined);
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    form.current
      ?.querySelector<HTMLElement>(
        'input:not([type="hidden"]), textarea, [role="switch"], [aria-haspopup="dialog"]',
      )
      ?.focus();
  }, []);
  return (
    <form
      ref={form}
      className="flex min-h-0 flex-col"
      method="post"
      onChange={() => setInvalid(undefined)}
      onSubmit={(event) => {
        event.preventDefault();
        if (pending) return;
        try {
          const { value, paths } = readForm(new FormData(event.currentTarget), original, model);
          if (original) {
            if (!paths.length) return close();
            submit({ kind: "update", value, paths });
          } else {
            const payload = toJsonString(model.schema, value);
            if (request.current?.payload !== payload) {
              request.current = { payload, key: crypto.randomUUID() };
            }
            submit({ kind: "create", value, key: request.current.key });
          }
        } catch (reason) {
          if (!(reason instanceof InvalidField)) throw reason;
          setInvalid(reason);
          document.getElementById(`field-${reason.field.name}`)?.focus();
        }
      }}
    >
      <div className="-mx-2 min-h-0 scroll-py-2 overflow-y-auto overscroll-contain px-2 py-1.5">
        <fieldset disabled={pending} className="grid min-w-0 gap-4">
          {model.fields
            .filter((field) => !field.outputOnly && !(original && field.immutable))
            .map((field) => (
              <Input
                key={field.name}
                field={field}
                value={!original && scope?.field === field ? scope.id : textFor(initial, field, true)}
                prefilled={!original && scope?.field === field}
                changed={() => setInvalid(undefined)}
                error={invalid?.field === field ? invalid.message : undefined}
              />
            ))}
        </fieldset>
      </div>
      <p role="alert" className="mt-4 text-destructive empty:hidden">
        {error}
      </p>
      <footer className="mt-4 flex shrink-0 justify-end gap-3">
        <Button variant="secondary" disabled={pending} onClick={close}>
          取消
        </Button>
        <Button type="submit" disabled={pending}>
          {pending ? "保存中…" : original ? "保存" : "创建"}
        </Button>
      </footer>
    </form>
  );
}

function Details({ model, record, edit }: { model: Model; record: ResourceRecord; edit: () => void }) {
  const metadata = [
    ["ID", record.id],
    ["创建时间", record.createdAt && dateFormat.format(timestampDate(record.createdAt))],
    ["更新时间", record.updatedAt && dateFormat.format(timestampDate(record.updatedAt))],
  ];
  const { access, granted } = useClient(model);
  const children = childrenOf(model).filter(({ model }) => access.get(model)?.list);
  return (
    <>
      <div className="-mx-2 min-h-0 overflow-y-auto overscroll-contain px-2 py-1">
        <dl className="grid gap-4 wrap-anywhere">
          {model.fields.map((field) => {
            const value = textFor(record, field);
            return (
              <div key={field.name}>
                <dt className="mb-1 text-sm text-muted-foreground">{field.label}</dt>
                <dd className="whitespace-pre-wrap">
                  {field.reference && value ? (
                    <ReferenceName model={referenced(field)} id={value} link />
                  ) : (
                    value || "—"
                  )}
                </dd>
              </div>
            );
          })}
        </dl>
        {children.length > 0 && (
          <nav aria-label="关联记录" className="mt-5 divide-y divide-border rounded-xl bg-muted px-4">
            {children.map(({ model: child, field }) => {
              const scope = { field, id: record.id };
              const multiple = children.some((entry) => entry.model === child && entry.field !== field);
              const title = multiple ? `${child.title} · ${field.label}` : child.title;
              return (
                <div
                  key={`${child.name}.${field.name}`}
                  className="flex items-center justify-between gap-3 text-primary"
                >
                  <Link
                    className="flex min-h-12 flex-1 items-center gap-2 font-semibold wrap-anywhere hover:underline"
                    to={href(child, undefined, scope)}
                  >
                    {title}
                    <ArrowUpRight className="size-4 shrink-0" aria-hidden />
                  </Link>
                  {access.get(child)?.create && !field.outputOnly && (
                    <Link
                      className="flex min-h-12 items-center gap-1 text-sm font-medium hover:underline"
                      aria-label={`新增${title}`}
                      to={href(child, { kind: "create" }, scope)}
                    >
                      <Plus className="size-4" aria-hidden />
                      新增
                    </Link>
                  )}
                </div>
              );
            })}
          </nav>
        )}
        <dl className="mt-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-2 border-t border-border pt-4 text-sm wrap-anywhere">
          {metadata.map(
            ([name, value]) =>
              value && (
                <div key={name} className="contents">
                  <dt className="text-muted-foreground">{name}</dt>
                  <dd>{value}</dd>
                </div>
              ),
          )}
        </dl>
      </div>
      {granted.edit && (
        <footer className="mt-5 flex justify-end">
          <Button onClick={edit}>
            <Pencil aria-hidden />
            编辑
          </Button>
        </footer>
      )}
    </>
  );
}

type Props = Actions & {
  panel: Panel;
  record?: ResourceRecord;
  edit: () => void;
  restoreFocus: (event: Event) => void;
};

export function Editor({ panel, record, edit, restoreFocus, ...actions }: Props) {
  const { pending, error, close, submit, model } = actions;
  const title = models.length > 1 ? model.title : "记录";
  const onOpenChange = (open: boolean) => {
    if (!open && !pending) close();
  };
  if (panel.kind === "delete") {
    return (
      <AlertDialog.Root open onOpenChange={onOpenChange}>
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="modal-backdrop" />
          <AlertDialog.Content className="modal-panel" onCloseAutoFocus={restoreFocus}>
            <AlertDialog.Title className="text-xl font-bold">删除{title}？</AlertDialog.Title>
            <AlertDialog.Description className="mt-3 line-clamp-4 wrap-anywhere">
              {nameFor(panel.record, model)}
            </AlertDialog.Description>
            <p role="alert" className="mt-4 text-destructive empty:hidden">
              {error}
            </p>
            <footer className="mt-6 flex justify-end gap-3">
              <AlertDialog.Cancel asChild>
                <Button variant="secondary" disabled={pending}>
                  取消
                </Button>
              </AlertDialog.Cancel>
              <Button
                variant="destructive"
                disabled={pending}
                onClick={() => submit({ kind: "delete", id: panel.record.id })}
              >
                {pending ? "删除中…" : "删除"}
              </Button>
            </footer>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    );
  }

  return (
    <Dialog.Root open onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="modal-backdrop" />
        <Dialog.Content
          className="modal-panel flex flex-col"
          aria-describedby={undefined}
          onCloseAutoFocus={restoreFocus}
        >
          <header className="mb-3 flex shrink-0 items-center justify-between gap-3">
            <Dialog.Title className="text-xl font-bold wrap-anywhere">
              {panel.kind === "detail"
                ? `${title}详情`
                : panel.kind === "create"
                  ? `新增${title}`
                  : `编辑${title}`}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button variant="ghost" size="icon" aria-label="关闭" disabled={pending}>
                <X aria-hidden />
              </Button>
            </Dialog.Close>
          </header>
          {panel.kind !== "create" && !record ? (
            error ? (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            ) : (
              <p role="status">加载中…</p>
            )
          ) : panel.kind === "detail" && record ? (
            <Details model={model} record={record} edit={edit} />
          ) : (
            <Form key={record?.id ?? "new"} original={record} {...actions} />
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

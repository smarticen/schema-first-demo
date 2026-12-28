import { Check, ChevronsUpDown, X } from "lucide-react";
import { Popover } from "radix-ui";
import { useState } from "react";
import { Button } from "@/components/ui/button.js";
import { type Field, type Model, nameFor, referenced } from "./fields.js";
import { ReferenceName, useClient, usePage } from "./records.js";
import { failure } from "./session.js";

type ChoicesProps = { model: Model; value: string; choose: (id: string) => void };

function Choices({ model, value, choose }: ChoicesProps) {
  const { list, items, pager } = usePage(model);
  if (list.isError) {
    return (
      <div className="flex flex-wrap items-center justify-between gap-2 p-2">
        <p role="alert" className="text-destructive">
          {failure(list.error) || "请求已取消。"}
        </p>
        <Button variant="secondary" onClick={() => void list.refetch()}>
          重试
        </Button>
      </div>
    );
  }
  return (
    <>
      {!items.length && (
        <p role="status" className="p-3 text-muted-foreground">
          {list.isPending ? "加载中…" : "暂无记录"}
        </p>
      )}
      <ul className="min-h-0 overflow-y-auto overscroll-contain p-1">
        {items.map((item) => (
          <li key={item.id}>
            <button
              type="button"
              className="flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-lg px-3 py-2 text-left wrap-anywhere hover:bg-muted focus-visible:-outline-offset-2 aria-pressed:bg-secondary aria-pressed:text-primary"
              aria-pressed={value === item.id}
              onClick={() => choose(item.id)}
            >
              {nameFor(item, model)}
              {value === item.id && <Check aria-hidden className="size-4 shrink-0" />}
            </button>
          </li>
        ))}
      </ul>
      {pager}
    </>
  );
}

type Props = {
  field: Field;
  initial: string;
  prefilled?: boolean;
  error?: string;
  changed: () => void;
};

export function Picker({ field, initial, error, changed, prefilled }: Props) {
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState(initial);
  const target = referenced(field);
  const { granted } = useClient(target);
  const id = `field-${field.name}`;
  function choose(next: string) {
    changed();
    setValue(next);
    setOpen(false);
  }
  return (
    <div className="flex min-w-0 items-center gap-1">
      <input type="hidden" name={field.name} value={value} />
      <Popover.Root open={open} onOpenChange={setOpen} modal>
        <Popover.Trigger
          id={id}
          disabled={!granted.list}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? `${id}-error` : undefined}
          className="task-input flex cursor-pointer items-center justify-between gap-3 text-left wrap-anywhere hover:border-primary"
        >
          {value ? (
            <ReferenceName model={target} id={value} prefilled={prefilled && value === initial} />
          ) : (
            <span className="text-muted-foreground">
              {granted.list ? `选择${field.label}` : "无查看权限"}
            </span>
          )}
          <ChevronsUpDown aria-hidden className="size-4 shrink-0 text-muted-foreground" />
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content
            aria-label={`选择${field.label}`}
            align="start"
            sideOffset={6}
            collisionPadding={12}
            className="z-[60] flex max-h-[min(22rem,var(--radix-popover-content-available-height))] w-[max(18rem,var(--radix-popover-trigger-width))] max-w-[calc(100vw-1.5rem)] flex-col rounded-xl border border-border bg-popover p-1 shadow-xl"
          >
            <Choices model={target} value={value} choose={choose} />
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      {!field.required && value && (
        <Button
          variant="ghost"
          size="icon"
          className="shrink-0"
          aria-label={`清除${field.label}`}
          onClick={() => choose("")}
        >
          <X aria-hidden />
        </Button>
      )}
    </div>
  );
}

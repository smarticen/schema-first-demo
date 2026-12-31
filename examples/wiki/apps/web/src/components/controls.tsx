import { ui } from "@client/pages/actions";
import type { ComponentProps, ReactNode, SubmitEvent } from "react";
import { AlertDialog, Dialog } from "radix-ui";
import {
  X,
  Plus,
  Trash2,
  ChevronUp,
  ChevronDown,
  ArrowUp,
  ArrowDown,
  ChevronLeft,
  ChevronRight,
  type LucideIcon,
} from "lucide-react";
import { useBeforeUnload, useBlocker } from "react-router";

type Choice = { id: string } & ({ title: string } | { label: string });
export function NamedOptions({ items }: { items?: readonly Choice[] }) {
  return items?.map((item) => (
    <option key={item.id} value={item.id}>
      {"title" in item ? item.title : item.label}
    </option>
  ));
}

export function Options({ items }: { items: Record<string, string> }) {
  return Object.entries(items).map(([id, name]) => (
    <option key={id} value={id}>
      {name}
    </option>
  ));
}

type DialogState = { open: boolean; onClose: () => void };
function dialogProps({ open, onClose }: Partial<DialogState>) {
  return {
    open,
    onOpenChange(next: boolean) {
      if (!next) onClose?.();
    },
  };
}

export function ConfirmModal(
  props: Partial<DialogState> & {
    trigger?: ReactNode;
    title: string;
    name: ReactNode;
    action: string;
    tone?: "danger" | "primary";
    onConfirm: () => void;
  },
) {
  const { title, name, action, tone = "danger", onConfirm } = props;
  return (
    <AlertDialog.Root {...dialogProps(props)}>
      {props.trigger}
      <AlertDialog.Portal>
        <AlertDialog.Overlay className="fixed inset-0 z-90 bg-black/40 backdrop-blur-xs" />
        <AlertDialog.Content className="fixed top-1/2 left-1/2 z-100 w-[min(24rem,90vw)] -translate-1/2 rounded-xl bg-(--bg-card) p-6 shadow-xl">
          <AlertDialog.Title className="text-lg font-semibold">
            {title}
          </AlertDialog.Title>
          <AlertDialog.Description className="mt-2 text-(--fg-secondary) wrap-anywhere">
            {name}
          </AlertDialog.Description>
          <div className="mt-6 flex justify-end gap-3">
            <AlertDialog.Cancel className="btn btn-outline">
              取消
            </AlertDialog.Cancel>
            <AlertDialog.Action asChild>
              {ui[tone](action, onConfirm)}
            </AlertDialog.Action>
          </div>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}

export function ConfirmDelete({
  name,
  onDelete,
  label = "删除",
  ...props
}: {
  name: string;
  onDelete: () => void;
  disabled?: boolean;
  label?: string;
  className?: string;
}) {
  return (
    <ConfirmModal
      trigger={
        <AlertDialog.Trigger className="btn btn-danger" {...props}>
          {label}
        </AlertDialog.Trigger>
      }
      title="确认删除？"
      name={name}
      action="删除"
      onConfirm={onDelete}
    />
  );
}

export function PaperDialog(
  props: DialogState & {
    title: ReactNode;
    contentClassName?: string;
    headerClassName?: string;
    titleClassName?: string;
    closeSize?: number;
    children: ReactNode;
  },
) {
  return (
    <Dialog.Root {...dialogProps(props)}>
      <Dialog.Portal>
        <Dialog.Overlay className="scrim" />
        <Dialog.Content
          aria-describedby={undefined}
          className={props.contentClassName ?? "paper-dialog"}
        >
          <div className={props.headerClassName ?? "bar"}>
            <Dialog.Title className={props.titleClassName}>
              {props.title}
            </Dialog.Title>
            <Dialog.Close aria-label="关闭" className="icon-btn">
              <X size={props.closeSize ?? 16} />
            </Dialog.Close>
          </div>
          {props.children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

export function useLeaveGuard(dirty: boolean) {
  const blocker = useBlocker(dirty);
  useBeforeUnload((event) => {
    if (dirty) {
      event.preventDefault();
      event.returnValue = true;
    }
  });
  return blocker;
}

type Click = () => void;

type RowAction = Parameters<typeof ui.icon>[2] & { onClick: Click };
export function AddRow({
  children,
  onClick,
  ...props
}: RowAction & { children: ReactNode }) {
  return ui.secondary(children, onClick, { icon: Plus, ...props });
}

export function RemoveRow({
  label,
  onClick,
  ...props
}: RowAction & { label: string }) {
  return ui.icon(null, onClick, {
    icon: Trash2,
    size: 14,
    "aria-label": label,
    ...props,
  });
}

export function RowTools({
  index,
  size,
  move,
  member = false,
}: {
  index: number;
  size: number;
  move(delta?: number): void;
  member?: boolean;
}) {
  const suffix = member ? "成员 " + (index + 1) : "";
  function action(icon: LucideIcon, label: string, delta?: number) {
    return ui.icon(null, () => move(delta), {
      icon,
      size: member || !delta ? 14 : 15,
      "aria-label": label + suffix,
      title: member ? undefined : label,
      disabled:
        delta !== undefined && (index + delta < 0 || index + delta >= size),
    });
  }
  return (
    <div className={member ? "member-tools" : "field-tools"}>
      {action(member ? ArrowUp : ChevronUp, "上移", -1)}
      {action(member ? ArrowDown : ChevronDown, "下移", 1)}
      {action(Trash2, member ? "删除" : "移除")}
    </div>
  );
}

export function PageTurns({
  previous,
  next,
  label = "",
  mode = "icon",
  children,
}: {
  previous?: Click;
  next?: Click;
  label?: string;
  mode?: "icon" | "text" | "preview" | "rows";
  children?: ReactNode;
}) {
  const text = mode === "text";
  const suffix = mode === "rows" ? "一组行" : "一页" + label;
  const button = text ? ui.outline : mode === "icon" ? ui.icon : ui.plain;
  function turn(direction: "上" | "下", action?: Click) {
    const left = direction === "上";
    const Icon = left ? ChevronLeft : ChevronRight;
    const name = direction + suffix;
    const arrow = <Icon size={mode === "rows" ? 14 : 16} />;
    const content = (
      <>
        {text && !left && name}
        {arrow}
        {text && left && name}
      </>
    );
    return button(content, action, {
      "aria-label": text ? undefined : name,
      disabled: !action,
    });
  }
  return (
    <>
      {turn("上", previous)}
      {children}
      {turn("下", next)}
    </>
  );
}

export function SelectField({
  label,
  ...props
}: ComponentProps<"select"> & { label: ReactNode }) {
  return (
    <label className="control">
      {label}
      <select className="input" {...props} />
    </label>
  );
}

export function InputField({
  label,
  children,
  ...props
}: Omit<ComponentProps<"input">, "label"> & { label: ReactNode }) {
  return (
    <label className="control">
      {label}
      <input className="input" {...props} />
      {children}
    </label>
  );
}

export function CheckField({
  children,
  ...props
}: Omit<ComponentProps<"input">, "type">) {
  return (
    <label className="check">
      <input type="checkbox" {...props} />
      {children}
    </label>
  );
}

// Keep field values on failed writes. A React form action would reset
// uncontrolled inputs when the callback hands off to mutate().
export function submitForm(save: (data: FormData) => void) {
  return (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault();
    save(new FormData(event.currentTarget));
  };
}

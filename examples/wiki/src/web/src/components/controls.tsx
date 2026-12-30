import type { ComponentProps, ReactNode } from "react";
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

function Confirmation({
  title,
  name,
  action,
  tone = "danger",
  onConfirm,
}: {
  title: string;
  name: ReactNode;
  action: string;
  tone?: "danger" | "primary";
  onConfirm: () => void;
}) {
  return (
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
          <AlertDialog.Action
            className={
              tone === "primary" ? "btn btn-primary" : "btn btn-danger"
            }
            onClick={onConfirm}
          >
            {action}
          </AlertDialog.Action>
        </div>
      </AlertDialog.Content>
    </AlertDialog.Portal>
  );
}

export function ConfirmDelete({
  name,
  onDelete,
  disabled,
  label = "删除",
  className,
}: {
  name: string;
  onDelete: () => void;
  disabled?: boolean;
  label?: string;
  className?: string;
}) {
  return (
    <AlertDialog.Root>
      <AlertDialog.Trigger className={className} disabled={disabled}>
        {label}
      </AlertDialog.Trigger>
      <Confirmation
        title="确认删除？"
        name={name}
        action="删除"
        onConfirm={onDelete}
      />
    </AlertDialog.Root>
  );
}

export function ConfirmModal({
  open,
  onClose,
  ...confirmation
}: Parameters<typeof Confirmation>[0] & {
  open: boolean;
  onClose: () => void;
}) {
  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <Confirmation {...confirmation} />
    </AlertDialog.Root>
  );
}

export function PaperDialog({
  open,
  onClose,
  title,
  contentClassName = "paper-dialog",
  headerClassName = "bar",
  titleClassName,
  closeSize = 16,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  contentClassName?: string;
  headerClassName?: string;
  titleClassName?: string;
  closeSize?: number;
  children: ReactNode;
}) {
  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="scrim" />
        <Dialog.Content
          aria-describedby={undefined}
          className={contentClassName}
        >
          <div className={headerClassName}>
            <Dialog.Title className={titleClassName}>{title}</Dialog.Title>
            <Dialog.Close aria-label="关闭" className="icon-btn">
              <X size={closeSize} />
            </Dialog.Close>
          </div>
          {children}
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

type RowAction = ComponentProps<"button"> & {
  icon?: LucideIcon;
  size?: number;
};
export function AddRow({
  children,
  icon: Icon = Plus,
  size = 15,
  ...props
}: RowAction) {
  return (
    <button type="button" className="plain-action secondary" {...props}>
      <Icon size={size} />
      {children}
    </button>
  );
}

export function RemoveRow({
  label,
  size = 14,
  icon: Icon = Trash2,
  ...props
}: RowAction & { label: string }) {
  return (
    <button type="button" className="icon-btn" aria-label={label} {...props}>
      <Icon size={size} />
    </button>
  );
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
  function action(Icon: LucideIcon, label: string, delta?: number) {
    return (
      <button
        type="button"
        className="icon-btn"
        aria-label={label + suffix}
        title={member ? undefined : label}
        disabled={
          delta !== undefined && (index + delta < 0 || index + delta >= size)
        }
        onClick={() => move(delta)}
      >
        <Icon size={member || !delta ? 14 : 15} />
      </button>
    );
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
  function turn(direction: string, action?: Click) {
    const left = direction === "上";
    const Icon = left ? ChevronLeft : ChevronRight;
    const name = direction + (mode === "rows" ? "一组行" : "一页" + label);
    return (
      <button
        type="button"
        className={
          text
            ? "btn btn-outline"
            : mode === "icon"
              ? "icon-btn"
              : "plain-action"
        }
        aria-label={text ? undefined : name}
        disabled={!action}
        onClick={action}
      >
        {text && !left && name}
        <Icon size={mode === "rows" ? 14 : 16} />
        {text && left && name}
      </button>
    );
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

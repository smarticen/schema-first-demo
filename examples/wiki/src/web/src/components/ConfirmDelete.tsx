import { AlertDialog } from "radix-ui";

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

export function Confirmation({
  title,
  name,
  action,
  onConfirm,
}: {
  title: string;
  name: string;
  action: string;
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
          <AlertDialog.Action className="btn btn-danger" onClick={onConfirm}>
            {action}
          </AlertDialog.Action>
        </div>
      </AlertDialog.Content>
    </AlertDialog.Portal>
  );
}

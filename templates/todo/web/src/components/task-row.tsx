import { Check, Pencil, Trash2 } from "lucide-react";
import { AlertDialog, Checkbox, Dialog } from "radix-ui";
import { useId, useState } from "react";
import { Button } from "@/components/ui/button.js";
import type { Todo } from "../gen/todo/v1/todo_pb.js";
import { failure } from "../session.js";
import type { useTodos } from "../use-todos.js";
import { TaskField } from "./task-field.js";

type Props = { todo: Todo } & Pick<ReturnType<typeof useTodos>, "save" | "discard" | "saving">;

function EditTask({ todo, save, saving }: Pick<Props, "todo" | "save" | "saving">) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!saving) {
          setOpen(next);
          setError("");
        }
      }}
    >
      <Dialog.Trigger asChild>
        <Button variant="ghost" size="icon" aria-label={`编辑“${todo.title}”`}>
          <Pencil aria-hidden />
        </Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="modal-backdrop" />
        <Dialog.Content className="modal-panel" aria-describedby={undefined}>
          <Dialog.Title className="mb-4 text-xl font-bold">编辑任务</Dialog.Title>
          <form
            id="edit"
            className="grid gap-4"
            onSubmit={async (event) => {
              event.preventDefault();
              const fields = new FormData(event.currentTarget);
              const title = String(fields.get("title")).trim();
              const content = String(fields.get("content"));
              try {
                await save(todo, {
                  ...(title !== todo.title && { title }),
                  ...(content !== todo.content && { content }),
                });
                setOpen(false);
              } catch (reason) {
                setError(failure(reason));
              }
            }}
          >
            <TaskField name="title" id="title" label="标题" initial={todo.title} />
            <TaskField name="content" id="content" label="备注" initial={todo.content} />
            <p role="alert" className="text-sm text-destructive empty:hidden">
              {error}
            </p>
            <footer className="flex flex-wrap justify-end gap-3">
              <Dialog.Close asChild>
                <Button variant="secondary" disabled={saving}>
                  取消
                </Button>
              </Dialog.Close>
              <Button type="submit" value="save" disabled={saving}>
                保存
              </Button>
            </footer>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

export function TaskRow({ todo, save, discard, saving }: Props) {
  const id = useId();
  const [error, setError] = useState("");
  return (
    <li className="grid min-h-18 grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center">
      <Checkbox.Root
        id={id}
        checked={todo.completed}
        disabled={saving}
        className="peer relative ms-1 grid size-5 cursor-pointer place-items-center rounded-md border border-input
          after:absolute after:-inset-3 data-[state=checked]:border-primary data-[state=checked]:bg-primary"
        onCheckedChange={async (checked) => {
          setError("");
          try {
            await save(todo, { completed: checked === true });
          } catch (reason) {
            setError(failure(reason));
          }
        }}
      >
        <Checkbox.Indicator>
          <Check aria-hidden className="size-4 text-white" strokeWidth={3} />
        </Checkbox.Indicator>
      </Checkbox.Root>
      <label
        htmlFor={id}
        className="flex min-h-12 cursor-pointer flex-col justify-center gap-1 px-3 py-4
        wrap-anywhere peer-data-[state=checked]:text-muted-foreground peer-data-[state=checked]:[&>span]:line-through"
      >
        <span>{todo.title}</span>
        {todo.content && (
          <small className="text-sm whitespace-pre-wrap text-muted-foreground">{todo.content}</small>
        )}
      </label>
      <EditTask todo={todo} save={save} saving={saving} />
      <AlertDialog.Root>
        <AlertDialog.Trigger asChild>
          <Button
            variant="ghost"
            size="icon"
            aria-label={`删除“${todo.title}”`}
            className="hover:bg-red-50 hover:text-destructive"
            disabled={saving}
          >
            <Trash2 aria-hidden />
          </Button>
        </AlertDialog.Trigger>
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="modal-backdrop" />
          <AlertDialog.Content id="remove" className="modal-panel">
            <AlertDialog.Title className="mb-4 text-xl font-bold">删除任务？</AlertDialog.Title>
            <AlertDialog.Description className="wrap-anywhere">{todo.title}</AlertDialog.Description>
            <footer className="mt-6 flex flex-wrap justify-end gap-3">
              <AlertDialog.Cancel asChild>
                <Button variant="secondary">取消</Button>
              </AlertDialog.Cancel>
              <AlertDialog.Action asChild>
                <Button
                  variant="destructive"
                  value="remove"
                  onClick={async () => {
                    setError("");
                    try {
                      await discard(todo.id);
                      if (document.activeElement === document.body)
                        document.getElementById("new-title")?.focus();
                    } catch (reason) {
                      setError(failure(reason));
                    }
                  }}
                >
                  删除
                </Button>
              </AlertDialog.Action>
            </footer>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
      <p role="alert" className="col-span-full pb-2 text-sm text-destructive empty:hidden">
        {error}
      </p>
    </li>
  );
}

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useMutation } from "@connectrpc/connect-query";
import { saveLibraryItem } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import type { LibraryItem } from "@gen/wiki/v1/wiki_pb";
import { Check, Pencil, X } from "lucide-react";
import { message, type WorkspaceProps } from "../app/workspace";
import { requireCurrentAccount } from "../data/api";
import { lostAccess } from "../data/queryAccess";

export type NameDraft = { base: LibraryItem; value: string };

type Props = Pick<WorkspaceProps, "info" | "refresh"> & {
  item: LibraryItem;
  writable: boolean;
  paused?: boolean;
  resume?: NameDraft;
  onDraft?: (draft?: NameDraft) => void;
  // DocumentStatus observes the room sooner than the directory poll.
  roomTitle?: string;
  onBusy?: (busy: boolean) => void;
  onSaved?: () => void;
  // A directory row opens on click, while a heading edits on click.
  row?: { label: string; icon: ReactNode; open: () => void };
};

export function changedName(base: LibraryItem, current: LibraryItem) {
  return (
    current.id !== base.id ||
    current.title !== base.title ||
    current.parent !== base.parent ||
    current.kind !== base.kind ||
    current.etag !== base.etag
  );
}

export default function LibraryName(props: Props) {
  const { info, item, row, writable } = props;
  // A paused connection keeps the open input mounted. Revoking the
  // workspace permission always drops it, including during an outage.
  const canRename = (writable || !!props.paused) && info.can(saveLibraryItem);
  const name = (
    <EditableName
      key={JSON.stringify([info.principal.id, info.id, item.id, canRename])}
      {...props}
      writable={writable && canRename}
      resume={writable && canRename ? props.resume : undefined}
    />
  );
  return row ? (
    <div className="library-row-name">{name}</div>
  ) : (
    <h1 className="doc-title library-heading">{name}</h1>
  );
}

function EditableName(props: Props) {
  const { item, row, roomTitle, writable } = props;
  const [base, edit] = useState(props.resume?.base);
  const trigger = useRef<HTMLButtonElement>(null);
  const restore = useRef(false);
  useLayoutEffect(() => {
    if (!base && restore.current) {
      restore.current = false;
      trigger.current?.focus({ preventScroll: true });
    }
  }, [base]);
  if (base)
    return (
      <NameField
        {...props}
        base={base}
        close={(focus) => {
          props.onDraft?.();
          restore.current = focus;
          edit(undefined);
        }}
      />
    );
  const syncing = roomTitle !== undefined && roomTitle !== item.title;
  const rename = () => edit(item);
  if (row)
    return (
      <>
        <button
          className="lib-file-main"
          title={row.label}
          onClick={row.open}
          ref={trigger}
          aria-keyshortcuts={writable ? "F2" : undefined}
          onKeyDown={(event) => {
            if (writable && event.key === "F2") {
              event.preventDefault();
              rename();
            }
          }}
        >
          {row.icon}
          <span className="truncate">{row.label}</span>
        </button>
        {writable && (
          <button
            className="icon-btn rename-action"
            aria-label={"重命名" + row.label}
            title="重命名 (F2)"
            type="button"
            onClick={rename}
          >
            <Pencil size={14} />
          </button>
        )}
      </>
    );
  if (!writable) return item.title;
  return (
    <button
      className="library-title-trigger"
      type="button"
      ref={trigger}
      title={syncing ? "正在更新目录…" : "点击重命名"}
      disabled={syncing}
      onClick={rename}
    >
      {item.title}
      <Pencil aria-hidden size={16} />
    </button>
  );
}

function NameField({
  base,
  writable,
  resume,
  onDraft,
  item,
  info,
  roomTitle,
  row,
  refresh,
  onBusy,
  onSaved,
  close,
}: Props & { base: LibraryItem; close: (focus: boolean) => void }) {
  const [draft, setDraft] = useState(resume?.value ?? base.title);
  const ref = useRef<HTMLTextAreaElement>(null);
  const mutation = useMutation(saveLibraryItem, {
    networkMode: "always",
    retry: false,
    onMutate: () => requireCurrentAccount(info.principal.id),
  });
  const stale =
    changedName(base, item) ||
    (roomTitle !== undefined && roomTitle !== base.title);
  const title = draft.trim();
  const changed = title !== base.title;
  const invalid = !title || /[\r\n]/.test(title);
  const pending = mutation.isPending;
  const locked = !writable || stale || pending;
  useLayoutEffect(() => {
    ref.current?.focus({ preventScroll: true });
    ref.current?.select();
  }, []);
  useLayoutEffect(() => {
    const box = ref.current;
    if (!box) return;
    box.style.height = "auto";
    box.style.height = box.scrollHeight + "px";
  }, [draft]);
  useLayoutEffect(() => {
    onBusy?.(changed || pending);
    return () => onBusy?.(false);
  }, [onBusy, changed, pending]);
  function save() {
    if (locked || invalid) return;
    if (!changed) return close(true);
    // Use the directory identity and etag from the start of this edit.
    // Do not include a Yjs snapshot or trigger a complete revision.
    mutation.mutate(
      { spaceId: info.id, item: { ...base, title } },
      {
        onSuccess() {
          close(false);
          onSaved?.();
          refresh();
        },
        onError(error) {
          if (lostAccess(error)) close(false);
          refresh();
        },
      },
    );
  }
  const issue = stale
    ? "目录中的名称或位置已变化，请取消后重新编辑"
    : invalid
      ? "名称不能为空或换行"
      : mutation.error && message(mutation.error);
  return (
    <span className="library-name-field" aria-busy={pending}>
      <textarea
        ref={ref}
        rows={1}
        spellCheck={false}
        maxLength={160}
        aria-label={
          row
            ? "目录项名称"
            : item.kind === "folder"
              ? "文件夹名称"
              : "文档标题"
        }
        aria-invalid={!!issue}
        aria-keyshortcuts="Enter Escape"
        placeholder="未命名"
        value={draft}
        readOnly={locked}
        onChange={(e) => {
          if (mutation.error) mutation.reset();
          if (locked) return;
          onDraft?.({ base, value: e.currentTarget.value });
          setDraft(e.currentTarget.value);
        }}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing || e.nativeEvent.keyCode === 229) {
            e.stopPropagation();
            return;
          }
          const shortcut =
            (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s";
          if (e.key !== "Enter" && e.key !== "Escape" && !shortcut) return;
          e.preventDefault();
          e.stopPropagation();
          if (pending || e.repeat) return;
          if (e.key === "Escape") close(true);
          else save();
        }}
      />
      <span className="rename-controls">
        <button
          type="button"
          className="icon-btn"
          title="确认 (Enter)"
          aria-label="确认重命名"
          disabled={invalid || locked}
          onClick={save}
        >
          <Check size={16} />
        </button>
        <button
          type="button"
          className="icon-btn"
          title="取消 (Esc)"
          aria-label="取消重命名"
          disabled={pending}
          onClick={() => close(true)}
        >
          <X size={16} />
        </button>
      </span>
      {issue && <small role="alert">{issue}</small>}
    </span>
  );
}

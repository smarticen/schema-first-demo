import { useEffect, useRef, useState, type PointerEvent } from "react";
import {
  ArrowDown,
  ArrowUp,
  Code2,
  Heading1,
  Table2,
  Lightbulb,
  TriangleAlert,
  type LucideIcon,
  List,
  Pilcrow,
  SquareCheck,
  MessageSquare,
  Plus,
  GripVertical,
  Trash2,
} from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { composingKey } from "./capturedInput";
import {
  blockKinds,
  isCallout,
  formats,
  slashChoices,
  type BlockKind,
} from "../data/blockEditing";
import "../styles/blockActions.css";

const formatIcons = {
  段落: Pilcrow,
  标题: Heading1,
  列表: List,
  待办: SquareCheck,
  代码: Code2,
  表格: Table2,
} satisfies Partial<Record<BlockKind, LucideIcon>>;
export function FormatLabel({
  kind,
  detailed = false,
}: {
  kind: BlockKind;
  detailed?: boolean;
}) {
  const Icon = isCallout(kind)
    ? formats[kind].tone === "warning" ? TriangleAlert : Lightbulb
    : formatIcons[kind];
  if (detailed)
    return (
      <>
        <span className="format-symbol">
          <Icon size={18} />
        </span>
        <span className="format-text">
          {kind}
          <small>{formats[kind].hint}</small>
        </span>
      </>
    );
  return (
    <>
      <Icon size={15} />
      {kind}
    </>
  );
}

type Actions = {
  kind: string;
  index: number;
  total: number;
  insert(kind: string): void;
  remove(): void;
  transform(kind: string): void;
  annotate(): void;
  move?: (destination: number, after: boolean, targetId?: string) => void;
};

// Mount the search state in the portal so reopening always starts unfiltered.
function ActionItems({
  kind,
  index,
  total,
  move,
  transform,
  annotate,
  remove,
  take,
}: Omit<Actions, "insert"> & { take(action: () => void): void }) {
  const [query, search] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const term = query.trim().toLowerCase();
  const types = "转换为".includes(term) ? blockKinds : slashChoices("/" + term);
  const moves = move
    ? (
        [
          ["上移此段", ArrowUp, "⌘ ⇧ ↑", false],
          ["下移此段", ArrowDown, "⌘ ⇧ ↓", true],
        ] as const
      ).filter(([label]) => label.includes(term))
    : [];
  const others = (
    [
      ["评论此段", MessageSquare, annotate],
      ["删除此段", Trash2, remove],
    ] as const
  ).filter(([label]) => label.includes(term));
  const matches = moves.length + others.length;

  return (
    <DropdownMenu.Group
      onKeyDownCapture={(event) => {
        const { key, target, currentTarget } = event;
        if (composingKey(event.nativeEvent)) return;
        const fromInput = target === input.current;
        if (
          !["ArrowUp", "ArrowDown", "Tab"].includes(key) &&
          !(fromInput && key === "Enter")
        )
          return;
        const items = currentTarget.querySelectorAll<HTMLElement>(
          '[role="menuitem"]:not([data-disabled])',
        );
        const backwards =
          key === "ArrowUp" || (key === "Tab" && event.shiftKey);
        const edge = items[backwards ? items.length - 1 : 0];
        if (
          !fromInput &&
          key !== "Tab" &&
          target !== items[backwards ? 0 : items.length - 1]
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        (fromInput ? edge : input.current)?.focus();
      }}
    >
      <label className="action-filter">
        <input
          autoFocus
          ref={input}
          value={query}
          placeholder="搜索操作…"
          aria-label="搜索操作"
          onChange={(event) => search(event.currentTarget.value)}
          onKeyDown={(event) => {
            // Don't let Radix typeahead steal text or IME keystrokes.
            if (event.key !== "Escape") event.stopPropagation();
          }}
        />
      </label>
      {types.length > 0 && <DropdownMenu.Label>转换为</DropdownMenu.Label>}
      {types.map((t) => (
        <DropdownMenu.Item key={t} onSelect={() => take(() => transform(t))}>
          <FormatLabel kind={t} />
          {t === kind ? " ✓" : ""}
        </DropdownMenu.Item>
      ))}
      {types.length > 0 && matches > 0 && <DropdownMenu.Separator />}
      {moves.map(([label, Icon, shortcut, down]) => (
        <DropdownMenu.Item
          key={label}
          disabled={down ? index + 1 === total : index === 0}
          onSelect={() => take(() => move?.(index + (down ? 1 : -1), down))}
        >
          <Icon size={16} />
          {label}
          <kbd aria-hidden="true">{shortcut}</kbd>
        </DropdownMenu.Item>
      ))}
      {moves.length > 0 && others.length > 0 && <DropdownMenu.Separator />}
      {others.map(([label, Icon, action]) => (
        <DropdownMenu.Item
          key={label}
          className={action === remove ? "danger-text" : undefined}
          onSelect={() => take(action)}
        >
          <Icon size={16} />
          {label}
        </DropdownMenu.Item>
      ))}
      {!types.length && !matches && <div role="status">未找到匹配的操作</div>}
    </DropdownMenu.Group>
  );
}

type GripEvent = PointerEvent<HTMLButtonElement>;
type Drag = {
  start: GripEvent;
  root: HTMLElement;
  source: HTMLElement;
  target?: HTMLElement;
  detach: AbortController;
};

function destination({ root, source }: Drag, { clientX, clientY }: GripEvent) {
  const { left, width, right } = root.getBoundingClientRect();
  if (clientX < left - 60 || clientX > right + 8) return;
  const row = document
    .elementFromPoint(left + width / 2, clientY)
    ?.closest<HTMLElement>(".edit-block[data-drop-id]");
  if (!row || row === source || !root.contains(row)) return;
  const bounds = row.getBoundingClientRect();
  row.dataset.place =
    clientY < bounds.top + bounds.height / 2 ? "before" : "after";
  return row;
}

// Keep focus on the new editor when an action replaces the current block.
export function editorPopup(focusMoved: React.RefObject<boolean>) {
  return {
    align: "start" as const,
    sideOffset: 5,
    collisionPadding: 10,
    onCloseAutoFocus(event: Event) {
      if (focusMoved.current) event.preventDefault();
      focusMoved.current = false;
    },
  };
}

export default function BlockTools({ insert, ...actions }: Actions) {
  const { index, move } = actions;
  const targetAfterMenu = useRef(false);
  const [open, toggle] = useState(false);
  const current = useRef<Drag | undefined>(undefined);
  // The same grip opens the menu on a click. Capture the pointer so a
  // release outside the editor never becomes an unintended block drop.
  function cancel() {
    const drag = current.current;
    if (!drag) return;
    drag.detach.abort();
    delete drag.source.dataset.moving;
    if (drag.target) delete drag.target.dataset.place;
    current.current = undefined;
  }
  useEffect(() => cancel, []);
  function press(event: GripEvent) {
    if (
      !move ||
      event.pointerType === "touch" ||
      event.button !== 0 ||
      event.ctrlKey
    )
      return;
    const handle = event.currentTarget;
    const source = handle.closest<HTMLElement>(".edit-block");
    const root = source?.closest<HTMLElement>(".bn-blocks");
    if (!source || !root) return;
    event.preventDefault();
    if (open) return toggle(false);
    handle.setPointerCapture(event.pointerId);
    const detach = new AbortController();
    current.current = { start: event, root, source, detach };
    window.addEventListener(
      "keydown",
      (key) => {
        if (key.key !== "Escape") return;
        key.preventDefault();
        cancel();
      },
      { capture: true, signal: detach.signal },
    );
    window.addEventListener("blur", cancel, { signal: detach.signal });
  }
  function drag(event: GripEvent) {
    const state = current.current;
    if (!state || state.start.pointerId !== event.pointerId) return;
    const { source, start } = state;
    const releasing = event.type === "pointerup";
    if (!source.dataset.moving) {
      if (releasing) {
        cancel();
        return toggle(true);
      }
      if (
        Math.hypot(
          event.clientX - start.clientX,
          event.clientY - start.clientY,
        ) < 5
      )
        return;
      source.dataset.moving = "true";
    }
    if (state.target) delete state.target.dataset.place;
    state.target = destination(state, event);
    if (!releasing) return;
    const { dropId, dropIndex, place } = state.target?.dataset ?? {};
    cancel();
    if (dropId && dropIndex !== undefined)
      move?.(Number(dropIndex), place === "after", dropId);
  }
  function take(action: () => void) {
    targetAfterMenu.current = true;
    action();
  }
  return (
    <div className="block-tools">
      {/* A selection can focus a new Yjs row in the same commit. A modal
          focus trap would pull focus back to the closing portal. */}
      <DropdownMenu.Root modal={false}>
        <DropdownMenu.Trigger
          className="icon-btn"
          aria-label="在此段后添加"
          title="在下方添加区块"
        >
          <Plus size={20} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="popup block-choices"
            aria-labelledby={undefined}
            aria-label="选择区块"
            {...editorPopup(targetAfterMenu)}
          >
            <DropdownMenu.Label>添加区块</DropdownMenu.Label>
            {blockKinds.map((t) => (
              <DropdownMenu.Item
                key={t}
                aria-label={t}
                textValue={t}
                onSelect={() => take(() => insert(t))}
              >
                <FormatLabel kind={t} detailed />
              </DropdownMenu.Item>
            ))}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      <DropdownMenu.Root modal={false} open={open} onOpenChange={toggle}>
        <DropdownMenu.Trigger
          className="icon-btn"
          aria-label={"第 " + (index + 1) + " 段操作"}
          title={move ? "拖动调整顺序，点击打开段落操作" : "打开段落操作"}
          data-grip={!!move || undefined}
          onPointerDown={press}
          onPointerMove={drag}
          onPointerUp={drag}
          onPointerCancel={cancel}
          onLostPointerCapture={cancel}
        >
          <GripVertical size={20} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="popup block-actions"
            {...editorPopup(targetAfterMenu)}
            onEscapeKeyDown={(event) => {
              if (composingKey(event)) event.preventDefault();
            }}
          >
            <ActionItems {...actions} take={take} />
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  );
}

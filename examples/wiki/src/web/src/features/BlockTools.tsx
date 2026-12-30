import { useEffect, useRef, useState, type PointerEvent } from "react";
import {
  ArrowDown,
  ArrowUp,
  Code2,
  Heading1,
  Table2,
  Lightbulb,
  List,
  Pilcrow,
  SquareCheck,
  MessageSquare,
  Plus,
  GripVertical,
  Trash2,
} from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { blockKinds, slashChoices } from "../data/blockEditing";
import "../styles/blockActions.css";

const formatIcons = {
  段落: Pilcrow,
  标题: Heading1,
  列表: List,
  待办: SquareCheck,
  提示: Lightbulb,
  代码: Code2,
  表格: Table2,
};
const hints = {
  段落: "写一段普通文字",
  标题: "标出一个小节",
  列表: "逐项列出要点",
  待办: "添加可勾选的任务",
  提示: "突出一段重要说明",
  代码: "保留空格和缩进",
  表格: "逐格记录和比较数据",
};
export function FormatLabel({
  kind,
  detailed = false,
}: {
  kind: (typeof blockKinds)[number];
  detailed?: boolean;
}) {
  const Icon = formatIcons[kind];
  if (detailed)
    return (
      <>
        <span className="format-symbol">
          <Icon size={18} />
        </span>
        <span className="format-text">
          {kind}
          <small>{hints[kind]}</small>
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
  const up = move && "上移此段".includes(term);
  const down = move && "下移此段".includes(term);
  const comment = "评论此段".includes(term);
  const discard = "删除此段".includes(term);
  const other = comment || discard;

  return (
    <DropdownMenu.Group
      onKeyDownCapture={(event) => {
        const { key, target, currentTarget } = event;
        if (event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229)
          return;
        const fromInput = target === input.current;
        if (
          key !== "ArrowUp" &&
          key !== "ArrowDown" &&
          key !== "Tab" &&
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
      {types.length > 0 && (up || down || other) && <DropdownMenu.Separator />}
      {up && (
        <DropdownMenu.Item
          disabled={index === 0}
          onSelect={() => take(() => move(index - 1, false))}
        >
          <ArrowUp size={16} />
          上移此段<kbd aria-hidden="true">⌘ ⇧ ↑</kbd>
        </DropdownMenu.Item>
      )}
      {down && (
        <DropdownMenu.Item
          disabled={index + 1 === total}
          onSelect={() => take(() => move(index + 1, true))}
        >
          <ArrowDown size={16} />
          下移此段<kbd aria-hidden="true">⌘ ⇧ ↓</kbd>
        </DropdownMenu.Item>
      )}
      {(up || down) && other && <DropdownMenu.Separator />}
      {comment && (
        <DropdownMenu.Item onSelect={() => take(annotate)}>
          <MessageSquare size={16} /> 评论此段
        </DropdownMenu.Item>
      )}
      {discard && (
        <DropdownMenu.Item
          className="danger-text"
          onSelect={() => take(remove)}
        >
          <Trash2 size={16} />
          删除此段
        </DropdownMenu.Item>
      )}
      {!types.length && !up && !down && !other && (
        <div role="status">未找到匹配的操作</div>
      )}
    </DropdownMenu.Group>
  );
}

type Drag = {
  pointer: number;
  x: number;
  y: number;
  root: HTMLElement;
  source: HTMLElement;
  started: boolean;
  target?: HTMLElement;
  detach: AbortController;
};

function clear(drag?: Drag) {
  if (!drag) return;
  drag.detach.abort();
  delete drag.source.dataset.moving;
  if (drag.target) delete drag.target.dataset.place;
}

function mark(drag: Drag, pointerX: number, y: number) {
  if (drag.target) delete drag.target.dataset.place;
  drag.target = undefined;
  const bounds = drag.root.getBoundingClientRect();
  if (pointerX < bounds.left - 60 || pointerX > bounds.right + 8) return;
  const x = bounds.left + bounds.width / 2;
  const target = document
    .elementFromPoint(x, y)
    ?.closest<HTMLElement>(".edit-block[data-drop-id]");
  if (!target || target === drag.source || !drag.root.contains(target)) return;
  const rect = target.getBoundingClientRect();
  target.dataset.place = y < rect.top + rect.height / 2 ? "before" : "after";
  drag.target = target;
}

export default function BlockTools({
  kind,
  index,
  total,
  insert,
  remove,
  transform,
  annotate,
  move,
}: Actions) {
  const targetAfterMenu = useRef(false);
  const [open, toggle] = useState(false);
  const current = useRef<Drag | undefined>(undefined);
  // The same grip opens the menu on a click. Capture the pointer so a
  // release outside the editor never becomes an unintended block drop.
  function cancel() {
    clear(current.current);
    current.current = undefined;
  }
  useEffect(() => cancel, []);
  function press(event: PointerEvent<HTMLButtonElement>) {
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
    current.current = {
      pointer: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      root,
      source,
      started: false,
      detach,
    };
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
  function hover(event: PointerEvent<HTMLButtonElement>) {
    const drag = current.current;
    if (!drag || drag.pointer !== event.pointerId) return;
    if (!drag.started) {
      if (Math.hypot(event.clientX - drag.x, event.clientY - drag.y) < 5)
        return;
      drag.started = true;
      drag.source.dataset.moving = "true";
    }
    mark(drag, event.clientX, event.clientY);
  }
  function release(event: PointerEvent<HTMLButtonElement>) {
    const drag = current.current;
    if (!drag || drag.pointer !== event.pointerId) return;
    if (drag.started) mark(drag, event.clientX, event.clientY);
    // Formatting can replace the editor control while the block remains.
    const target = drag.target;
    const after = target?.dataset.place === "after";
    cancel();
    if (!drag.started) return toggle(true);
    if (!target?.isConnected || !drag.root.contains(target)) return;
    const { dropId, dropIndex } = target.dataset;
    if (dropId && dropIndex !== undefined)
      move?.(Number(dropIndex), after, dropId);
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
            align="start"
            sideOffset={5}
            collisionPadding={10}
            onCloseAutoFocus={(event) => {
              if (targetAfterMenu.current) event.preventDefault();
              targetAfterMenu.current = false;
            }}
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
          onPointerMove={hover}
          onPointerUp={release}
          onPointerCancel={cancel}
          onLostPointerCapture={cancel}
        >
          <GripVertical size={20} />
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            className="popup block-actions"
            collisionPadding={10}
            onEscapeKeyDown={(event) => {
              if (event.isComposing || event.keyCode === 229)
                event.preventDefault();
            }}
            align="start"
            sideOffset={5}
            onCloseAutoFocus={(event) => {
              if (targetAfterMenu.current) event.preventDefault();
              targetAfterMenu.current = false;
            }}
          >
            <ActionItems
              {...{
                kind,
                index,
                total,
                move,
                remove,
                transform,
                annotate,
                take,
              }}
            />
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  );
}

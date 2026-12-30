import { useEffect, useRef, type Dispatch, type SetStateAction } from "react";
import { CornerUpLeft, X } from "lucide-react";
import { focusBlock } from "./LiveText";
import type * as Y from "yjs";
import {
  locateComment,
  type CommentAnchor,
  type LiveComment,
} from "../data/collaboration";
import type { readBlock } from "../data/blockEditing";

export type CommentDraft = { text: string; anchor?: CommentAnchor };
type Props = {
  doc: Y.Doc;
  entries: ReturnType<typeof readBlock>[];
  discussion: LiveComment[];
  author: string;
  writable: boolean;
  draft: CommentDraft;
  setDraft: Dispatch<SetStateAction<CommentDraft>>;
  close: () => void;
};

export default function DocumentComments({
  doc,
  entries,
  discussion,
  author,
  writable,
  draft,
  setDraft,
  close,
}: Props) {
  const composer = useRef<HTMLTextAreaElement>(null);
  const dismiss = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    // The thread follows the entire document on narrow screens. Move to
    // its heading without opening a soft keyboard for users just reading.
    if (!draft.anchor && !matchMedia("(max-width: 1100px)").matches) return;
    const pending = requestAnimationFrame(() => {
      if (draft.anchor && composer.current) return composer.current.focus();
      dismiss.current?.focus({ preventScroll: true });
      dismiss.current?.scrollIntoView({ block: "center", inline: "nearest" });
    });
    return () => cancelAnimationFrame(pending);
  }, [draft.anchor]);

  const blocks = new Map<string, { index: number; text: Y.Text }>();
  entries.forEach((entry, index) => {
    if (entry) blocks.set(entry.id, { index, text: entry.text });
  });
  function locate(anchor: CommentAnchor) {
    const block = blocks.get(anchor.block);
    if (!block) return;
    const span = locateComment(doc, block.text, anchor);
    if (!span) return;
    return { ...block, ...span };
  }
  function jump(anchor: CommentAnchor) {
    const target = locate(anchor);
    const control = document.getElementById("block-" + anchor.block);
    if (!target || !control) return;
    const cells = control
      .closest("tr")
      ?.querySelectorAll<HTMLTextAreaElement>("textarea[data-cell-start]");
    if (cells?.length) {
      const selected = Array.from(cells).find(
        (c) =>
          Number(c.dataset.cellStart) <= target.start &&
          Number(c.dataset.cellEnd) >= target.end,
      );
      if (selected) {
        const offset = Number(selected.dataset.cellStart);
        focusBlock(selected, target.start - offset, target.end - offset);
      } else control.focus();
    } else if (control instanceof HTMLInputElement) {
      control.focus();
    } else {
      if (
        control instanceof HTMLTextAreaElement &&
        control.value !== target.text.toString()
      )
        return;
      focusBlock(control, target.start, target.end);
    }
    control.scrollIntoView({ block: "center", inline: "nearest" });
  }
  function reference(anchor: CommentAnchor) {
    const target = locate(anchor);
    if (!target)
      return <small className="comment-detached">引用内容已移除</small>;
    const { index, text, start, end } = target;
    const excerpt = text
      .toString()
      .slice(start, Math.min(start + 72, end))
      .replace(/\s+/g, " ")
      .trim();
    return (
      <button
        className="comment-jump"
        type="button"
        aria-label={"定位第 " + (index + 1) + " 段"}
        onClick={() => jump(anchor)}
      >
        <CornerUpLeft size={13} />
        <span>第 {index + 1} 段</span>
        {excerpt && <span>{excerpt}</span>}
      </button>
    );
  }
  function send() {
    const text = draft.text.trim();
    if (!writable || !text || (draft.anchor && !locate(draft.anchor))) return;
    const comment: LiveComment = {
      id: crypto.randomUUID(),
      author,
      text,
      at: Date.now(),
    };
    if (draft.anchor) comment.anchor = draft.anchor;
    doc.getArray<LiveComment>("comments").push([comment]);
    setDraft({ text: "" });
    composer.current?.focus();
  }
  return (
    <aside
      id="document-comments"
      className="collab-comments"
      aria-label="文档评论"
      onKeyDown={(event) => {
        if (event.key !== "Escape" || event.nativeEvent.isComposing) return;
        event.preventDefault();
        event.stopPropagation();
        close();
      }}
    >
      <div className="bar">
        <h3>评论</h3>
        <button
          ref={dismiss}
          className="icon-btn"
          onClick={close}
          aria-label="关闭评论"
        >
          <X size={15} />
        </button>
      </div>
      {discussion.length === 0 && (
        <p className="comment-help">
          {writable
            ? "选中文字后按 Ctrl / ⌘ + Alt + M 添加批注，也可以直接评论全文。"
            : "暂无评论"}
        </p>
      )}
      {discussion.map((entry) => (
        <div className="comment-card" key={entry.id}>
          <small>
            {entry.author} · {new Date(entry.at).toLocaleTimeString()}
          </small>
          {entry.anchor && reference(entry.anchor)}
          <p>{entry.text}</p>
        </div>
      ))}
      {writable && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            send();
          }}
        >
          {draft.anchor && (
            <div className="comment-target">
              {reference(draft.anchor)}
              <button
                type="button"
                className="icon-btn"
                aria-label="取消批注定位"
                onClick={() => setDraft({ text: draft.text })}
              >
                <X size={14} />
              </button>
            </div>
          )}
          <textarea
            className="input"
            placeholder="添加评论"
            aria-label="添加评论"
            ref={composer}
            value={draft.text}
            onChange={(event) =>
              setDraft({ ...draft, text: event.target.value })
            }
            onKeyDown={(event) => {
              if (
                event.key === "Enter" &&
                (event.metaKey || event.ctrlKey) &&
                !event.nativeEvent.isComposing &&
                !event.repeat
              ) {
                event.preventDefault();
                send();
              }
            }}
          />
          <button
            type="submit"
            className="btn btn-primary"
            disabled={
              !draft.text.trim() || (!!draft.anchor && !locate(draft.anchor))
            }
          >
            发送
          </button>
        </form>
      )}
    </aside>
  );
}

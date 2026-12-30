import { useId, useLayoutEffect, useRef, useState } from "react";
import { EditorView, keymap, placeholder } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { Braces, TextCursorInput } from "lucide-react";
import { formatted, eraseEmptyRuns, SelectionTools } from "./LiveText";
import {
  inlineLayout,
  markers,
  styleEdit,
  styleKey,
  visibleSlice,
  type Style,
} from "../data/inlineFormat";
import {
  sourceSegments,
  sourceParagraphs,
  replaceSegment,
  isSourceBlock,
  declarationBody,
  type editableClaim,
} from "../data/facts";
import { rangeMembers } from "../data/attributeValues";
import type { WorkspaceInfo } from "../app/workspace";

import { replaceCaption } from "../data/liveIllustration";
import { sourceMedia } from "../data/sourceMedia";
import { ambiguous } from "../data/pipeTable";
import { IllustrationFrame } from "./LiveIllustration";
import "../styles/liveTable.css";

type Input = { value: string; onChange: (value: string) => void };
function SourceProse({
  value,
  onChange,
  compact,
}: Input & { compact?: boolean }) {
  const host = useRef<HTMLDivElement>(null);
  const editor = useRef<EditorView | null>(null);
  const latest = useRef(onChange);
  const [selection, select] = useState<Style[]>();
  function apply(style: Style) {
    const view = editor.current;
    if (!view) return false;
    const { from, to } = view.state.selection.main;
    const change = styleEdit(view.state.doc.toString(), from, to, style);
    if (!change) return false;
    view.dispatch({
      changes: change.changes,
      selection: { anchor: change.range.start, head: change.range.end },
      userEvent: "input.format",
    });
    return true;
  }
  useLayoutEffect(() => {
    latest.current = onChange;
  });
  useLayoutEffect(() => {
    const view = new EditorView({
      parent: host.current!,
      doc: value,
      extensions: [
        EditorState.lineSeparator.of("\n"),
        EditorView.lineWrapping,
        formatted,
        eraseEmptyRuns,
        EditorView.contentAttributes.of({
          role: "textbox",
          "aria-label": "原文",
          "aria-multiline": "true",
        }),
        placeholder(compact ? "继续输入" : "粘贴原文，空行区分段落"),
        history(),
        EditorView.domEventHandlers({
          keydown(e) {
            if (e.isComposing || e.keyCode === 229) return false;
            const style = styleKey(e);
            return style ? apply(style) : false;
          },
        }),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        // Normalize Windows clipboard text before the exact declaration round trip.
        EditorView.clipboardInputFilter.of((text) =>
          text.replaceAll("\r\n", "\n"),
        ),
        EditorView.clipboardOutputFilter.of((value, state) => {
          const { from, to } = state.selection.main;
          return from === to
            ? value
            : visibleSlice(state.doc.toString(), from, to);
        }),
        EditorView.updateListener.of((update) => {
          const { from, to } = update.state.selection.main;
          if (update.docChanged) latest.current(update.state.doc.toString());
          if (update.focusChanged || update.docChanged || update.selectionSet)
            select(
              from === to || !update.view.hasFocus
                ? undefined
                : inlineLayout(update.state.doc.toString()).flatMap((s) =>
                    s.style &&
                    Object.hasOwn(markers, s.style) &&
                    s.outer &&
                    s.outer.from <= from &&
                    s.outer.to >= to
                      ? [s.style as Style]
                      : [],
                  ),
            );
        }),
      ],
    });
    editor.current = view;
    return () => {
      editor.current = null;
      view.destroy();
    };
  }, []);
  useLayoutEffect(() => {
    const view = editor.current;
    if (view && view.state.doc.toString() !== value)
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: value },
      });
  }, [value]);
  return (
    <div className="source-prose live-prose">
      {selection && <SelectionTools pressed={selection} onStyle={apply} />}
      <div ref={host} />
    </div>
  );
}

function SourceContent({ value, onChange }: Input) {
  const id = useId();
  const [error, report] = useState<number>();
  const parts = sourceMedia(value);
  if (!parts.length) return <SourceProse {...{ value, onChange }} />;
  return (
    <div className="source-media">
      {parts.map((part, index) => {
        const { from, to, table, image } = part;
        const original = value.slice(from, to);
        const replace = (next: string) =>
          onChange(replaceSegment(value, part, next));
        if (image) {
          const target = id + "-" + index;
          return (
            <IllustrationFrame key={index} {...image} id={target}>
              <input
                type="text"
                id={target}
                aria-label="图片替代文字"
                placeholder="添加图片描述"
                value={image.alt}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.nativeEvent.isComposing)
                    e.preventDefault();
                }}
                onChange={(e) => {
                  const next = replaceCaption(original, e.currentTarget.value);
                  if (next !== undefined) replace(next);
                }}
              />
            </IllustrationFrame>
          );
        }
        if (!table)
          return (
            <SourceProse
              key={index}
              compact
              value={original}
              onChange={replace}
            />
          );
        const rowAt = (n: number) => {
          const { from: start, cells } = table.rows[n]!;
          const Tag = n ? "td" : "th";
          return (
            <tr key={n}>
              {cells.map((cell, column) => (
                <Tag key={column} scope={n ? undefined : "col"}>
                  <textarea
                    rows={1}
                    value={cell.value}
                    aria-label={
                      (n ? "第 " + (n - 1) + " 行" : "表头") +
                      "第 " +
                      (column + 1) +
                      " 列"
                    }
                    onChange={(e) => {
                      const next = e.currentTarget.value;
                      if (ambiguous.test(next)) {
                        report(index);
                        return;
                      }
                      report(undefined);
                      onChange(
                        value.slice(0, start + cell.start) +
                          next +
                          value.slice(start + cell.end),
                      );
                    }}
                  />
                </Tag>
              ))}
            </tr>
          );
        };
        return (
          <section className="live-table" key={index}>
            <div className="live-table-scroll">
              <table
                aria-label="原文表格"
                style={{ minWidth: table.columns * 102 }}
              >
                <thead>{rowAt(0)}</thead>
                <tbody>{table.rows.slice(2).map((_, i) => rowAt(i + 2))}</tbody>
              </table>
            </div>
            {error === index && (
              <small role="alert">
                单元格仅接受单行文本。请使用全角竖线、反斜线或引号。
              </small>
            )}
          </section>
        );
      })}
    </div>
  );
}

type Claim = NonNullable<ReturnType<typeof editableClaim>>;
function Declaration({
  claim,
  info,
  paragraphs,
  onChange,
}: {
  claim: Claim;
  info: WorkspaceInfo;
  paragraphs: string[];
  onChange: (next: string) => void;
}) {
  const { key, value, refs, range } = claim;
  const types = info.governance.published;
  const schema = types.find((t) =>
    t.questions.some((q) => q.id === key.questionId),
  );
  const question = schema?.questions.find((q) => q.id === key.questionId);
  const label = (id?: string) =>
    schema?.properties.find((p) => p.key === id)?.label ?? "适用条件";
  const who = (id: string) =>
    id === "$page"
      ? "本页"
      : info.pages.find((p) => p.topicId === id)?.title || "待核对的主题";
  const point = range ?? key.primary;
  const set = types
    .flatMap((t) => t.orderedSets)
    .find((s) => s.id === point?.setId && s.ownerId === key.ownerId);
  const branch = set?.branches.find(
    (b) => b.id === point?.branchId && b.revision === point.revision,
  );
  const covered = range
    ? rangeMembers(set, range)
        .map((m) => m.label)
        .join("、")
    : undefined;
  const scope =
    point &&
    ("kind" in point && point.kind === "text"
      ? point.text
      : "kind" in point && point.kind === "none"
        ? "无附加条件"
        : (branch?.label ? branch.label + " · " : "") +
          (covered ||
            branch?.members.find((m) => m.id === key.primary?.memberId)
              ?.label ||
            "范围待核对"));
  return (
    <section className="source-claim" aria-label="原文声明">
      <small>
        {who(key.topicId)}
        {key.ownerId !== key.topicId && " · " + who(key.ownerId)}
      </small>
      <strong>{question?.label || "问题定义待核对"}</strong>
      {scope && (
        <div>
          <span>{label(question?.primaryField)}</span>
          {scope}
        </div>
      )}
      {key.axes.map((axis, index) => (
        <div key={index}>
          <span>{label(axis.id)}</span>
          {axis.value}
        </div>
      ))}
      <label className="claim-value">
        <span>原文值</span>
        <textarea
          required
          rows={1}
          ref={(node) =>
            node?.setCustomValidity(value.trim() ? "" : "请填写原文值")
          }
          aria-label="原文值"
          value={value}
          onChange={(e) =>
            onChange(declarationBody(key, e.target.value, refs, range))
          }
        />
      </label>
      {refs.map((ref, i) => {
        const n = Number(ref.slice(1));
        const original = paragraphs[n - 1];
        return (
          <small key={i}>
            第 {n} 段 ·{" "}
            {original
              ? original.trimStart().startsWith("```ares-facts")
                ? "原文声明"
                : visibleSlice(original).slice(0, 120)
              : "这条依据需要重新核对"}
            <select
              aria-label={"更换第 " + n + " 段依据"}
              value={ref}
              onChange={(event) => {
                const next = [...refs];
                next[i] = event.target.value;
                onChange(declarationBody(key, value, next, range));
              }}
            >
              {(!original || isSourceBlock(original)) && (
                <option value={ref} disabled>
                  请选择依据
                </option>
              )}
              {paragraphs.map((p, j) => {
                const id = "p" + (j + 1);
                if (!p || isSourceBlock(p) || (id !== ref && refs.includes(id)))
                  return null;
                return (
                  <option key={id} value={id}>
                    第 {j + 1} 段
                    {ref !== id && " · " + visibleSlice(p).slice(0, 42)}
                  </option>
                );
              })}
            </select>
          </small>
        );
      })}
    </section>
  );
}

export function SourcePaper({
  body,
  write,
  info,
}: {
  body: string;
  write: (next: string) => void;
  info: WorkspaceInfo;
}) {
  const [raw, toggle] = useState(false);
  const pieces = sourceSegments(body);
  const paragraphs = sourceParagraphs(body);
  return (
    <section className="source-paper">
      <div className="bar">
        <span className="muted">原文</span>
        <button
          type="button"
          className="plain-action"
          onClick={() => toggle(!raw)}
        >
          {raw ? (
            <>
              <TextCursorInput size={14} />
              返回正文
            </>
          ) : (
            <>
              <Braces size={14} />
              查看原始文本
            </>
          )}
        </button>
      </div>
      <textarea
        className="input"
        rows={8}
        name="content"
        aria-label="原始文本"
        hidden={!raw}
        readOnly={!raw}
        required={raw}
        value={body}
        onChange={(e) => write(e.target.value)}
      />
      {!raw &&
        pieces.map((piece, index) => {
          const { from, to, claim, unknown } = piece;
          const replace = (next: string) =>
            write(replaceSegment(body, piece, next));
          if (unknown)
            return (
              <button
                type="button"
                key={index}
                className="plain-action"
                onClick={() => toggle(true)}
              >
                此声明需要在原始文本中核对
              </button>
            );
          return claim ? (
            <Declaration
              key={index}
              {...{ claim, info, paragraphs }}
              onChange={replace}
            />
          ) : (
            <SourceContent
              key={pieces.length + "-" + index}
              value={body.slice(from, to)}
              onChange={replace}
            />
          );
        })}
    </section>
  );
}

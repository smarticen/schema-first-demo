import { cellLabel, PipeGrid } from "./PipeGrid";
import { ui } from "@client/pages/actions";
import { useEffectEvent, useLayoutEffect, useState } from "react";
import { EditorView, keymap, placeholder } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import { Braces, TextCursorInput } from "lucide-react";
import {
  formatted,
  useProse,
  selectedStyles,
  SelectionTools,
} from "./LiveText";
import { composingKey } from "./capturedInput";
import {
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
import { updateAt } from "../data/orderDraft";
import { bind } from "./draftFields";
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
  const write = useEffectEvent(onChange);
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
  const { root, editor } = useProse(
    () => ({
      doc: value,
      extensions: [
        EditorState.lineSeparator.of("\n"),
        EditorView.contentAttributes.of({
          role: "textbox",
          "aria-label": "原文",
          "aria-multiline": "true",
        }),
        placeholder(compact ? "继续输入" : "粘贴原文，空行区分段落"),
        history(),
        EditorView.domEventHandlers({
          keydown(e) {
            if (composingKey(e)) return false;
            const style = styleKey(e);
            return style ? apply(style) : false;
          },
        }),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        // Normalize Windows clipboard text before the exact declaration round trip.
        EditorView.clipboardInputFilter.of((text) =>
          text.replaceAll("\r\n", "\n"),
        ),
        EditorView.updateListener.of((update) => {
          const { state, docChanged, focusChanged, selectionSet } = update;
          if (docChanged) write(state.doc.toString());
          if (!focusChanged && !docChanged && !selectionSet) return;
          const { from, to } = state.selection.main;
          const syntax = state.field(formatted).syntax;
          select(
            from !== to && update.view.hasFocus
              ? selectedStyles(syntax, from, to)
              : undefined,
          );
        }),
      ],
    }),
    [],
  );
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
      <div ref={root} />
    </div>
  );
}

function SourceContent({ value, onChange }: Input) {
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
        if (image)
          return (
            <IllustrationFrame
              key={index}
              {...image}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !composingKey(e.nativeEvent))
                  e.preventDefault();
              }}
              onChange={(e) => {
                const next = replaceCaption(original, e.currentTarget.value);
                if (next !== undefined) replace(next);
              }}
            />
          );
        if (!table)
          return (
            <SourceProse
              key={index}
              compact
              value={original}
              onChange={replace}
            />
          );
        return (
          <section className="live-table" key={index}>
            <PipeGrid
              table={table}
              label="原文表格"
              render={({ cells, from }, row, column) => {
                const cell = cells[column]!;
                return (
                  <textarea
                    rows={1}
                    value={cell.value}
                    aria-label={cellLabel(row, column)}
                    onChange={(e) => {
                      const next = e.currentTarget.value;
                      if (ambiguous.test(next)) return report(index);
                      report(undefined);
                      onChange(
                        value.slice(0, from + cell.start) +
                          next +
                          value.slice(from + cell.end),
                      );
                    }}
                  />
                );
              }}
            />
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
  function condition() {
    if (key.primary?.kind === "text") return key.primary.text;
    if (key.primary?.kind === "none") return "无附加条件";
    const point = range ?? key.primary;
    if (!point) return;
    const set = types
      .flatMap((t) => t.orderedSets)
      .find((s) => s.id === point.setId && s.ownerId === key.ownerId);
    const branch = set?.branches.find(
      (b) => b.id === point.branchId && b.revision === point.revision,
    );
    const covered = range
      ? rangeMembers(set, range)
          .map((m) => m.label)
          .join("、")
      : branch?.members.find((m) => m.id === key.primary?.memberId)?.label;
    const title = covered || "范围待核对";
    return branch?.label ? branch.label + " · " + title : title;
  }
  const scope = condition();
  const write = (text: string, requires = refs) =>
    onChange(declarationBody(key, text, requires, range));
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
          {...bind(value, write)}
        />
      </label>
      {refs.map((ref, i) => {
        const n = Number(ref.slice(1));
        const original = paragraphs[n - 1];
        return (
          <small key={i}>
            第 {n} 段 ·{" "}
            {original
              ? isSourceBlock(original)
                ? "原文声明"
                : visibleSlice(original).slice(0, 120)
              : "这条依据需要重新核对"}
            <select
              aria-label={"更换第 " + n + " 段依据"}
              {...bind(ref, (next) => write(value, updateAt(refs, i, next)))}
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
  const pieces = raw ? [] : sourceSegments(body);
  const paragraphs = pieces.some((piece) => piece.claim?.refs.length)
    ? sourceParagraphs(body)
    : [];
  return (
    <section className="source-paper">
      <div className="bar">
        <span className="muted">原文</span>
        {ui.plain(raw ? "返回正文" : "查看原始文本", () => toggle(!raw), {
          icon: raw ? TextCursorInput : Braces,
          size: 14,
        })}
      </div>
      <textarea
        className="input"
        rows={8}
        name="content"
        aria-label="原始文本"
        hidden={!raw}
        readOnly={!raw}
        required={raw}
        {...bind(body, write)}
      />
      {pieces.map((piece, index) => {
        const { from, to, claim, unknown } = piece;
        const replace = (next: string) =>
          write(replaceSegment(body, piece, next));
        if (unknown)
          return ui.plain("此声明需要在原始文本中核对", () => toggle(true), {
            key: index,
          });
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

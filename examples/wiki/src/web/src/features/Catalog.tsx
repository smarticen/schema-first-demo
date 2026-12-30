import { useId, useLayoutEffect, useState } from "react";
import { Plus, X } from "lucide-react";
import { useOrderPage } from "./OrderPage";
import "../styles/catalog.css";

type CatalogProps = {
  value: string;
  onChange: (value: string) => void;
  aliases?: boolean;
};

// Identity names share a case-insensitive dictionary. Property options are
// exact values. Normalization here is for hints only, never for serialization.
function issues(rows: string[][], aliases: boolean) {
  const seen = new Map<string, number>();
  const errors = new Map<number, string>();
  rows.forEach((row, i) => {
    for (const cell of row) {
      if (!cell.trim()) {
        if (!aliases || row.length > 1)
          errors.set(
            i,
            aliases ? "请填写主题名称和别名，或移除空项" : "候选值不能为空",
          );
        continue;
      }
      const key = aliases
        ? cell.trim().replace(/\s+/gu, " ").toLowerCase()
        : cell;
      const prior = seen.get(key);
      if (prior !== undefined) {
        errors.set(
          i,
          prior === i ? "名称或别名重复" : "与第 " + (prior + 1) + " 行重复",
        );
      } else seen.set(key, i);
    }
  });
  return errors;
}

export function Catalog({ value, onChange, aliases = false }: CatalogProps) {
  const id = useId();
  const [bulk, setBulk] = useState(false);
  const [notice, warn] = useState("");
  const [focus, setFocus] = useState("");
  const label = aliases ? "主题名称与别名" : "候选值";
  const noun = aliases ? "主题" : "候选值";
  const rows = value
    .split("\n")
    .map((line) => (aliases ? line.split("|") : [line]));
  const errors = issues(rows, aliases);
  const page = useOrderPage(rows, noun);
  const inputId = (i: number, j: number) => id + "-" + i + "-" + j;

  useLayoutEffect(() => {
    if (focus) {
      document.getElementById(focus)?.focus();
      setFocus("");
    }
  }, [focus]);

  function commit() {
    warn("");
    onChange(rows.map((row) => row.join("|")).join("\n"));
  }
  function go(i: number, j = 0) {
    page.reveal(i);
    setFocus(inputId(i, j));
  }
  function addRow() {
    if (rows.at(-1)![0] !== "") {
      rows.push([""]);
      commit();
    }
    go(rows.length - 1);
  }
  function addAlias(i: number) {
    const row = rows[i]!;
    if (row.length === 1 || row.at(-1) !== "") {
      row.push("");
      commit();
    }
    go(i, row.length - 1);
  }
  function remove(i: number, j: number) {
    if (j) rows[i]!.splice(j, 1);
    else rows.splice(i, 1);
    commit();
    go(Math.max(0, Math.min(i, rows.length - 1)), Math.max(0, j - 1));
  }
  function field(i: number, j: number) {
    const name = j ? "主题 " + (i + 1) + " 的别名 " + j : noun + " " + (i + 1);
    const cell = rows[i]![j]!;
    return (
      <div key={j} className={j ? "catalog-alias" : "catalog-entry"}>
        <input
          className="input"
          id={inputId(i, j)}
          aria-label={name}
          placeholder={j ? "别名" : aliases ? "主题名称" : "候选值"}
          value={cell}
          onChange={(e) => {
            const next = e.target.value;
            if (aliases && next.includes("|")) {
              warn("请用「添加别名」逐个录入，或切换到批量编辑。");
              return;
            }
            rows[i]![j] = next;
            commit();
          }}
          onPaste={(e) => {
            if (/[\r\n]/.test(e.clipboardData.getData("text/plain"))) {
              e.preventDefault();
              warn("多行内容请粘贴到批量编辑中。");
            }
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
            e.preventDefault();
            if (j) addAlias(i);
            else if (i + 1 < rows.length) go(i + 1);
            else addRow();
          }}
        />
        {!j && aliases && (
          <button
            type="button"
            className="plain-action secondary"
            onClick={() => addAlias(i)}
          >
            <Plus size={13} />
            添加别名
          </button>
        )}
        <button
          type="button"
          className="icon-btn"
          aria-label={"移除" + name}
          disabled={!value}
          onClick={() => remove(i, j)}
        >
          <X size={14} />
        </button>
      </div>
    );
  }
  return (
    <div className="catalog" role="group" aria-label={label}>
      <div className="bar">
        <span>{label}</span>
        <button
          type="button"
          className="plain-action secondary"
          onClick={() => {
            warn("");
            setBulk(!bulk);
            if (bulk) go(0);
            else setFocus(id);
          }}
        >
          {bulk ? "逐项编辑" : "批量编辑"}
        </button>
      </div>
      {bulk ? (
        <>
          <small id={id + "-hint"}>
            {aliases
              ? "每行一个主题，用 | 分隔名称与别名。例如　华东区 | East"
              : "每行一个值，标点和空格原样保留。"}
          </small>
          <textarea
            id={id}
            aria-label={label}
            aria-describedby={id + "-hint"}
            className="input"
            rows={4}
            value={value}
            onChange={(e) => onChange(e.target.value)}
          />
        </>
      ) : (
        <>
          {page.controls}
          {page.entries.map(({ value: row, index: i }) => (
            <div className="catalog-row" key={i}>
              {field(i, 0)}
              {row.length > 1 && (
                <div className="catalog-aliases">
                  {row.slice(1).map((_, j) => field(i, j + 1))}
                </div>
              )}
              {value && errors.has(i) && (
                <small role="status">{errors.get(i)}</small>
              )}
            </div>
          ))}
          <button
            type="button"
            className="plain-action secondary"
            onClick={addRow}
          >
            <Plus size={14} />
            添加{noun}
          </button>
        </>
      )}
      {notice && <small role="alert">{notice}</small>}
    </div>
  );
}

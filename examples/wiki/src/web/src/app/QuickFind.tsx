import { useEffect, useState, useMemo } from "react";
import { useQuery } from "@connectrpc/connect-query";
import { Dialog } from "radix-ui";
import {
  Search,
  FileText,
  Folder,
  ArrowUpRight,
  CornerDownLeft,
} from "lucide-react";
import { browseDirectory } from "@gen/wiki/v1/wiki-WikiService_connectquery";
import { activeRead, visibleData } from "../data/queryAccess";
import { libraryLabels, message, type WorkspaceProps } from "./workspace";

export function useDelayed(value: string, wait = 200) {
  const [delayed, set] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => set(value), wait);
    return () => clearTimeout(timer);
  }, [value, wait]);
  return delayed;
}
type Target = {
  id: string;
  name: string;
  detail: string;
  view: string;
  folder?: boolean;
};
export default function QuickFind({
  info,
  view,
  go,
  close,
  groups,
}: Pick<WorkspaceProps, "info" | "view" | "go" | "groups"> & {
  close: () => void;
}) {
  const [text, change] = useState(""),
    [index, select] = useState(0);
  const query = useDelayed(text.trim(), 120);
  const library = view === "library";
  const typing = text.trim() !== query;
  const result = useQuery(
    browseDirectory,
    { spaceId: info.id, query, nodeType: "*", limit: 8 },
    { ...activeRead, enabled: !library && !typing },
  );
  const data = visibleData(result, !typing && !library);
  const error = !typing && !library ? result.error : null;
  const label = useMemo(
    () => libraryLabels(library ? info.libraryDocs : []),
    [library, info.libraryDocs],
  );
  const choices: Target[] = library
    ? info.libraryDocs
        .filter((item) =>
          item.title
            .toLocaleLowerCase()
            .includes(text.trim().toLocaleLowerCase()),
        )
        .slice(0, 10)
        .map((item) => ({
          id: item.id,
          name: label(item),
          detail: item.author,
          view: "library",
          folder: item.kind === "folder",
        }))
    : (data?.items || []).map((item) => ({
        id: item.pageKey,
        name: item.title,
        detail: groups.find((g) => g.id === item.schemaId)?.name || "",
        view: "WikiPage",
      }));
  const deep: Target = {
    id: text.trim() ? "q-" + text.trim() : "",
    name: text.trim()
      ? "在全部知识中搜索「" + text.trim() + "」"
      : "打开知识检索",
    detail: "含原文与图片",
    view: "ask",
  };
  if (!library) choices.push(deep);
  const active = Math.max(0, Math.min(index, choices.length - 1));
  function visit(choice?: Target) {
    if (!choice) return;
    close();
    go(choice.view, choice.id);
  }
  return (
    <Dialog.Root
      open
      onOpenChange={(value) => {
        if (!value) close();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="scrim" />
        <Dialog.Content aria-describedby={undefined} className="finder">
          <Dialog.Title className="sr-only">快速搜索</Dialog.Title>
          <div className="finder-input">
            <Search size={20} />
            <input
              autoFocus
              role="combobox"
              aria-expanded
              aria-controls="matches"
              aria-activedescendant={
                choices.length ? "match-" + active : undefined
              }
              aria-label="查找"
              maxLength={512}
              placeholder={
                library
                  ? "查找文档和文件夹"
                  : "搜索页面，或按住 Shift + Enter 检索全文"
              }
              value={text}
              onChange={(e) => {
                change(e.target.value);
                select(0);
              }}
              onKeyDown={(e) => {
                if (e.nativeEvent.isComposing) return;
                if (e.key === "Enter") {
                  e.preventDefault();
                  visit(
                    !library && (e.shiftKey || text.trim() !== query)
                      ? deep
                      : choices[active],
                  );
                }
                if (
                  !choices.length ||
                  !["ArrowDown", "ArrowUp"].includes(e.key)
                )
                  return;
                e.preventDefault();
                const next =
                  (active + (e.key === "ArrowDown" ? 1 : -1) + choices.length) %
                  choices.length;
                select(next);
                document
                  .getElementById("match-" + next)
                  ?.scrollIntoView({ block: "nearest" });
              }}
            />
            <Dialog.Close className="kbd" aria-label="关闭">
              Esc
            </Dialog.Close>
          </div>
          {error && <p role="alert">{message(error)}</p>}
          <div
            className="finder-list"
            id="matches"
            role="listbox"
            aria-label="搜索结果"
          >
            {choices.map((item, i) => (
              <button
                role="option"
                key={item.view + item.id}
                id={"match-" + i}
                aria-selected={active === i}
                tabIndex={-1}
                onPointerMove={() => select(i)}
                onClick={() => visit(item)}
              >
                {item.view === "ask" ? (
                  <ArrowUpRight size={17} />
                ) : item.folder ? (
                  <Folder size={17} />
                ) : (
                  <FileText size={17} />
                )}
                <span className="truncate">{item.name}</span>
                <small>{item.detail}</small>
                {active === i && <CornerDownLeft size={14} />}
              </button>
            ))}
          </div>
          {!choices.length && <p className="muted">没找到匹配的文档</p>}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

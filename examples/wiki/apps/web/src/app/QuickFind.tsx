import { useEffect, useState } from "react";
import { useQuery } from "@connectrpc/connect-query";
import { Dialog } from "radix-ui";
import {
  type LucideIcon,
  Search,
  FileText,
  Folder,
  ArrowUpRight,
  CornerDownLeft,
} from "lucide-react";
import { browseDirectory } from "@client/wiki/v1/wiki-WikiService_connectquery";
import { activeRead, visibleData } from "../data/queryAccess";
import { message, type WorkspaceProps } from "./workspace";

export function useDelayed<T>(value: T, wait = 200) {
  const [delayed, set] = useState(() => value);
  useEffect(() => {
    const timer = setTimeout(() => set(() => value), wait);
    return () => clearTimeout(timer);
  }, [value, wait]);
  return delayed;
}
type Target = {
  id: string;
  name: string;
  detail: string;
  view: string;
  icon: LucideIcon;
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
  const term = text.trim();
  const query = useDelayed(term, 120);
  const library = view === "library";
  const typing = term !== query;
  const enabled = !library && !typing;
  const result = useQuery(
    browseDirectory,
    { spaceId: info.id, query, nodeType: "*", limit: 8 },
    { ...activeRead, enabled },
  );
  const data = visibleData(result, enabled);
  const error = enabled && result.error;
  const needle = term.toLocaleLowerCase();
  const choices: Target[] = library
    ? info.libraryDocs
        .filter((item) => item.title.toLocaleLowerCase().includes(needle))
        .slice(0, 10)
        .map((item) => ({
          id: item.id,
          name: info.library.label(item),
          detail: item.author,
          view: "library",
          icon: item.kind === "folder" ? Folder : FileText,
        }))
    : (data?.items || []).map((item) => ({
        id: item.pageKey,
        name: item.title,
        detail: groups.find((g) => g.id === item.schemaId)?.name || "",
        view: "WikiPage",
        icon: FileText,
      }));
  const deep: Target = {
    id: term ? "q-" + term : "",
    name: term ? "在全部知识中搜索「" + term + "」" : "打开知识检索",
    detail: "含原文与图片",
    view: "ask",
    icon: ArrowUpRight,
  };
  if (!library) choices.push(deep);
  const active = Math.max(0, Math.min(index, choices.length - 1));
  function visit(choice?: Target) {
    if (!choice) return;
    close();
    go(choice.view, choice.id);
  }
  return (
    <Dialog.Root open onOpenChange={close}>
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
                    !library && (e.shiftKey || typing) ? deep : choices[active],
                  );
                }
                const delta =
                  e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
                if (!delta || !choices.length) return;
                e.preventDefault();
                const next = (active + delta + choices.length) % choices.length;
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
                <item.icon size={17} />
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

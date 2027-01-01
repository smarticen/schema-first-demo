import { useEffect, useState } from "react";
import { useQuery } from "@connectrpc/connect-query";
import { browseDirectory } from "@client/wiki/v1/wiki-WikiService_connectquery";
import { activeRead, visibleData } from "./queryAccess";

export function useDelayed<T>(value: T, wait = 200) {
  const [delayed, set] = useState(() => value);
  useEffect(() => {
    const timer = setTimeout(() => set(() => value), wait);
    return () => clearTimeout(timer);
  }, [value, wait]);
  return delayed;
}

// A cursor is valid for exactly one search. Never allow a click on the last
// successful response while a new term is settling or access is being checked.
export function useDirectorySearch(
  spaceId: string,
  { nodeType = "*", limit = 30, enabled = true, delay = 200 } = {},
) {
  const [term, setTerm] = useState("");
  const [history, turn] = useState<string[]>([]);
  const cursor = history.at(-1) || "";
  const query = useDelayed(term.trim(), delay);
  const typing = query !== term.trim();
  const active = enabled && !typing;
  const result = useQuery(
    browseDirectory,
    { spaceId, nodeType, query, cursor, limit },
    { ...activeRead, enabled: active },
  );
  const data = visibleData(result, active);
  const next = data?.nextCursor;
  const reset = () => turn([]);
  return {
    term,
    query,
    typing,
    data,
    error: active ? result.error : null,
    pending: typing || (enabled && result.isPending),
    change(text: string) {
      setTerm(text);
      reset();
    },
    reset,
    retry: cursor ? reset : () => void result.refetch(),
    page: history.length + 1,
    previous: cursor ? () => turn(history.slice(0, -1)) : undefined,
    next: next ? () => turn([...history, next]) : undefined,
  };
}

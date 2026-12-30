import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { Dialog, DropdownMenu } from "radix-ui";
import {
  ArrowRight,
  BookOpenText,
  ChevronsUpDown,
  Check,
  LockKeyhole,
  MailOpen,
  Moon,
  Plus,
  Search,
  Star,
  Sun,
  Users,
  X,
} from "lucide-react";
import { useNavigate } from "react-router";
import { pageLink } from "@gen/pages/App";
import type { Account, SpaceSummary } from "@gen/space/v1/space_pb";
import {
  mySpaces,
  acceptInvitation,
  logoutAccount,
} from "@gen/space/v1/space-SpaceService_connectquery";
import { useQueryClient } from "@tanstack/react-query";
import { message } from "../app/workspace";
import { clearDrafts } from "../data/drafts";
import NewSpace from "./NewSpace";

const roles: Record<string, string> = {
  owner: "所有者",
  admin: "管理员",
  editor: "编辑者",
  viewer: "读者",
};

export function ThemeButton() {
  const [dark, set] = useState(localStorage.wikiTheme === "dark");
  useEffect(() => {
    document.body.dataset.theme = localStorage.wikiTheme = dark
      ? "dark"
      : "light";
  }, [dark]);
  return (
    <button
      className="icon-btn"
      aria-label={dark ? "使用浅色模式" : "使用深色模式"}
      onClick={() => set(!dark)}
    >
      {dark ? <Sun size={16} /> : <Moon size={16} />}
    </button>
  );
}
export function DateLabel({ value }: { value: string }) {
  const time = new Date(
    value.includes("T") ? value : value.replace(" ", "T") + "Z",
  );
  return (
    <time dateTime={value}>
      {Number.isFinite(+time)
        ? time.toLocaleDateString("zh-CN", { month: "short", day: "numeric" })
        : "—"}
    </time>
  );
}
export function useStars(key: string) {
  const [list, set] = useState<string[]>(() => {
    try {
      const v: unknown = JSON.parse(localStorage.getItem(key) || "[]");
      if (Array.isArray(v))
        return v.filter((item): item is string => typeof item === "string");
    } catch {
      /* A corrupt local preference must not block a space. */
    }
    return [];
  });
  function toggle(id: string) {
    const next = list.includes(id)
      ? list.filter((x) => x !== id)
      : [id, ...list];
    localStorage.setItem(key, JSON.stringify(next));
    set(next);
  }
  return { list, toggle };
}
function SpaceRow({
  item,
  open,
  star,
  selected,
}: {
  item: SpaceSummary;
  open: (id: string) => void;
  star: () => void;
  selected: boolean;
}) {
  return (
    <li className="space-line">
      <button className="space-entry" onClick={() => open(item.id)}>
        <span className="space-glyph">
          {item.personal ? <LockKeyhole size={19} /> : <Users size={19} />}
        </span>
        <span className="space-name">
          {item.name}
          <small>
            {(item.personal ? "个人空间 · " : "") + item.members + " 位成员"} ·{" "}
            {roles[item.role]}
          </small>
        </span>
        <span className="space-date">
          <DateLabel value={item.updated} />
        </span>
        <ArrowRight size={16} />
      </button>
      <button
        className="icon-btn"
        onClick={star}
        aria-label={(selected ? "取消收藏" : "收藏") + item.name}
        aria-pressed={selected}
      >
        <Star size={15} className={selected ? "is-starred" : ""} />
      </button>
    </li>
  );
}

export default function Home({ user }: { user: Account }) {
  const navigate = useNavigate(),
    cache = useQueryClient();
  const {
    data: snapshot,
    error,
    refetch,
  } = useQuery(
    mySpaces,
    {},
    { gcTime: 0, retry: false, refetchInterval: 30_000 },
  );
  // A failed permission refresh must hide the previous authorized result.
  const data = error ? undefined : snapshot;
  const [adding, create] = useState(false),
    [query, search] = useState(""),
    [note, notify] = useState("");
  const stars = useStars("wiki/spaces/" + user.email);
  const open = (id: string, view = "WikiPage") =>
    void navigate(pageLink(view, "", id));
  const accept = useMutation(acceptInvitation);
  function join(invitationId: string) {
    // A response arriving after navigation must not switch the new page.
    accept.mutate(
      { invitationId },
      {
        onSuccess: ({ spaceId }) => open(spaceId),
        onError: (e) => {
          notify(message(e));
          void refetch();
        },
      },
    );
  }
  const logout = useMutation(logoutAccount, {
    onSuccess: async () => {
      await clearDrafts().catch(() => undefined);
      cache.clear();
      location.replace("/");
    },
  });
  const spaces =
    data?.spaces
      .filter((s) => s.name.toLowerCase().includes(query.toLowerCase()))
      .sort(
        (a, b) =>
          Number(b.personal) - Number(a.personal) ||
          Number(stars.list.includes(b.id)) - Number(stars.list.includes(a.id)),
      ) || [];
  return (
    <div className="shelf">
      <header className="shelf-bar">
        <div className="brand">
          <BookOpenText size={19} /> Ares Wiki
        </div>
        <ThemeButton />
        <DropdownMenu.Root>
          <DropdownMenu.Trigger className="plain-action">
            {user.name} <ChevronsUpDown size={14} />
          </DropdownMenu.Trigger>
          <DropdownMenu.Portal>
            <DropdownMenu.Content align="end" className="popup">
              <DropdownMenu.Label>{user.email}</DropdownMenu.Label>
              <DropdownMenu.Item onSelect={() => logout.mutate({})}>
                退出登录
              </DropdownMenu.Item>
            </DropdownMenu.Content>
          </DropdownMenu.Portal>
        </DropdownMenu.Root>
      </header>
      <main className="shelf-main">
        <div className="bar">
          <h1 className="doc-title">我的空间</h1>
          <button className="btn btn-primary" onClick={() => create(true)}>
            <Plus size={15} /> 新建空间
          </button>
        </div>
        {error && (
          <p role="alert">
            {message(error)}{" "}
            <button onClick={() => void refetch()}>重试</button>
          </p>
        )}
        {note && <p role="status">{note}</p>}
        {data?.invitations.map((inv) => (
          <div className="invite-line" key={inv.id}>
            <MailOpen size={18} />
            <span>
              {inv.invitedBy} 邀请你加入 <strong>{inv.name}</strong>
              <small>
                {roles[inv.role]} ·{" "}
                {new Date(Number(inv.expires) * 1000).toLocaleDateString(
                  "zh-CN",
                )}{" "}
                前有效
              </small>
            </span>
            <button
              className="btn btn-outline"
              disabled={accept.isPending}
              onClick={() => join(inv.id)}
            >
              <Check size={16} />
              接受
            </button>
          </div>
        ))}
        <label className="shelf-find">
          <Search size={16} />
          <input
            aria-label="查找空间"
            placeholder="查找空间"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
        </label>
        <ul className="space-list">
          {spaces.map((item) => (
            <SpaceRow
              key={item.id}
              item={item}
              open={open}
              selected={stars.list.includes(item.id)}
              star={() => stars.toggle(item.id)}
            />
          ))}
        </ul>
        {!data && !error && <p role="status">正在读取空间…</p>}
        {data && !spaces.length && (
          <p className="empty-box">
            {query ? "没有匹配的空间" : "先创建一个工作空间"}
          </p>
        )}
      </main>
      <Dialog.Root open={adding} onOpenChange={create}>
        <Dialog.Portal>
          <Dialog.Overlay className="scrim" />
          <Dialog.Content aria-describedby={undefined} className="paper-dialog">
            <div className="bar">
              <Dialog.Title>新建空间</Dialog.Title>
              <Dialog.Close aria-label="关闭" className="icon-btn">
                <X size={16} />
              </Dialog.Close>
            </div>
            <NewSpace
              open={() => create(false)}
              refresh={() => void refetch()}
              switchSpace={open}
              notify={notify}
            />
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </div>
  );
}

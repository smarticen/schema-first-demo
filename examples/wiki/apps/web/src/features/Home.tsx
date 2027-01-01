import { item as menuItem, Popup, ui } from "@client/pages/actions";
import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import { DropdownMenu } from "radix-ui";
import { PaperDialog } from "../components/controls";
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
} from "lucide-react";
import { useNavigate } from "react-router";
import { pageLink } from "@client/pages/App";
import type { Account } from "@client/space/v1/space_pb";
import {
  mySpaces,
  acceptInvitation,
} from "@client/space/v1/space-SpaceService_connectquery";
import { roleLabels as roles } from "@client/wiki/rules";
import { message } from "../app/workspace";
import { pollingRead, visibleData } from "../data/queryAccess";
import { useLogout } from "./Accounts";
import NewSpace from "./NewSpace";

export function ThemeButton() {
  const [dark, set] = useState(localStorage.wikiTheme === "dark");
  useEffect(() => {
    document.body.dataset.theme = localStorage.wikiTheme = dark
      ? "dark"
      : "light";
  }, [dark]);
  return ui.icon(
    dark ? <Sun size={16} /> : <Moon size={16} />,
    () => set(!dark),
    { "aria-label": dark ? "使用浅色模式" : "使用深色模式" },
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
  function button(
    id: string,
    { name, archived }: { name?: string; archived?: boolean },
  ) {
    const selected = list.includes(id);
    const label = selected
      ? "取消收藏" + (name ?? "")
      : "收藏" + (name ?? "页面");
    return ui.icon(
      <Star
        size={name === undefined ? 17 : 15}
        className={selected ? "is-starred" : ""}
      />,
      () => toggle(id),
      {
        "aria-label": label,
        "aria-pressed": selected,
        disabled: archived && !selected,
      },
    );
  }
  return { list, button };
}

export function shelfFind(
  label: string,
  value: string,
  change: (query: string) => void,
  type = "text",
  placeholder = label,
) {
  return (
    <label className="shelf-find">
      <Search size={type === "search" ? 15 : 16} />
      <input
        type={type}
        aria-label={label}
        placeholder={placeholder}
        value={value}
        onChange={(event) => change(event.currentTarget.value)}
      />
    </label>
  );
}

export default function Home({ user }: { user: Account }) {
  const navigate = useNavigate();
  const result = useQuery(mySpaces, {}, pollingRead);
  const { error, refetch } = result;
  const data = visibleData(result);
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
  const logout = useLogout();
  const spaces =
    data?.spaces
      .filter((s) => s.name.toLowerCase().includes(query.toLowerCase()))
      .sort(
        (a, b) =>
          Number(b.personal) - Number(a.personal) ||
          Number(stars.list.includes(b.id)) - Number(stars.list.includes(a.id)),
      ) || [];
  return (
    <div className="min-h-dvh">
      <header className="shelf-bar">
        <div className="brand">
          <BookOpenText size={19} /> Ares Wiki
        </div>
        <ThemeButton />
        <Popup
          trigger={{
            className: "plain-action",
            children: (
              <>
                {user.name} <ChevronsUpDown size={14} />
              </>
            ),
          }}
          sideOffset={0}
        >
          <DropdownMenu.Label>{user.email}</DropdownMenu.Label>
          {menuItem("退出登录", () => logout.mutate({}))}
        </Popup>
      </header>
      <main className="shelf-main">
        <div className="space-cover" aria-hidden="true" />
        <div className="bar">
          <h1 className="doc-title">我的空间</h1>
          {ui.primary("新建空间", () => create(true), { icon: Plus })}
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
            {ui.outline("接受", () => join(inv.id), {
              icon: Check,
              size: 16,
              disabled: accept.isPending,
            })}
          </div>
        ))}
        {shelfFind("查找空间", query, search)}
        <ul className="list-none p-zero">
          {spaces.map((item) => (
            <li key={item.id} className="space-line">
              <button className="space-entry" onClick={() => open(item.id)}>
                <span className="space-glyph">
                  {item.personal ? (
                    <LockKeyhole size={19} />
                  ) : (
                    <Users size={19} />
                  )}
                </span>
                <span className="space-name">
                  {item.name}
                  <small>
                    {(item.personal ? "个人空间 · " : "") +
                      item.members +
                      " 位成员"}{" "}
                    · {roles[item.role]}
                  </small>
                </span>
                <span className="space-date">
                  <DateLabel value={item.updated} />
                </span>
                <ArrowRight size={16} />
              </button>
              {stars.button(item.id, item)}
            </li>
          ))}
        </ul>
        {!data && !error && <p role="status">正在读取空间…</p>}
        {data && !spaces.length && (
          <p className="empty-box">
            {query ? "没有匹配的空间" : "先创建一个工作空间"}
          </p>
        )}
      </main>
      <PaperDialog open={adding} onClose={() => create(false)} title="新建空间">
        <NewSpace
          open={() => create(false)}
          refresh={() => void refetch()}
          switchSpace={open}
          notify={notify}
        />
      </PaperDialog>
    </div>
  );
}

import {
  useCallback,
  useEffect,
  useState,
  type ReactNode,
  type SubmitEvent,
} from "react";
import { create } from "@bufbuild/protobuf";
import { useNavigate } from "react-router";
import {
  createConnectQueryKey,
  useMutation,
  useQuery,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { AlertDialog, Popover } from "radix-ui";
import type { Account, Member } from "@gen/space/v1/space_pb";
import {
  acceptInvitation,
  changePassword,
  currentAccount,
  forgotPassword,
  listDevLetters,
  inviteMember,
  loginAccount,
  logoutAccount,
  manageMember,
  registerAccount,
  resetPassword,
} from "@gen/space/v1/space-SpaceService_connectquery";
import { sessionChangeKey } from "../data/api";
import { clearDrafts } from "../data/drafts";
import { message, type WorkspaceProps } from "../app/workspace";

const roles: Record<string, string> = {
  owner: "所有者",
  admin: "管理员",
  editor: "编辑者",
  viewer: "读者",
};
const params = new URLSearchParams(location.hash.slice(1));
const labels = {
  login: "登录",
  register: "注册账号",
  forgot: "忘记密码",
  reset: "重置密码",
};
type AuthPage = keyof typeof labels;

function Mailbox() {
  const { data, refetch, isError } = useQuery(listDevLetters);
  if (isError || !data) return null;
  const { letters } = data;
  return (
    <details
      className="mail-preview"
      onToggle={(event) => {
        if (event.currentTarget.open) void refetch();
      }}
    >
      <summary>本地收件箱</summary>
      <button type="button" onClick={() => void refetch()}>
        刷新
      </button>
      {letters.length ? (
        letters.map((letter) => (
          <a
            className="line"
            key={letter.link}
            href={letter.link}
            onClick={(event) => {
              event.preventDefault();
              location.hash = letter.link.slice(1);
              location.reload();
            }}
          >
            <strong>{letter.subject}</strong>
            <small>{letter.to}</small>
          </a>
        ))
      ) : (
        <small>暂无邮件</small>
      )}
    </details>
  );
}
export function Gate({ children }: { children: (user: Account) => ReactNode }) {
  const navigate = useNavigate();
  const session = useQuery(
    currentAccount,
    {},
    { staleTime: Infinity, retry: false },
  );
  const cache = useQueryClient();
  const transport = useTransport();
  const [page, show] = useState<AuthPage>(
    params.has("reset") ? "reset" : "login",
  );
  const [error, fail] = useState("");
  const [email, edit] = useState("");
  const login = useMutation(loginAccount, { gcTime: 0 });
  const register = useMutation(registerAccount, { gcTime: 0 });
  const forgot = useMutation(forgotPassword);
  const reset = useMutation(resetPassword, { gcTime: 0 });
  const busy =
    login.isPending ||
    register.isPending ||
    forgot.isPending ||
    reset.isPending;

  // Keep the active session observer, but never share cached documents across accounts.
  const changeAccount = useCallback(
    (account?: Account) => {
      const queryKey = createConnectQueryKey({
        schema: currentAccount,
        transport,
        input: {},
        cardinality: "finite",
      });
      const auth = cache.getQueryCache().find({ queryKey });
      cache.removeQueries({ predicate: (query) => query !== auth });
      cache.getMutationCache().clear();
      cache.setQueryData(queryKey, create(currentAccount.output, { account }));
    },
    [cache, transport],
  );
  useEffect(() => {
    const expire = () => changeAccount();
    const switched = (event: StorageEvent) => {
      if (event.key === sessionChangeKey) expire();
    };
    window.addEventListener("expired", expire);
    window.addEventListener("storage", switched);
    return () => {
      window.removeEventListener("expired", expire);
      window.removeEventListener("storage", switched);
    };
  }, [changeAccount]);

  async function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = event.currentTarget;
    const fields = new FormData(form);
    const passphrase = String(fields.get("passphrase") ?? "");
    try {
      if (page === "login" || page === "register") {
        const { account } =
          page === "login"
            ? await login.mutateAsync({ email, passphrase })
            : await register.mutateAsync({
                email,
                passphrase,
                name: String(fields.get("name") ?? ""),
              });
        if (!account) throw Error("未获取到账号");
        changeAccount(account);
        fail("");
        show("login");
        return;
      }
      if (page === "reset") {
        await reset.mutateAsync({
          token: params.get("reset") ?? "",
          replacement: String(fields.get("replacement") ?? ""),
        });
        void navigate("/", { replace: true });
        localStorage.removeItem("spaceWikiID");
        changeAccount();
        fail("密码已重置，请登录");
      } else {
        await forgot.mutateAsync({ email });
        fail("如账号存在，请查收重置邮件");
      }
      show("login");
    } catch (reason) {
      fail(message(reason));
    } finally {
      login.reset();
      register.reset();
      reset.reset();
    }
  }
  if (session.isPending) return null;
  const user = session.data?.account;
  if (user && page !== "reset") {
    if (params.has("invite")) return <Invitation user={user} />;
    return children(user);
  }
  const links: AuthPage[] =
    page === "login" ? ["register", "forgot"] : ["login"];
  return (
    <main className="sign-in">
      <div className="panel stack">
        <strong>Ares Wiki</strong>
        <h1>{labels[page]}</h1>
        {params.has("invite") && <small>请使用受邀邮箱登录或注册</small>}
        <form key={page} className="stack" onSubmit={submit}>
          {page === "register" && (
            <label>
              姓名
              <input
                autoComplete="name"
                required
                className="input"
                name="name"
              />
            </label>
          )}
          {page !== "reset" && (
            <label>
              邮箱
              <input
                type="email"
                autoComplete="email"
                required
                className="input"
                name="email"
                value={email}
                onChange={(event) => edit(event.target.value)}
              />
            </label>
          )}
          {["login", "register", "reset"].includes(page) && (
            <label>
              {page === "reset" ? "新密码" : "密码"}
              <input
                required
                className="input"
                name={page === "reset" ? "replacement" : "passphrase"}
                minLength={8}
                type="password"
                autoComplete={
                  page === "login" ? "current-password" : "new-password"
                }
                placeholder="至少 8 位"
              />
            </label>
          )}
          {error && <small role="status">{error}</small>}
          <button disabled={busy} className="btn btn-primary">
            {page === "register"
              ? "注册并登录"
              : page === "forgot"
                ? "发送重置邮件"
                : labels[page]}
          </button>
        </form>
        <div className="row">
          {links.map((name) => (
            <button
              key={name}
              onClick={() => {
                show(name);
                fail("");
              }}
            >
              {labels[name]}
            </button>
          ))}
        </div>
        <Mailbox />
      </div>
    </main>
  );
}
function useLogout() {
  const cache = useQueryClient();
  return useMutation(logoutAccount, {
    onSuccess: async () => {
      await clearDrafts().catch(() => undefined);
      cache.clear();
      localStorage.removeItem("spaceWikiID");
      if (params.has("invite")) location.reload();
      else location.replace("/");
    },
  });
}

function Invitation({ user }: Pick<WorkspaceProps, "user">) {
  const logout = useLogout();
  const accept = useMutation(acceptInvitation, {
    onSuccess: ({ spaceId }) => {
      localStorage.setItem("spaceWikiID", spaceId);
      location.assign("/");
    },
  });
  return (
    <main className="sign-in">
      <div className="panel stack">
        <h1>加入知识空间</h1>
        {user.email}
        {accept.error?.rawMessage || logout.error?.rawMessage}
        <button
          className="btn btn-primary"
          disabled={accept.isPending}
          onClick={() => accept.mutate({ token: params.get("invite") ?? "" })}
        >
          接受邀请
        </button>
        <button disabled={logout.isPending} onClick={() => logout.mutate({})}>
          切换账号
        </button>
        <a href="/">返回</a>
      </div>
    </main>
  );
}
export function Profile({
  user,
  open,
  notify,
}: Pick<WorkspaceProps, "user" | "open" | "notify">) {
  const logout = useLogout();
  return (
    <div className="profile">
      <Popover.Root>
        <Popover.Trigger className="nav-btn">
          {user.name} · 账号
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content
            side="top"
            align="start"
            sideOffset={6}
            collisionPadding={8}
            aria-label="账号"
            className="panel stack z-50 w-57 shadow-(--shadow-paper)"
          >
            <small>{user.email}</small>
            <Mailbox />
            <Popover.Close onClick={() => open({ kind: "接受邀请" })}>
              接受邀请
            </Popover.Close>
            <Popover.Close onClick={() => open({ kind: "修改密码" })}>
              修改密码
            </Popover.Close>
            <button
              disabled={logout.isPending}
              onClick={() =>
                logout.mutate(
                  {},
                  { onError: (error) => notify(message(error)) },
                )
              }
            >
              退出登录
            </button>
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
    </div>
  );
}

export function ChangeSecret() {
  const cache = useQueryClient();
  const update = useMutation(changePassword, {
    gcTime: 0,
    onSuccess: async () => {
      await clearDrafts().catch(() => undefined);
      cache.clear();
      location.reload();
    },
  });
  return (
    <form
      className="stack"
      onSubmit={(event) => {
        event.preventDefault();
        const fields = new FormData(event.currentTarget);
        update.mutate({
          passphrase: String(fields.get("passphrase") ?? ""),
          replacement: String(fields.get("replacement") ?? ""),
        });
      }}
    >
      <input
        required
        className="input"
        type="password"
        name="passphrase"
        placeholder="原密码"
      />
      <input
        required
        minLength={8}
        className="input"
        type="password"
        name="replacement"
        placeholder="新密码（至少 8 位）"
      />
      {update.error?.rawMessage}
      <button disabled={update.isPending} className="btn btn-primary">
        保存并重新登录
      </button>
    </form>
  );
}
const memberActions = {
  cancel: "撤销邀请",
  remove: "移除成员",
  transfer: "转让所有权",
  role: "修改权限",
};

export function Members({
  info,
  open,
  notify,
  refresh,
}: Pick<WorkspaceProps, "info" | "open" | "notify" | "refresh">) {
  const { role, members, user } = info;
  const owner = role === "owner",
    manage = info.can(manageMember);
  const update = useMutation(manageMember, {
    onSuccess: () => refresh(),
    onError: (error) => notify(message(error)),
  });
  const [decision, review] = useState<{
    member: Member;
    action: keyof typeof memberActions;
    role?: Member["role"];
  } | null>(null);
  return (
    <div className="stack">
      <div className="bar">
        <h2>空间成员 · {roles[role]}</h2>
        {info.can(inviteMember) && (
          <button
            className="btn btn-primary"
            onClick={() => open({ kind: "邀请成员" })}
          >
            邀请成员
          </button>
        )}
      </div>
      {members.map((member) => {
        const pending = !!member.invitationId,
          can =
            manage &&
            member.email !== user.email &&
            (owner || (pending && member.role === "viewer"));
        return (
          <div key={member.invitationId || member.email} className="line">
            <strong>{pending ? "待接受" : member.name}</strong>
            <small>{member.email}</small>
            <div className="ml-auto flex flex-wrap items-center gap-3">
              {can && !pending ? (
                <select
                  className="input"
                  disabled={update.isPending}
                  aria-label={member.name + "的权限"}
                  value={member.role}
                  onChange={(event) =>
                    review({ member, action: "role", role: event.target.value })
                  }
                >
                  {Object.entries(roles)

                    .map(([key, name]) => (
                      <option key={key} value={key}>
                        {name}
                      </option>
                    ))}
                </select>
              ) : (
                roles[member.role]
              )}
              {owner && can && !pending && member.role !== "owner" && (
                <button
                  disabled={update.isPending}
                  onClick={() => review({ member, action: "transfer" })}
                >
                  转让
                </button>
              )}
              {can && (
                <button
                  disabled={update.isPending}
                  className="btn btn-danger"
                  onClick={() =>
                    review({ member, action: pending ? "cancel" : "remove" })
                  }
                >
                  {pending ? "撤销邀请" : "移除"}
                </button>
              )}
            </div>
          </div>
        );
      })}
      {decision && (
        <AlertDialog.Root open onOpenChange={() => review(null)}>
          <AlertDialog.Portal>
            <AlertDialog.Overlay className="fixed inset-0 z-90 bg-black/40 backdrop-blur-xs" />
            <AlertDialog.Content className="fixed top-1/2 left-1/2 z-100 w-[min(24rem,90vw)] -translate-1/2 rounded-xl bg-(--bg-card) p-6 shadow-xl">
              <AlertDialog.Title className="text-lg font-semibold">
                确认{memberActions[decision.action]}？
              </AlertDialog.Title>
              <AlertDialog.Description className="mt-2 text-(--fg-secondary) wrap-anywhere">
                {decision.member.email}
                {decision.role ? " · " + roles[decision.role] : ""}
              </AlertDialog.Description>
              <div className="mt-6 flex justify-end gap-3">
                <AlertDialog.Cancel className="btn btn-outline">
                  取消
                </AlertDialog.Cancel>
                <AlertDialog.Action
                  className="btn btn-primary"
                  onClick={() =>
                    update.mutate({
                      spaceId: info.id,
                      email: decision.member.email,
                      invitationId: decision.member.invitationId,
                      action: decision.action,
                      role: decision.role,
                    })
                  }
                >
                  确认
                </AlertDialog.Action>
              </div>
            </AlertDialog.Content>
          </AlertDialog.Portal>
        </AlertDialog.Root>
      )}
    </div>
  );
}

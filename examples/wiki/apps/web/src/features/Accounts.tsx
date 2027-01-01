import { BookOpenText } from "lucide-react";
import { guarded, ui } from "@client/pages/actions";
import { useEffectEvent, useEffect, useState, type ReactNode } from "react";
import { create } from "@bufbuild/protobuf";
import { useNavigate } from "react-router";
import {
  createQueryOptions,
  useMutation,
  useQuery,
  useTransport,
} from "@connectrpc/connect-query";
import { useQueryClient } from "@tanstack/react-query";
import { Popover } from "radix-ui";
import { ConfirmModal, Options } from "../components/controls";
import {
  AuthForm,
  ChangePasswordAction,
  labels,
  type AuthPage,
} from "@client/pages/views/accounts";
import type { Account, Member } from "@client/space/v1/space_pb";
import {
  acceptInvitation,
  currentAccount,
  listDevLetters,
  logoutAccount,
  manageMember,
} from "@client/space/v1/space-SpaceService_connectquery";
import { roleLabels as roles } from "@client/wiki/rules";
import { sessionChangeKey } from "../data/api";
import { clearDrafts } from "../data/drafts";
import { message, type WorkspaceProps } from "../app/workspace";

const params = new URLSearchParams(location.hash.slice(1));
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
  // Keep the active session observer, but never share cached documents across accounts.
  function changeAccount(account?: Account) {
    const { queryKey } = createQueryOptions(currentAccount, {}, { transport });
    const auth = cache.getQueryCache().find({ queryKey });
    cache.removeQueries({ predicate: (query) => query !== auth });
    cache.getMutationCache().clear();
    cache.setQueryData(queryKey, create(currentAccount.output, { account }));
  }
  const expire = useEffectEvent(() => changeAccount());
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const switched = (event: StorageEvent) => {
      if (event.key === sessionChangeKey) expire();
    };
    window.addEventListener("expired", expire, { signal });
    window.addEventListener("storage", switched, { signal });
    return () => controller.abort();
  }, []);

  function switchPage(next: AuthPage, notice = "") {
    show(next);
    fail(notice);
  }
  function signedIn({ account }: { account?: Account }) {
    if (!account) throw Error("未获取到账号");
    changeAccount(account);
    switchPage("login");
  }
  function passwordChanged() {
    void navigate("/", { replace: true });
    localStorage.removeItem("spaceWikiID");
    changeAccount();
    switchPage("login", "密码已重置，请登录");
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
        <div className="space-cover" aria-hidden="true" />
        <strong className="brand">
          <BookOpenText size={21} /> Ares Wiki
        </strong>
        <h1>{labels[page]}</h1>
        {params.has("invite") && <small>请使用受邀邮箱登录或注册</small>}
        <AuthForm
          page={page}
          email={email}
          edit={edit}
          error={error && <small role="status">{error}</small>}
          onError={(reason) => fail(message(reason))}
          actions={{
            login: { onSaved: signedIn },
            register: { onSaved: signedIn },
            forgot: {
              onSaved: () => switchPage("login", "如账号存在，请查收重置邮件"),
            },
            reset: {
              input: { token: params.get("reset") ?? "" },
              onSaved: passwordChanged,
            },
          }}
        />
        <div className="row">
          {links.map((name) => (
            <button key={name} onClick={() => switchPage(name)}>
              {labels[name]}
            </button>
          ))}
        </div>
        <Mailbox />
      </div>
    </main>
  );
}
function useEndSession(reason: "logout" | "password") {
  const cache = useQueryClient();
  return async () => {
    await clearDrafts().catch(() => undefined);
    cache.clear();
    if (reason === "logout") localStorage.removeItem("spaceWikiID");
    if (reason === "password" || params.has("invite")) location.reload();
    else location.replace("/");
  };
}

export function useLogout() {
  return useMutation(logoutAccount, { onSuccess: useEndSession("logout") });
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
        {ui.primary(
          "接受邀请",
          () => accept.mutate({ token: params.get("invite") ?? "" }),
          { disabled: accept.isPending },
        )}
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
  const signOut = () =>
    logout.mutate({}, { onError: (error) => notify(message(error)) });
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
            {(["接受邀请", "修改密码"] as const).map((kind) => (
              <Popover.Close key={kind} onClick={() => open({ kind })}>
                {kind}
              </Popover.Close>
            ))}
            <button disabled={logout.isPending} onClick={signOut}>
              退出登录
            </button>
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
    </div>
  );
}

export function ChangeSecret() {
  const onSaved = useEndSession("password");
  return <ChangePasswordAction onSaved={onSaved} />;
}
const memberActions = {
  cancel: "撤销邀请",
  remove: "移除成员",
  transfer: "转让所有权",
  role: "修改权限",
};
type MemberAction = keyof typeof memberActions;
type Decision = Pick<Member, "email" | "invitationId"> & {
  action: MemberAction;
  role?: Member["role"];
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
  const [decision, review] = useState<Decision>();
  const disabled = update.isPending;
  return (
    <div className="stack">
      <div className="bar">
        <h2>空间成员 · {roles[role]}</h2>
        {guarded.invite(info, () => open({ kind: "邀请成员" }))}
      </div>
      {members.map(({ email, invitationId, role, name }) => {
        const ask = (action: MemberAction, role?: string) =>
          review({ email, invitationId, action, role });
        const pending = !!invitationId,
          can =
            manage &&
            email !== user.email &&
            (owner || (pending && role === "viewer"));
        return (
          <div key={invitationId || email} className="line">
            <strong>{pending ? "待接受" : name}</strong>
            <small>{email}</small>
            <div className="ml-auto flex flex-wrap items-center gap-3">
              {can && !pending ? (
                <select
                  className="input"
                  disabled={disabled}
                  aria-label={name + "的权限"}
                  value={role}
                  onChange={(event) => ask("role", event.target.value)}
                >
                  <Options items={roles} />
                </select>
              ) : (
                roles[role]
              )}
              {owner && can && !pending && role !== "owner" && (
                <button disabled={disabled} onClick={() => ask("transfer")}>
                  转让
                </button>
              )}
              {can &&
                ui.danger(
                  pending ? memberActions.cancel : "移除",
                  () => ask(pending ? "cancel" : "remove"),
                  { disabled },
                )}
            </div>
          </div>
        );
      })}
      {decision && (
        <ConfirmModal
          open
          onClose={() => review(undefined)}
          title={"确认" + memberActions[decision.action] + "？"}
          name={
            decision.email + (decision.role ? " · " + roles[decision.role] : "")
          }
          action="确认"
          tone="primary"
          onConfirm={() => update.mutate({ spaceId: info.id, ...decision })}
        />
      )}
    </div>
  );
}

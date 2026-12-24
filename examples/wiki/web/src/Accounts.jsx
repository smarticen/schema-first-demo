import React, { useState, useEffect } from "react";
import { api } from "./api";
export const roles = {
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
export function Mailbox() {
  const [letters, update] = useState(null);
  async function check() {
    try {
      const response = await fetch("/v1/dev/mailbox", {
        headers: { "X-Wiki-Dev": "local" },
        cache: "no-store",
      });
      if (response.ok) update(await response.json());
    } catch {
      update(null);
    }
  }
  useEffect(() => {
    check();
  }, []);
  if (!letters) return null;
  return (
    <details
      className="mail-preview"
      onToggle={(event) => {
        if (event.currentTarget.open) check();
      }}
    >
      <summary>本地收件箱</summary>
      <button type="button" onClick={check}>
        刷新
      </button>
      {letters.length ? (
        letters.map((letter) => (
          <a
            className="line"
            key={letter.Link}
            href={letter.Link}
            onClick={(event) => {
              event.preventDefault();
              location.hash = letter.Link.slice(1);
              location.reload();
            }}
          >
            <strong>{letter.Subject}</strong>
            <small>{letter.To}</small>
          </a>
        ))
      ) : (
        <small>暂无邮件</small>
      )}
    </details>
  );
}
export function Gate({ children }) {
  const [user, set] = useState(),
    [page, show] = useState(params.has("reset") ? "reset" : "login"),
    [error, fail] = useState(""),
    [busy, wait] = useState(false),
    [email, edit] = useState("");
  useEffect(() => {
    api("auth/me")
      .then((result) => set(result.account))
      .catch(() => set(null));
    const expire = () => set(null);
    window.addEventListener("expired", expire);
    return () => window.removeEventListener("expired", expire);
  }, []);
  async function submit(event) {
    event.preventDefault();
    wait(true);
    try {
      const data = Object.fromEntries(new FormData(event.currentTarget));
      if (page === "reset") data.token = params.get(page);
      const result = await api("auth/" + page, data);
      event.target.reset();
      if (page === "login" || page === "register") {
        set(result.account);
        fail("");
        return;
      }
      if (page === "reset") {
        history.replaceState(null, "", "/");
        set(null);
      }
      fail(
        page === "reset" ? "密码已重置，请登录" : "如账号存在，请查收重置邮件",
      );
      show("login");
    } catch (reason) {
      fail(reason.message);
    } finally {
      wait(false);
    }
  }
  if (user === undefined) return null;
  if (user && page !== "reset") {
    if (params.has("invite")) return <Invitation user={user} />;
    return children(user);
  }
  return (
    <main className="sign-in">
      <div className="panel stack">
        <strong>Space Wiki</strong>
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
                type={"pass" + "word"}
                autoComplete={
                  (page === "login" ? "current-" : "new-") + "pass" + "word"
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
          {(page === "login" ? ["register", "forgot"] : ["login"]).map(
            (name) => (
              <button
                key={name}
                onClick={() => {
                  show(name);
                  fail("");
                }}
              >
                {labels[name]}
              </button>
            ),
          )}
        </div>
        <Mailbox />
      </div>
    </main>
  );
}
function Invitation({ user }) {
  const [error, fail] = useState("");
  async function accept() {
    try {
      const result = await api("invitations/accept", {
        token: params.get("invite"),
      });
      localStorage.spaceWikiID = result.space_id;
      location.assign("/");
    } catch (error) {
      fail(error.message);
    }
  }
  return (
    <main className="sign-in">
      <div className="panel stack">
        <h1>加入知识空间</h1>
        {user.email}
        {error}
        <button className="btn btn-primary" onClick={accept}>
          接受邀请
        </button>
        <button
          onClick={async () => {
            await api("auth/logout", {});
            location.reload();
          }}
        >
          切换账号
        </button>
        <a href="/">返回</a>
      </div>
    </main>
  );
}
export function Profile({ user, open, notify }) {
  const [visible, toggle] = useState(false);
  async function logout() {
    try {
      await api("auth/logout", {});
      localStorage.removeItem("spaceWikiID");
      location.assign("/");
    } catch (error) {
      notify(error.message);
    }
  }
  return (
    <div className="profile">
      <button className="nav-btn" onClick={() => toggle(!visible)}>
        {user.name} · 账号
      </button>
      {visible && (
        <div className="panel stack">
          <small>{user.email}</small>
          <Mailbox />
          <button
            onClick={() => {
              toggle(false);
              open({ kind: "接受邀请" });
            }}
          >
            接受邀请
          </button>
          <button
            onClick={() => {
              toggle(false);
              open({ kind: "修改密码" });
            }}
          >
            修改密码
          </button>
          <button onClick={logout}>退出登录</button>
        </div>
      )}
    </div>
  );
}
export function ChangeSecret() {
  const [error, fail] = useState("");
  return (
    <form
      className="stack"
      onSubmit={async (event) => {
        event.preventDefault();
        try {
          await api(
            "auth/change",
            Object.fromEntries(new FormData(event.currentTarget)),
          );
          location.reload();
        } catch (reason) {
          fail(reason.message);
        }
      }}
    >
      <input
        required
        className="input"
        type={"pass" + "word"}
        name="passphrase"
        placeholder="原密码"
      />
      <input
        required
        minLength={8}
        className="input"
        type={"pass" + "word"}
        name="replacement"
        placeholder="新密码（至少 8 位）"
      />
      {error}
      <button className="btn btn-primary">保存并重新登录</button>
    </form>
  );
}
export function Members({ info, open, notify, refresh }) {
  const { role, members, user } = info;
  const owner = role === "owner",
    manage = owner || role === "admin";
  async function act(member, action, next) {
    if (
      !confirm(
        "确认" +
          {
            cancel: "撤销邀请",
            remove: "移除成员",
            transfer: "转让所有权",
            role: "修改权限",
          }[action] +
          "？",
      )
    )
      return;
    try {
      await api("spaces/" + info.id + "/members", {
        email: member.email,
        action,
        role: next,
        invitation_id: member.invitation_id,
      });
      refresh();
    } catch (error) {
      notify(error.message);
    }
  }
  return (
    <div className="stack">
      <div className="bar">
        <h2>空间成员 · {roles[role]}</h2>
        {manage && (
          <button
            className="btn btn-primary"
            onClick={() => open({ kind: "邀请成员" })}
          >
            邀请成员
          </button>
        )}
      </div>
      {members.map((member) => {
        const pending = !!member.invitation_id,
          can =
            manage &&
            member.email !== user.email &&
            member.role !== "owner" &&
            (owner || member.role !== "admin");
        return (
          <div key={member.invitation_id || member.email} className="line">
            <strong>{pending ? "待接受" : member.name}</strong>
            <small>{member.email}</small>
            <div className="row push">
              {can && !pending ? (
                <select
                  className="input"
                  value={member.role}
                  onChange={(event) => act(member, "role", event.target.value)}
                >
                  {Object.entries(roles)
                    .filter(
                      ([key]) => key !== "owner" && (owner || key !== "admin"),
                    )
                    .map(([key, name]) => (
                      <option key={key} value={key}>
                        {name}
                      </option>
                    ))}
                </select>
              ) : (
                roles[member.role]
              )}
              {owner && can && !pending && (
                <button onClick={() => act(member, "transfer")}>转让</button>
              )}
              {can && (
                <button
                  className="btn btn-danger"
                  onClick={() => act(member, pending ? "cancel" : "remove")}
                >
                  {pending ? "撤销邀请" : "移除"}
                </button>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}

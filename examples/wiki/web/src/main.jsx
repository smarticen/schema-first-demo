import { Gate, ChangeSecret } from "./Accounts";
import React, { useEffect, useState, useRef } from "react";
import { createRoot } from "react-dom/client";
import { X } from "lucide-react";
import { load } from "./api";

import { Reader, Overview, Ask } from "./Reader";
import { Preferences, Editor } from "./Manage";
import Library from "./Library";
import Graph from "./Graph";
import "./workspace.css";
import Shell from "./Shell";
import NewSpace from "./NewSpace";
import "./prototype.css";
import "./app.css";
const route = new URLSearchParams(location.hash.slice(1));
function App({ user }) {
  const [id, setSpace] = useState(
      route.get("space") || localStorage.spaceWikiID || "",
    ),
    [data, setData] = useState({ spaces: [] }),
    [view, setView] = useState(route.has("doc") ? "library" : "wiki"),
    [selected, select] = useState(route.get("doc") || ""),
    [tab, setTab] = useState("数据源"),
    [dialog, open] = useState(null),
    [notice, notify] = useState(""),
    [revision, reload] = useState(0);
  const spaces = data.spaces,
    space = spaces.find((item) => item.id === id),
    info = data.id && data.id === id ? data : null;
  function refresh() {
    reload((value) => value + 1);
  }
  function go(next, item = "") {
    if (location.hash)
      history.replaceState(null, "", location.pathname + location.search);
    setView(next);
    select(item);
    open(null);
    window.scrollTo(0, 0);
  }
  function switchSpace(key) {
    setSpace(key);
    localStorage.spaceWikiID = key;
    go("wiki", key === "" ? "" : "");
  }
  function settings(name) {
    setTab(name);
    go("settings");
  }
  useEffect(() => {
    let active = true;
    load(id)
      .then((result) => {
        if (active) {
          setData(result);
          if (!result.id && result.spaces.length)
            switchSpace(result.spaces[0].id);
        }
      })
      .catch((error) => notify(error.message));
    return () => {
      active = false;
    };
  }, [revision, id]);
  useEffect(() => {
    function shortcut(event) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        go("ask");
      }
    }
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, []);
  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => notify(""), 4200);
    return () => clearTimeout(timer);
  }, [notice]);
  if (!info)
    return (
      <div className="empty-box">
        {notice || "加载中…"}
        {data.empty && <NewSpace {...{ switchSpace, refresh, open }} />}
      </div>
    );
  const { pages, schemas } = info,
    page = pages.find((item) => item.id === selected) || pages[0],
    groups = [...schemas, { name: "其他页面", id: "pages" }]
      .map((schema) => ({
        ...schema,
        items: pages.filter((item) => item.typeId === schema.id),
      }))
      .filter((group) => group.items.length);
  const props = {
    user,
    space,
    spaces,
    info: { ...info, user },
    page,
    go,
    open,
    refresh,
    switchSpace,
    notify,
    settings,
    tab,
    selected,
    groups,
    view,
  };
  const Screen = {
    settings: Preferences,
    library: Library,
    ask: Ask,
    wiki: page ? Reader : Overview,
    graph: Graph,
    overview: Overview,
  }[view];
  return (
    <Shell {...props}>
      <Screen key={id + view + selected} {...props} />
      {dialog && (
        <Modal
          close={() => open(null)}
          title={dialog.kind === "新建空间" ? "新建知识空间" : dialog.kind}
        >
          {dialog.kind === "新建空间" ? (
            <NewSpace {...props} />
          ) : dialog.kind === "修改密码" ? (
            <ChangeSecret />
          ) : (
            <Editor {...props} dialog={dialog} />
          )}
        </Modal>
      )}
      {notice && (
        <div role="alert" className="message">
          {notice}
        </div>
      )}
    </Shell>
  );
}
function Modal({ title, close, children }) {
  const ref = useRef();
  useEffect(() => {
    ref.current.showModal();
  }, []);
  return (
    <dialog ref={ref} onCancel={close}>
      <div className="dlg-head">
        <h2>{title}</h2>
        <button className="icon-btn" onClick={close}>
          <X size={16} />
        </button>
      </div>
      <div className="dlg-body">{children}</div>
    </dialog>
  );
}
createRoot(document.getElementById("root")).render(
  <Gate>{(user) => <App user={user} />}</Gate>,
);

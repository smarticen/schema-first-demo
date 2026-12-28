import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router";
import { Application, type PageRoute } from "@gen/pages/App";
import type { Principal } from "@gen/sdk";
import { triggerRefresh } from "@gen/refresh/v1/refresh-RefreshService_connectquery";

const viewer = {
  id: "a",
  roles: ["viewer"],
  permissions: ["wiki:read", "space:read"],
  scopes: ["team"],
};
const editor = {
  ...viewer,
  roles: ["editor"],
  permissions: [...viewer.permissions, "wiki:write"],
};

function render(path: string, principal: Principal | null) {
  let renders = 0;
  const result = renderToStaticMarkup(
    createElement(
      MemoryRouter,
      { initialEntries: [path] },
      createElement(Application, {
        principal,
        scope: "team",
        views: {
          WikiPage: (route: PageRoute) => {
            renders++;
            return [route.mode, route.id, route.scope].join("/");
          },
        },
        extensions: [
          { name: "sync", title: "同步", method: triggerRefresh, element: "任务" },
        ],
      }),
    ),
  );
  return { result, renders };
}

test("navigation and deep links apply the same generated policy before mounting a view", () => {
  const { result, renders } = render("/WikiPage/p?scope=team", viewer);
  assert.equal(renders, 1);
  assert.match(result, /detail\/p\/team/);
  assert.match(result, /href="\/Space\?scope=team"/);
  assert.doesNotMatch(result, /数据源|同步/);
  for (const [path, principal] of [
    ["/WikiPage", null],
    ["/WikiPage/new", viewer],
    ["/WikiPage/p/edit", { ...editor, roles: viewer.roles }],
    ["/WikiPage/p/edit", { ...editor, permissions: viewer.permissions }],
    ["/WikiPage/p/edit?scope=other", editor],
    ["/WikiPage/p", { ...editor, scopes: ["other"] }],
    ["/sync", editor],
  ] as const) {
    const denied = render(path, principal);
    assert.equal(denied.renders, 0, path);
    assert.match(denied.result, /无访问权限/);
  }
  assert.match(render("/WikiPage/p/edit", editor).result, /edit\/p\/team/);
  assert.match(render("/WikiPage/p/edit/more", editor).result, /页面不存在/);
  assert.match(
    render("/sync", {
      ...editor,
      roles: ["admin"],
      permissions: [...editor.permissions, "refresh:trigger"],
    }).result,
    /任务/,
  );
});

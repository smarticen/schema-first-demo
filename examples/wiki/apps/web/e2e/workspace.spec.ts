import { createSampleDocument, invite, removeMemberAndRecheck, reviewVisibleTab, textEnd, expectStableAfterReply } from "./workspaceSteps";
import { fromBinary } from "@bufbuild/protobuf";
import {
  BrowseDirectoryRequestSchema,
  SpaceGraphRequestSchema,
} from "@client/wiki/v1/wiki_pb";
import { IssueAgentTokenRequestSchema } from "@client/space/v1/space_pb";
import { SearchKnowledgeRequestSchema } from "@client/retrieval/v1/retrieval_pb";
import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";

const btn = (p: Page, name: string) =>
  p.getByRole("button", { name, exact: true });
const link = (p: Page, name: string) =>
  p.getByRole("link", { name, exact: true });
const tab = (p: Page, name: string) =>
  p.getByRole("tab", { name, exact: true });
const paragraph = (p: Page, n = 1) =>
  p.getByLabel("正文 " + n, { exact: true });
const saved = (p: Page) =>
  expect(p.locator(".edit-toolbar [role=status]")).toContainText("草稿已保存");

async function register(p: Page, name: string) {
  const email = randomUUID() + "@example.org";
  await p.goto("/");
  await btn(p, "注册账号").click();
  await p.locator('input[name="email"]').fill(email);
  await p.locator('input[name="name"]').fill(name);
  await p.locator('input[name="passphrase"]').fill("Test-" + randomUUID());
  await btn(p, "注册并登录").click();
  await expect(p.locator(".space-entry").first()).toBeVisible({
    timeout: 95_000,
  });
  return email;
}

async function create(p: Page, name: string) {
  await btn(p, "新建空间").click();
  await p.locator('[data-field="name"] input').fill(name);
  await btn(p, "创建空间").click();
  await expect(p.locator(".blueprints")).toBeVisible();
}

async function openNewDoc(p: Page) {
  await link(p, "文档库").click();
  await btn(p, "新建文档").click();
  await p
    .getByRole("dialog")
    .locator('input[name="title"]')
    .fill("降雨记录如何交接");
  await btn(p, "保存").click();
  await saved(p);
  await expect(paragraph(p)).toBeEditable();
}

async function editMultipleBlocks(page: Page) {
  const first = paragraph(page);
  await first.press("End");
  await first.evaluate((box) => {
    const data = new DataTransfer();
    data.setData("text/plain", "一\r\n二\n三");
    box.dispatchEvent(
      new ClipboardEvent("paste", {
        clipboardData: data,
        bubbles: true,
        cancelable: true,
      }),
    );
  });
  await expect(paragraph(page, 3)).toHaveValue("三");
  await page.keyboard.press("Control+z");
  await expect(first).toHaveValue("甲乙原始资料");
  await expect(paragraph(page, 2)).toHaveCount(0);
  await page.keyboard.press("Control+Shift+z");
  await expect(paragraph(page, 3)).toHaveValue("三");
  await first.press("Control+a");
  await page.keyboard.press("Control+a");
  await expect(page.locator(".edit-block[data-selected]")).toHaveCount(3);
  await page.keyboard.press("Backspace");
  await expect(first).toHaveValue("");
  await expect(paragraph(page, 2)).toHaveCount(0);
  await page.keyboard.press("Control+z");
  await expect(paragraph(page, 3)).toHaveValue("三");
  await paragraph(page, 2).press("Home");
  await page.keyboard.press("Backspace");
  await expect(first).toHaveValue("甲乙原始资料一二");
  await expect(paragraph(page, 2)).toHaveValue("三");
  await saved(page);
}

async function pendingDraft(tab: Page) {
  return tab.evaluate(
    () =>
      new Promise<boolean>((resolve, reject) => {
        const open = indexedDB.open("wiki-drafts");
        open.onerror = () => reject(open.error);
        open.onsuccess = () => {
          const db = open.result;
          const get = db
            .transaction("unconfirmed")
            .objectStore("unconfirmed")
            .getAll();
          get.onerror = () => reject(get.error);
          get.onsuccess = () =>
            resolve(get.result.some((v) => (v?.bytes ?? v)?.byteLength > 0));
          db.close();
        };
      }),
  );
}

test("标准 WebSocket 同账号双标签断线、纯删除恢复及登出", async ({
  page: p,
}) => {
  test.slow();
  await register(p, "记录员");
  await create(p, "标签页验收");
  await openNewDoc(p);
  await paragraph(p).fill("原始资料待删");
  await saved(p);
  const tab = await p.context().newPage();
  const urls: string[] = [];
  let hold = false;
  let interrupt!: () => Promise<void>;
  await tab.routeWebSocket("**/live/**", (ws) => {
    urls.push(ws.url());
    const server = ws.connectToServer();
    interrupt = () => ws.close({ code: 4403, reason: "membership changed" });
    ws.onMessage((frame) => {
      if (!hold) server.send(frame);
    });
  });
  await tab.goto(p.url());
  await saved(tab);
  await interrupt();
  await expect.poll(() => urls.length).toBe(2);
  await saved(tab);
  expect(new URL(urls[0]!).search).toBe("");
  expect(urls[0]).toEqual(urls[1]);
  await paragraph(tab).press("Home");
  await paragraph(tab).pressSequentially("乙");
  await expect(paragraph(p)).toHaveValue("乙原始资料待删");
  await saved(tab);
  await expect.poll(() => pendingDraft(tab)).toBe(false);

  // Simulate an outgoing frame lost immediately before a tab closes.
  // The same-browser peer must not receive it by BroadcastChannel.
  hold = true;
  await paragraph(tab).fill("乙原始资料");
  await expect.poll(() => pendingDraft(tab)).toBe(true);
  await paragraph(p).press("Home");
  await paragraph(p).pressSequentially("甲");
  await expect(paragraph(tab)).toHaveValue("甲乙原始资料");
  await expect(paragraph(p)).toHaveValue("甲乙原始资料待删");
  await saved(p);
  await tab.close();

  // Only the pending delete is in IndexedDB. A new Y.Doc must replay it
  // against the server draft and preserve the other tab's concurrent edit.
  const reopened = await p.context().newPage();
  await reopened.goto(p.url());
  for (const page of [p, reopened]) {
    await expect(paragraph(page)).toHaveValue("甲乙原始资料");
    await saved(page);
  }
  await expect.poll(() => pendingDraft(reopened)).toBe(false);
  await editMultipleBlocks(p);
  await expect(paragraph(reopened, 2)).toHaveValue("三");
  await btn(p, "记录员 · 账号").click();
  await btn(p, "退出登录").click();
  await expect(reopened.locator('input[name="passphrase"]')).toBeVisible();
  await expect(paragraph(reopened)).toHaveCount(0);
});

// Hold the first completion after the client has captured its visible
// snapshot. A second browser persists a deletion before the request arrives.
async function concurrentSave(p: Page, q: Page) {
  const path = "**/SaveCompleteDocument";
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await p.route(
    path,
    async (route) => {
      await held;
      await route.continue();
    },
    { times: 1 },
  );
  const requested = p.waitForRequest(path);
  try {
    await btn(p, "保存完整修订").click();
    await requested;
    await paragraph(q, 2).press("End");
    await paragraph(q, 2).press("Backspace");
    await saved(q);
    await expect(paragraph(p, 2)).toHaveValue("复核原始数");
  } finally {
    release();
  }
  await expect(
    p.getByText("文档已变化，请核对最新草稿后重新保存完整修订"),
  ).toBeVisible();
  await expect(btn(p, "保存完整修订")).toBeEnabled();
  for (const editor of [p, q]) {
    await expect(paragraph(editor, 2)).toHaveValue("复核原始数");
    await expect(editor.locator(".edit-toolbar [role=status]")).toContainText(
      "待完整保存",
    );
  }
}

test("标准 WebSocket 同步、断线恢复和撤销编辑权限", async ({
  page: p,
  browser,
}) => {
  // Allow time for two fresh account workspaces and independent browsers.
  test.slow();
  const guest = await browser.newContext();
  try {
    const q = await guest.newPage();
    const name = "协作验收";
    await register(p, "林然");
    const email = await register(q, "余桐");
    await create(p, name);
    await invite(p, q, name, email);
    await openNewDoc(p);
    const a = paragraph(p);
    const seed = "记录降雨量，核对交班时间。";
    await a.fill(seed);
    await saved(p);
    // Hash navigation in an already open tab exercises stale directory data.
    await q.goto(p.url());
    await saved(q);
    const b = paragraph(q);
    await expect(b).toHaveValue(seed);
    await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
      "2 人在线",
    );
    await b.click();
    await b.press("End");
    await expect(p.locator(".remote-caret")).toHaveCount(1);
    // An incoming update can land between two keystrokes. Both clients
    // must preserve the opposite end before the next native edit.
    for (let round = 0; round < 6; round++) {
      if (round) {
        await a.fill(seed);
        await expect(b).toHaveValue(seed);
        await b.press("End");
      }
      await a.press("Home");
      await Promise.all([a.pressSequentially("A "), b.pressSequentially(" B")]);
      for (const editor of [a, b])
        await expect(editor).toHaveValue("A " + seed + " B");
    }
    await btn(p, "评论 0").click();
    await p.getByPlaceholder("添加评论").fill("请把原始读数一同保存。");
    await btn(p, "发送").click();
    await btn(q, "评论 1").click();
    await expect(
      q.getByText("请把原始读数一同保存。", { exact: true }),
    ).toBeVisible();
    await guest.setOffline(true);
    await a.press("End");
    await a.press("Enter");
    const second = paragraph(p, 2);
    await second.fill("/");
    await second.press("ArrowDown");
    await second.press("Enter");
    await expect(second).toHaveClass("bn-h");
    await second.fill("复核原始数据");
    await saved(p);
    await guest.setOffline(false);
    await q.reload();
    await saved(q);
    await expect(paragraph(q, 2)).toHaveValue("复核原始数据");
    await btn(q, "评论 1").click();
    await expect(
      q.getByText("请把原始读数一同保存。", { exact: true }),
    ).toBeVisible();
    await p.reload();
    await saved(p);
    await expect(a).toHaveValue("A 记录降雨量，核对交班时间。 B");
    await expect(second).toHaveValue("复核原始数据");
    await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
      "待完整保存",
    );
    await concurrentSave(p, q);
    await btn(p, "保存完整修订").click();
    for (const browser of [p, q]) {
      await expect(
        browser.locator(".edit-toolbar [role=status]"),
      ).toContainText("已完整保存");
      await expect(btn(browser, "保存完整修订")).toBeDisabled();
    }
    await second.press("End");
    await second.press("Backspace");
    await expect(paragraph(q, 2)).toHaveValue("复核原始");
    await expect(btn(q, "保存完整修订")).toBeEnabled();
    await paragraph(q, 2).press("Control+s");
    await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
      "已完整保存",
    );
    await q.getByPlaceholder("添加评论").fill("读数已核实。");
    await btn(q, "发送").click();
    await expect(btn(p, "评论 2")).toBeVisible();
    await saved(q);
    await expect(btn(q, "保存完整修订")).toBeDisabled();
    // Keep the second socket connected while the owner changes its grant.
    await link(p, "空间设置").click();
    await tab(p, "空间成员").click();
    await p.getByLabel("余桐的权限").selectOption("viewer");
    await btn(p, "确认").click();
    await expect(q.locator(".edit-toolbar [role=status]")).toContainText(
      "只读",
    );
    await expect(b).not.toBeEditable();
    await expect(q.getByPlaceholder("添加评论")).toHaveCount(0);
    await expect(btn(q, "保存完整修订")).toHaveCount(0);
    await btn(p, "移除").click();
    await btn(p, "确认").click();
    await expect(b).toHaveCount(0);
    await expect(q.getByText("读数已核实。", { exact: true })).toHaveCount(0);
  } finally {
    await guest.close();
  }
});

test("草稿离开保护、预览、保存、发布和回退", async ({ page: p }) => {
  await register(p, "阿青");
  await create(p, "规程维护");
  await btn(p, "新增页面类型").first().click();
  const title = p.getByLabel("页面类型名称");
  await title.fill("设备手册");
  await link(p, "文档库").click();
  await p
    .getByRole("alertdialog")
    .getByRole("button", { name: "取消" })
    .click();
  await expect(title).toHaveValue("设备手册");
  await link(p, "文档库").click();
  await btn(p, "放弃并离开").click();
  await expect(btn(p, "新建文档")).toBeVisible();
  await link(p, "空间设置").click();
  await tab(p, "页面蓝图").click();
  await expect(p.locator(".change-dot")).toHaveCount(0);
  await btn(p, "新增页面类型").first().click();
  await title.fill("操作指南");
  await btn(p, "预览影响").click();
  await btn(p, "保存新类型").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await p
    .locator(".blueprints aside")
    .getByText("1 项待生效", { exact: false })
    .click();
  await submitAndWait(p, "已完成");
  await submitAndWait(p, "无变化");
  await tab(p, "页面蓝图").click();
  await expect(p.getByText("线上生效 · 操作指南")).toBeVisible();
  await title.fill("维护指南");
  await btn(p, "预览影响").click();
  await btn(p, "保存更改").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await p.getByText("线上生效 · 操作指南").click();
  await btn(p, "用线上结构填入草稿").click();
  await btn(p, "预览影响").click();
  await btn(p, "保存更改").click();
  await expect(p.locator(".change-dot")).toHaveCount(0);
  await expect(title).toHaveValue("操作指南");
});

async function search(p: Page, text: string) {
  await link(p, "知识检索").click();
  await p.getByLabel("检索词").fill(text);
  await btn(p, "搜索").click();
  await expect(p.locator(".result-item").first()).toBeVisible();
}

async function submitAndWait(p: Page, status: string) {
  const runs = p.locator("section.history-line");
  const count = await runs.count();
  const latest = runs.first();
  const previous = (await latest.count()) ? await latest.innerText() : "";
  await btn(p, "立即更新").click();
  if (count < 30) await expect(runs).toHaveCount(count + 1, { timeout: 95000 });
  else await expect(latest).not.toHaveText(previous, { timeout: 95000 });
  await expect(latest).toContainText("· " + status, { timeout: 95000 });
}

async function publish(p: Page) {
  await link(p, "空间设置").click();
  await tab(p, "自动更新").click();
  await submitAndWait(p, "已完成");
}

test("扩展验证 · 从检索结果定位到日志原行", async ({ page: p }) => {
  await register(p, "星野");
  await create(p, "故障排查");
  await link(p, "文档库").click();
  const picker = p.getByLabel("上传文件", { exact: true }).last();
  await expect(picker).toHaveAttribute("accept", /\.jsonl/);
  const record = '{"code":"OBS_8721","message":"同步超时"}';
  await picker.setInputFiles({
    name: "同步记录.jsonl",
    mimeType: "application/x-ndjson",
    buffer: Buffer.from('{"event":"start"}\r\n\r\n' + record + "\n"),
  });
  const preview = p.locator(".file-preview");
  await preview.getByLabel("原文位置").selectOption("p2");
  await expect(preview.locator(".excerpt")).toContainText("行 3");
  await expect(preview.locator(".excerpt")).toContainText(record);
  await link(p, "知识库").click();
  await search(p, "OBS_8721");
  const raw = p.locator(".result-item").filter({ hasText: "OBS_8721" }).first();
  await raw.locator(".result-citations button").first().click();
  const excerpt = p.getByRole("dialog").locator(".excerpt");
  await expect(excerpt).toContainText("行 3");
  await expect(excerpt).toContainText(record);
  await expect(excerpt).not.toContainText("start");
});

test("扩展验证 · 警告区块在保存修订后保留类型和内容", async ({ page: p }) => {
  await createSampleDocument(p, "小夏", "排障手册");
  const first = paragraph(p);
  await first.fill("/warning");
  await expect(p.getByRole("option", { name: "警告", exact: true })).toBeVisible();
  await first.press("Enter");
  await expect(first).toHaveClass(/\bbn-warning\b/);
  const message = "切换主节点前，请先确认备份已完成。";
  await first.fill(message);
  await saved(p);
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText("已完整保存");
  await p.reload();
  await expect(p.locator(".warning-caption")).toHaveText("警告");
  await expect(first).toHaveClass(/\bbn-warning\b/);
  await expect(first).toHaveValue(message);
});

test("表格上传、检索和反馈都使用同一份原件", async ({ page: p }) => {
  await register(p, "安若");
  await create(p, "巡检记录");
  await link(p, "文档库").click();
  const buffer = Buffer.from("站点,记录\n东侧,OBS_7284\n西侧,OBS_0208\n");
  await p.getByLabel("上传文件", { exact: true }).last().setInputFiles({
    name: "巡检站点.csv",
    mimeType: "text/csv",
    buffer,
  });
  const preview = p.locator(".file-preview");
  await expect(
    preview.locator("td").filter({ hasText: "OBS_7284" }),
  ).toContainText("B2");
  await expect(preview).not.toContainText("核验");
  const download = p.waitForEvent("download");
  await link(p, "下载原件").click();
  const file = await download;
  expect(file.suggestedFilename()).toBe("巡检站点.csv");
  const chunks: Buffer[] = [];
  for await (const part of await file.createReadStream())
    chunks.push(Buffer.from(part));
  expect(Buffer.concat(chunks)).toEqual(buffer);
  await link(p, "知识库").click();
  await search(p, "OBS_7284");
  const raw = p
    .locator(".result-item")
    .filter({ has: p.getByText("原始资料", { exact: true }) })
    .first();
  await expect(raw).toContainText("OBS_7284");
  await expect(
    p
      .locator(".result-item")
      .filter({ has: p.getByText("知识页", { exact: true }) }),
  ).toHaveCount(0);
  await raw.locator(".result-citations button").first().click();
  await expect(p.getByRole("dialog").locator(".sheet")).toContainText(
    "OBS_7284",
  );
  await p.keyboard.press("Escape");
  await publish(p);
  await search(p, "OBS_7284");
  const result = p
    .locator(".result-item")
    .filter({ has: p.getByText("知识页", { exact: true }) })
    .first();
  await expect(result).toContainText("OBS_7284");
  await result.locator("h3 a").click();
  const statement = p.locator(".statement").filter({ hasText: "OBS_7284" });
  await statement.hover();
  await statement.getByLabel("反馈原文问题").click();
  await expect(
    p.getByLabel("反馈类型").locator(`option[value=verified]`),
  ).toHaveCount(0);
  await p.getByLabel("反馈类型").selectOption("questioned");
  await p.getByLabel("疑问或处理说明").fill("核对原件的第二行与采集记录。");
  await btn(p, "提交反馈").click();
  await expect(statement).toContainText("核对原件的第二行");
  await search(p, "OBS_7284");
  await expect(result).toContainText("有异议");
  await expect(result).not.toContainText("确定答案");
});

test("窄屏导航、快速查找与编辑", async ({ page: p }) => {
  await p.setViewportSize({ width: 390, height: 844 });
  const fits = async () => {
    const overflow = await p.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  };
  await register(p, "小云");
  await fits();
  await p.locator(".space-entry").first().click();
  const opener = btn(p, "打开菜单");
  await opener.click();
  await expect(link(p, "知识库")).toBeFocused();
  await p.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await opener.press("Enter");
  await link(p, "知识库").click();
  await expect(p.locator(".sidebar.open")).toHaveCount(0);
  await expect(opener).toBeFocused();
  await fits();
  await p.keyboard.press("Control+k");
  await p.getByLabel("查找", { exact: true }).fill("观察");
  await expect(p.getByRole("listbox")).toBeVisible();
  await p.keyboard.press("Escape");
  await btn(p, "打开菜单").click();
  await openNewDoc(p);
  await paragraph(p).fill("记录今天的风向和风力。");
  await saved(p);
  await fits();
  await p.reload();
  await expect(paragraph(p)).toHaveValue("记录今天的风向和风力。");
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
    "已完整保存",
  );
  await fits();
  // An existing original can be deliberately cleared. A delete by itself
  // does not advance a Yjs state vector.
  await paragraph(p).fill("");
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
    "已完整保存",
  );
  await p.reload();
  await saved(p);
  await expect(paragraph(p)).toHaveValue("");
  await expect(btn(p, "保存完整修订")).toBeDisabled();

  await mobileBlocksAndComments(p);
  await fits();
});

async function mobileBlocksAndComments(p: Page) {
  const first = paragraph(p);
  const enter = (isComposing: boolean) =>
    first.evaluate(
      (el, composing) =>
        el.dispatchEvent(
          new InputEvent("beforeinput", {
            bubbles: true,
            cancelable: true,
            inputType: "insertLineBreak",
            isComposing: composing,
          }),
        ),
      isComposing,
    );
  await first.fill("/todo");
  await expect(p.getByRole("option", { name: "待办" })).toBeVisible();
  expect(await enter(true)).toBe(true);
  await expect(first).toHaveValue("/todo");
  expect(await enter(false)).toBe(false);
  await expect(p.getByLabel("第 1 段已完成")).toBeVisible();
  await expect(p.getByLabel("第 1 段已完成")).not.toBeChecked();
  await first.fill("查看第二次观测");
  await first.press("End");
  expect(await enter(false)).toBe(false);
  const task = p.getByLabel("第 2 段已完成");
  await expect(task).toBeVisible();
  await btn(p, "撤销").click();
  await expect(task).toHaveCount(0);
  await btn(p, "重做").click();
  await expect(task).toBeVisible();
  await paragraph(p, 2).fill("远处的风向已经发生变化。".repeat(100));
  await saved(p);
  const thread = btn(p, "评论 0");
  await thread.click();
  const close = btn(p, "关闭评论");
  await expect(close).toBeFocused();
  await expect(close).toBeInViewport();
  await close.click();
  await expect(thread).toBeFocused();
  await expect(thread).toBeInViewport();
}

async function addClaim(
  p: Page,
  name: string,
  subject: boolean,
  value: string,
) {
  await btn(p, "添加数据源").click();
  const form = p.getByRole("dialog");
  await form.locator("input[name=name]").fill(name);
  if (subject)
    await form.getByLabel("归入页面类型").selectOption({ label: "设备设置" });
  await form
    .getByRole("textbox", { name: "原文", exact: true })
    .fill("固件标识 6.1.4+ 的默认打印状态为" + value + "。");
  await form.getByText("添加结构化声明", { exact: true }).click();
  await form
    .getByLabel("按已发布问题登记原文")
    .selectOption({ label: "打印默认状态" });
  if (subject) {
    await form.getByLabel("使用这份原稿将生成的唯一主题").check();
  } else {
    await btn(p, "主题").click();
    await p
      .locator(".owner-list")
      .getByRole("button", { name: /打印机/ })
      .click();
  }
  await form.getByPlaceholder("按原文精确填写").fill("6.1.4+");
  await form.getByLabel("原文记录的值").fill(value);
  await form.getByText("同时需要的原文段落").click();
  await form.getByLabel(/第 1 段/).check();
  await btn(p, "插入原文声明").click();
  const claim = form.getByRole("region", { name: "原文声明" });
  await expect(claim).toContainText("打印默认状态");
  await expect(claim).toContainText("6.1.4+");
  await expect(claim).toContainText("第 1 段");
  const original = form.getByLabel("原始文本", { exact: true });
  await expect(original).toBeHidden();
  await expect(original).toHaveValue(/ares-facts/);
  const field = claim.getByLabel("原文值");
  await expect(field).toHaveValue(value);
  const initial = await original.inputValue();
  await field.fill("新值");
  await expect(original).toHaveValue(/"value": "新值"/);
  await field.fill(value);
  await btn(p, "查看原始文本").click();
  await expect(original).toBeVisible();
  await expect(original).toHaveValue(initial);
  await btn(p, "返回正文").click();
  await expect(field).toHaveValue(value);
  await btn(p, "保存来源").click();
  await expect(form).toHaveCount(0);
  await expect(btn(p, name + "的操作")).toBeVisible();
}
async function askPrinter(p: Page) {
  await link(p, "知识检索").click();
  await btn(p, "按问题查询").click();
  await p.getByLabel("要查什么").selectOption({ label: "打印默认状态" });
  await btn(p, "主题").click();
  await p
    .locator(".owner-list")
    .getByRole("button", { name: /打印机/ })
    .click();
  await p.getByPlaceholder("按原文精确填写").fill("6.1.4+");
  await btn(p, "查询完整依据").click();
}
test("原件登记、精确条件、未发布的反证和撤回共用事实判断", async ({
  page: p,
}) => {
  await register(p, "顾云");
  await create(p, "印刷手册");
  await btn(p, "新增页面类型").first().click();
  await p.getByLabel("页面类型名称").fill("设备设置");
  await btn(p, "添加属性").click();
  await p.getByLabel("属性名称").fill("固件标识");
  await btn(p, "新增问题").click();
  await p.getByLabel("问题名称").fill("打印默认状态");
  await p
    .getByRole("combobox", { name: "主条件", exact: true })
    .selectOption({ label: "固件标识 · 精确文本" });
  await btn(p, "预览影响").click();
  await btn(p, "保存新类型").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await publish(p);
  await tab(p, "数据源").click();
  await addClaim(p, "打印机", true, "开启");
  await publish(p);
  await askPrinter(p);
  const answer = p.locator(".fact-response");
  await expect(answer).toContainText("有确定值");
  await expect(answer.locator(".fact-value")).toContainText("开启");
  await expect(
    p.getByRole("region", { name: "采用的原文" }).getByRole("button"),
  ).toHaveCount(1);
  const photo = await answer.screenshot();
  await p
    .getByRole("combobox", { name: "来源", exact: true })
    .selectOption({ label: "打印机" });
  await p.getByLabel("检索词").fill("固件标识");
  await p
    .getByLabel("添加截图")
    .setInputFiles({ name: "附图.png", mimeType: "image/png", buffer: photo });
  await expect(p.getByAltText("用于检索的截图")).toBeVisible();
  const [request] = await Promise.all([
    p.waitForRequest(
      (r) => r.method() === "POST" && r.url().endsWith("/SearchKnowledge"),
    ),
    btn(p, "查询完整依据").click(),
  ]);
  const combined = fromBinary(
    SearchKnowledgeRequestSchema,
    request.postDataBuffer()!,
  );
  expect(combined.query).toBe("固件标识");
  expect(combined.imageData).toMatch(/^data:image\/png;base64,/);
  expect(combined.sourceId).toBeTruthy();
  expect(combined.fact?.primary?.text).toBe("6.1.4+");
  await expect(answer).toContainText("有确定值");
  await p
    .getByRole("region", { name: "采用的原文" })
    .getByRole("button", { name: /打印机/ })
    .click();
  await expect(p.getByRole("dialog")).toContainText("固件标识 6.1.4+");
  await p.keyboard.press("Escape");
  await answer.getByRole("button", { name: /查看全部依据 · 2/ }).click();
  await expect(p.getByRole("dialog")).toContainText("固件标识 6.1.4+");
  await p.keyboard.press("Escape");
  await btn(p, "移除图片").click();
  await p.getByLabel("检索词").fill("");
  await p.getByRole("combobox", { name: "来源", exact: true }).selectOption("");
  await p.getByPlaceholder("按原文精确填写").fill("7.0");
  await btn(p, "查询完整依据").click();
  await expect(answer).toContainText("未找到对应声明");
  await expect(p.getByRole("region", { name: "采用的原文" })).toHaveCount(0);
  await expect(answer.locator(".fact-value")).toHaveCount(0);
  await link(p, "空间设置").click();
  await tab(p, "数据源").click();
  await addClaim(p, "补充清单", false, "关闭");
  await btn(p, "补充清单的操作").click();
  await p.getByRole("menuitem", { name: "立即同步" }).click();
  await expect(p.getByText(/已同步 1 项/)).toBeVisible();
  await askPrinter(p);
  await expect(answer).toContainText("原件说法不一");
  await expect(answer.locator(".fact-value")).toHaveCount(2);
  await expect(answer).not.toContainText("有确定值");
  await link(p, "空间设置").click();
  await tab(p, "知识治理").click();
  await p.getByRole("button", { name: /^来源冲突\s+1$/ }).click();
  const conflict = p
    .locator(".health-item")
    .filter({ hasText: "打印默认状态" });
  await expect(conflict).toHaveCount(1);
  await expect(conflict).toContainText("6.1.4+");
  await expect(conflict).toContainText("开启");
  await expect(conflict).toContainText("关闭");
  await conflict
    .getByRole("button", { name: "核对 4 处原文", exact: true })
    .click();
  const drawer = p.getByRole("dialog");
  const references = drawer.getByRole("combobox", {
    name: "选择引用",
    exact: true,
  });
  await expect(references.locator("option")).toHaveCount(4);
  // The selector only lists positions. Each original is authorized anew
  // before the preview reveals its name or contents.
  const owners: string[] = [];
  for (let index = 0; index < 4; index++) {
    await references.selectOption(String(index));
    const title = drawer.locator(".file-preview h2").first();
    await expect(title).toBeVisible();
    owners.push(await title.innerText());
  }
  expect(owners.sort()).toEqual(["打印机", "打印机", "补充清单", "补充清单"]);
  await p.keyboard.press("Escape");
  await link(p, "关系图").click();
  await p.getByRole("radio", { name: "来源冲突页", exact: true }).click();
  await expect(btn(p, "打印机 · 来源冲突页")).toHaveAttribute(
    "data-highlighted",
    "true",
  );
  await link(p, "空间设置").click();
  await tab(p, "数据源").click();
  await btn(p, "补充清单的操作").click();
  await p.getByRole("menuitem", { name: "移除来源" }).click();
  await btn(p, "确认移除并撤回").click();
  await expect(p.getByRole("dialog")).toHaveCount(0);
  await askPrinter(p);
  await expect(answer).toContainText("有确定值");
  await expect(answer.locator(".fact-value")).toContainText("开启");
  await link(p, "空间设置").click();
  await tab(p, "知识治理").click();
  await expect(p.getByRole("button", { name: /^来源冲突\s+0$/ })).toBeVisible();
  await expect(conflict).toHaveCount(0);
});

test("侧栏的目录操作使用选中的目标，最近与我的文档跨目录打开", async ({
  page: p,
}) => {
  await register(p, "林原");
  await create(p, "产品手册");
  await link(p, "文档库").click();
  const plus = async (target: string, action: string) => {
    await btn(p, "在" + target + "中新增").click();
    await p.getByRole("menuitem", { name: action, exact: true }).click();
  };
  const saveAs = async (title: string) => {
    const dialog = p.getByRole("dialog");
    await dialog.locator('input[name="title"]').fill(title);
    await dialog.getByRole("button", { name: "保存", exact: true }).click();
    await expect(dialog).toHaveCount(0);
  };
  await plus("全部文档", "新建子目录");
  await saveAs("编写中");
  await expect(
    p.getByRole("heading", { name: "编写中", exact: true }),
  ).toBeVisible();
  await plus("编写中", "新建子目录");
  await saveAs("交接材料");
  await plus("交接材料", "新建在线文档");
  await saveAs("交接要点");
  await saved(p);
  await expect(paragraph(p)).toBeEditable();
  const crumbs = p.getByRole("navigation", { name: "当前位置" });
  await expect(crumbs).toContainText("交接要点");
  await btn(p, "上级目录").click();
  await p.getByRole("menuitem", { name: "编写中", exact: true }).click();
  await expect(
    p.getByRole("heading", { name: "编写中", exact: true }),
  ).toBeVisible();
  const choose = p.waitForEvent("filechooser");
  await plus("交接材料", "上传本地文件");
  await (
    await choose
  ).setFiles({
    name: "站点.csv",
    mimeType: "text/csv",
    buffer: Buffer.from("站点,序号\n西区,OBS_408\n"),
  });
  await expect(p.locator(".file-preview")).toContainText("OBS_408");
  await expect(crumbs).toContainText("交接材料");
  await link(p, "全部文档").click();
  await expect(btn(p, "打开最近更新的交接要点")).toBeVisible();
  await tab(p, "我的文档").click();
  const list = p.getByRole("tabpanel");
  await expect(list).toContainText("交接要点");
  await expect(list).toContainText("站点.csv");
  await p.getByRole("searchbox", { name: "查找文档" }).fill("交接要点");
  await expect(list).not.toContainText("站点.csv");
  await list.getByRole("button", { name: "交接要点", exact: true }).click();
  await saved(p);
  await expect(paragraph(p)).toBeEditable();
  await p.setViewportSize({ width: 390, height: 844 });
  await btn(p, "打开菜单").click();
  await link(p, "全部文档").click();
  await expect(btn(p, "打开最近更新的站点.csv")).toBeVisible();
  expect(
    await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
  ).toBe(true);
});

test("标准 WebSocket 选区批注、失效定位和键盘区块编辑", async ({ page: p }) => {
  test.slow();
  await register(p, "观测站逐项交接登记记录员");
  await p.locator(".space-entry").first().click();
  await openNewDoc(p);
  const first = paragraph(p);
  await first.fill("甲乙原始资料");
  await saved(p);
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
    "已完整保存",
  );

  // The quote is a pair of relative Y.Text positions, never a second copy.
  await first.evaluate((el) => {
    const box = el as HTMLTextAreaElement;
    box.focus();
    box.setSelectionRange(2, 6);
  });
  await p.keyboard.press("Control+Alt+m");
  const composer = p.getByPlaceholder("添加评论");
  await expect(composer).toBeFocused();
  await expect(btn(p, "定位第 1 段")).toContainText("原始资料");
  await composer.fill("数值已核实。");
  await composer.press("Control+Enter");
  await expect(btn(p, "评论 1")).toBeVisible();
  await saved(p);
  await expect(btn(p, "保存完整修订")).toBeDisabled();

  await first.press("Home");
  await first.pressSequentially("补");
  await saved(p);
  const guest = await p.context().newPage();
  await guest.goto(p.url());
  await saved(guest);
  await btn(guest, "评论 1").click();
  const target = btn(guest, "定位第 1 段");
  await expect(target).toContainText("原始资料");
  await target.click();
  await expect(paragraph(guest)).toBeFocused();
  expect(
    await paragraph(guest).evaluate((el) => {
      const box = el as HTMLTextAreaElement;
      return box.value.slice(box.selectionStart, box.selectionEnd);
    }),
  ).toBe("原始资料");
  await guest.keyboard.press("Backspace");
  await expect(first).toHaveValue("补甲乙");
  for (const tab of [p, guest]) {
    await expect(btn(tab, "定位第 1 段")).toHaveCount(0);
    await expect(tab.getByText("引用内容已移除")).toBeVisible();
    await expect(tab.getByText("数值已核实。", { exact: true })).toBeVisible();
  }
  await btn(p, "关闭评论").click();
  await first.press("End");
  await first.press("Enter");
  const task = paragraph(p, 2);
  await task.fill("/待办");
  await expect(p.getByRole("option", { name: "待办" })).toBeVisible();
  await task.press("Enter");
  await task.fill("核对签名");
  await task.press("Control+Enter");
  await expect(guest.getByLabel("第 2 段已完成")).toBeChecked();
  await task.press("End");
  await task.press("Enter");
  const hint = paragraph(p, 3);
  await expect(p.getByLabel("第 3 段已完成")).not.toBeChecked();
  await hint.press("Enter");
  await expect(p.getByLabel("第 3 段已完成")).toHaveCount(0);
  await hint.fill("/提示框");
  await hint.press("Enter");
  await expect(hint).toHaveClass("bn-callout");
  await hint.fill("注意单位");
  await hint.press("End");
  await hint.press("Enter");

  const code = paragraph(p, 4);
  await code.fill("/code");
  await code.press("Tab");
  await expect(code).toHaveClass("bn-code");
  await code.fill("记录");
  await code.press("End");
  await code.press("Enter");
  await code.press("Tab");
  await code.pressSequentially("签收");
  await expect(code).toHaveValue("记录\n  签收");
  await code.press("Control+Enter");
  const list = paragraph(p, 5);
  await list.fill("/列表");
  await list.press("Enter");
  await list.fill("待发送");
  await list.press("Home");
  await list.press("ArrowLeft");
  await expect(code).toBeFocused();
  await code.press("ArrowRight");
  await expect(list).toBeFocused();
  await saved(p);
  await expect(paragraph(guest, 4)).toHaveValue("记录\n  签收");
  await expect(guest.locator(".block-marker")).toHaveCount(1);
  // The list starts focused at the beginning. A change to a different
  // block must not rewind the next local keystroke to that old position.
  const remoteCode = paragraph(guest, 4);
  await remoteCode.press(textEnd);
  await remoteCode.pressSequentially("稿");
  await expect(code).toHaveValue("记录\n  签收稿");
  await list.press("End");
  await list.pressSequentially("件");
  await expect(list).toHaveValue("待发送件");
  await expect
    .poll(() =>
      list.evaluate((el) => (el as HTMLTextAreaElement).selectionStart),
    )
    .toBe(4);
  await saved(p);
  await guest.setViewportSize({ width: 390, height: 844 });
  await list.fill("待发送件需要根据原台账核实");
  await list.press("End");
  await saved(p);
  await expect(paragraph(guest, 5)).toHaveValue("待发送件需要根据原台账核实");
  const label = guest.locator(".remote-caret b");
  await expect(label).toBeVisible();
  await expect
    .poll(() =>
      label.evaluate((el) => {
        const bounds = el.closest(".cursor-mirror")!.getBoundingClientRect();
        const name = el.getBoundingClientRect();
        return name.left >= bounds.left - 1 && name.right <= bounds.right + 1;
      }),
    )
    .toBe(true);
  await guest.reload();
  await saved(guest);
  await btn(guest, "评论 1").click();
  await expect(guest.getByText("引用内容已移除")).toBeVisible();
  await expect(btn(guest, "定位第 1 段")).toHaveCount(0);
  await guest.close();
});

test("标准 WebSocket 拒收后本地复制、重试、确认恢复及撤权", async ({
  page: p,
}) => {
  test.slow();
  await register(p, "草稿恢复");
  await p.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await p.locator(".space-entry").first().click();
  let blocked = false;
  let reject!: () => Promise<void>;
  let connections = 0;
  await p.routeWebSocket("**/live/**", (ws) => {
    connections++;
    const server = ws.connectToServer();
    reject = () => ws.close({ code: 4409, reason: "update rejected" });
    ws.onMessage((frame) => {
      if (!blocked) server.send(frame);
    });
  });
  await openNewDoc(p);
  const first = paragraph(p);
  // A grant change can reach an in-flight status check before the
  // WebSocket receives its 4403. Re-authorize and resume the same draft.
  const before = connections;
  await p.route(
    "**/DocumentStatus",
    async (route) => {
      await route.fulfill({
        status: 403,
        contentType: "application/json",
        body: JSON.stringify({
          code: "permission_denied",
          message: "授权刚刚更新",
        }),
      });
    },
    { times: 1 },
  );
  await first.fill("已接收的正文");
  await expect.poll(() => connections).toBe(before + 1);
  await saved(p);
  await expect(first).toHaveValue("已接收的正文");
  async function rejectEdit(text: string) {
    blocked = true;
    const previous = connections;
    await first.fill(text);
    await expect.poll(() => pendingDraft(p)).toBe(true);
    await reject();
    await expect(btn(p, "复制本地文字")).toBeVisible();
    await expect(first).not.toBeEditable();
    await expect(first).toHaveValue(text);
    expect(connections).toBe(previous);
    blocked = false;
  }
  await rejectEdit("第一份本地草稿");
  await btn(p, "复制本地文字").click();
  await expect(p.getByText("本地正文和评论已复制")).toBeVisible();
  expect(await p.evaluate(() => navigator.clipboard.readText())).toBe(
    "第一份本地草稿",
  );
  await btn(p, "重试同步").click();
  await saved(p);
  await expect(first).toBeEditable();
  await expect.poll(() => pendingDraft(p)).toBe(false);

  await rejectEdit("第二份本地草稿");
  await btn(p, "重新载入服务器草稿").click();
  await btn(p, "取消").click();
  await expect(first).toHaveValue("第二份本地草稿");
  await btn(p, "重新载入服务器草稿").click();
  await btn(p, "确认舍弃本地修改").click();
  await saved(p);
  await expect(first).toHaveValue("第一份本地草稿");
  await expect.poll(() => pendingDraft(p)).toBe(false);

  await rejectEdit("第三份本地草稿");
  // Invalidate the cookie without the application's cross-tab notification.
  // A paused document must keep checking its own access.
  const res = await p.request.post("/v1/auth/logout", { data: {} });
  expect(res.ok()).toBeTruthy();
  await expect(first).toHaveCount(0);
  await expect(btn(p, "复制本地文字")).toHaveCount(0);
  await expect(p.getByLabel("待复制的本地文字")).toHaveCount(0);
});

test("标准 WebSocket 多人区块重排保留评论、同伴编辑和完整修订", async ({
  page: p,
}) => {
  test.slow();
  await register(p, "顺序验收");
  await p.locator(".space-entry").first().click();
  await openNewDoc(p);
  const a = paragraph(p);
  await a.fill("甲");
  await a.press("End");
  await a.press("Enter");
  await paragraph(p, 2).fill("乙");
  await paragraph(p, 2).press("End");
  await paragraph(p, 2).press("Enter");
  const last = paragraph(p, 3);
  await last.fill("丙");
  await last.press("Control+a");
  await last.press("Control+Alt+m");
  await p.getByLabel("添加评论").fill("核对丙的次序");
  await btn(p, "发送").click();
  await expect(btn(p, "定位第 3 段")).toContainText("丙");
  await btn(p, "关闭评论").click();
  await saved(p);
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
    "已完整保存",
  );

  const q = await p.context().newPage();
  await q.goto(p.url());
  await saved(q);
  await btn(q, "评论 1").click();
  await last.press("Control+Shift+ArrowUp");
  await expect(paragraph(p, 2)).toHaveValue("丙");
  await expect(paragraph(p, 2)).toBeFocused();
  await p.keyboard.press("Control+Shift+ArrowUp");
  await expect(paragraph(q)).toHaveValue("丙");
  await btn(q, "定位第 1 段").click();
  await paragraph(q).press("End");
  await paragraph(q).pressSequentially("改");
  await expect(a).toHaveValue("丙改");
  await btn(p, "撤销").click();
  await expect(paragraph(q, 2)).toHaveValue("丙改");
  await btn(p, "重做").click();
  await expect(paragraph(q)).toHaveValue("丙改");
  await saved(p);

  // Drop the first block after the third without replacing the Y.Text.
  await a.hover();
  await btn(p, "第 1 段操作").dragTo(last, {
    targetPosition: { x: 30, y: 26 },
  });
  await expect(last).toHaveValue("丙改");
  await expect(btn(q, "定位第 3 段")).toContainText("丙");
  await btn(p, "第 3 段操作").click();
  await p.getByRole("menuitem", { name: /上移此段/ }).click();
  await expect(paragraph(q, 2)).toHaveValue("丙改");
  await saved(p);
  await btn(p, "保存完整修订").click();
  await expect(p.locator(".edit-toolbar [role=status]")).toContainText(
    "已完整保存",
  );
  await q.reload();
  await saved(q);
  await expect(paragraph(q)).toHaveValue("甲");
  await expect(paragraph(q, 2)).toHaveValue("丙改");
  await expect(paragraph(q, 3)).toHaveValue("乙");
  await expect(btn(q, "保存完整修订")).toBeDisabled();
  await btn(q, "评论 1").click();
  await btn(q, "定位第 2 段").click();
  await expect(paragraph(q, 2)).toBeFocused();
  await q.close();
});

test("标准 WebSocket 降权只读，恢复编辑权限后需确认以前的本地删除", async ({
  page: p,
  browser,
}) => {
  test.slow();
  const guest = await browser.newContext();
  try {
    const q = await guest.newPage();
    // Drop outgoing traffic from this one socket. Further connections
    // forward every frame, including the provider's automatic SyncStep2.
    let stall!: () => void;
    await q.routeWebSocket("**/live/**", (ws) => {
      const server = ws.connectToServer();
      let held = false;
      stall = () => {
        held = true;
      };
      ws.onMessage((frame) => {
        if (!held) server.send(frame);
      });
    });
    const name = "恢复授权";
    await register(p, "辛宇");
    const email = await register(q, "江雪");
    await create(p, name);
    await invite(p, q, name, email);
    await openNewDoc(p);
    await paragraph(p).fill("已核对资料待删");
    await saved(p);

    await q.goto(p.url());
    await saved(q);
    await expect(paragraph(q)).toHaveValue("已核对资料待删");
    const settings = await p.context().newPage();
    await settings.goto(p.url());
    await saved(settings);
    await link(settings, "空间设置").click();
    await tab(settings, "空间成员").click();
    const role = settings.getByLabel("江雪的权限");
    stall();
    await paragraph(q).fill("已核对资料");
    await expect.poll(() => pendingDraft(q)).toBe(true);
    await expect(paragraph(p)).toHaveValue("已核对资料待删");

    let merged = "已核对资料";
    for (let round = 0; round < 2; round++) {
      await role.selectOption("viewer");
      await btn(settings, "确认").click();
      await expect(q.locator(".edit-toolbar [role=status]")).toContainText(
        "只读",
      );
      await expect(paragraph(q)).not.toBeEditable();
      await expect(paragraph(q)).toHaveValue(merged + "待删");
      await expect(q.getByLabel("本地合并预览")).toHaveCount(0);
      await expect(btn(q, "查看合并预览")).toHaveCount(0);
      await role.selectOption("editor");
      await btn(settings, "确认").click();
      await expect(btn(q, "查看合并预览")).toBeVisible();
      await expect(btn(q, "确认合并并同步")).toHaveCount(0);
      await btn(q, "查看合并预览").click();
      await expect(q.getByLabel("本地合并预览")).toHaveValue(merged);
      await expect.poll(() => pendingDraft(q)).toBe(true);
      await expect(paragraph(q)).toHaveValue(merged + "待删");
      await expect(paragraph(p)).toHaveValue(merged + "待删");
      // A remote edit must also retire the old plaintext preview.
      if (round === 0) {
        await paragraph(p).press("Home");
        await paragraph(p).pressSequentially("新");
        merged = "新" + merged;
        await expect(paragraph(q)).toHaveValue(merged + "待删");
        await expect(q.getByLabel("本地合并预览")).toHaveCount(0);
        await btn(q, "查看合并预览").click();
        await expect(q.getByLabel("本地合并预览")).toHaveValue(merged);
      }
    }
    await btn(q, "确认合并并同步").click();
    for (const editor of [p, q]) {
      await expect(paragraph(editor)).toHaveValue(merged);
      await saved(editor);
    }
    await expect.poll(() => pendingDraft(q)).toBe(false);
    await q.reload();
    await saved(q);
    await expect(paragraph(q)).toHaveValue(merged);
    await expect(btn(q, "查看合并预览")).toHaveCount(0);
  } finally {
    await guest.close();
  }
});

test("切换空间并返回后不再跳转到旧上传的回执", async ({ page: p }) => {
  test.slow();
  await register(p, "回执验收");
  await create(p, "临时空间");
  await link(p, "文档库").click();
  const heading = p.locator(".lib-home h1");
  await expect(heading).toHaveText("文档库");
  const address = p.url();
  await expectStableAfterReply(
    p,
    "**/UploadDocument",
    () =>
      p
        .getByLabel("上传文件", { exact: true })
        .last()
        .setInputFiles({
          name: "观察回执.md",
          mimeType: "text/markdown",
          buffer: Buffer.from("# 观察回执\n这是原空间中成功上传的完整材料。"),
        }),
    async () => {
      await p.locator(".space-picker").click();
      await p.getByRole("menuitem").filter({ hasText: "自然观察手册" }).click();
      await expect(p.locator(".space-picker")).toContainText("自然观察手册");
      await p.goBack();
    },
    async () => {
      await expect(p).toHaveURL(address);
      await expect(heading).toHaveText("文档库");
      await expect(
        p.locator(".lib-file-main").filter({ hasText: "观察回执" }),
      ).toBeVisible();
    },
  );
});

test("收藏、相关页面与反向引用都跳转到当前可见的内容", async ({ page: p }) => {
  await register(p, "纸鸢");
  await p.locator(".space-entry").first().click();
  await p
    .locator(".directory-grid .category")
    .filter({ hasText: "天空观察" })
    .click();
  const collection = p.locator(".collection");
  const pageRow = (title: string) =>
    collection.locator(".page-row").filter({ hasText: title });
  await pageRow("月相记录方法").click();
  const heading = p.locator(".reading h1");
  await expect(heading).toHaveText("月相记录方法");
  await btn(p, "收藏页面").click();
  const starred = p
    .locator(".sidebar-tree > a.tree-link")
    .filter({ hasText: "月相记录方法" });
  await expect(starred).toBeVisible();

  const related = p.getByRole("region", { name: "相关页面" });
  const group = related
    .locator(".incoming")
    .filter({ hasText: "辨认云的形态" });
  await group.getByRole("link", { name: "查看全部" }).click();
  await expect(
    collection.getByRole("button", { name: "月相记录方法" }),
  ).toBeVisible();
  await expect(collection).toContainText("引用的页面");
  await pageRow("辨认云的形态").click();
  await expect(heading).toHaveText("辨认云的形态");
  const inbound = p.getByRole("region", { name: "反向引用" });
  await inbound
    .getByRole("link", { name: "月相记录方法", exact: true })
    .click();
  await expect(heading).toHaveText("月相记录方法");
  await p.locator(".reading .refs button").first().click();
  const source = p.getByRole("dialog");
  await source
    .locator("summary")
    .filter({ hasText: /被 .* 页引用/ })
    .first()
    .click();
  await expect(
    source.getByRole("button", { name: "月相记录方法", exact: true }),
  ).toBeVisible();
  await p.keyboard.press("Escape");
  await btn(p, "取消收藏").click();
  await expect(starred).toHaveCount(0);
});

test("步骤动图在当前位置暂停、恢复并直达所引段落", async ({ page: p }) => {
  test.slow();
  await register(p, "原图验收");
  await create(p, "图文说明");
  await link(p, "文档库").click();
  // Two one-pixel frames, black and white, each lasting 200 ms.
  const gif = Buffer.from(
    "47494638396101000100800000000000ffffff" +
      "21ff0b4e45545343415045322e300301000000" +
      "21f90400140000002c0000000001000100000202440100" +
      "21f90400140000002c00000000010001000002024c01003b",
    "hex",
  );
  await p
    .getByLabel("上传文件", { exact: true })
    .last()
    .setInputFiles({
      name: "操作步骤.md",
      mimeType: "text/markdown",
      buffer: Buffer.from(
        "记录实验 GIF_TEST_7023。\n\n导出结果。![导出动图](data:image/gif;base64," +
          gif.toString("base64") +
          ")",
      ),
    });
  await expect(p.locator(".file-preview .asset").first()).toBeVisible();
  await publish(p);
  await search(p, "GIF_TEST_7023");
  await p
    .locator(".result-item")
    .filter({ has: p.getByText("知识页", { exact: true }) })
    .first()
    .locator("h3 a")
    .click();
  const asset = p.locator(".reading .asset").first();
  await asset.scrollIntoViewIfNeeded();
  const frame = asset.locator("canvas");
  await expect(frame).toBeVisible();
  const pixel = () =>
    frame.evaluate(
      (c: HTMLCanvasElement) =>
        c.getContext("2d")!.getImageData(0, 0, 1, 1).data[0]!,
    );
  const first = await pixel();
  await expect.poll(pixel).not.toEqual(first);
  await asset.getByRole("button", { name: "暂停动图" }).click();
  const stopped = await pixel();
  // During a full cycle no frame should change, including a late decode.
  await expect(
    frame.evaluate(async (c: HTMLCanvasElement) => {
      const samples = new Set<number>();
      const end = performance.now() + 500;
      do {
        samples.add(c.getContext("2d")!.getImageData(0, 0, 1, 1).data[0]!);
        await new Promise<void>((resolve) =>
          requestAnimationFrame(() => resolve()),
        );
      } while (performance.now() < end);
      return [...samples];
    }),
  ).resolves.toEqual([stopped]);
  await asset.getByRole("button", { name: "播放动图" }).click();
  await expect.poll(pixel).not.toEqual(stopped);
  await asset.getByRole("button", { name: "查看动图来源" }).click();
  const source = p.getByRole("dialog");
  await expect(source.getByLabel("原文位置")).toHaveValue("p2");
  await expect(source.locator(".excerpt .asset")).toBeVisible();
  await expect(source.locator(".excerpt")).toContainText("导出结果");
  await expect(source.locator(".excerpt")).not.toContainText("GIF_TEST_7023");
});

test("AI 助手的提案须由管理员核对原件后写入", async ({ page: p, request }) => {
  await register(p, "值班主管");
  await create(p, "售后归档");
  await link(p, "文档库").click();
  await btn(p, "在全部文档中新增").click();
  await p.getByRole("menuitem", { name: "新建子目录", exact: true }).click();
  const dialog = p.getByRole("dialog");
  await dialog.locator('input[name="title"]').fill("客服案例");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await link(p, "空间设置").click();
  await tab(p, "Agent 接入").click();
  await btn(p, "创建接入凭证").click();
  await dialog.getByLabel("凭证名称").fill("值班助手");
  await dialog.getByLabel("授权类型").selectOption("write");
  await dialog.getByLabel("文档目录").selectOption({ label: "客服案例" });
  await expect(dialog.getByLabel("核实方式")).toHaveValue("review");
  await dialog.getByLabel("新建案例").check();
  const [issue] = await Promise.all([
    p.waitForRequest((r) => r.url().endsWith("/IssueAgentToken")),
    btn(p, "生成凭证").click(),
  ]);
  const { spaceId, folderId, scopes } = fromBinary(
    IssueAgentTokenRequestSchema,
    issue.postDataBuffer()!,
  );
  expect(scopes).toContain("case:review");
  expect(scopes).toContain("case:create");
  expect(folderId).toBeTruthy();
  const token = await dialog
    .getByLabel("接入凭证", { exact: true })
    .inputValue();
  expect(token.startsWith("wiki_")).toBe(true);
  await btn(p, "完成").click();
  // The assistant uses only its own credential, without the administrator's cookie.
  const write = async () => {
    const result = await request.post("/v1/spaces/" + spaceId + "/cases", {
      // Match the generated Kratos client. JSON alone selects Go struct
      // tags, whereas ProtoJSON handles the contract's camelCase fields.
      headers: {
        Authorization: "Bearer " + token,
        "Content-Type": "application/protojson",
        Accept: "application/protojson",
      },
      data: {
        spaceId,
        folderId,
        system: "support",
        caseId: "A17",
        eventId: "first",
        action: "create",
        title: "报表分页案例",
        context: "特殊纸型没有分页",
        solution: "按纸型核对页边距",
        evidence: ["售后工单 A17 原始截图"],
        confirmed: true,
      },
    });
    expect(result.status()).toBe(200);
    return result.json();
  };
  expect((await write()).pending).toBe(true);
  await btn(p, "刷新待核实案例").click();
  const review = p.getByRole("region", { name: "待核实案例" });
  await review.getByText("报表分页案例").click();
  await expect(review).toContainText("特殊纸型没有分页");
  await expect(review).toContainText("售后工单 A17 原始截图");
  await btn(p, "确认并写入").click();
  await expect(review.getByRole("checkbox")).not.toBeChecked();
  expect((await write()).pending).toBe(true);
  await review.getByRole("checkbox").check();
  await btn(p, "确认并写入").click();
  await expect(review).toContainText("暂无待核实的案例");
  const saved = await write();
  expect(saved.replayed).toBe(true);
  expect(saved.id).toBeTruthy();
  expect(saved.version).toBeTruthy();
  await link(p, "文档库").click();
  await expect(
    p.getByText("报表分页案例", { exact: true }).first(),
  ).toBeVisible();
});

test("局部关系图按空间请求一至二跳，不遍历全部目录", async ({ page: p }) => {
  await register(p, "图谱验收");
  await p.locator(".space-entry").first().click();
  await p
    .locator(".directory-grid .category")
    .filter({ hasText: "天空观察" })
    .click();
  await p
    .locator(".collection .page-row")
    .filter({ hasText: "月相记录方法" })
    .click();
  await expect(p.locator(".reading h1")).toHaveText("月相记录方法");
  const crawls: string[] = [];
  p.on("request", (r) => {
    if (r.method() !== "POST" || !r.url().endsWith("/BrowseDirectory")) return;
    const input = fromBinary(BrowseDirectoryRequestSchema, r.postDataBuffer()!);
    if (input.nodeType === "*" || input.cursor)
      crawls.push(input.cursor || "first");
  });
  const waiting = (hops: number) =>
    p.waitForRequest(
      (r) =>
        r.method() === "POST" &&
        r.url().endsWith("/SpaceGraph") &&
        fromBinary(SpaceGraphRequestSchema, r.postDataBuffer()!).hops === hops,
    );
  const [request] = await Promise.all([waiting(1), btn(p, "关系图").click()]);
  const local = fromBinary(SpaceGraphRequestSchema, request.postDataBuffer()!);
  expect(local.limit).toBe(30);
  expect(local.centerId).toBeTruthy();
  expect(local.spaceId).toBeTruthy();
  await expect(p.getByRole("heading", { name: "局部关系图" })).toBeVisible();
  const graph = p.locator(".graph-svg");
  const cloud = graph.getByRole("button", {
    name: "辨认云的形态",
    exact: true,
  });
  await expect(cloud).toBeVisible();
  const [two] = await Promise.all([waiting(2), btn(p, "2 跳").click()]);
  const extended = fromBinary(SpaceGraphRequestSchema, two.postDataBuffer()!);
  expect(extended.centerId).toBe(local.centerId);
  expect(extended.spaceId).toBe(local.spaceId);
  await cloud.press("Enter");
  await expect(p.locator(".panel strong")).toContainText("辨认云的形态");
  const [all] = await Promise.all([waiting(0), btn(p, "全局").click()]);
  const global = fromBinary(SpaceGraphRequestSchema, all.postDataBuffer()!);
  expect(global.centerId).toBe("");
  expect(global.limit).toBe(120);
  const search = p.getByLabel("搜索节点");
  await search.fill("月相");
  await expect(
    graph.getByRole("button", { name: "月相记录方法", exact: true }),
  ).toBeVisible();
  await expect(cloud).toHaveCount(0);
  await expect(search).toBeFocused();
  expect(crawls).toEqual([]);
});

test("空段全选保护、输入法、撤销重选及代码块键盘导航", async ({
  page: p,
  browser,
}) => {
  test.slow();
  const guest = await browser.newContext();
  try {
    const q = await guest.newPage();
    const name = "键盘交接";
    await register(p, "陈新");
    const email = await register(q, "陈阅");
    await create(p, name);
    await invite(p, q, name, email, "viewer");
    await openNewDoc(p);
    const first = paragraph(p);
    const empty = paragraph(p, 2);
    const code = paragraph(p, 3);
    const selected = (tab: Page) => tab.locator(".edit-block[data-selected]");
    await first.fill("保留原记录");
    await first.press("End");
    await first.press("Enter");
    await empty.press("Enter");
    await code.fill("/code");
    await code.press("Enter");
    await code.fill("  return 42");
    await code.press("Escape");
    await p.keyboard.press("Tab");
    await expect(btn(p, "新增段落")).toBeFocused();
    await code.press("Escape");
    await p.keyboard.press("Shift+Tab");
    await expect(btn(p, "第 3 段操作")).toBeFocused();
    await expect(code).toHaveValue("  return 42");

    await empty.press("Control+a");
    await expect(selected(p)).toHaveCount(0);
    await p.keyboard.press("x");
    await expect(empty).toHaveValue("x");
    await p.keyboard.press("Control+z");
    await expect(empty).toHaveValue("");
    await expect(first).toHaveValue("保留原记录");
    await empty.press("Control+a");
    await expect(selected(p)).toHaveCount(0);
    await empty.evaluate((el) => {
      const init = { bubbles: true, cancelable: true };
      el.dispatchEvent(new CompositionEvent("compositionstart", init));
      el.dispatchEvent(
        new KeyboardEvent("keydown", {
          ...init,
          key: "Enter",
          isComposing: true,
        }),
      );
      el.dispatchEvent(new CompositionEvent("compositionend", init));
      el.dispatchEvent(new KeyboardEvent("keyup", { ...init, key: "Enter" }));
    });
    await expect(code).toHaveValue("  return 42");
    await empty.press("Control+a");
    await expect(selected(p)).toHaveCount(0);
    await p.keyboard.press("Control+a");
    await expect(selected(p)).toHaveCount(3);
    await p.keyboard.press("Backspace");
    await expect(empty).toHaveCount(0);
    await p.keyboard.press("Control+z");
    await expect(code).toHaveValue("  return 42");
    await empty.press("Control+a");
    await expect(selected(p)).toHaveCount(0);
    await saved(p);

    await q.goto(p.url());
    await expect(q.locator(".edit-toolbar [role=status]")).toContainText(
      "只读",
    );
    await expect(paragraph(q, 2)).not.toBeEditable();
    await paragraph(q, 2).press("Control+a");
    await expect(selected(q)).toHaveCount(0);
    await q.keyboard.press("Control+a");
    await expect(selected(q)).toHaveCount(3);
    await q.keyboard.press("Delete");
    await q.keyboard.press("Escape");
    await expect(selected(q)).toHaveCount(0);
    await paragraph(q, 3).press("Shift+Tab");
    await expect(paragraph(q, 2)).toBeFocused();
    await expect(paragraph(q)).toHaveValue("保留原记录");
    await expect(paragraph(q, 3)).toHaveValue("  return 42");
    await expect(btn(q, "保存完整修订")).toHaveCount(0);
  } finally {
    await guest.close();
  }
});

test("关系图只有一个制表焦点，方向键选择后可直接移出", async ({ page: p }) => {
  await register(p, "图谱键盘验收");
  await p.locator(".space-entry").first().click();
  await link(p, "关系图").click();
  const graph = p.getByRole("group", { name: "关系图节点" });
  const nodes = graph.getByRole("button");
  const stop = graph.locator('g[data-id][tabindex="0"]');
  await expect(stop).toHaveCount(1);
  await expect(nodes.nth(1)).toBeVisible();
  await stop.focus();
  await p.keyboard.press("End");
  await expect(nodes.last()).toBeFocused();
  await p.keyboard.press("Home");
  await expect(nodes.first()).toBeFocused();
  await p.keyboard.press("ArrowRight");
  await expect(nodes.nth(1)).toBeFocused();
  await expect(nodes.nth(1)).toHaveAttribute("aria-pressed", "true");
  await expect(stop).toHaveCount(1);
  await p.keyboard.press("Tab");
  await expect(btn(p, "−")).toBeFocused();
  await p.keyboard.press("Shift+Tab");
  await expect(nodes.nth(1)).toBeFocused();
  await p.keyboard.press("ArrowUp");
  await expect(nodes.first()).toBeFocused();
});

test("快速搜索重查失权不显示旧标题，窄屏图谱跟随指针", async ({ page: p }) => {
  await register(p, "查找复核");
  await p.locator(".space-entry").first().click();
  await expect(link(p, "关系图")).toBeVisible();
  await p.keyboard.press("Control+k");
  const finder = p.getByRole("dialog");
  await finder.getByRole("combobox").fill("月相");
  const title = finder.getByRole("option").filter({ hasText: "月相记录方法" });
  await expect(title).toBeVisible();
  await p.route("**/BrowseDirectory", async (route) => {
    const body = route.request().postDataBuffer();
    if (
      body &&
      fromBinary(BrowseDirectoryRequestSchema, body).query === "月相"
    ) {
      await route.fulfill({
        status: 403,
        contentType: "application/json",
        body: JSON.stringify({
          code: "permission_denied",
          message: "权限已变化",
        }),
      });
    } else await route.continue();
  });
  await reviewVisibleTab(p);
  await expect(finder.getByRole("alert")).toBeVisible();
  await expect(title).toHaveCount(0);
  await p.keyboard.press("Escape");
  await link(p, "关系图").click();
  const svg = p.locator(".graph-svg");
  await expect(svg.locator("g[data-id]").first()).toBeVisible();
  await p.setViewportSize({ width: 390, height: 844 });
  await svg.scrollIntoViewIfNeeded();
  const rect = (await svg.boundingBox())!;
  const center = () =>
    svg
      .locator(":scope > g")
      .evaluate((el) => (el as SVGGElement).getScreenCTM()!.e);
  const start = await center();
  await p.mouse.move(rect.x + 24, rect.y + 24);
  await p.mouse.down();
  await p.mouse.move(rect.x + 72, rect.y + 24);
  await p.mouse.up();
  await expect.poll(async () => (await center()) - start).toBeCloseTo(48, 0);
});

test("管理员撤销时清空一次性凭证，成员离开后旧工作区不可复现", async ({
  page: p,
  browser,
}) => {
  test.slow();
  const other = await browser.newContext();
  try {
    const q = await other.newPage();
    await register(p, "账号管理");
    const email = await register(q, "委派管理");
    const name = "重新核对授权";
    await create(p, name);
    await invite(p, q, name, email, "admin");
    await link(q, "空间设置").click();
    await tab(q, "Agent 接入").click();
    await btn(q, "创建接入凭证").click();
    const modal = q.getByRole("dialog");
    await modal.getByLabel("凭证名称").fill("临时工具");
    await btn(q, "生成凭证").click();
    const once = modal.getByLabel("接入凭证");
    await expect(once).toBeVisible();
    await tab(p, "Agent 接入").click();
    const token = p.locator(".history-line").filter({ hasText: "临时工具" });
    await token.getByRole("button", { name: "撤销" }).click();
    await p
      .getByRole("alertdialog")
      .getByRole("button", { name: "删除" })
      .click();
    await expect(token).toHaveCount(0);
    await reviewVisibleTab(q);
    await expect(once).toHaveCount(0);
    await expect(modal).toHaveCount(0);

    // Keep only the compact MySpaces check operational. Retrying the full
    // load must not expose the previous roster while the retry is failing.
    await q.route("**/ListSpaces", (route) => route.abort("failed"));
    await tab(p, "空间成员").click();
    await p.reload();
    await removeMemberAndRecheck(p, q);
    await expect(btn(q, "创建接入凭证")).toHaveCount(0);
    await Promise.all([
      q.waitForEvent("requestfailed", (request) =>
        request.url().endsWith("/ListSpaces"),
      ),
      btn(q, "重试").click(),
    ]);
    await expect(q.locator(".sidebar")).toHaveCount(0);
    await q.unroute("**/ListSpaces");
    await btn(q, "重试").click();
    await expect(q.getByText("无法访问此空间")).toBeVisible();
  } finally {
    await other.close();
  }
});

test("目录刷新断网保留本地草稿，移除后重授相同角色须重新确认", async ({
  page: p,
  browser,
}) => {
  test.slow();
  const guest = await browser.newContext();
  try {
    const q = await guest.newPage();
    const name = "核对旧授权";
    await register(p, "文档维护");
    const email = await register(q, "文档协作");
    await create(p, name);
    await invite(p, q, name, email);
    await openNewDoc(p);
    await paragraph(p).fill("原始记录");
    await saved(p);
    const doc = p.url();
    // Hold outgoing frames until the old grant is gone. On re-entry all
    // frames (including the provider's first SyncStep2) are delivered.
    let stalled = false;
    await q.routeWebSocket("**/live/**", (ws) => {
      const server = ws.connectToServer();
      ws.onMessage((frame) => {
        if (!stalled) server.send(frame);
      });
    });
    await q.goto(doc);
    await saved(q);
    await expect(paragraph(q)).toHaveValue("原始记录");
    stalled = true;
    await paragraph(q).fill("旧授权下的本地修改");
    await expect.poll(() => pendingDraft(q)).toBe(true);
    let rosters = 0;
    q.on("request", (request) => {
      if (request.url().endsWith("/ListMembers")) rosters++;
    });
    await q.route("**/ListLibrary", (route) => route.abort("failed"));
    await Promise.all([
      q.waitForEvent("requestfailed", (request) =>
        request.url().endsWith("/ListLibrary"),
      ),
      reviewVisibleTab(q),
    ]);
    await expect(paragraph(q)).toHaveValue("旧授权下的本地修改");
    await expect.poll(() => pendingDraft(q)).toBe(true);
    await q.unroute("**/ListLibrary");
    await Promise.all([
      q.waitForResponse(
        (response) => response.ok() && response.url().endsWith("/ListLibrary"),
      ),
      reviewVisibleTab(q),
    ]);
    await expect(paragraph(q)).toHaveValue("旧授权下的本地修改");
    await expect(paragraph(p)).toHaveValue("原始记录");
    expect(rosters).toBe(0);
    await link(p, "空间设置").click();
    await tab(p, "空间成员").click();
    await removeMemberAndRecheck(p, q);
    await expect(paragraph(q)).toHaveCount(0);
    await expect(btn(q, "查看合并预览")).toHaveCount(0);
    await q.goto("/");
    stalled = false;
    await invite(p, q, name, email);
    await p.goto(doc);
    await saved(p);
    await q.goto(doc);
    await expect(btn(q, "查看合并预览")).toBeVisible();
    await expect(paragraph(q)).not.toBeEditable();
    await expect(paragraph(q)).toHaveValue("原始记录");
    await expect(paragraph(p)).toHaveValue("原始记录");
    await btn(q, "查看合并预览").click();
    await expect(q.getByLabel("本地合并预览")).toHaveValue(
      "旧授权下的本地修改",
    );
    await expect(paragraph(p)).toHaveValue("原始记录");
    await btn(q, "确认合并并同步").click();
    await expect(paragraph(p)).toHaveValue("旧授权下的本地修改");
    await saved(q);
    await expect.poll(() => pendingDraft(q)).toBe(false);
  } finally {
    await guest.close();
  }
});

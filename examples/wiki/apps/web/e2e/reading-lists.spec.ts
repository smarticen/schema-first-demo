import { expect, test, type Page, type Request } from "@playwright/test";
import {
  invite,
  openSampleSpace,
  registerSample,
  removeMemberAndRecheck,
  reviewVisibleTab,
  expectStableAfterReply,
} from "./workspaceSteps";

const moon = "月相记录方法";
const cloud = "辨认云的形态";
const button = (p: Page, name: string) =>
  p.getByRole("button", { name, exact: true });
const link = (p: Page, name: string) =>
  p.getByRole("link", { name, exact: true });
const nameField = (p: Page) => p.getByRole("dialog").getByLabel("清单名称");
const detail = (p: Page) => p.getByRole("region", { name: "清单内容" });

async function create(p: Page, title: string) {
  await button(p, "新建清单").click();
  await nameField(p).fill(title);
  await button(p, "创建清单").click();
  await expect(detail(p).getByRole("heading")).toHaveText(title);
}

test("从阅读页收藏到清单，跨刷新读写进度、选页和删除不改变原文", async ({
  page: p,
}, testInfo) => {
  await openSampleSpace(p, "小满");
  await p
    .locator(".directory-grid .category")
    .filter({ hasText: "天空观察" })
    .click();
  await p.locator(".collection .page-row").filter({ hasText: moon }).click();
  await expect(p.locator(".reading h1")).toHaveText(moon);
  const original = p.url();
  await button(p, "加入阅读清单").click();
  await nameField(p).fill("周末阅读");
  await button(p, "创建并加入").click();
  await expect(p.getByText("已加入「周末阅读」")).toBeVisible();
  await expect(button(p, "收藏页面")).toBeVisible();
  await link(p, "阅读清单").click();
  const list = detail(p);
  const check = list.getByRole("checkbox", { name: moon });
  await expect(check).toBeEnabled();
  const reads: string[] = [];
  const record = (req: Request) => {
    if (/\/(?:ListReadingLists|GetReadingList)$/.test(req.url()))
      reads.push(req.url());
  };
  p.on("request", record);
  await check.click();
  await expect(check).toBeChecked();
  await expect(list).toContainText("已读 1 / 1");
  p.off("request", record);
  expect(reads).toEqual([]);
  await p.reload();
  await expect(check).toBeChecked();
  await button(p, "添加页面").click();
  const dialog = p.getByRole("dialog");
  await dialog.getByLabel("搜索页面").fill("月相");
  await expect(
    dialog.getByRole("button", { name: new RegExp(moon) }),
  ).toBeDisabled();
  await dialog.getByLabel("搜索页面").fill("辨认云");
  await dialog.getByRole("button", { name: cloud }).click();
  await expect(list).toContainText("已读 1 / 2");
  await p.screenshot({ path: testInfo.outputPath("reading-desktop.png") });
  await button(p, "未读").click();
  await expect(check).toHaveCount(0);
  await expect(list.getByRole("link")).toHaveText(cloud);
  await button(p, "已读").click();
  await list.getByRole("link", { name: moon }).click();
  await expect(p).toHaveURL(original);
  await button(p, "加入阅读清单").click();
  await dialog.getByRole("button", { name: "周末阅读" }).click();
  await expect(dialog).toHaveCount(0);
  await link(p, "阅读清单").click();
  await expect(check).toBeChecked();
  await p.setViewportSize({ width: 375, height: 812 });
  await p.screenshot({ path: testInfo.outputPath("reading-mobile.png") });
  expect(
    await p.evaluate(() => document.documentElement.scrollWidth),
  ).toBeLessThanOrEqual(375);
  await check.click();
  await expect(check).not.toBeChecked();
  await expect(list).toContainText("已读 0 / 2");
  await button(p, "移出清单：" + moon).click();
  await expect(list).toContainText("已读 0 / 1");
  await button(p, "删除清单").click();
  await p.keyboard.press("Escape");
  await expect(list.getByRole("link")).toHaveText(cloud);
  await button(p, "删除清单").click();
  await p
    .getByRole("alertdialog")
    .getByRole("button", { name: "删除" })
    .click();
  await expect(p.getByText("创建第一份阅读清单")).toBeVisible();
  await p.reload();
  await expect(p.getByText("创建第一份阅读清单")).toBeVisible();
  await p.goto(original);
  await expect(p.locator(".reading h1")).toHaveText(moon);
});

test("同一篇文章在两份清单中独立计进度，删除清单保留星标和另一份进度", async ({
  page: p,
}) => {
  await openSampleSpace(p, "夏至");
  await link(p, "阅读清单").click();
  const list = detail(p);
  const check = list.getByRole("checkbox", { name: moon });
  for (const title of ["个人精读", "读书会"]) {
    await create(p, title);
    await button(p, "添加页面").click();
    const dialog = p.getByRole("dialog");
    await dialog.getByLabel("搜索页面").fill("月相");
    await dialog.getByRole("button", { name: moon }).click();
    await expect(check).toBeEnabled();
    await expect(check).not.toBeChecked();
    if (title === "个人精读") {
      await check.click();
      await expect(check).toBeChecked();
    }
  }

  await list.getByRole("link", { name: moon }).click();
  await button(p, "收藏页面").click();
  const starred = p
    .locator(".sidebar-tree > a.tree-link")
    .filter({ hasText: moon });
  await expect(starred).toBeVisible();
  await link(p, "阅读清单").click();
  await link(p, "读书会").click();
  await expect(list.getByRole("heading")).toHaveText("读书会");
  await expect(check).not.toBeChecked();
  await button(p, "删除清单").click();
  await p
    .getByRole("alertdialog")
    .getByRole("button", { name: "删除" })
    .click();
  await expect(list.getByRole("heading")).toHaveText("个人精读");
  await p.reload();
  await expect(check).toBeChecked();
  await expect(link(p, "读书会")).toHaveCount(0);
  await starred.click();
  await expect(p.locator(".reading h1")).toHaveText(moon);
  await expect(button(p, "取消收藏")).toBeVisible();
});

test("重名保留输入，旧标签页无法覆盖改名或误删新版本", async ({ page: p }) => {
  await openSampleSpace(p, "清和");
  await link(p, "阅读清单").click();
  await create(p, "观星");
  await button(p, "新建清单").click();
  await nameField(p).fill("  观星  ");
  await button(p, "创建清单").click();
  await expect(p.getByRole("dialog").getByRole("alert")).toContainText("同名");
  await expect(nameField(p)).toHaveValue("  观星  ");
  await nameField(p).fill("读书会");
  await button(p, "创建清单").click();
  await expect(detail(p).getByRole("heading")).toHaveText("读书会");
  const other = await p.context().newPage();
  await other.goto(p.url());
  async function rename(title: string) {
    await button(other, "重命名清单").click();
    await nameField(other).fill(title);
    await button(other, "保存").click();
    await expect(detail(other).getByRole("heading")).toHaveText(title);
  }
  await button(p, "重命名清单").click();
  await nameField(p).fill("较早的草稿");
  await rename("读书会 · 一月");
  await p.bringToFront();
  await button(p, "保存").click();
  await expect(p.getByRole("alert")).toContainText("清单已更新");
  await expect(detail(p).getByRole("heading")).toHaveText("读书会 · 一月");
  await button(p, "删除清单").click();
  await rename("读书会 · 二月");
  await p.bringToFront();
  await p
    .getByRole("alertdialog")
    .getByRole("button", { name: "删除" })
    .click();
  await expect(detail(p).getByRole("heading")).toHaveText("读书会 · 二月");
  await p.reload();
  await expect(detail(p).getByRole("heading")).toHaveText("读书会 · 二月");
  await link(p, "观星").click();
  await expect(detail(p).getByRole("heading")).toHaveText("观星");
});

test("延迟的已读回执不会恢复另一标签页已删除的清单", async ({ page: p }) => {
  await openSampleSpace(p, "谷雨");
  await link(p, "阅读清单").click();
  await create(p, "下次观测");
  await button(p, "添加页面").click();
  const dialog = p.getByRole("dialog");
  await dialog.getByLabel("搜索页面").fill("月相");
  await dialog.getByRole("button", { name: moon }).click();
  const check = (tab: Page) =>
    detail(tab).getByRole("checkbox", { name: moon });
  await expect(check(p)).toBeEnabled();
  const missing = () =>
    expect(p.getByRole("alert")).toContainText("找不到这份清单");
  await expectStableAfterReply(
    p,
    "**/ChangeReadingListPage",
    () => check(p).click(),
    async () => {
      const other = await p.context().newPage();
      await other.goto(p.url());
      await expect(check(other)).toBeChecked();
      await button(other, "删除清单").click();
      await other
        .getByRole("alertdialog")
        .getByRole("button", { name: "删除" })
        .click();
      await expect(other.getByText("创建第一份阅读清单")).toBeVisible();
      await reviewVisibleTab(p);
    },
    async () => {
      await missing();
      await expect(p.getByText("下次观测")).toHaveCount(0);
      await expect(check(p)).toHaveCount(0);
    },
  );
});

test("同一空间的读者只能看见自己的清单，粘贴其他成员链接也不例外", async ({
  page: p,
  browser,
}) => {
  await openSampleSpace(p, "林间");
  await link(p, "阅读清单").click();
  await create(p, "个人笔记");
  const privateLink = p.url();
  await link(p, "空间设置").click();
  const context = await browser.newContext();
  try {
    const viewer = await context.newPage();
    const email = await registerSample(viewer, "山野");
    await invite(p, viewer, "自然观察手册", email, "viewer");
    await viewer.goto(privateLink);
    await expect(viewer.getByRole("alert")).toContainText("找不到这份清单");
    await expect(viewer.getByText("个人笔记")).toHaveCount(0);
    await button(viewer, "返回我的清单").click();
    await expect(viewer.getByText("创建第一份阅读清单")).toBeVisible();
    await create(viewer, "个人笔记");
    expect(viewer.url()).not.toEqual(privateLink);
    await p.reload();
    await removeMemberAndRecheck(p, viewer);
    await expect(viewer.getByText("个人笔记")).toHaveCount(0);
  } finally {
    await context.close();
  }
});

test("清单超过一页后还能打开旧清单，刷新深链接仍指向选中的清单", async ({
  page: p,
}) => {
  await openSampleSpace(p, "清明");
  await expect(link(p, "阅读清单")).toBeVisible();
  const address = new URL(p.url());
  const space = new URL(address.hash.slice(1), address.origin).searchParams.get(
    "scope",
  );
  expect(space).toBeTruthy();
  for (let i = 1; i <= 21; i++) {
    const response = await p.request.post(
      "/v1/spaces/" + space + "/reading-lists",
      {
        data: { title: "摘录 " + i },
      },
    );
    expect(response.ok()).toBeTruthy();
  }
  await link(p, "阅读清单").click();
  const index = p.getByRole("navigation", { name: "我的清单" });
  await expect(index.getByRole("link")).toHaveCount(20);
  await button(p, "更多清单").click();
  await expect(index.getByRole("link")).toHaveCount(21);
  await link(p, "摘录 1").click();
  await expect(detail(p).getByRole("heading")).toHaveText("摘录 1");
  await p.reload();
  await expect(detail(p).getByRole("heading")).toHaveText("摘录 1");
  const current = index.getByRole("link", { name: "摘录 1", exact: true });
  await expect(current).toHaveAttribute("aria-current", "page");
  await button(p, "更多清单").click();
  await expect(index.getByRole("link")).toHaveCount(21);
  await expect(current).toHaveCount(1);
});

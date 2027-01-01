import { test, expect } from "@playwright/test";
import { openSampleSources } from "./workspaceSteps";

test("侧栏浮出、固定、键盘导航和宽度记忆均不干扰手机菜单", async ({
  page: p,
  browser,
}) => {
  test.slow();
  const desktop = { width: 1320, height: 860 };
  await p.setViewportSize(desktop);
  await openSampleSources(p, "侧栏体验");
  const button = (name: string) => p.getByRole("button", { name, exact: true });
  const sidebar = p.locator("#workspace-sidebar");
  const opener = button("展开侧栏");
  const grip = p.getByRole("separator", { name: "侧栏宽度" });
  const width = () =>
    sidebar.evaluate((el) => Math.round(el.getBoundingClientRect().width));
  const initial = await width();
  const size = async (n: number) => {
    await expect.poll(width).toBe(n);
    await expect(grip).toHaveAttribute("aria-valuenow", String(n));
  };
  await grip.press("ArrowRight");
  await size(initial + 12);
  await grip.press("Home");
  await size(204);
  const rect = (await grip.boundingBox())!;
  const x = rect.x + rect.width / 2;
  // Drag across a link row so native link dragging can interrupt the resize
  // if the handle forgets to claim the gesture.
  const row = (await sidebar
    .getByRole("link", { name: "阅读清单", exact: true })
    .boundingBox())!;
  const y = row.y + row.height / 2;
  await p.mouse.move(x, y);
  await p.mouse.down();
  await p.mouse.move(x + 130, y, { steps: 5 });
  await p.mouse.up();
  await size(334);
  await p.reload();
  await expect(grip).toBeVisible();
  await size(334);
  await p.setViewportSize({ width: 858, height: 860 });
  await size(286);
  await p.setViewportSize(desktop);
  await size(334);
  await grip.dblclick();
  await size(initial);

  await button("折叠侧栏").click();
  await expect(sidebar).toBeHidden();
  const canvas = p.locator(".canvas");
  const left = async () =>
    canvas.evaluate((el) => el.getBoundingClientRect().left);
  const edge = await left();
  await p.mouse.move(3, 15);
  await expect(sidebar).toBeVisible();
  expect(await left()).toBe(edge);
  await sidebar.locator(".space-picker").click();
  const menu = p.getByRole("menu");
  await menu.hover();
  await expect(menu).toBeVisible();
  await p.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await p.keyboard.press("Escape");
  await expect(sidebar).toBeHidden();
  await opener.hover();
  await expect(sidebar).toBeVisible();
  await p.mouse.move(700, 320);
  await expect(sidebar).toBeHidden();
  await opener.press("ArrowDown");
  await expect(
    sidebar.getByRole("link", { name: "知识库", exact: true }),
  ).toBeFocused();
  await p.keyboard.press("Escape");
  await expect(opener).toBeFocused();
  await opener.hover();
  await opener.click();
  await expect(grip).toBeVisible();
  expect(await left()).toBe(initial);

  await p.keyboard.press("Control+Backslash");
  await expect(sidebar).toBeHidden();
  await p.reload();
  await expect(opener).toBeVisible();
  await opener.hover();
  await sidebar.getByRole("link", { name: "知识检索", exact: true }).click();
  await expect(p.getByLabel("检索词")).toBeVisible();
  await expect(sidebar).toBeHidden();

  const touch = await browser.newContext({
    storageState: await p.context().storageState(),
    hasTouch: true,
    viewport: desktop,
  });
  try {
    const q = await touch.newPage();
    await q.goto(p.url());
    await q.getByRole("button", { name: "展开侧栏" }).tap();
    await expect(q.getByRole("separator", { name: "侧栏宽度" })).toBeVisible();
    await q.setViewportSize({ width: 390, height: 844 });
    await expect(q.locator("#workspace-sidebar")).toBeHidden();
    const mobile = q.getByRole("button", { name: "打开菜单" });
    await mobile.tap();
    await expect(q.locator(".sidebar.open")).toBeVisible();
    await expect(q.locator(".sidebar-resize")).toBeHidden();
    await q.keyboard.press("Escape");
    await expect(mobile).toBeFocused();

    await q.setViewportSize({ width: 667, height: 320 });
    await mobile.tap();
    const drawer = q.locator("#workspace-sidebar");
    const branch = drawer.getByRole("button", { name: "展开天空观察" });
    await expect(branch).toHaveCSS("width", "32px");
    await expect(branch).toHaveCSS("height", "32px");
    await branch.tap();
    await expect(
      drawer.getByRole("link", { name: "月相记录方法" }),
    ).toBeVisible();
    const theme = drawer.getByRole("button", { name: /使用[深浅]色模式/ });
    await theme.scrollIntoViewIfNeeded();
    await expect(theme).toBeInViewport({ ratio: 1 });
    expect(await drawer.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
    await drawer.getByRole("link", { name: "空间设置" }).tap();
    await expect(drawer).toBeHidden();
    await expect(q.getByRole("tab", { name: "数据源" })).toBeVisible();
  } finally {
    await touch.close();
  }
});

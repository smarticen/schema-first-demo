import { expect, test } from "@playwright/test";
import { createSampleDocument } from "./workspaceSteps";

test("六点菜单搜索操作、键盘选择与 Esc 恢复焦点", async ({ page }) => {
  await createSampleDocument(page, "手柄搜索", "操作筛选");

  const first = page.getByLabel("正文 1", { exact: true });
  const grip = page.getByRole("button", { name: "第 1 段操作", exact: true });
  const filter = page.getByRole("textbox", { name: "搜索操作" });
  const items = page.getByRole("menuitem");
  const text = "记录月相变化";
  await expect(first).toBeEditable();
  await first.fill(text);
  await first.hover();
  await grip.click();
  await expect(filter).toBeFocused();
  await filter.fill("无此操作");
  await expect(items).toHaveCount(0);
  await expect(page.getByText("未找到匹配的操作")).toBeVisible();
  await filter.fill("评论");
  await expect(items).toHaveCount(1);
  await filter.press("ArrowUp");
  await expect(items).toBeFocused();
  await expect(items).toHaveAccessibleName("评论此段");
  await page.keyboard.press("Escape");
  await expect(grip).toBeFocused();

  await grip.press("Enter");
  await expect(filter).toBeFocused();
  await expect(filter).toHaveValue("");
  await page.keyboard.type("todo");
  await expect(items).toHaveCount(1);
  await expect(items).toHaveAccessibleName("待办");
  await filter.press("ArrowDown");
  await expect(items).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(filter).toBeHidden();
  await expect(page.getByLabel("第 1 段已完成")).toBeVisible();
  await expect(first).toBeFocused();
  await expect(first).toHaveValue(text);
});

test("六点手柄可将段落拖到插图和富文本之前，保存重载保留次序", async ({
  page,
}) => {
  await createSampleDocument(page, "区块排序", "观测顺序");
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  const paragraph = (n: number) =>
    page.getByLabel("正文 " + n, { exact: true });
  const blocks = page.locator(".bn-blocks > .edit-block");
  const bold = page.locator(".cm-live-bold");
  const image = page.getByRole("img", { name: "月相图", exact: true });
  await expect(paragraph(1)).toBeEditable();
  await paragraph(1).fill("**傍晚观察**");
  await expect(bold).toHaveText("傍晚观察");
  await button("新增段落").click();
  await paragraph(2).fill("![月相图](/field/sky-1.svg)");
  await expect(image).toBeVisible();
  await button("新增段落").click();
  await paragraph(3).fill("先确认天气");
  const id = await paragraph(3).getAttribute("id");

  for (const [from, target] of [
    [3, image],
    [2, bold],
  ] as const) {
    await paragraph(from).hover();
    await button("第 " + from + " 段操作").dragTo(target, {
      targetPosition: { x: 8, y: 4 },
    });
    await expect(paragraph(from - 1)).toHaveAttribute("id", id!);
    await expect(blocks.nth(from - 1).locator(target)).toBeVisible();
  }

  const status = page.locator(".edit-toolbar [role=status]");
  await expect(status).toContainText("草稿已保存");
  await button("保存完整修订").click();
  await expect(status).toContainText("已完整保存");
  await page.reload();
  await expect(blocks).toHaveCount(3);
  await expect(paragraph(1)).toHaveValue("先确认天气");
  await expect(blocks.nth(1).locator(bold)).toHaveText("傍晚观察");
  await expect(blocks.nth(2).locator(image)).toBeVisible();
});

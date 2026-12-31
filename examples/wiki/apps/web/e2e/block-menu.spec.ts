import { expect, test } from "@playwright/test";
import { createSampleDocument } from "./workspaceSteps";

test("左侧加号先选区块，取消不插入，待办可撤销，表格保留原段，斜杠菜单支持键盘与说明", async ({
  page,
}) => {
  await createSampleDocument(page, "区块体验", "观察小记");

  const blocks = page.locator(".bn-blocks > .edit-block");
  const first = page.getByLabel("正文 1", { exact: true });
  const second = page.getByLabel("正文 2", { exact: true });
  const original = "在同一地点记录月相";
  await expect(first).toBeEditable();
  await first.fill(original);
  const id = await first.getAttribute("id");
  const menu = page.getByRole("menu", { name: "选择区块", exact: true });
  const item = (name: string) =>
    menu.getByRole("menuitem", { name, exact: true });
  const open = async () => {
    await first.hover();
    await blocks.first().getByRole("button", { name: "在此段后添加" }).click();
    await expect(menu).toBeVisible();
  };

  await open();
  for (const kind of ["段落", "标题", "列表", "待办", "提示", "代码", "表格"])
    await expect(item(kind)).toBeVisible();
  await expect(item("待办").getByText("添加可勾选的任务")).toBeVisible();
  await expect(blocks).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(blocks).toHaveCount(1);
  await expect(first).toHaveValue(original);

  await page.setViewportSize({ width: 390, height: 844 });
  await open();
  const left = await item("段落").boundingBox();
  const right = await item("标题").boundingBox();
  expect(left!.y).toBe(right!.y);
  expect(left!.x + left!.width).toBeLessThanOrEqual(right!.x);
  expect(right!.x + right!.width).toBeLessThanOrEqual(390);
  expect(right!.height).toBeGreaterThanOrEqual(44);
  await item("待办").click();
  await expect(second).toBeFocused();
  const task = blocks.nth(1).getByRole("checkbox");
  await expect(task).toBeVisible();
  await expect(task).not.toBeChecked();
  await page.keyboard.insertText("核对观测时间");
  await expect(second).toHaveValue("核对观测时间");
  await second.press("Control+z");
  await expect(second).toHaveValue("");
  await expect(task).toBeVisible();
  await second.press("Control+z");
  await expect(blocks).toHaveCount(1);
  await expect(first).toHaveValue(original);

  await page.setViewportSize({ width: 1360, height: 868 });
  await open();
  await item("表格").click();
  const table = blocks.nth(1).getByRole("table", { name: "协作表格" });
  await expect(table.getByLabel("表头第 1 列", { exact: true })).toBeFocused();
  await expect(blocks).toHaveCount(2);
  await expect(first).toHaveAttribute("id", id!);
  await expect(first).toHaveValue(original);

  // Keep the pointer away from the options so only the keyboard moves selection.
  await page.mouse.move(12, 12);
  await first.press("End");
  await first.press("Enter");
  await expect(second).toBeFocused();
  await page.keyboard.type("/");
  await expect(second).toHaveValue("/");
  const slash = page.getByRole("listbox", { name: "转换段落" });
  const heading = slash.getByRole("option", { name: "标题", exact: true });
  await expect(heading.getByText("标出一个小节")).toBeVisible();
  await second.press("ArrowDown");
  await expect(heading).toHaveAttribute("aria-selected", "true");
  await second.press("Enter");
  await expect(slash).toBeHidden();
  await expect(second).toHaveClass(/\bbn-h\b/);
  await expect(second).toHaveValue("");
  await expect(first).toHaveValue(original);
  await expect(blocks.nth(2).getByRole("table")).toBeVisible();

  // Reproduce a render between the native input and React's bubbling
  // change handler. Opening the desktop thread updates the same parent
  // as a peer-presence refresh, without changing the text or its focus.
  await second.press("Enter");
  const third = page.getByLabel("正文 3", { exact: true });
  await expect(third).toBeFocused();
  await third.evaluate((box) => {
    const thread = document.querySelector<HTMLButtonElement>(
      ".edit-toolbar button[aria-expanded]",
    );
    if (!thread) throw Error("未找到评论按钮");
    box.addEventListener("input", () => thread.click(), { once: true });
  });
  await page.keyboard.type("/");
  await expect(
    page.getByRole("complementary", { name: "文档评论" }),
  ).toBeVisible();
  await expect(third).toBeFocused();
  await expect(third).toHaveValue("/");
  await expect(slash).toBeVisible();
  await page.keyboard.type("todo");
  await expect(third).toHaveValue("/todo");
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("第 3 段已完成")).toBeVisible();
  await expect(third).toHaveValue("");
  await expect(first).toHaveValue(original);
  await expect(blocks.nth(3).getByRole("table")).toBeVisible();
});

import { randomUUID } from "node:crypto";
import { fromBinary } from "@bufbuild/protobuf";
import { DocumentStatusRequestSchema } from "@client/wiki/v1/wiki_pb";
import { expect, test } from "@playwright/test";

test("空白段插入表格后原地编辑、撤销重做并保存为同一份原稿", async ({
  page,
}) => {
  const account = await page.request.post("/v1/auth/register", {
    data: {
      email: randomUUID() + "@example.org",
      name: "采样员",
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  await page.goto("/");
  await page.locator(".space-entry").first().click();
  await page.getByRole("link", { name: "文档库", exact: true }).click();
  await button("新建文档").click();
  await page
    .getByRole("dialog")
    .locator('input[name="title"]')
    .fill("采样记录");
  const [request] = await Promise.all([
    page.waitForRequest(
      (r) => r.method() === "POST" && r.url().endsWith("/DocumentStatus"),
    ),
    button("保存").click(),
  ]);
  const { spaceId, id } = fromBinary(
    DocumentStatusRequestSchema,
    request.postDataBuffer()!,
  );
  const status = page.locator(".edit-toolbar [role=status]");
  await expect(status).toContainText("草稿已保存");
  const empty = page.getByLabel("正文 1", { exact: true });
  await expect(empty).toHaveValue("");
  await empty.fill("/table");
  await expect(
    page.getByRole("option", { name: "表格", exact: true }),
  ).toBeVisible();
  await empty.press("Enter");
  const table = page.getByRole("table", { name: "协作表格" });
  const cell = (name: string) => table.getByLabel(name, { exact: true });
  await expect(cell("表头第 1 列")).toBeFocused();
  await cell("表头第 1 列").fill("样点");
  await page.keyboard.press("Tab");
  await expect(cell("表头第 2 列")).toBeFocused();
  await cell("表头第 2 列").fill("读数");
  await page.keyboard.press("Tab");
  await cell("第 1 行第 1 列").fill("北岸");
  await page.keyboard.press("Tab");
  const last = cell("第 1 行第 2 列");
  await expect(last).toBeFocused();
  await last.fill("17.5");
  await last.press("Control+z");
  await expect(last).toHaveValue("");
  await last.press("Control+Shift+z");
  await expect(last).toHaveValue("17.5");

  // A leading table has no preceding text block to offer an insertion point.
  await page.setViewportSize({ width: 390, height: 844 });
  const menu = page.getByRole("menu", { name: "表格操作", exact: true });
  for (const [side, index] of [
    ["上方", 1],
    ["下方", 4],
  ] as const) {
    await button("表格操作").click();
    await menu
      .getByRole("menuitem", { name: side + "插入段落", exact: true })
      .click();
    const paragraph = page.getByLabel("正文 " + index, { exact: true });
    await expect(paragraph).toBeFocused();
    await expect(paragraph).toHaveValue("");
    await button("撤销").click();
    await expect(paragraph).toHaveCount(0);
    await expect(cell("表头第 1 列")).toHaveValue("样点");
    await expect(last).toHaveValue("17.5");
  }
  await expect(status).toContainText("草稿已保存");
  await button("保存完整修订").click();
  await expect(status).toContainText("已完整保存");
  const res = await page.request.get("/v1/retrieval/sources/" + id, {
    params: { space_id: spaceId },
  });
  expect(res.ok()).toBeTruthy();
  expect((await res.json()).content).toBe(
    "|样点|读数|\n|---|---|\n|北岸|17.5|",
  );
});

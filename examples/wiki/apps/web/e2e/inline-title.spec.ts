import { randomUUID } from "node:crypto";
import { fromBinary } from "@bufbuild/protobuf";
import {
  DocumentStatusRequestSchema,
  SaveLibraryItemRequestSchema,
} from "@client/wiki/v1/wiki_pb";
import { expect, test, type Page } from "@playwright/test";

const openLibrary = (tab: Page) =>
  tab.getByRole("link", { name: "文档库", exact: true }).click();
const heading = (tab: Page) => tab.locator(".collab-paper .library-heading");
const field = (tab: Page) => tab.getByLabel("文档标题", { exact: true });
const saved = (tab: Page) =>
  expect(tab.locator(".edit-toolbar [role=status]")).toContainText(
    "草稿已保存",
  );

test("直接修改标题，拦截过期改名并保留原件直到正文明确保存", async ({
  page,
  context,
}) => {
  const data = {
    name: "编目员",
    email: randomUUID() + "@example.org",
    passphrase: "Test-" + randomUUID(),
  };
  const registered = await page.request.post("/v1/auth/register", {
    data,
    timeout: 100_000,
  });
  expect(registered.ok()).toBe(true);
  const before = "月相记录方法 · 观察原稿";
  const renamed = "月相记录 · 观测计划";
  const finalName = "月相记录 · 定稿";
  let commits = 0;
  context.on("request", (request) => {
    if (request.url().endsWith("/SaveCompleteDocument")) commits++;
  });
  await page.goto("/");
  await page
    .locator(".space-entry")
    .filter({ hasText: "自然观察手册" })
    .first()
    .click();
  await openLibrary(page);
  const opening = page.waitForRequest(
    (r) => r.url().endsWith("/DocumentStatus") && r.method() === "POST",
  );
  await page.locator(".lib-file-main").filter({ hasText: before }).click();
  const { id, spaceId } = fromBinary(
    DocumentStatusRequestSchema,
    (await opening).postDataBuffer()!,
  );
  async function original() {
    const response = await page.request.get("/v1/retrieval/sources/" + id, {
      params: { space_id: spaceId },
    });
    expect(response.ok()).toBe(true);
    const { content, version } = await response.json();
    return { version, content };
  }
  await saved(page);
  const initial = await original();
  expect(initial.version).toBeTruthy();
  await heading(page).click();
  await expect(field(page)).toBeFocused();
  await field(page).fill("未确认的标题");
  await context.setOffline(true);
  try {
    await expect(field(page)).toHaveValue("未确认的标题");
    await expect(field(page)).not.toBeEditable();
    await expect(
      heading(page).getByRole("button", { name: "确认重命名" }),
    ).toBeDisabled();
    await field(page).press("Enter");
  } finally {
    await context.setOffline(false);
  }
  await saved(page);
  await expect(field(page)).toBeEditable();
  await expect(field(page)).toHaveValue("未确认的标题");
  await field(page).press("Escape");
  await expect(heading(page)).toHaveText(before);
  const other = await context.newPage();
  try {
    await other.goto(page.url());
    await saved(other);
    await heading(other).click();
    await field(other).fill("来自过时标签的名称");
    await page.bringToFront();
    await heading(page).click();
    await field(page).fill(renamed);
    const saving = page.waitForRequest((r) =>
      r.url().endsWith("/SaveLibraryItem"),
    );
    await field(page).press("Enter");
    const edit = fromBinary(
      SaveLibraryItemRequestSchema,
      (await saving).postDataBuffer()!,
    );
    expect(edit.item).toMatchObject({ id, title: renamed });
    expect(edit.item?.etag).toBeTruthy();
    expect(edit.initial).toHaveLength(0);
    await expect(heading(page)).toHaveText(renamed);
    await other.bringToFront();
    await expect(heading(other).getByRole("alert")).toContainText("已变化");
    await expect(
      heading(other).getByRole("button", { name: "确认重命名" }),
    ).toBeDisabled();
    await field(other).press("Escape");
    await expect(heading(other)).toHaveText(renamed);

    await openLibrary(other);
    await other
      .locator(".lib-file-main")
      .filter({ hasText: renamed })
      .press("F2");
    const directoryName = other.getByLabel("目录项名称", { exact: true });
    await directoryName.fill(finalName);
    await directoryName.press("Control+s");
    await expect(
      other.locator(".lib-file-main").filter({ hasText: finalName }),
    ).toBeVisible();
    await page.bringToFront();
    await expect(heading(page)).toHaveText(finalName);
    await expect(page.locator(".edit-toolbar [role=status]")).toContainText(
      "待完整保存",
    );
    await expect(
      page.getByRole("button", { name: "保存完整修订", exact: true }),
    ).toBeEnabled();
    await heading(page).click();
    await field(page).press("Control+s");
    await expect(field(page)).toHaveCount(0);
    expect(await original()).toEqual(initial);
    expect(commits).toBe(0);
    await page
      .getByRole("textbox", { name: "正文 7", exact: true })
      .press("Control+s");
    await expect(page.locator(".edit-toolbar [role=status]")).toContainText(
      "已完整保存",
    );
    expect(commits).toBe(1);
    const committed = await original();
    expect(committed.version).not.toBe(initial.version);
    expect(committed.content).toBe(initial.content);
  } finally {
    await other.close();
  }
});

import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";

export const textStart =
  process.platform === "darwin" ? "Meta+ArrowUp" : "Control+Home";
export const textEnd =
  process.platform === "darwin" ? "Meta+ArrowDown" : "Control+End";

export async function openSampleSources(p: Page, name: string) {
  const account = await p.request.post("/v1/auth/register", {
    data: {
      email: randomUUID() + "@example.org",
      name,
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await p.goto("/");
  await p
    .locator(".space-entry")
    .filter({ hasText: "自然观察手册" })
    .first()
    .click();
  await p.getByRole("link", { name: "空间设置", exact: true }).click();
  await p.getByRole("tab", { name: "数据源", exact: true }).click();
}

export async function createSampleDocument(
  page: Page,
  name: string,
  title: string,
) {
  await openSampleSources(page, name);
  await page.getByRole("link", { name: "文档库", exact: true }).click();
  await page.getByRole("button", { name: "新建文档" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.locator('input[name="title"]').fill(title);
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
}

export async function invite(
  p: Page,
  q: Page,
  name: string,
  email: string,
  role: "editor" | "viewer" | "admin" = "editor",
) {
  await p.getByRole("tab", { name: "空间成员", exact: true }).click();
  await p.getByRole("button", { name: "邀请成员", exact: true }).click();
  const form = p.getByRole("dialog");
  await form.locator('input[name="email"]').fill(email);
  await form.getByLabel("成员权限").selectOption(role);
  await p.getByRole("button", { name: "确定", exact: true }).click();
  await expect(form).toHaveCount(0);
  await expect(p.getByText("待接受").first()).toBeVisible();
  await q.reload();
  await q
    .locator(".invite-line")
    .filter({ hasText: name })
    .getByRole("button", { name: "接受" })
    .click();
  await expect(q.locator(".sidebar")).toBeVisible();
}

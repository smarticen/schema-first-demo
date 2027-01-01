import { randomUUID } from "node:crypto";
import { expect, type Page } from "@playwright/test";

export const textStart =
  process.platform === "darwin" ? "Meta+ArrowUp" : "Control+Home";
export const textEnd =
  process.platform === "darwin" ? "Meta+ArrowDown" : "Control+End";

export async function registerSample(page: Page, name: string) {
  const email = randomUUID() + "@example.org";
  const account = await page.request.post("/v1/auth/register", {
    data: { name, email, passphrase: "Test-" + randomUUID() },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await page.goto("/");
  return email;
}

export async function openSampleSpace(p: Page, name: string) {
  await registerSample(p, name);
  await p
    .locator(".space-entry")
    .filter({ hasText: "自然观察手册" })
    .first()
    .click();
}

export async function openSampleSources(p: Page, name: string) {
  await openSampleSpace(p, name);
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

export async function removeMemberAndRecheck(p: Page, q: Page) {
  const btn = (p: Page, name: string) =>
    p.getByRole("button", { name, exact: true });
  await btn(p, "移除").click();
  await btn(p, "确认").click();
  await expect(btn(p, "移除")).toHaveCount(0);
  await reviewVisibleTab(q);
  await expect(q.locator(".sidebar")).toHaveCount(0);
}

export async function reviewVisibleTab(p: Page) {
  await p.bringToFront();
  await p.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
}

// Delay only delivery. The real server commits the write before the next action.
export async function expectStableAfterReply(
  p: Page,
  endpoint: string,
  write: () => Promise<void>,
  afterCommit: () => Promise<void>,
  assertCurrent: () => Promise<void>,
) {
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  let committed!: () => void;
  const ready = new Promise<void>((resolve) => {
    committed = resolve;
  });
  await p.route(
    endpoint,
    async (route) => {
      const response = await route.fetch({ timeout: 180_000 });
      expect(response.ok()).toBeTruthy();
      committed();
      await hold;
      await route.fulfill({ response });
    },
    { times: 1 },
  );
  try {
    await write();
    await ready;
    await afterCommit();
    await assertCurrent();
    const delivered = p.waitForResponse(endpoint);
    release();
    await (await delivered).finished();
    await p.evaluate(
      () =>
        new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        ),
    );
    await assertCurrent();
  } finally {
    release();
  }
}

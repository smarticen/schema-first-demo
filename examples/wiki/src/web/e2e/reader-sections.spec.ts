import { randomUUID } from "node:crypto";
import { test, expect } from "@playwright/test";

test("阅读页章节链接只携带当前空间与页面定位，支持键盘、窄屏与失效处理", async ({
  page,
  context,
}) => {
  const account = await page.request.post("/v1/auth/register", {
    data: {
      name: "章节阅读",
      email: randomUUID() + "@example.org",
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await page.goto("/");
  await page
    .locator(".space-entry")
    .filter({ hasText: "自然观察手册" })
    .first()
    .click();
  await page
    .locator(".directory-grid .category")
    .filter({ hasText: "天空观察" })
    .click();
  await page
    .locator(".collection .page-row")
    .filter({ hasText: "月相记录方法" })
    .click();
  const headings = page.locator(".reader-body > div > h2.reader-heading");
  await expect(headings.first()).toContainText("现场观察");
  const table = page.locator(".reader-body .prose table").first();
  expect(
    await table.evaluate((el) =>
      Math.abs(el.getBoundingClientRect().width - el.parentElement!.clientWidth),
    ),
  ).toBeLessThanOrEqual(1);
  const source = new URL(page.url());
  const route = new URL(source.hash.slice(1), source.origin);
  await context.grantPermissions(["clipboard-read", "clipboard-write"], {
    origin: source.origin,
  });
  source.search = "?ticket=outer-test";
  await page.goto(source.href + "&other=inner-test");
  await expect(page.getByText("页面不存在", { exact: true })).toBeVisible();
  await page.goto(source.href);

  const last = headings.last();
  const button = last.getByRole("button", { name: "复制章节链接" });
  await last.hover();
  await expect(button).toHaveCSS("opacity", "1");
  await page.mouse.move(1, 1);
  await button.focus();
  await expect(button).toHaveCSS("opacity", "1");
  await button.press("Enter");
  await expect(page.getByText("章节链接已复制", { exact: true })).toBeVisible();
  const copied = new URL(
    await page.evaluate(() => navigator.clipboard.readText()),
  );
  expect(copied.origin).toBe(source.origin);
  expect([...copied.searchParams.keys()]).toEqual(["section"]);
  expect(copied.searchParams.get("section")).toMatch(/^[a-f0-9]{20}$/);
  expect(copied.href).not.toContain("outer-test");
  expect(copied.href).not.toContain("inner-test");
  const target = new URL(copied.hash.slice(1), copied.origin);
  expect(target.pathname).toBe(route.pathname);
  expect([...target.searchParams.keys()]).toEqual(["scope"]);
  expect(target.searchParams.get("scope")).toBe(
    route.searchParams.get("scope"),
  );
  await page.setViewportSize({ width: 390, height: 690 });
  await page.goto(copied.href);
  await expect(last).toHaveClass(/\bsection-target\b/);
  await expect(last).toBeFocused();
  await expect(last).toBeInViewport();
  await expect(last).not.toHaveClass(/\bsection-target\b/);
  await expect(headings.first().locator(".section-copy")).toHaveCSS(
    "opacity",
    "1",
  );
  await expect(page.locator(".reading .refs button").first()).toBeAttached();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    ),
  ).toBeLessThanOrEqual(1);

  expect(new URL(page.url()).search).toBe("");
  copied.searchParams.set("section", "missing");
  await page.goto(copied.href);
  await expect(
    page.getByText("此章节已更改或移除，请查看当前页面。", { exact: true }),
  ).toBeVisible();
  await expect(page.locator(".section-target")).toHaveCount(0);
  await expect(page.locator(".reading h1.doc-title")).toBeInViewport();
  expect(await page.evaluate(() => scrollY)).toBe(0);
  expect(new URL(page.url()).search).toBe("");
  await page.evaluate(() => {
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: undefined,
    });
  });
  await button.click();
  const manual = page.getByLabel("请手动复制章节链接");
  await expect(manual).toHaveValue(/\?section=[0-9a-f]{20}#\/WikiPage\//);
  await expect(manual).toBeFocused();
  await manual.press("Escape");
  await expect(button).toBeFocused();
});

import { invite } from "./workspaceSteps";
import { randomUUID } from "node:crypto";
import { fromBinary } from "@bufbuild/protobuf";
import { SearchKnowledgeRequestSchema } from "@client/retrieval/v1/retrieval_pb";
import { expect, test, type Page } from "@playwright/test";

const space = "自然观察手册";
const pageTitle = "月相记录方法";
const docTitle = pageTitle + " · 观察原稿";
const link = (page: Page, name: string) =>
  page.getByRole("link", { name, exact: true });
const button = (page: Page, name: string) =>
  page.getByRole("button", { name, exact: true });
const original = (page: Page) => link(page, "编辑原稿「" + docTitle + "」");

async function register(page: Page, name: string) {
  const email = randomUUID() + "@example.org";
  const account = await page.request.post("/v1/auth/register", {
    data: { name, email, passphrase: "Test-" + randomUUID() },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await page.goto("/");
  return email;
}

async function search(page: Page) {
  await link(page, "知识检索").click();
  await page.getByLabel("检索词").fill("月相");
  await button(page, "搜索").click();
  await expect(page.locator(".result-item").first()).toBeVisible();
}

async function snapshot(page: Page, selector: string) {
  const url = page.url();
  await page.locator(selector).first().click();
  const evidence = page.getByRole("dialog");
  await expect(evidence.locator(".verbatim").first()).toBeVisible();
  await expect(evidence.getByText(/引用快照/).first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(evidence).toHaveCount(0);
  await expect(page).toHaveURL(url);
}

test("知识页和检索中的引用保留快照，编辑者只跳到同一份在线原稿，读者只见依据", async ({
  page: p,
  browser,
}) => {
  test.slow();
  await register(p, "寻月");
  await p.locator(".space-entry").filter({ hasText: space }).first().click();
  await p
    .locator(".directory-grid .category")
    .filter({ hasText: "天空观察" })
    .click();
  await p
    .locator(".collection .page-row")
    .filter({ hasText: pageTitle })
    .click();
  await expect(p.locator(".reading h1")).toHaveText(pageTitle);
  async function checkPaper(title: string, body: string) {
    await expect(p.locator(title)).toHaveCSS("font-size", "40px");
    await expect(p.locator(title)).toHaveCSS("line-height", "48px");
    await expect(p.locator(body)).toHaveCSS("width", "720px");
    await expect(p.locator(body)).toHaveCSS("font-size", "16px");
    await expect(p.locator(body)).toHaveCSS("line-height", "24px");
  }
  await checkPaper(".reading h1", ".reader-body");
  const readingURL = p.url();
  await expect(p.locator(".reading .edit-original")).toHaveCount(1);
  await snapshot(p, ".reading .refs button");
  await original(p).click();
  await expect(p.locator(".collab-paper h1")).toHaveText(docTitle);
  await expect(p.getByLabel("图片替代文字", { exact: true })).toBeEditable();
  await checkPaper(".collab-paper h1", ".bn-blocks");
  const docURL = p.url();
  await link(p, "知识库").click();
  await search(p);
  await expect(original(p)).toHaveCount(1);
  await snapshot(p, ".result-citations button");
  await original(p).click();
  await expect(p).toHaveURL(docURL);
  await expect(p.locator(".collab-paper h1")).toHaveText(docTitle);

  const viewer = await browser.newContext();
  try {
    const q = await viewer.newPage();
    const email = await register(q, "观月");
    await link(p, "知识库").click();
    await link(p, "空间设置").click();
    await invite(p, q, space, email, "viewer");
    await q.goto(readingURL);
    await expect(q.locator(".reading h1")).toHaveText(pageTitle);
    await expect(q.locator(".edit-original")).toHaveCount(0);
    await snapshot(q, ".reading .refs button");
    await search(q);
    await expect(q.locator(".edit-original")).toHaveCount(0);
    await snapshot(q, ".result-citations button");
  } finally {
    await viewer.close();
  }
});

test("筛选即时检索、更新时收起旧命中、输入法组字过程中不提交", async ({
  page: p,
}) => {
  test.slow();
  await register(p, "查找观察");
  await p.locator(".space-entry").filter({ hasText: space }).first().click();
  await search(p);
  const query = p.getByLabel("检索词");
  const filter = p.getByRole("combobox", { name: "页面类型", exact: true });
  const requests: string[] = [];
  p.on("request", (request) => {
    if (
      request.method() === "POST" &&
      request.url().endsWith("/SearchKnowledge")
    ) {
      requests.push(
        fromBinary(SearchKnowledgeRequestSchema, request.postDataBuffer()!)
          .query,
      );
    }
  });
  let release!: () => void;
  const hold = new Promise<void>((resolve) => {
    release = resolve;
  });
  await p.route(
    "**/SearchKnowledge",
    async (route) => {
      await hold;
      await route.continue();
    },
    { times: 1 },
  );
  try {
    const [request] = await Promise.all([
      p.waitForRequest(
        (r) => r.method() === "POST" && r.url().endsWith("/SearchKnowledge"),
      ),
      filter.selectOption({ label: "天空观察" }),
    ]);
    const payload = fromBinary(
      SearchKnowledgeRequestSchema,
      request.postDataBuffer()!,
    );
    expect(payload.nodeType).toBe(await filter.inputValue());
    expect(payload.query).toBe("月相");
    await expect(p.locator(".result-item")).toHaveCount(0);
    await expect(p.getByText("正在检索知识页和原文…")).toBeVisible();
  } finally {
    release();
  }
  await expect(original(p)).toHaveCount(1);
  await button(p, "清除筛选").click();
  await expect(filter).toHaveValue("");
  await expect(original(p)).toHaveCount(1);

  await query.focus();
  await query.dispatchEvent("compositionstart", { data: "" });
  await query.fill("yue");
  // Cross the search delay while the user is still choosing a character.
  await p.waitForTimeout(480);
  await expect(p.locator(".result-item")).toHaveCount(0);
  expect(requests).not.toContain("yue");
  await query.fill(pageTitle);
  await query.dispatchEvent("compositionend", { data: pageTitle });
  await expect(original(p)).toHaveCount(1);
  expect(requests.at(-1)).toBe(pageTitle);

  await test.step("替换截图时移除图片，迟到的读取不能恢复图片或自动检索", async () => {
    const count = requests.length;
    const input = p.getByLabel("添加截图");
    const file = {
      name: "guide.png",
      mimeType: "image/png",
      buffer: await query.screenshot(),
    };
    await input.setInputFiles(file);
    const preview = p.getByAltText("用于检索的截图");
    await expect(preview).toBeVisible();
    await expect(p.locator(".result-item")).toHaveCount(0);

    // Hold only the next FileReader. Complete its actual read after removal.
    const release = await p.evaluateHandle(() => {
      const read = FileReader.prototype.readAsDataURL;
      let resume!: () => Promise<void>;
      FileReader.prototype.readAsDataURL = function (file) {
        FileReader.prototype.readAsDataURL = read;
        resume = () =>
          new Promise<void>((resolve) => {
            this.onloadend = () => requestAnimationFrame(() => resolve());
            read.call(this, file);
          });
      };
      return () => resume();
    });
    await input.setInputFiles(file);
    await expect(p.getByText("正在读取截图…")).toBeVisible();
    await button(p, "移除图片").click();
    await release.evaluate((resume) => resume());
    await expect(preview).toHaveCount(0);
    await expect(button(p, "搜索")).toBeEnabled();
    expect(requests).toHaveLength(count);
  });
});

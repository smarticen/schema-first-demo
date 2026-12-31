import { randomUUID } from "node:crypto";
import { fromBinary } from "@bufbuild/protobuf";
import { DocumentStatusRequestSchema } from "@client/wiki/v1/wiki_pb";
import { expect, test, type Page } from "@playwright/test";

const title = "月相记录方法 · 观察原稿";
const question = "傍晚的月亮为什么有时找不到？";
const caption = (page: Page) =>
  page.getByLabel("图片替代文字", { exact: true });
const cell = (page: Page) => page.getByLabel("第 1 行第 1 列", { exact: true });
const status = (page: Page) => page.locator(".edit-toolbar [role=status]");
const saved = (page: Page) => expect(status(page)).toContainText("草稿已保存");
const boldLine = (page: Page) =>
  page.locator('.cm-content[data-block-index="6"]');
const open = (page: Page) =>
  page.locator(".lib-file-main").filter({ hasText: title }).click();

async function checkBlocks(page: Page, alt: string, date: string) {
  const heading = page.locator(".cm-live-heading2").first();
  await expect(heading).toHaveText("现场观察");
  await expect(heading).toBeVisible();
  const image = page.locator("figure.live-illustration img");
  await expect(image).toHaveAttribute("src", "/field/sky-1.svg");
  await expect(image).toHaveAttribute("alt", alt);
  await expect
    .poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth))
    .toBeGreaterThan(0);
  await expect(caption(page)).toHaveValue(alt);
  await expect(cell(page)).toHaveValue(date);
  await expect(page.getByRole("table", { name: "协作表格" })).toBeVisible();
  const raw = await page
    .locator(".bn-blocks textarea:not(.bn-code):visible")
    .evaluateAll((inputs: HTMLTextAreaElement[]) =>
      inputs.map((el) => el.value).join("\n"),
    );
  expect(raw).not.toMatch(/^(?:#{2,3} |!\[|\|---\|)|\*\*/m);
}

async function checkBold(page: Page, value: string) {
  const line = boldLine(page);
  await expect(line.locator(".cm-live-bold").first()).toBeVisible();
  // A remote caret can split a bold span and adds the collaborator's name.
  // Neither the caret nor the Markdown delimiters are rendered prose.
  await expect
    .poll(() =>
      line.evaluate((el) => {
        const copy = el.cloneNode(true) as HTMLElement;
        copy
          .querySelectorAll(".remote-caret")
          .forEach((widget) => widget.remove());
        return [
          copy.textContent,
          Array.from(
            copy.querySelectorAll(".cm-live-bold"),
            (span) => span.textContent,
          ).join(""),
        ];
      }),
    )
    .toEqual([value, value]);
}

test("月相原稿所见即所得，图片、单元格和行内加粗跨标签同步且仅显式保存生成修订", async ({
  page: p,
}) => {
  test.slow();
  const account = await p.request.post("/v1/auth/register", {
    data: {
      email: randomUUID() + "@example.org",
      name: "观测员",
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await p.goto("/");
  const origin = new URL(p.url()).origin;
  const external: string[] = [];
  await p.context().route(
    (url) => url.origin !== origin && /^https?:$/.test(url.protocol),
    (route) => {
      if (route.request().resourceType() === "image")
        external.push(route.request().url());
      return route.abort();
    },
  );
  await p
    .locator(".space-entry")
    .filter({ hasText: "自然观察手册" })
    .first()
    .click();
  const library = p.getByRole("link", { name: "文档库", exact: true });
  await library.click();
  const [request] = await Promise.all([
    p.waitForRequest(
      (r) => r.method() === "POST" && r.url().endsWith("/DocumentStatus"),
    ),
    open(p),
  ]);
  const { spaceId, id } = fromBinary(
    DocumentStatusRequestSchema,
    request.postDataBuffer()!,
  );
  async function original(version = "") {
    const res = await p.request.get("/v1/retrieval/sources/" + id, {
      params: { space_id: spaceId, version },
    });
    expect(res.ok()).toBeTruthy();
    const source = (await res.json()) as { content: string; version: string };
    return { content: source.content, version: source.version };
  }
  await saved(p);
  const initial = await original();
  expect(initial.content).toContain(question);
  const q = await p.context().newPage();
  try {
    await q.goto(p.url());
    await saved(q);
    await expect(status(p)).toContainText("2 人在线");
    const priorAlt = "月相记录方法观察示意图";
    const alt = "初三、初八、十五的月相";
    const date = "初三傍晚";
    await checkBlocks(q, priorAlt, "初三");
    await caption(p).fill(alt);
    await expect(caption(q)).toHaveValue(alt);
    await cell(q).fill(date);
    await expect(cell(p)).toHaveValue(date);
    await saved(q);
    await saved(p);
    await q.reload();
    await saved(q);
    await checkBlocks(q, alt, date);

    await p.bringToFront();
    const paragraph = p.locator('textarea[data-block-index="6"]');
    await expect(paragraph).toHaveValue(question);
    await paragraph.press("Control+a");
    const bar = p.getByRole("toolbar", { name: "文字样式" });
    await expect(bar).toBeVisible();
    const headingBounds = await p
      .locator(".cm-live-heading2")
      .first()
      .evaluate((node) => {
        const range = document.createRange();
        range.selectNodeContents(node);
        return range.getBoundingClientRect().toJSON();
      });
    const barBounds = (await bar.boundingBox())!;
    expect(
      barBounds.y >= headingBounds.bottom ||
        barBounds.y + barBounds.height <= headingBounds.top ||
        barBounds.x >= headingBounds.right,
    ).toBe(true);
    await p.keyboard.press("Control+b");
    await expect(boldLine(p)).toBeFocused();
    await checkBold(p, question);
    await checkBold(q, question);
    const italic = bar.getByRole("button", { name: "斜体" });
    await expect(bar.getByRole("button", { name: "加粗" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    await italic.click();
    await expect(italic).toHaveAttribute("aria-pressed", "true");
    await expect(boldLine(q).locator(".cm-live-italic").first()).toBeVisible();
    await checkBold(q, question);
    await italic.click();
    await expect(boldLine(q).locator(".cm-live-italic")).toHaveCount(0);
    await boldLine(p).locator(".cm-live-bold").first().click();
    await p.keyboard.insertText("晴天");
    await expect(boldLine(p)).toContainText("晴天");
    const edited = await boldLine(p).innerText();
    expect(edited.replace("晴天", "")).toBe(question);
    await checkBold(p, edited);
    await checkBold(q, edited);
    await saved(p);
    await expect(status(p)).toContainText("待完整保存");
    expect(await original()).toEqual(initial);

    await library.click();
    await open(p);
    await saved(p);
    await checkBold(p, edited);
    await p.getByRole("button", { name: "保存完整修订", exact: true }).click();
    for (const view of [p, q])
      await expect(status(view)).toContainText("已完整保存");
    const next = await original();
    expect(next.version).not.toBe(initial.version);
    expect(next.content).toBe(
      initial.content
        .replace(question, "**" + edited + "**")
        .replace("![" + priorAlt + "]", "![" + alt + "]")
        .replace("|初三|细弧|", "|" + date + "|细弧|"),
    );
    expect(await original(initial.version)).toEqual(initial);
    await p.reload();
    await saved(p);
    await checkBlocks(p, alt, date);
    await checkBold(p, edited);

    // An unapproved image is a visible placeholder, never a network fetch.
    await p
      .locator('textarea[data-block-index="1"]')
      .fill("![外部图片](https://example.invalid/photo.png)");
    for (const view of [p, q]) {
      await expect(view.locator(".missing-illustration")).toHaveText(
        "此图片未获准加载",
      );
    }
    await saved(p);
    expect(external).toEqual([]);
    expect(await original()).toEqual(next);
  } finally {
    await q.close();
  }
});

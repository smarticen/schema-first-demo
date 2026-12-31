import { randomUUID } from "node:crypto";
import { test, expect, type Locator, type Page } from "@playwright/test";

const button = (p: Page, name: string) =>
  p.getByRole("button", { name, exact: true });
const tab = (p: Page, name: string) =>
  p.getByRole("tab", { name, exact: true });
const textbox = (p: Page, name: string) =>
  p.getByRole("textbox", { name, exact: true });
const combo = (p: Page | Locator, name: string) =>
  p.getByRole("combobox", { name, exact: true });
const navigate = (p: Page, name: string) =>
  p.getByRole("link", { name, exact: true }).click();

async function prepare(p: Page) {
  await p.goto("/");
  await button(p, "注册账号").click();
  await p.locator('input[name="email"]').fill(randomUUID() + "@example.org");
  await p.locator('input[name="name"]').fill("林月");
  await p.locator('input[name="passphrase"]').fill("Test-" + randomUUID());
  await button(p, "注册并登录").click();
  await expect(p.locator(".space-entry").first()).toBeVisible({
    timeout: 95_000,
  });
  await button(p, "新建空间").click();
  await p.locator('[data-field="name"] input').fill("会员权益");
  await button(p, "创建空间").click();
  await p
    .locator(".blueprints > aside")
    .getByRole("button", { name: "新增页面类型", exact: true })
    .click();
  await textbox(p, "页面类型名称").fill("会员卡");
  await button(p, "预览影响").click();
  await button(p, "保存新类型").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await navigate(p, "文档库");
  await p
    .getByLabel("上传文件", { exact: true })
    .last()
    .setInputFiles({
      name: "周末卡.csv",
      mimeType: "text/csv",
      buffer: Buffer.from("名称,权益\n周末卡,适用范围见说明\n"),
    });
  await expect(p.locator(".file-preview")).toContainText("适用范围见说明");
  await navigate(p, "空间设置");
  await tab(p, "数据源").click();
  await p
    .locator(".source-list > li")
    .filter({ hasText: "周末卡.csv" })
    .getByRole("button", { name: "归类", exact: true })
    .click();
  const dialog = p.getByRole("dialog", { name: "原稿归类", exact: true });
  await dialog
    .getByRole("button", { name: "指定目标页面", exact: true })
    .click();
  await combo(dialog, "页面类型").selectOption({ label: "会员卡" });
  await combo(dialog, "页面主题").fill("周末卡");
  await button(p, "保存归类").click();
  await expect(button(p, "保存归类")).toHaveCount(0);
}
async function applyChanges(p: Page) {
  await tab(p, "自动更新").click();
  const changes = p.getByRole("heading", { name: /结构变更/ });
  await expect(changes).toBeVisible();
  const runs = p.locator("section.history-line");
  const count = await runs.count();
  await button(p, "立即更新").click();
  await expect(runs).toHaveCount(count + 1, { timeout: 95000 });
  await expect(runs.first()).toContainText("· 已完成", { timeout: 95000 });
  await expect(changes).toHaveCount(0, { timeout: 95000 });
}
async function publish(p: Page, title = "会员卡") {
  await applyChanges(p);
  await tab(p, "页面蓝图").click();
  await expect(
    p.getByText("线上生效 · " + title, { exact: true }),
  ).toBeVisible();
}
test("清单区间、问题和复核在同一份线上蓝图中生效", async ({ page: p }) => {
  await prepare(p);
  await publish(p);
  await button(p, "新建有序清单").click();
  await textbox(p, "清单名称").fill("会员等级");
  await button(p, "所属对象").click();
  await p
    .locator(".owner-list")
    .getByRole("button", { name: /周末卡/ })
    .click();
  await textbox(p, "成员名称 1").fill("普通");
  await button(p, "添加成员").click();
  await textbox(p, "成员名称 2").fill("银卡");
  await button(p, "添加成员").click();
  await textbox(p, "成员名称 3").fill("银卡");
  const branchError = p.locator(".order-branch [role=alert]");
  await expect(branchError).toContainText("重名成员");
  await textbox(p, "成员名称 3").fill("金卡");
  await expect(branchError).toHaveCount(0);
  await button(p, "添加属性").click();
  await textbox(p, "属性名称").fill("适用等级");
  await combo(p, "属性形式").selectOption("range");
  await combo(p, "使用清单").selectOption({ label: "会员等级" });
  await button(p, "添加区间").click();
  await combo(p, "起点成员").selectOption({ label: "银卡" });
  const coverage = p.locator(".range-preview");
  await expect(coverage).toContainText("当前覆盖 2 项");
  await expect(coverage).not.toContainText("普通");
  await combo(p, "终点边界").selectOption("open");
  await expect(coverage).toContainText("当前覆盖 1 项");
  await combo(p, "终点边界").selectOption("closed");
  await button(p, "新增问题").click();
  const originalQuestion = "会员在周末可以享受折扣吗？";
  await textbox(p, "问题名称").fill("周末优惠");
  await textbox(p, "完整问句").fill(originalQuestion);
  await combo(p, "主条件").selectOption({ label: "适用等级 · 有序成员" });
  await button(p, "预览影响").click();
  const reviewPages = p
    .locator(".impact-pages")
    .filter({ hasText: "需复核的候选页" });
  await reviewPages.locator("summary").click();
  await expect(reviewPages.locator("li")).toContainText(["周末卡"]);
  await button(p, "保存更改").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await publish(p);
  await expect(combo(p, "主条件")).toBeDisabled();
  const meaning = p.locator(".question .question-meaning");
  await expect(meaning).toContainText(originalQuestion);
  await button(p, "移除问题").click();
  await expect(p.locator(".question-removed")).toContainText(originalQuestion);
  await button(p, "恢复问题").click();
  await textbox(p, "问题名称").fill("周末折扣");
  await expect(meaning).toContainText(originalQuestion);
  await button(p, "添加成员").click();
  await textbox(p, "成员名称 4").fill("银卡 Plus");
  await button(p, "上移成员 4").click();
  const settings = button(p, "属性设置 1");
  await expect(settings).toHaveAttribute("aria-expanded", "false");
  await settings.click();
  await button(p, "按新的顺序重新核对").click();
  await expect(coverage).toContainText("当前覆盖 3 项");
  await button(p, "预览影响").click();
  const review = p.getByRole("region", { name: "范围复核" });
  await expect(review).toContainText("原顺序");
  await expect(review).toContainText("新范围");
  const firstChange = review.locator("[data-change]").first();
  await expect(firstChange).toHaveText("银卡 Plus");
  await button(p, "保存待复核").click();
  await expect(p.locator(".queued > summary")).toContainText("待复核");
  await p.reload();
  await expect(p.locator(".queued > summary")).toContainText("待复核");
  await p.setViewportSize({ width: 390, height: 844 });
  await button(p, "属性设置 1").click();
  await expect(coverage).toContainText("银卡 Plus");
  expect(
    await p.evaluate(() => document.documentElement.scrollWidth - innerWidth),
  ).toBeLessThanOrEqual(1);
  await button(p, "预览影响").click();
  await p.getByRole("checkbox", { name: /已核对原有范围/ }).check();
  await button(p, "确认范围并保存").click();
  await expect(p.locator(".queued > summary")).toContainText("待生效");
  await p.setViewportSize({ width: 1360, height: 868 });
  await publish(p);
  await expect(p.locator(".queued")).toHaveCount(0);
  await expect(textbox(p, "问题名称")).toHaveValue("周末折扣");
  await expect(meaning).toContainText(originalQuestion);
  await p.getByText("线上生效 · 会员卡", { exact: true }).click();
  await expect(p.locator(".blueprint-sample")).toContainText("银卡 Plus");
});

test("合并到新类型时能对照缺失的内容，沿用原清单和问题后再发布", async ({
  page: p,
}) => {
  await prepare(p);
  await publish(p);
  await button(p, "新建有序清单").click();
  await textbox(p, "清单名称").fill("卡面");
  await button(p, "所属对象").click();
  await p
    .locator(".owner-list")
    .getByRole("button", { name: /周末卡/ })
    .click();
  await textbox(p, "成员名称 1").fill("标准");
  await button(p, "添加成员").click();
  await textbox(p, "成员名称 2").fill("限定");
  await button(p, "添加属性").click();
  await textbox(p, "属性名称").fill("卡面适用范围");
  await combo(p, "属性形式").selectOption("range");
  await combo(p, "使用清单").selectOption({ label: "卡面" });
  await button(p, "添加区间").click();
  await button(p, "新增问题").click();
  await textbox(p, "问题名称").fill("可续期");
  const meaning = "周末卡到期后可以续期吗？";
  await textbox(p, "完整问句").fill(meaning);
  await combo(p, "主条件").selectOption({ label: "卡面适用范围 · 有序成员" });
  await button(p, "预览影响").click();
  await button(p, "保存更改").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await publish(p);

  const next = "权益卡";
  await button(p, "新增页面类型").click();
  await textbox(p, "页面类型名称").fill(next);
  await button(p, "预览影响").click();
  await button(p, "保存新类型").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  const types = p.locator(".blueprints > aside button");
  await types.filter({ hasText: "会员卡" }).click();
  await button(p, "停用此类型").click();
  await combo(p, "停用方式").selectOption("merge");
  await combo(p, "目标类型").selectOption({ label: next });
  await button(p, "预览影响").click();
  const exits = p
    .locator(".impact-pages")
    .filter({ hasText: "退出当前发布的旧页" });
  await exits.locator("summary").click();
  await expect(exits.locator("li")).toContainText(["周末卡"]);
  await button(p, "确认合并类型").click();
  const destination = types.filter({ hasText: next });
  await expect(destination).toContainText("待复核");
  await destination.click();
  await button(p, "预览影响").click();
  const review = p.getByRole("region", { name: "范围复核" });
  await expect(review).toContainText("从「会员卡」并入");
  await expect(review).toContainText("无绑定");
  await button(p, "沿用问题与清单").click();
  await expect(review).toHaveCount(0);
  await expect(p.locator(".question .question-meaning")).toContainText(meaning);
  await expect(textbox(p, "成员名称 2")).toHaveValue("限定");
  await button(p, "预览影响").click();
  await expect(review).toContainText("新顺序");
  await expect(review).not.toContainText("无绑定");
  await p.getByRole("checkbox", { name: /已核对原有范围/ }).check();
  await button(p, "确认范围并保存").click();
  await expect(p.locator(".queued > summary")).toContainText("待生效");
  await publish(p, next);
  await expect(types.filter({ hasText: "会员卡" })).toHaveCount(0);
  await expect(textbox(p, "清单名称")).toHaveValue("卡面");
  await expect(p.locator(".question .question-meaning")).toContainText(meaning);
});

test("合并前逐项确认关联，撤销时保留后续手工修改", async ({ page: p }) => {
  await prepare(p);
  await publish(p);
  const types = p.locator(".blueprints > aside button");
  const selectType = async (title: string) =>
    types.filter({ hasText: title }).click();
  const source = "会员卡",
    destination = "商户权益",
    guide = "操作手册";
  await button(p, "新增页面类型").click();
  await textbox(p, "页面类型名称").fill(guide);
  await button(p, "添加属性").click();
  await textbox(p, "属性名称").fill("所属卡片");
  await combo(p, "属性形式").selectOption("relation");
  await combo(p, "关联的主题类型").selectOption({ label: source });
  await button(p, "预览影响").click();
  await button(p, "保存新类型").click();
  await expect(types.filter({ hasText: guide })).toBeVisible();
  await button(p, "新增页面类型").click();
  await textbox(p, "页面类型名称").fill(destination);
  await button(p, "预览影响").click();
  await button(p, "保存新类型").click();
  await expect(types.filter({ hasText: destination })).toBeVisible();
  await selectType(source);
  await button(p, "停用此类型").click();
  await combo(p, "停用方式").selectOption("merge");
  await combo(p, "目标类型").selectOption({ label: destination });
  await button(p, "预览影响").click();
  const submit = button(p, "确认合并类型");
  await expect(p.locator(".draft > .impact")).toContainText(
    "操作手册 · 关联 所属卡片 将从「会员卡」改为「商户权益」",
  );
  await expect(submit).toBeDisabled();
  await p.getByRole("checkbox", { name: /已核对上述关联改向/ }).check();
  await expect(submit).toBeEnabled();
  await submit.click();
  await expect(button(p, "撤销退役")).toBeVisible();
  await selectType(guide);
  await button(p, "属性设置 1").click();
  const target = combo(p, "关联的主题类型").locator("option:checked");
  await expect(target).toHaveText(destination);
  await textbox(p, "属性名称").fill("会员凭证");
  await button(p, "预览影响").click();
  await button(p, "保存更改").click();
  await expect(button(p, "停用此类型")).toBeVisible();
  await selectType(source);
  await button(p, "撤销退役").click();
  await expect(button(p, "停用此类型")).toBeVisible();
  await selectType(guide);
  await button(p, "属性设置 1").click();
  await expect(target).toHaveText(source);
  await expect(textbox(p, "属性名称")).toHaveValue("会员凭证");
});

test("停用类型后，归档旧链接保留来源并能返回归档列表", async ({ page: p }) => {
  await prepare(p);
  await publish(p);
  const row = p.locator(".collection .page-row").filter({ hasText: "周末卡" });
  await p.locator('.sidebar-tree a[title="会员卡"]').click();
  await row.click();
  const actions = p.locator(".topbar-actions");
  const graph = actions.getByRole("button", { name: "关系图", exact: true });
  await expect(graph).toBeVisible();
  const oldLink = p.url();
  await navigate(p, "空间设置");
  await tab(p, "页面蓝图").click();
  await button(p, "停用此类型").click();
  await expect(combo(p, "停用方式")).toHaveValue("archive");
  await button(p, "预览影响").click();
  await button(p, "确认归档页面").click();
  await expect(p.locator(".change-dot")).toHaveCount(1);
  await applyChanges(p);

  await p.goto(oldLink);
  const notice = p.getByText("此页已归档，不参与检索。", { exact: true });
  await expect(notice).toBeVisible();
  await expect(graph).toHaveCount(0);
  await expect(actions.getByRole("button", { name: /^来源/ })).toBeVisible();
  const path = p.getByRole("navigation", { name: "当前位置" });
  await path.getByRole("button", { name: "归档", exact: true }).click();
  const archive = p.locator(".collection h1");
  await expect(archive).toHaveText("归档");
  await row.click();
  await expect(notice).toBeVisible();
  await actions.getByRole("button", { name: "更多操作" }).click();
  await expect(p.getByRole("menuitem", { name: "查看关系图" })).toHaveCount(0);
  await p.getByRole("menuitem", { name: "返回列表" }).click();
  await expect(archive).toHaveText("归档");
  await expect(row).toBeVisible();
});

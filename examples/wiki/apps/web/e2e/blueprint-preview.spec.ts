import { randomUUID } from "node:crypto";
import { test, expect, type Page } from "@playwright/test";
import { openSampleSources } from "./workspaceSteps";

async function openDraft(page: Page) {
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  const account = await page.request.post("/v1/auth/register", {
    data: {
      name: "蓝图体验",
      email: randomUUID() + "@example.org",
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(account.ok()).toBeTruthy();
  await page.setViewportSize({ width: 1440, height: 920 });
  await page.goto("/");
  await button("新建空间").click();
  await page.locator('[data-field="name"] input').fill("技术手册");
  await button("创建空间").click();
  await page
    .locator(".blueprints > aside")
    .getByRole("button", { name: "新增页面类型" })
    .click();
  return button;
}

test("蓝图预览沿用参考页图文，改名保留板块内容，切换参考页清除旧样本", async ({
  page,
}) => {
  await openSampleSources(page, "观察手册编者");
  await page.getByRole("tab", { name: "页面蓝图", exact: true }).click();
  const sky = page
    .locator(".blueprints > aside")
    .getByRole("button", { name: "天空观察", exact: true });
  await sky.click();
  await expect(sky).toHaveAttribute("aria-current", "page");
  const preview = page.getByRole("region", { name: "页面效果" });
  const first = preview.locator(".page-section").first();
  await expect(first.locator(".statement").first()).toBeVisible();

  const reference = page.getByLabel("预览参考页", { exact: true });
  await reference.selectOption({ label: "月相记录方法" });
  const moon = first.locator(".statement").filter({
    hasText: "傍晚的月亮为什么有时找不到？",
  });
  const image = first.locator('.illustration[alt="月相记录方法观察示意图"]');
  await expect(moon).toBeVisible();
  await expect(image).toBeVisible();
  const heading = first.getByLabel("板块名称", { exact: true });
  await expect(heading).toHaveValue("现场观察");
  await heading.fill("夜间观测");
  await page.getByRole("button", { name: "整页预览", exact: true }).click();
  const edit = first.getByRole("button", { name: "编辑板块 1 夜间观测" });
  await expect(edit).toBeVisible();
  await expect(moon).toBeVisible();
  await expect(image).toBeVisible();
  const table = first.getByRole("table");
  await expect(table.getByRole("columnheader")).toHaveText([
    "日期",
    "亮面",
    "方向",
  ]);
  await expect(table.getByRole("cell")).toHaveText([
    "初三",
    "细弧",
    "西偏南",
    "初八",
    "约半圆",
    "南方",
    "十五",
    "近圆形",
    "东方",
  ]);

  await edit.click();
  await expect(heading).toBeFocused();
  await expect(heading).toHaveValue("夜间观测");
  await expect(moon).toBeVisible();
  await reference.selectOption({ label: "辨认云的形态" });
  await expect(
    first.locator(".statement").filter({ hasText: "云量增加就一定要下雨吗？" }),
  ).toBeVisible();
  await expect(moon).toHaveCount(0);
  await expect(image).toHaveCount(0);
  await expect(heading).toHaveValue("夜间观测");
});

test("整页蓝图跟随本地修改，点击预览可返回对应控件，预览不改变保存目标", async ({
  page,
}) => {
  const button = await openDraft(page);
  const writes: string[] = [];
  page.on("request", (req) => {
    if (
      /\/(CreateMetaSchema|UpdateMetaSchema|PreviewEvolution|RetireSchema)$/.test(
        req.url(),
      )
    )
      writes.push(req.url());
  });
  const title = page.getByLabel("页面类型名称", { exact: true });
  const preview = page.getByRole("region", { name: "页面效果" });
  await title.fill("设备说明");
  await expect(preview).toBeVisible();
  await expect(preview.getByLabel("页面类型名称")).toHaveValue("设备说明");
  await expect(preview.getByLabel("归类提示")).toBeHidden();
  await expect(preview.locator(".page-section .summary")).toBeVisible();
  await button("添加属性").click();
  const property = page.getByLabel("属性名称", { exact: true });
  await expect(property).toBeFocused();
  await expect(preview.getByLabel("属性形式", { exact: true })).toHaveValue(
    "text",
  );
  const longName = "设备完成首次安全检查并通过第三方认证的日期";
  await property.fill(longName);
  await property.press("Enter");
  await expect(property).toHaveValue(longName);
  expect(
    await property.evaluate((el) => el.scrollHeight - el.clientHeight),
  ).toBeLessThanOrEqual(1);
  await button("整页预览").click();
  await expect(preview.locator(".page-property .row-name")).toHaveText(
    longName,
  );
  await button("编辑属性 1 " + longName).click();
  await expect(property).toBeFocused();
  await property.fill("适用日期");
  await page.getByLabel("属性形式", { exact: true }).selectOption("date");
  const propertySettings = button("属性设置 1");
  await expect(propertySettings).toHaveAttribute("aria-expanded", "false");
  await propertySettings.click();
  await page.getByRole("checkbox", { name: "必填", exact: true }).check();
  await propertySettings.click();
  await expect(preview.locator(".row-flags")).toHaveText("必填");
  await button("整页预览").click();
  await expect(preview.locator(".page-property")).toContainText("日期 · 必填");
  await button("编辑属性 1 适用日期").click();
  await expect(property).toBeFocused();
  await property.fill("启用日期");
  await expect(preview.locator(".page-property .row-name")).toHaveValue(
    "启用日期",
  );
  await button("添加板块").click();
  const sections = page.getByLabel("板块名称", { exact: true });
  await expect(sections.last()).toBeFocused();
  await expect(
    preview.getByLabel("板块形式", { exact: true }).last(),
  ).toHaveValue("summary");
  await sections.last().fill("开始操作");
  await page
    .getByLabel("板块形式", { exact: true })
    .last()
    .selectOption("procedure");
  await expect(preview.locator(".procedure")).toContainText("图片 / 动图");
  await button("板块设置 2").click();
  await page.getByLabel("撰写要求").fill("步骤配图");
  await button("板块设置 2").click();
  await page.locator(".page-section").last().hover();
  await page
    .locator(".ordered-field")
    .last()
    .getByRole("button", { name: "上移" })
    .click();
  await expect(sections.first()).toHaveValue("开始操作");
  await expect(sections.last()).toHaveValue("概述");
  await expect(
    preview.locator(".page-section").first().locator(".procedure"),
  ).toBeVisible();
  await button("板块设置 1").click();
  await expect(page.getByLabel("撰写要求")).toHaveValue("步骤配图");
  await button("板块设置 1").click();
  await button("整页预览").click();
  await expect(title).toBeHidden();
  await expect(preview.locator(".page-section .row-name")).toHaveText([
    "开始操作",
    "概述",
  ]);
  await button("编辑板块 1 开始操作").press("Enter");
  await expect(sections.first()).toBeFocused();
  await sections.first().fill("操作流程");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(preview.locator(".page-section .row-name").first()).toHaveValue(
    "操作流程",
  );
  await button("添加板块").click();
  await expect(sections).toHaveCount(3);
  await preview
    .locator(".page-section")
    .last()
    .getByRole("button", { name: "移除" })
    .click();
  await expect(sections).toHaveCount(2);
  await expect(sections.last()).toBeFocused();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    ),
  ).toBeLessThanOrEqual(1);
  await button("整页预览").click();
  await expect(preview).toContainText("操作流程");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    ),
  ).toBeLessThanOrEqual(1);
  await button("编辑类型名称 设备说明").click();
  await expect(title).toBeFocused();
  await title.fill("维护说明");
  await button("整页预览").click();
  await expect(preview).toContainText("维护说明");
  await button("返回编辑").click();
  await expect(title).toHaveValue("维护说明");
  await expect(property).toHaveValue("启用日期");

  await button("添加属性").click();
  await property.last().fill("启用日期");
  await preview.getByLabel("属性形式").last().selectOption("date");
  const hints = preview.locator(".property-hint");
  const order = ["同名属性 1/2", "同名属性 2/2"];
  await expect(hints.locator("summary")).toHaveText(order);
  const identifier = hints.last().locator("code");
  await expect(identifier).toBeHidden();
  await hints.last().locator("summary").press("Enter");
  await expect(identifier).toBeVisible();
  const stable = await identifier.innerText();
  await property.last().press("Control+Shift+ArrowUp");
  await expect(property.first()).toBeFocused();
  await expect(hints.first().locator("code")).toHaveText(stable);
  await button("整页预览").click();
  await expect(hints.locator("summary")).toHaveText(order);
  await expect(hints.first().locator("code")).toHaveText(stable);
  await button("编辑属性 1 启用日期").click();
  await expect(property.first()).toBeFocused();
  await property.first().fill("停用日期");
  await expect(hints).toHaveCount(0);
  await expect(property.last()).toHaveValue("启用日期");
  await expect(page.locator(".change-dot")).toHaveCount(0);
  await expect(page.locator(".draft-bar")).toContainText("未保存的本地草稿");
  expect(writes).toEqual([]);
  await button("取消").click();
  await expect(preview).toHaveCount(0);
  await expect(page.locator(".change-dot")).toHaveCount(0);
});

test("蓝图清单逐项编辑和批量编辑共用原值，主题别名与文本候选值分别处理", async ({
  page,
}) => {
  const button = await openDraft(page);
  const field = (name: string) =>
    page.getByRole("textbox", { name, exact: true });
  const topics = page.getByRole("group", {
    name: "主题名称与别名",
    exact: true,
  });
  const values = page.getByRole("group", { name: "候选值", exact: true });
  await field("页面类型名称").fill("设备说明");
  await page.getByText("页面归类与组织方式", { exact: true }).click();
  await page.getByLabel("可创建的主题").selectOption("suggested");
  await field("主题 1").fill("设备,海外");
  await button("添加别名").click();
  const alias = field("主题 1 的别名 1");
  await expect(alias).toBeFocused();
  await alias.fill("海外版");
  await button("添加主题").click();
  await expect(field("主题 2")).toBeFocused();
  await field("主题 2").fill("海外版");
  await expect(topics.getByRole("status")).toContainText("与第 1 行重复");
  await field("主题 2").fill("国内版");
  await topics.getByRole("button", { name: "批量编辑" }).click();
  const topicText = field("主题名称与别名");
  await expect(topicText).toHaveValue("设备,海外|海外版\n国内版");
  const raw = "设备,海外 | 别名，乙 | Overseas\n设备、国内";
  await topicText.fill(raw);
  await button("逐项编辑").click();
  await expect(alias).toHaveValue(" 别名，乙 ");
  await field("主题 2").fill("启用设备");
  await field("主题 2").fill("误录|不得拆分");
  await expect(topics.getByRole("alert")).toBeVisible();
  await expect(field("主题 2")).toHaveValue("启用设备");
  await topics.getByRole("button", { name: "批量编辑" }).click();
  await expect(topicText).toHaveValue(
    "设备,海外 | 别名，乙 | Overseas\n启用设备",
  );
  await button("逐项编辑").click();
  await button("移除主题 1 的别名 1").click();
  await expect(alias).toHaveValue(" Overseas");

  await button("添加属性").click();
  await field("属性名称").fill("产品标识");
  await button("属性设置 1").click();
  await page.getByLabel("取值来源").selectOption("strict");
  await field("候选值 1").fill(" 06,LTS | A ");
  await field("候选值 1").press("Enter");
  await expect(field("候选值 2")).toBeFocused();
  await field("候选值 2").fill("06,LTS | A");
  await expect(values.getByRole("status")).toHaveCount(0);
  await values.getByRole("button", { name: "批量编辑" }).click();
  const rawValues = field("候选值");
  await expect(rawValues).toHaveValue(" 06,LTS | A \n06,LTS | A");
  const list = Array.from({ length: 10 }, (_, i) => " 0" + i + " | LTS ").join(
    "\n",
  );
  await rawValues.fill(list);
  await values.getByRole("button", { name: "逐项编辑" }).click();
  await button("下一页候选值").click();
  await expect(field("候选值 10")).toHaveValue(" 09 | LTS ");
  await button("移除候选值 9").click();
  await values.getByRole("button", { name: "批量编辑" }).click();
  await expect(rawValues).toHaveValue(list.replace(" 08 | LTS \n", ""));
  await button("逐项编辑").click();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    ),
  ).toBeLessThanOrEqual(1);
  await button("预览影响").click();
  await expect(button("保存新类型")).toBeEnabled();
});

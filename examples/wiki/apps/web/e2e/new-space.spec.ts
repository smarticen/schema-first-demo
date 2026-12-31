import { randomUUID } from "node:crypto";
import { fromBinary } from "@bufbuild/protobuf";
import { test, expect } from "@playwright/test";
import type { MetaSchema } from "@client/metaschema/v1/metaschema_pb";
import { createMetaSchema } from "@client/metaschema/v1/metaschema-MetaSchemaService_connectquery";

test("新建空间先查看模板页面，再提交选中的同一组属性和正文板块", async ({
  page,
}) => {
  const response = await page.request.post("/v1/auth/register", {
    data: {
      email: randomUUID() + "@example.org",
      name: "空间模板",
      passphrase: "Test-" + randomUUID(),
    },
    timeout: 100_000,
  });
  expect(response.ok()).toBeTruthy();
  await page.goto("/");
  await page.getByRole("button", { name: "新建空间", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "新建空间" });
  const submit = dialog.getByRole("button", { name: "创建空间", exact: true });
  await expect(submit).toHaveCount(1);
  const name = dialog.getByLabel("给空间起个名字");
  await name.fill("交接手册");
  const choose = async (title: string) => {
    await dialog.getByText(title, { exact: true }).click();
    await expect(dialog.getByRole("radio", { name: title })).toBeChecked();
  };
  const sent: MetaSchema[] = [];
  page.on("request", (request) => {
    if (!request.url().endsWith("/CreateMetaSchema")) return;
    const model = fromBinary(
      createMetaSchema.input,
      request.postDataBuffer()!,
    ).metaSchema;
    if (model) sent.push(model);
  });
  await expect(dialog.getByRole("radio", { name: "空白空间" })).toBeChecked();
  await expect(dialog.getByRole("tablist")).toHaveCount(0);
  await choose("产品与客户支持");
  await dialog.getByRole("tab", { name: "发版说明" }).click();
  const sample = dialog.getByRole("tabpanel");
  await expect(sample).toContainText("发布日期");
  await expect(sample.locator("h4")).toHaveText([
    "变更概述",
    "升级步骤",
    "注意事项",
  ]);
  await expect(sample.locator(".procedure")).toContainText("图片 / 动图");
  await choose("空白空间");
  await expect(dialog.getByRole("tablist")).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await choose("研发与运维团队");
  const types = dialog.getByRole("tab");
  await expect(types).toHaveText(["服务", "操作手册", "故障复盘"]);
  const expectedTypes = await types.allTextContents();
  await dialog.getByRole("tab", { name: "故障复盘" }).click();
  await expect(sample.locator(".line")).toContainText(["关联服务", "发生日期"]);
  const blocks = await sample.locator("h4").allTextContents();
  expect(blocks).toEqual(["影响与原因", "恢复过程", "改进项"]);
  expect(
    await dialog.evaluate((el) => el.scrollWidth - el.clientWidth),
  ).toBeLessThanOrEqual(1);
  await expect(name).toHaveValue("交接手册");
  expect(sent).toHaveLength(0);
  await submit.click();
  await expect(dialog).toHaveCount(0, { timeout: 95_000 });
  expect(sent.map((p) => p.title)).toEqual(expectedTypes);
  const record = sent.find((p) => p.title === "故障复盘")!;
  expect(record.kind).toBe("record");
  expect(record.blocks.map((b) => b.title)).toEqual(blocks);
  expect(record.properties.map((p) => p.label)).toEqual([
    "关联服务",
    "发生日期",
  ]);
  expect(record.properties[0]?.targetType).toBeTruthy();
  expect(record.properties[0]?.targetType).not.toBe(sent[0]?.schemaKey);
  await page.setViewportSize({ width: 1360, height: 868 });
  await page.getByRole("link", { name: "空间设置", exact: true }).click();
  await page.getByRole("tab", { name: "页面蓝图", exact: true }).click();
  await page
    .locator(".blueprints > aside")
    .getByRole("button", { name: "故障复盘", exact: true })
    .click();
  await expect(page.locator(".live-summary summary")).toHaveText(
    "线上生效 · 故障复盘",
  );
  for (const [i, title] of blocks.entries())
    await expect(
      page.getByLabel("板块名称", { exact: true }).nth(i),
    ).toHaveValue(title);
});

import { openSampleSources } from "./workspaceSteps";
import { fromBinary } from "@bufbuild/protobuf";
import { ClassifyDocumentRequestSchema } from "@client/source/v1/source_pb";
import { expect, test } from "@playwright/test";

test("归类中勾选的原稿段落、事实位置和提交的锚点一致", async ({ page: p }) => {
  test.slow();
  await openSampleSources(p, "段落核对");
  const title = "月相记录方法 · 观察原稿";
  await p.getByLabel("查找来源").fill(title);
  await p
    .locator(".source-list > li")
    .filter({ hasText: title })
    .getByRole("button", { name: "归类", exact: true })
    .click();
  const dialog = p.getByRole("dialog", { name: "原稿归类", exact: true });
  const save = dialog.getByRole("button", { name: "保存归类", exact: true });
  const evidence = dialog.locator(".target-evidence");
  const checks = evidence.locator(".anchor-list input");
  await expect(evidence.locator("summary")).toContainText("使用全部原稿段落");
  await evidence.locator("summary").click();
  await expect(checks.nth(1)).toBeChecked();
  const count = await checks.count();
  await expect(evidence.locator(".anchor-list input:checked")).toHaveCount(
    count,
  );
  await checks.first().uncheck();
  await expect(evidence.locator(".anchor-list input:checked")).toHaveCount(
    count - 1,
  );
  await expect(evidence.locator("summary")).toContainText(
    "已选 " + (count - 1) + " 段",
  );
  await checks.first().check();
  await evidence.getByRole("button", { name: "清空选择" }).click();
  await expect(save).toBeDisabled();
  await expect(evidence.locator(".anchor-list input:checked")).toHaveCount(0);
  await checks.nth(1).check();
  await expect(evidence.locator("summary")).toContainText("已选 1 段");
  await dialog
    .locator("summary")
    .filter({ hasText: "跨页面核对同一事实" })
    .click();
  const assertions = dialog.getByPlaceholder("例如　A 平台附件上限");
  await expect(assertions).toHaveCount(1);
  await assertions.fill("月相观测");
  await checks.nth(1).uncheck();
  await expect(save).toBeDisabled();
  await expect(dialog.getByRole("alert")).toContainText("选择范围外");
  await checks.nth(1).check();
  await expect(save).toBeEnabled();
  const [request] = await Promise.all([
    p.waitForRequest(
      (r) => r.method() === "POST" && r.url().endsWith("/ClassifyDocument"),
    ),
    save.click(),
  ]);
  const body = fromBinary(
    ClassifyDocumentRequestSchema,
    request.postDataBuffer()!,
  );
  expect(body.targets).toHaveLength(1);
  expect(body.targets[0]?.anchors).toEqual(["p2"]);
  expect(body.targets[0]?.assertionKeys).toEqual({ p2: "月相观测" });
  expect(body.baseVersion).toBeTruthy();
  await expect(dialog).toHaveCount(0);
});

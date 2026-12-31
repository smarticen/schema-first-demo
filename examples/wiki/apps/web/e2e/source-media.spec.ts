import { create } from "@bufbuild/protobuf";
import { FactSelectorSchema } from "@client/metaschema/v1/facts_pb";
import { expect, test } from "@playwright/test";
import { appendDeclaration } from "../src/data/facts";
import { openSampleSources } from "./workspaceSteps";

test("原文表格和插图可就地修改，只有变动的声明依据需要重审", async ({
  page,
  context,
}) => {
  await openSampleSources(page, "图文记录员");
  await page.getByRole("button", { name: "添加数据源", exact: true }).click();
  const dialog = page.getByRole("dialog");
  const action = (name: string) =>
    dialog.getByRole("button", { name, exact: true });
  await dialog.getByLabel("名称", { exact: true }).fill("月相图表");

  // The old cell value recurs in another row and in the declaration.
  // Editing one cell must preserve both copies, separators and alignment.
  const tableText = "|甲|乙|\n|:---|---:|\n|朔月|初一|\n|参照|朔月|";
  const original = appendDeclaration(
    tableText + "\n\n![图](/field/sky-1.svg)",
    create(FactSelectorSchema, {
      topicId: "$page",
      ownerId: "$page",
      questionId: "phase",
      primary: { kind: "none" },
    }),
    "朔月",
    ["p1"],
  );
  await context.grantPermissions(["clipboard-read", "clipboard-write"], {
    origin: new URL(page.url()).origin,
  });
  const editor = dialog.getByRole("textbox", { name: "原文", exact: true });
  await editor.click();
  await page.evaluate((text) => navigator.clipboard.writeText(text), original);
  await page.keyboard.press("ControlOrMeta+v");

  const table = dialog.getByRole("table", { name: "原文表格", exact: true });
  const first = table.getByLabel("第 1 行第 1 列", { exact: true });
  const caption = dialog.getByLabel("图片替代文字", { exact: true });
  const raw = dialog.getByLabel("原始文本", { exact: true });
  const claim = dialog.getByRole("region", { name: "原文声明" });
  const review = dialog.getByRole("region", { name: "重新核对依据" });
  const save = action("保存来源");
  const confirm = action("确认当前依据");
  await expect(first).toHaveValue("朔月");
  await expect(caption).toHaveValue("图");
  await expect(
    dialog.getByRole("img", { name: "图", exact: true }),
  ).toHaveAttribute("src", "/field/sky-1.svg");
  await expect(claim).toHaveCount(1);
  await expect(raw).toHaveValue(original);
  await expect(save).toBeDisabled();
  await confirm.click();
  await expect(save).toBeEnabled();

  await first.fill("新月");
  const changed = original.replace("|朔月|初一|", "|新月|初一|");
  await expect(raw).toHaveValue(changed);
  await expect(claim.getByLabel("原文值")).toHaveValue("朔月");
  await expect(review).toContainText("原先选中");
  await expect(review).toContainText("现在指向");
  await expect(save).toBeDisabled();
  await confirm.click();
  await expect(save).toBeEnabled();

  // The illustration is paragraph 2. Its caption cannot invalidate p1.
  await caption.fill("月相示意图");
  const final = changed.replace("![图]", "![月相示意图]");
  await expect(raw).toHaveValue(final);
  await expect(review).toHaveCount(0);
  await expect(save).toBeEnabled();
  await action("查看原始文本").click();
  await expect(raw).toBeEditable();
  await expect(raw).toHaveValue(final);
  await action("返回正文").click();
  await expect(first).toHaveValue("新月");
  await expect(caption).toHaveValue("月相示意图");
  await expect(
    dialog.getByRole("img", { name: "月相示意图", exact: true }),
  ).toHaveAttribute("src", "/field/sky-1.svg");
  await expect(claim).toHaveCount(1);
  await expect(raw).toHaveValue(final);
  await expect(save).toBeEnabled();
});

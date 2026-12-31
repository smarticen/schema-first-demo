import { openSampleSources, textEnd, textStart } from "./workspaceSteps";
import { test, expect } from "@playwright/test";
import { create } from "@bufbuild/protobuf";
import { FactSelectorSchema } from "@client/metaschema/v1/facts_pb";
import { appendDeclaration } from "../src/data/facts";

test("原稿与声明一起粘贴后，修改正文不会复制声明或悄悄替换依据", async ({
  page: p,
}) => {
  await openSampleSources(p, "核对原文");
  await p.getByRole("button", { name: "添加数据源", exact: true }).click();
  const form = p.getByRole("dialog");
  await form.locator("input[name=name]").fill("值和依据");
  const save = form.getByRole("button", { name: "保存来源" });
  const prose = form.getByRole("textbox", { name: "原文", exact: true });
  const claim = form.getByRole("region", { name: "原文声明" });
  const raw = form.getByLabel("原始文本", { exact: true });
  const ref = create(FactSelectorSchema, {
    questionId: "question",
    topicId: "$page",
    ownerId: "$page",
    primary: { kind: "none" },
  });
  const initial = appendDeclaration("原来选中的依据", ref, "第一行\n第二行", [
    "p1",
  ]);
  await prose.click();
  await p.keyboard.insertText(initial);
  await expect(claim).toHaveCount(1);
  await expect(prose).toHaveCount(2);
  await expect(prose.first()).not.toContainText("ares-facts");
  await expect(raw).toHaveValue(initial);
  await expect(save).toBeDisabled();
  await form.getByRole("button", { name: "确认当前依据" }).click();
  await expect(save).toBeEnabled();
  const field = claim.getByLabel("原文值");
  await expect(field).toHaveValue("第一行\n第二行");
  await field.press(textEnd);
  await field.press("x");
  await expect(raw).toHaveValue(initial.replace("第二行", "第二行x"));
  await prose.first().press(textStart);
  await p.keyboard.insertText("新加入的段落\n\n");
  await expect(claim).toHaveCount(1);
  const review = form.getByRole("region", { name: "重新核对依据" });
  await expect(review).toContainText("原先选中 · 原来选中的依据");
  await expect(review).toContainText("现在指向 · 新加入的段落");
  await expect(save).toBeDisabled();
  await claim.getByLabel("更换第 1 段依据").selectOption("p2");
  await expect(review).toContainText("现在指向 · 原来选中的依据");
  await form.getByRole("button", { name: "确认当前依据" }).click();
  await expect(save).toBeEnabled();
  await prose.last().click();
  await p.keyboard.insertText("继续写正文");
  await expect(claim).toHaveCount(1);
  await expect(raw).toHaveValue(
    "新加入的段落\n\n" +
      initial.replace('"p1"', '"p2"').replace("第二行", "第二行x") +
      "\n\n继续写正文",
  );
});

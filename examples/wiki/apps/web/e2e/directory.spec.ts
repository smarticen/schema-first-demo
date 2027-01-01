import { expect, test } from "@playwright/test";
import { openSampleSpace } from "./workspaceSteps";

test("总览可隐藏封面，窄屏上收起筛选后仍能清除生效条件", async ({
  page,
}, testInfo) => {
  await openSampleSpace(page, "观星");
  const cover = page.locator("main .space-cover");
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  const toggle = async (name: string) => {
    await button("更多操作").click();
    await page.getByRole("menuitem", { name }).click();
  };
  const fits = async () => {
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - innerWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  };
  await expect(cover).toBeVisible();
  await toggle("隐藏总览封面");
  await expect(cover).toBeHidden();
  await page.reload();
  const overview = page.locator(".overview");
  await expect(
    overview.getByRole("heading", { name: "自然观察手册" }),
  ).toBeVisible();
  await expect(cover).toBeHidden();
  await toggle("显示总览封面");
  await expect(cover).toBeVisible();
  await button("使用深色模式").click();
  await expect(page.locator("body")).toHaveAttribute("data-theme", "dark");
  await page.screenshot({
    path: testInfo.outputPath("overview-dark.png"),
    animations: "disabled",
  });
  await page.setViewportSize({ width: 320, height: 740 });
  await fits();
  await expect(button("检索知识")).toBeVisible();
  await overview.getByRole("link", { name: /天空观察/ }).click();
  const rows = page.locator(".collection .page-row");
  await expect(rows).toHaveCount(3);
  const term = page.getByRole("searchbox", { name: "查找" });
  await expect(rows.first().locator("small")).toBeVisible();
  await fits();
  await term.fill("月相");
  await expect(rows).toHaveCount(1);
  await button("筛选").press("Enter");
  const owner = page.getByLabel("观察者", { exact: true });
  await owner.fill("不存在的观察者");
  await expect(page.getByText("暂无匹配页面")).toBeVisible();
  await fits();
  const filter = page.getByRole("button", { name: /^筛选/ });
  await page.screenshot({
    path: testInfo.outputPath("filters-phone.png"),
    animations: "disabled",
  });
  await filter.click();
  await expect(filter).toHaveAttribute("aria-expanded", "false");
  await expect(filter).toContainText("1");
  await expect(owner).toBeHidden();
  await expect(page.getByText("暂无匹配页面")).toBeVisible();
  await button("清除筛选").click();
  await expect(term).toHaveValue("月相");
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("月相记录方法");
  await page.getByRole("link", { name: "页面目录" }).click();
  await overview.getByRole("button", { name: "全部页面" }).click();
  await expect(page.getByRole("heading", { name: "全部页面" })).toBeVisible();
  await fits();
});

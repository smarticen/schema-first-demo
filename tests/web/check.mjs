import assert from "node:assert/strict";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { audit, runBrowser } from "./browser.mjs";
import { checkApps, headers, rpc } from "./app.mjs";

async function todo(page) {
  const row = (title) => page.getByRole("listitem").filter({ hasText: title });
  const empty = page.getByText("暂无任务", { exact: true });
  const changed = "复核接口约定";
  const note = "检查协议字段和错误提示";
  const pending = "整理用户反馈";
  const add = async (title) => {
    const input = page.getByRole("textbox", { name: "新任务" });
    await input.fill(title);
    await input.press("Enter");
    await row(title).waitFor();
  };

  await empty.waitFor();
  await add("复核接口");
  await row("复核接口").getByRole("button", { name: /^编辑/ }).click();
  await page.getByLabel("标题", { exact: true }).fill(changed);
  await page.getByLabel("备注", { exact: true }).fill(note);
  await audit(page, "编辑任务");
  await page.getByRole("button", { name: "保存" }).click();
  await row(changed).getByText(note).waitFor();
  await row(changed).getByRole("checkbox").click();
  await row(changed).getByRole("checkbox", { checked: true }).waitFor();
  await add(pending);
  await page.reload();
  await row(changed).getByRole("checkbox", { checked: true }).waitFor();
  await row(changed).getByText(note).waitFor();
  await row(pending).waitFor();
  await audit(page, "任务列表");

  await page.locator('label[for="active"]').click();
  await row(changed).waitFor({ state: "hidden" });
  await row(pending).waitFor();
  await page.locator('label[for="done"]').click();
  await row(changed).waitFor();
  await row(pending).waitFor({ state: "hidden" });
  await page.locator('label[for="all"]').click();
  await row(pending).waitFor();

  for (const title of [changed, pending]) {
    await row(title).getByRole("button", { name: /^删除/ }).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "删除" }).click();
    await row(title).waitFor({ state: "hidden" });
  }
  await empty.waitFor();
  await page.reload();
  await empty.waitFor();
  await audit(page, "空列表");
}

async function inventory(page, app) {
  const button = (name) => page.getByRole("button", { name, exact: true });
  const dialog = page.getByRole("dialog");
  const empty = page.getByText("暂无记录", { exact: true });
  const label = "实木台灯";
  const count = "9007199254740993";
  await empty.waitFor();
  await button("新增").click();
  await button("创建").click();
  await dialog.locator('[name="label"]:required:invalid').waitFor();
  await dialog.locator('[name="label"]').fill(label);
  await dialog.getByRole("switch").click();
  await dialog.locator('[name="count"]').fill(count);
  await dialog.locator('[name="release_date"]').fill("2026-07-01T14:05");
  await audit(page, "新增库存");
  await button("创建").click();
  await button(label).waitFor();
  await page.reload();
  await button(label).click();
  await dialog.getByText(count, { exact: true }).waitFor();
  await audit(page, "查看库存");
  await button("关闭").click();
  const initial = (await rpc(app, "ListStockItems")).stockItems[0];
  assert.equal(initial.count, count);
  assert.equal(initial.available, true);
  assert.ok(initial.releaseDate);
  await page.getByRole("button", { name: /^编辑/ }).click();
  await dialog.getByRole("switch", { checked: true }).click();
  await dialog.locator('[name="release_date"]').fill("");
  await button("保存").click();
  await dialog.waitFor({ state: "hidden" });
  await audit(page, "库存列表");
  const changed = (await rpc(app, "ListStockItems")).stockItems[0];
  assert.equal(changed.id, initial.id);
  assert.equal(changed.label, label);
  assert.equal(changed.count, count);
  assert.equal(changed.available ?? false, false);
  assert.equal(changed.releaseDate, undefined);
  await page.getByRole("button", { name: /^删除/ }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "删除" }).click();
  await empty.waitFor();
  await page.reload();
  await empty.waitFor();
}

// Verify the transport too. The stock starter deliberately changes the
// not-found response in its schema, without editing any generated handler.
async function errorContract(app, custom) {
  const method = custom ? "GetStockItem" : "GetTodo";
  const response = await fetch(app.api + method, {
    method: "POST",
    headers: { ...headers, "X-SF-Local": "1" },
    body: JSON.stringify({ id: "065df34c-9ba8-4082-938d-08565108e891" }),
    signal: AbortSignal.any([app.signal, AbortSignal.timeout(5000)]),
  });
  const body = await response.json();
  assert.equal(response.status, custom ? 429 : 404, JSON.stringify(body));
  assert.equal(body.code, custom ? "resource_exhausted" : "not_found");
  assert.equal(body.message, custom ? "retry later at 95%" : "todo not found");
  assert.equal(response.headers.get("x-error-reason"), custom ? "STOCK_ITEM_NOT_FOUND" : "TODO_NOT_FOUND");
  assert.equal(response.headers.get("x-i18n-key"), custom ? "err.stock_item.busy" : "err.todo.not_found");
  assert.equal(response.headers.get("x-retryable"), custom ? "true" : null);
  assert.equal(response.headers.get("x-fault-class"), custom ? "2" : null);
  console.log(`[${app.target}] ${method} error contract HTTP ${response.status} passed`);
  if (!custom) return;

  // The request passes Protobuf validation. Only the handler checks the
  // field path. Its private diagnostic must not replace an empty default.
  const invalid = await fetch(app.api + "UpdateStockItem", {
    method: "POST",
    headers: { ...headers, "X-SF-Local": "1" },
    body: JSON.stringify({
      stockItem: { id: "065df34c-9ba8-4082-938d-08565108e891", label: "valid" },
      updateMask: "doesNotExist",
    }),
    signal: AbortSignal.any([app.signal, AbortSignal.timeout(5000)]),
  });
  const failure = await invalid.json();
  assert.equal(invalid.status, 400, JSON.stringify(failure));
  assert.equal(failure.code, "invalid_argument");
  assert.equal(failure.message ?? "", "");
  assert.equal(invalid.headers.get("x-error-reason"), "STOCK_ITEM_INVALID_ARGUMENT");
  assert.equal(invalid.headers.get("x-i18n-key"), "err.stock_item.invalid_argument");
  console.log(`[${app.target}] UpdateStockItem metadata-only HTTP 400 passed`);
}

async function run(app, scenario) {
  await errorContract(app, scenario === inventory);
  await runBrowser(app, scenario);
}

await checkApps((app) => run(app, todo));
if (!process.exitCode) {
  await checkApps((app) => run(app, inventory), {
    model: new URL("../../examples/inventory/", import.meta.url),
    service: "stock_item.v1.StockItemService",
    async prepare(dir) {
      const path = join(dir, "proto/api/stock_item/v1/error_reason.proto");
      const faults = await readFile(path, "utf8");
      const tuned = faults.replace("(errors.code) = 404", "(errors.code) = 429")
        .replace("stock_item not found", "retry later at 95%")
        .replace('message: "invalid stock_item argument"', "")
        .replace('i18n_key: "err.stock_item.not_found"', 'i18n_key: "err.stock_item.busy" retryable: true fault_class: FAULT_CLASS_TRANSIENT');
      assert.notEqual(tuned, faults);
      assert.ok(!tuned.includes("invalid stock_item argument"));
      await writeFile(path, tuned);
    },
    list: "ListStockItems",
    items: "stockItems",
  });
}

if (!process.exitCode) await import("./studio.mjs");

import assert from "node:assert/strict";
import { AxeBuilder } from "@axe-core/playwright";
import { chromium } from "playwright";

export async function audit(page, state) {
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  assert.deepEqual(
    violations.map(({ id, nodes }) => [id, nodes.map((node) => node.target)]),
    [],
    `axe: ${state}`,
  );
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), state);
}

async function exercise(browser, app, width, height, scenario) {
  const context = await browser.newContext({
    viewport: { width, height },
    isMobile: width < 500,
    hasTouch: width < 500,
    locale: "zh-CN",
    reducedMotion: "reduce",
  });
  const page = await context.newPage();
  const issues = [];
  page.on("pageerror", (error) => issues.push(error.message));
  page.on("console", (entry) => { if (entry.type() === "error") issues.push(entry.text()); });
  page.on("response", (r) => { if (r.status() >= 400) issues.push(`${r.status()} ${r.url()}`); });
  page.setDefaultTimeout(10_000);

  try {
    await page.goto(app.origin);
    await scenario(page, app);
    assert.deepEqual(issues, []);
    console.log(`[${app.target} ${width}×${height}] ${scenario.name} CRUD, reload and axe passed`);
  } catch (error) {
    console.error(page.url(), issues, await page.locator("body").innerText().catch(() => ""));
    throw error;
  } finally {
    await context.close();
  }
}

export async function runBrowser(app, scenario) {
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH || undefined,
    handleSIGINT: false,
    handleSIGTERM: false,
  });
  const interrupt = () => void browser.close();
  app.signal.addEventListener("abort", interrupt, { once: true });
  try {
    app.signal.throwIfAborted();
    await exercise(browser, app, 1366, 900, scenario);
    await exercise(browser, app, 375, 812, scenario);
  } finally {
    app.signal.removeEventListener("abort", interrupt);
    await browser.close();
  }
}

import { defineConfig } from "@playwright/test";

const port = Number(process.env.WIKI_E2E_PORT || 18532);
if (!Number.isInteger(port) || port < 1024 || port > 65535)
  throw Error("WIKI_E2E_PORT is invalid");
const baseURL = "http://127.0.0.1:" + port;
export default defineConfig({
  testDir: "./src/web/e2e",
  workers: 1,
  retries: 0,
  timeout: 300_000,
  expect: { timeout: 40_000 },
  outputDir: "./out/browser-tests",
  reporter: "line",
  use: {
    baseURL,
    locale: "zh-CN",
    viewport: { width: 1360, height: 868 },
    browserName: "chromium",
    screenshot: "only-on-failure",
    actionTimeout: 45_000,
    launchOptions: { executablePath: process.env.WIKI_CHROMIUM },
  },
  webServer: {
    command: "node src/web/e2e/serve.mjs",
    url: baseURL,
    env: { HTTP_ADDR: "127.0.0.1:" + port },
    reuseExistingServer: false,
    timeout: 120_000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 15000 },
  },
});

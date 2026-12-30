import { expect, test, type BrowserContext } from "@playwright/test";
import {
  execFileSync,
  spawn,
  spawnSync,
  type ChildProcess,
} from "node:child_process";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import * as Y from "yjs";

// Use a private process and database. Restarting the shared Playwright server
// could interfere with other scenarios, and a page reload keeps rooms alive.
async function isolatedServer() {
  const probe = createServer();
  probe.listen(0, "127.0.0.1");
  await once(probe, "listening");
  const address = probe.address();
  if (!address || typeof address === "string") throw Error("No loopback port");
  const endpoint = "127.0.0.1:" + address.port;
  await new Promise<void>((resolve) => probe.close(() => resolve()));
  const dir = mkdtempSync(join(tmpdir(), "wiki-restart-"));
  const db = join(dir, "wiki.db");
  const baseURL = "http://" + endpoint;
  const serverEnv = {
    KRATOS_HTTP_ADDR: endpoint,
    KRATOS_GRPC_ADDR: "127.0.0.1:0",
    KRATOS_HTTP_TIMEOUT: "90s",
    KRATOS_GRPC_TIMEOUT: "90s",
    KRATOS_DATABASE_SOURCE: db,
    WIKI_DEV_MAIL: "1",
    PATH: process.env.PATH,
    HOME: dir,
  };
  let child: ChildProcess | undefined;
  async function stop() {
    if (!child || child.exitCode !== null || child.signalCode !== null) return;
    const done = once(child, "exit");
    child.kill("SIGTERM");
    const timeout = setTimeout(() => child?.kill("SIGKILL"), 15000);
    try {
      await done;
    } finally {
      clearTimeout(timeout);
    }
  }
  return {
    baseURL,
    async start() {
      if (!child)
        execFileSync("atlas", [
          "migrate",
          "apply",
          "--dir",
          "file://schema/sql/migrations",
          "--url",
          "sqlite://file:" + db + "?_fk=1",
        ]);
      await stop();
      child = spawn(
        resolve("bin/server"),
        ["-conf", resolve("out/wiki/configs")],
        {
          cwd: dir,
          env: serverEnv,
          stdio: ["ignore", "ignore", "inherit"],
        },
      );
      await expect
        .poll(async () => {
          const response = await fetch(baseURL).catch(() => undefined);
          await response?.body?.cancel();
          return response?.ok && child?.exitCode === null;
        })
        .toBe(true);
    },
    rejectAnotherWriter() {
      // Use a different port so only writer admission can account for a
      // refusal. A competing startup must never enter recovery.
      const result = spawnSync(
        resolve("bin/server"),
        ["-conf", resolve("out/wiki/configs")],
        {
          cwd: dir,
          env: { ...serverEnv, KRATOS_HTTP_ADDR: "127.0.0.1:0" },
          encoding: "utf8",
          timeout: 90_000,
        },
      );
      expect(result.error).toBeUndefined();
      expect(result.status).toBe(1);
      expect(result.stderr + result.stdout).toContain(
        "another Wiki server already owns this SQLite database",
      );
    },
    async dispose() {
      await stop();
      rmSync(dir, { recursive: true, force: true });
    },
  };
}

async function call(ctx: BrowserContext, path: string, data?: object) {
  const res = data
    ? await ctx.request.post(path, { data, timeout: 100_000 })
    : await ctx.request.get(path);
  if (!res.ok())
    throw Error(path + " returned " + res.status() + " " + (await res.text()));
  return res.json();
}

async function account(ctx: BrowserContext) {
  const email = randomUUID() + "@example.org";
  await call(ctx, "/v1/auth/register", {
    email,
    name: "记录员",
    passphrase: "Test-" + randomUUID(),
  });
  return email;
}

async function openHandover(ctx: BrowserContext, path: string) {
  const page = await ctx.newPage();
  await page.goto(path);
  // On a cold visit, distinguish workspace access, the editor module
  // becoming available and the server restoring the Yjs content.
  await expect(
    page.getByRole("link", { name: "交班单", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await expect(
    page.getByRole("heading", { name: "交班单", level: 1 }),
  ).toBeVisible();
  return page;
}

async function denied(ctx: BrowserContext, status: string, room: string) {
  const res = await ctx.request.get(status);
  expect([401, 403, 404]).toContain(res.status());
  const page = await ctx.newPage();
  await page.goto("/");
  const outcome = await page.evaluate((url) => {
    return new Promise<string>((done) => {
      const ws = new WebSocket(url);
      ws.onopen = () => done("connected");
      ws.onmessage = () => done("received data");
      ws.onclose = () => done("denied");
      setTimeout(() => done("no reply"), 10000);
    });
  }, room);
  expect(outcome).toBe("denied");
  await page.close();
}

test("服务重启后独立恢复协作草稿和原稿，撤权与移除继续生效", async ({
  browser,
}) => {
  test.slow();
  const service = await isolatedServer();
  const { baseURL } = service;
  let owner = await browser.newContext({ baseURL });
  const guest = await browser.newContext({ baseURL });
  try {
    await service.start();
    await account(owner);
    const email = await account(guest);
    const { id: space } = await call(owner, "/v1/spaces", {
      name: "重启核验",
      slug: "restart-" + randomUUID(),
    });
    const root = "/v1/spaces/" + space;
    await call(owner, root + "/invitations", {
      email,
      role: "editor",
    });
    const { invitations } = await call(guest, "/v1/me/spaces");
    await call(guest, "/v1/invitations/accept", {
      invitation_id: invitations[0].id,
    });
    const original = "雨量 12 毫米，设备正常。";
    const draft = "雨量 12 毫米。";
    const doc = new Y.Doc();
    const block = new Y.Map();
    block.set("id", randomUUID());
    block.set("type", "段落");
    block.set("text", new Y.Text(original));
    doc.getArray("blocks").push([block]);
    const { id } = await call(owner, root + "/library", {
      item: { title: "交班单", kind: "doc" },
      initial: Buffer.from(Y.encodeStateAsUpdate(doc)).toString("base64"),
    });
    doc.destroy();
    const status = root + "/library/" + id + "/status";
    const path = "/#/library/" + id + "?scope=" + space;
    const raw = "/v1/retrieval/sources/" + id + "?space_id=" + space;
    const initial = await call(owner, status);
    const download = await call(
      owner,
      "/v1/retrieval/files/" + id + "?space_id=" + space,
    );
    const link = download.download_url ?? download.downloadUrl;
    expect(link).toMatch(/^\/downloads\?/);
    const room =
      baseURL.replace("http:", "ws:") +
      (initial.server_path ?? initial.serverPath) +
      "/" +
      initial.room;
    const editor = await openHandover(guest, path);
    const text = editor.getByLabel("正文 1", { exact: true });
    await expect(text).toHaveValue(original);
    await expect(text).toBeEditable();
    await text.fill(draft);
    await editor.getByRole("button", { name: "评论 0" }).click();
    await editor.getByPlaceholder("添加评论").fill("尚未复检。");
    await editor.getByRole("button", { name: "发送" }).click();
    await expect(editor.locator(".edit-toolbar [role=status]")).toContainText(
      "草稿已保存 · 待完整保存",
    );
    const pending = await call(owner, status);
    expect(pending.version).toBe(initial.version);
    expect(BigInt(pending.sequence)).toBeGreaterThan(BigInt(initial.sequence));
    expect(pending.dirty).toBe(true);
    service.rejectAnotherWriter();
    expect(await call(owner, status)).toEqual(pending);
    await call(owner, root + "/members", { email, action: "remove" });
    await expect(text).toHaveCount(0);
    await editor.close();

    // Carry only the session. No in-memory Y.Doc, IndexedDB, or live peer
    // can repopulate the room after the server starts with the same database.
    const cookies = await owner.cookies();
    await owner.close();
    await service.start();
    owner = await browser.newContext({ baseURL });
    await owner.addCookies(cookies);
    await denied(guest, status, room);
    expect(await call(owner, status)).toEqual(pending);
    expect(await call(owner, raw)).toMatchObject({
      version: initial.version,
      content: original,
    });
    const previous = await owner.request.get(link);
    expect(previous.status()).toBe(200);
    expect(await previous.text()).toBe(original);
    const reopened = await openHandover(owner, path);
    await expect(reopened.getByLabel("正文 1", { exact: true })).toHaveValue(
      draft,
    );
    await reopened.getByRole("button", { name: "评论 1" }).click();
    await expect(
      reopened.getByText("尚未复检。", { exact: true }),
    ).toBeVisible();
    await reopened.getByRole("button", { name: "保存完整修订" }).click();
    await expect(reopened.locator(".edit-toolbar [role=status]")).toContainText(
      "已完整保存",
    );
    const saved = await call(owner, raw);
    expect(saved.content).toBe(draft);
    expect(saved.version).not.toBe(initial.version);
    expect(
      (await call(owner, raw + "&version=" + initial.version)).content,
    ).toBe(original);
    await call(owner, root + "/library", { item: { id }, remove: true });
    await expect(reopened.getByLabel("正文 1", { exact: true })).toHaveCount(0);
    await reopened.close();
    await service.start();
    await call(owner, "/v1/auth/me");
    await denied(owner, status, room);
    const old = await owner.request.get(raw + "&version=" + initial.version);
    expect([403, 404]).toContain(old.status());
    expect([403, 404]).toContain((await owner.request.get(link)).status());
  } finally {
    await Promise.allSettled([owner.close(), guest.close()]);
    await service.dispose();
  }
});

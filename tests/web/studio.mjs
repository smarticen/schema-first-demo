import assert from "node:assert/strict";
import { checkApps, headers } from "./app.mjs";
import { audit, runBrowser } from "./browser.mjs";
import { checkStudioDatabase } from "./studio-database.mjs";

// Use the public Connect protocol independently of the generated UI.
async function request(app, type, method, body, expected = 200, reason) {
  const domain = type.replace(/([a-z])([A-Z])/g, "$1_$2").toLowerCase();
  const url = `${app.origin}/rpc/${domain}.v1.${type}Service/${method}`;
  const response = await fetch(url, {
    method: "POST",
    headers: {
      ...headers, "Idempotency-Key": crypto.randomUUID(),
      ...(expected === 401 ? {} : { "X-SF-Local": "1" }),
    },
    body: JSON.stringify(body),
    signal: AbortSignal.any([app.signal, AbortSignal.timeout(5000)]),
  });
  const payload = await response.json();
  assert.equal(response.status, expected, `${method}: ${JSON.stringify(payload)}`);
  if (reason) assert.equal(response.headers.get("X-Error-Reason"), reason);
  return payload;
}

async function studio(page, app) {
  const phone = page.viewportSize().width < 500;
  const title = phone ? "东岸导视系统" : "秋季品牌手册";
  const customer = phone ? "东岸美术馆" : "北山书店";
  const member = phone ? "林晓" : "陈屿";
  const mail = phone ? "xiao@example.com" : "yu@example.com";
  const task = phone ? "展厅标识打样" : "封面提案";
  const dialog = page.getByRole("dialog");
  const button = (name) => page.getByRole("button", { name, exact: true });
  const nav = (name) => page.getByRole("navigation", { name: "资源" }).getByRole("link", { name, exact: true });
  const input = (field) => dialog.locator(`[name="${field}"]`);
  const choose = async (field, name) => {
    await page.locator(`#field-${field}`).click();
    await button(name).click();
    await page.locator(`#field-${field}`).getByText(name, { exact: true }).waitFor();
  };
  const submit = async (name = "创建") => {
    await button(name).click();
    await dialog.waitFor({ state: "hidden" });
  };
  const follow = async (name) => {
    await dialog.getByRole("navigation", { name: "关联记录" }).getByRole("link", { name, exact: true }).click();
  };
  const create = async (values) => {
    await button("新增").click();
    for (const [key, value] of Object.entries(values)) await input(key).fill(value);
    await submit();
  };
  const remove = async (title) => {
    await button(`删除“${title}”`).click();
    await page.getByRole("alertdialog").getByRole("button", { name: "删除", exact: true }).click();
    await button(title).waitFor({ state: "hidden" });
  };
  const get = (type, id) => request(app, type, "Get" + type, { id });
  const projectByTitle = async () => {
    const result = await request(app, "Project", "ListProjects", { filter: `title = "${title}"` });
    assert.equal(result.projects.length, 1);
    return result.projects[0];
  };

  // Seed an unrelated project so an unfiltered child query cannot pass.
  const other = await request(app, "Customer", "CreateCustomer", { customer: { name: `独立客户-${mail}` } });
  const unrelated = await request(app, "Project", "CreateProject", {
    project: { customerId: other.id, title: `其他项目-${mail}` },
  });
  await nav("成员").click();
  await create({ name: member, email: mail, role: "设计师" });
  await button(member).waitFor();
  await nav("客户").click();
  await create({ name: customer, contact: "王彤", email: "contact@example.com" });
  await button(customer).click();
  await follow("新增项目");
  await input("title").fill(title);
  const customerId = await input("customer_id").inputValue();
  assert.equal((await get("Customer", customerId)).name, customer);
  await choose("owner_id", member);
  await input("deadline").fill("2027-04-01T09:30");
  await audit(page, "关联项目表单");
  await submit();
  await button(title).waitFor();
  await page.reload();
  await button(title).waitFor();
  assert.equal(await button(unrelated.title).count(), 0);
  assert.equal(new URLSearchParams(page.url().split("?")[1]).get("customer_id"), customerId);
  const project = await projectByTitle();
  assert.equal(project.customerId, customerId);
  assert.equal((await get("Member", project.ownerId)).name, member);
  await audit(page, "客户的项目");

  // An association is a real, independently editable resource. Exercise
  // both directions, including an aliased member_id and a compound key.
  await button(title).click();
  await follow("新增项目成员");
  assert.equal(await input("project_id").inputValue(), project.id);
  await choose("member_id", member);
  await input("role").fill("创意负责人");
  await submit();
  await button("创意负责人").waitFor();
  const join = (projectId, memberId, status = 200, reason) => request(app, "ProjectMember",
    "CreateProjectMember", { projectMember: { role: "设计", projectId, memberId } }, status, reason);
  const colleague = await request(app, "Member", "CreateMember", {
    member: { name: "吴墨", email: "second-" + mail },
  });
  await join(project.id, project.ownerId, 409, "REFERENCE_DUPLICATE");
  const otherTeam = await join(unrelated.id, project.ownerId);
  const teammate = await join(project.id, colleague.id);
  const team = (await request(app, "ProjectMember", "ListProjectMembers", {
    filter: `project_id = "${project.id}"`,
  })).projectMembers;
  assert.deepEqual(team.map((r) => r.memberId).sort(), [project.ownerId, colleague.id].sort());
  // Cold page, two distinct members. Resolve them with one authorized
  // List instead of a Get per row, with both names displayed correctly.
  const reads = [];
  const capture = (req) => {
    if (req.url().includes("/member.v1.MemberService/")) reads.push(req);
  };
  page.on("request", capture);
  await page.reload();
  await page.getByRole("link", { name: "吴墨", exact: true }).first().waitFor();
  await page.getByRole("link", { name: member, exact: true }).first().waitFor();
  page.off("request", capture);
  assert.deepEqual(reads.map((req) => req.url().split("/").at(-1)), ["ListMembers"]);
  // Connect-Web uses binary Protobuf. Match both literal IDs in the
  // filter and assert the response via the rendered links above.
  const payload = reads[0].postDataBuffer();
  for (const part of [project.ownerId, colleague.id, " OR "]) assert.ok(payload.includes(part));
  const detach = (id) => request(app, "ProjectMember", "DeleteProjectMember", { id });
  await detach(teammate.id);
  await detach(otherTeam.id);
  await remove("创意负责人");
  await detach((await join(project.id, project.ownerId)).id);
  await request(app, "Member", "DeleteMember", { id: colleague.id });
  await nav("项目").click();
  await button(title).click();
  await follow("新增任务");
  assert.equal(await input("project_id").inputValue(), project.id);
  await input("title").fill(task);
  await choose("assignee_id", member);
  await input("hours").fill("5");
  await submit();
  await button(task).click();
  await dialog.getByRole("link", { name: member, exact: true }).waitFor();
  await audit(page, "项目任务详情");
  await button("编辑").click();
  await button("清除执行人").click();
  await dialog.getByRole("switch").click();
  await submit("保存");
  await page.reload();
  await button(task).waitFor();
  const listed = await request(app, "Task", "ListTasks", { filter: `project_id = "${project.id}"` });
  assert.equal(listed.tasks.length, 1);
  const record = listed.tasks[0];
  assert.equal(record.assigneeId ?? "", "");
  assert.equal(record.done, true);
  assert.equal(record.hours, 5);
  assert.equal(record.projectId, project.id);
  assert.equal(record.title, task);

  // Invalid writes must leave every field and relation unchanged.
  const missing = await request(app, "Task", "UpdateTask", {
    task: { id: record.id, projectId: crypto.randomUUID(), title: "不应保存" },
    updateMask: "projectId,title",
  }, 400, "REFERENCE_MISSING");
  assert.equal(missing.code, "invalid_argument");
  assert.deepEqual(await get("Task", record.id), record);
  for (const [type, id] of [["Project", project.id], ["Member", project.ownerId], ["Customer", customerId]]) {
    const blocked = await request(app, type, "Delete" + type, { id }, 409, "REFERENCE_IN_USE");
    assert.equal(blocked.code, "aborted");
  }

  await remove(task);
  await nav("项目").click();
  await button(`编辑“${title}”`).click();
  await choose("customer_id", other.name);
  await submit("保存");
  await button(title).waitFor();
  const moved = await projectByTitle();
  assert.equal(moved.customerId, other.id);
  assert.equal(moved.ownerId, project.ownerId);
  assert.equal(moved.deadline, project.deadline);
  await nav("客户").click();
  await remove(customer);
  await request(app, "Project", "CreateProject", {
    project: { title: "无效项目", customerId },
  }, 400, "REFERENCE_MISSING");
  await nav("项目").click();
  await remove(title);
  await remove(unrelated.title);
  await nav("客户").click();
  await remove(other.name);
  await nav("成员").click();
  await remove(member);
  await audit(page, "解除全部关联");
}

async function checkStudio(app) {
  for (const type of ["Customer", "Project", "Member", "ProjectMember", "Task"]) {
    await request(app, type, `List${type}s`, {}, 401);
  }
  await request(app, "Customer", "CreateCustomer", { customer: { name: "校验", email: "invalid" } }, 400);
  await request(app, "Project", "CreateProject", { project: { title: "缺少客户" } }, 400);
  await runBrowser(app, studio);
}

const starter = {
  model: new URL("../../examples/studio/", import.meta.url),
  service: "customer.v1.CustomerService", list: "ListCustomers", items: "customers",
};
if (process.env.SF_STUDIO_DB) {
  await checkStudioDatabase(process.env.SF_STUDIO_DB, starter, checkStudio, request);
} else {
  await checkApps(checkStudio, starter);
}

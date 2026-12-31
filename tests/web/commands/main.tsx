import { createRouterTransport, Code, ConnectError } from "@connectrpc/connect";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { type Calibration, MachineService } from "./gen/factory/v1/machine_pb.js";
import { commandForms, Identity } from "./gen/pages/controls.js";
import type { Principal } from "./gen/sdk.js";

const Calibrate = commandForms["/factory.v1.MachineService/Calibrate"];
const Reset = commandForms["/factory.v1.MachineService/Reset"];
const fixed = { machineId: "press", plantId: "north" };
const operator = { id: "a", permissions: ["machine:write", "machine:reset"], scopes: ["north"] };
const inputs: Calibration[] = [];
const notices: string[] = [];
let resets = 0;
let fail = false;
let delay: Promise<void> | undefined;
const transport = createRouterTransport(router => router.service(MachineService, {
  async calibrate(input) {
    inputs.push(input);
    if (fail) throw new ConnectError("offline", Code.Unavailable);
    await delay;
    return { receipt: input.machineId };
  },
  reset() { resets++; return {}; },
}));
const common = { transport, fixed, invalidate: (view: "status") => notices.push(view) };

// The negative cases must fail at compile time, even if another RPC uses the same request.
export function typeChecks() {
  // @ts-expect-error scope is never a control
  <Calibrate {...common} fields={["plantId"]} />;
  // @ts-expect-error sensitive scalar
  <Calibrate {...common} fields={["operatorEmail"]} />;
  // @ts-expect-error cannot overwrite fixed values
  <Calibrate {...common} fields={["machineId"]} />;
  // @ts-expect-error type of draft follows the selected field
  <Calibrate {...common} fields={["offset"]} draft={{ offset: "0" }} />;
  // @ts-expect-error choices only configure a selected string control
  <Calibrate {...common} fields={["offset"]} choices={{ offset: [] }} />;
  // @ts-expect-error no controls for a nested message
  <Reset transport={transport} fixed={{}} fields={["source"]} invalidate={common.invalidate} />;
  // @ts-expect-error query
  void commandForms["/factory.v1.MachineService/Status"];
}

const root = createRoot(document.getElementById("root")!);
let context: typeof fixed;
function render(user: Principal | null, key = "press", offset: number | undefined = 0, machineId = "press") {
  context = { ...fixed, machineId };
  const draft = { offset, profile: "fine", machineId: "forged", operatorEmail: "hidden" };
  flushSync(() => root.render(
    <Identity.Provider value={user}>
      <Calibrate {...common} key={key} fixed={context} draft={draft}
        fields={["offset", "profile", "enabled", "cycles"]}
        choices={{ profile: [{ value: "coarse", label: "Coarse" }] }}
        onSuccess={async result => { notices.push(result.receipt); throw new Error("notification unavailable"); }} />
    </Identity.Provider>,
  ));
}

function check(ok: boolean, message: string) {
  if (!ok) throw new Error(message + " " + document.body.innerText);
}
const tick = () => new Promise(resolve => setTimeout(resolve, 10));
async function until(test: () => boolean) {
  for (let i = 0; i < 400; i++) {
    if (test()) return;
    await tick();
  }
  throw new Error("timeout " + document.body.innerText);
}
function change(key: string, value: string) {
  const input = document.querySelector<HTMLInputElement | HTMLSelectElement>(`[name="${key}"]`)!;
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(input), "value")!.set!.call(input, value);
  input.dispatchEvent(new Event("input", { bubbles: true }));
  input.dispatchEvent(new Event("change", { bubbles: true }));
}
function submit() {
  const form = document.querySelector("form")!;
  form.requestSubmit();
  form.requestSubmit();
}
async function idle() {
  await tick();
  await until(() => !document.querySelector('[aria-busy="true"]'));
}
const error = () => document.querySelector('[role="alert"]')?.textContent ?? "";

async function run() {
  render(null);
  check(!document.querySelector("form"), "anonymous access");
  render({ ...operator, scopes: ["south"] });
  check(!document.querySelector("form"), "cross-plant access");

  render(operator, "conflict");
  Object.assign(context, { offset: 12 });
  submit();
  await idle();
  check(error().includes("fixed command field") && !inputs.length, "fixed override");
  render(operator, "missing", undefined, "");
  submit();
  await idle();
  check(error().includes("machine_id") && !inputs.length, "missing fixed argument");
  render(operator, "invalid", 26);
  submit();
  await idle();
  check(!!error() && !inputs.length && !notices.length, "validation");

  render(operator);
  change("offset", "");
  submit();
  await idle();
  check(error().includes("offset") && !inputs.length, "absent required optional");
  change("offset", "0");
  change("enabled", "false");
  change("cycles", "9007199254740993");
  change("profile", "coarse");
  submit();
  await idle();
  const [first] = inputs;
  check(inputs.length === 1 && first?.plantId === "north" && first.machineId === "press" && !first.operatorEmail,
    "fixed and hidden fields");
  check(first?.offset === 0 && first.enabled === false && first.cycles === 9007199254740993n && first.profile === "coarse",
    "typed values and presence");
  check(!error() && notices.join() === "status,press", "post-commit callbacks");

  fail = true;
  submit();
  await idle();
  check(inputs.length === 2 && !!error() && notices.length === 2, "RPC failure retried or invalidated");
  fail = false;
  change("offset", "4");
  submit();
  render(null);
  await idle();
  check(inputs.length === 2, "sent after sign-out during validation");

  render(operator);
  let release!: () => void;
  delay = new Promise(resolve => { release = resolve; });
  submit();
  await until(() => inputs.length === 3);
  check(inputs[2]?.offset === 0 && inputs[2]?.enabled === undefined, "stale draft");
  render({ ...operator, id: "b" });
  release();
  await tick();
  check(notices.length === 2, "old completion reached a new session");

  flushSync(() => root.render(<Reset transport={transport} principal={operator} fields={[]}
    fixed={{ source: { ...fixed, offset: 0, profile: "fine" } }} invalidate={common.invalidate} />));
  submit();
  await idle();
  check(resets === 1 && notices.length === 2, "confirmation-only command");
}

run().then(() => { document.title = "PASS"; }, error => { document.title = String(error); console.error(error); });

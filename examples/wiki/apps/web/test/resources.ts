// Invoked by task check:bindings. Use the current Buf input, independent of
// either generated SDK. A skipped Go test must never serve as binding evidence.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createInterface } from "node:readline";
import { fromBinary } from "@bufbuild/protobuf";
import {
  FileDescriptorSetSchema,
  type MethodDescriptorProto,
} from "@bufbuild/protobuf/wkt";
import { hostedServices, operationOf, policies } from "@client/sdk";

const passed = new Set<string>();
for await (const line of createInterface({ input: process.stdin })) {
  const event = JSON.parse(line);
  assert.notEqual(
    event.Action,
    "skip",
    "Skipped Go test " + (event.Test ?? event.Package),
  );
  if (event.Action === "pass" && event.Test) {
    passed.add(event.Package.split("/").at(-1) + "." + event.Test);
  }
  if (
    event.Output &&
    !event.Output.startsWith("=== RUN") &&
    !event.Output.includes("--- PASS")
  ) {
    process.stderr.write(event.Output);
  }
}

const descriptor = fromBinary(
  FileDescriptorSetSchema,
  execFileSync(
    "buf",
    [
      "build",
      "contracts/api",
      "--exclude-imports",
      "--as-file-descriptor-set",
      "-o",
      "-",
    ],
    { cwd: "../.." },
  ),
);
function signature(path: string, method: MethodDescriptorProto) {
  const { inputType, outputType, clientStreaming, serverStreaming } = method;
  return { path, inputType, outputType, clientStreaming, serverStreaming };
}
const declared = descriptor.file.flatMap((file) =>
  file.service.flatMap((service) =>
    service.method.map((method) =>
      signature(
        "/" + file.package + "." + service.name + "/" + method.name,
        method,
      ),
    ),
  ),
);
const client = hostedServices.flatMap((service) =>
  service.methods.map((method) => signature(operationOf(method), method.proto)),
);
const byPath = (a: { path: string }, b: { path: string }) =>
  a.path.localeCompare(b.path);
assert.ok(declared.length > 0, "No public RPCs in contracts/api");
assert.deepEqual(client.sort(byPath), declared.sort(byPath));

const required = [
  "biz.TestDeliveryPolicy",
  "domain.TestReadingListResourceGuards",
  "data.TestReadingListRecords",
  "data.TestReadingListPages",
  "integration.TestReadingListLifecycle",
  "integration.TestReadingListTransaction",
  "integration.TestReadingListProgress",
  "integration.TestReadingListConcurrentChanges",
  "integration.TestReadingListDelivery",
];
for (const { path, inputType, outputType } of declared) {
  assert.ok(
    Object.hasOwn(policies, path),
    "Missing browser policy for " + path,
  );
  required.push(
    "server.TestPublishedRPCBindings" +
      path +
      "/" +
      inputType.slice(1) +
      "/" +
      outputType.slice(1),
  );
}
assert.deepEqual(
  required.filter((name) => !passed.has(name)),
  [],
  "Missing passing Go tests",
);
console.log(
  "Verified",
  declared.length,
  "RPCs against Buf, server tests and browser policies",
);

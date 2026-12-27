import assert from "node:assert/strict";
import { test } from "node:test";
import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { createInfiniteQueryOptions } from "@connectrpc/connect-query";
import { QueryClient } from "@tanstack/react-query";
import { createBrowserClients, createClients, policies, services } from "../.build/src/gen/sdk.js";
import { TodoSchema } from "../.build/src/gen/todo/v1/todo_pb.js";
import { listTodos } from "../.build/src/gen/todo/v1/todo-TodoService_connectquery.js";

const service = "todo.v1.TodoService";

test("every public RPC has a transport client and a generated policy", () => {
  const browser = createBrowserClients({ baseUrl: "http://localhost/rpc" });
  const clients = createClients(createRouterTransport(() => {}));
  for (const [name, descriptor] of Object.entries(services)) {
    for (const method of descriptor.methods) {
      assert.ok(policies[`/${name}/${method.name}`]);
      assert.equal(typeof clients[name][method.localName], "function");
      const canFetch = ["unary", "server_streaming"].includes(method.methodKind);
      assert.equal(method.localName in browser[name], canFetch);
    }
  }
  assert.equal(typeof browser[service].watchTodos, "function");
  assert.equal(typeof clients[service].syncTodos, "function");
  assert.equal("syncTodos" in browser[service], false);
});

test("typed RPCs use Protobuf-ES for transport and binary round trips", async () => {
  const transport = createRouterTransport((router) => {
    router.service(services[service], {
      createTodo: (req) => req.todo,
    });
  });
  const title = "整理本周计划";
  const todo = await createClients(transport)[service].createTodo({ todo: { title } });
  assert.deepEqual(fromBinary(TodoSchema, toBinary(TodoSchema, todo)), create(TodoSchema, { title }));
});

test("Connect Query maps server page tokens into TanStack Query", async () => {
  const cache = new QueryClient();
  const transport = createRouterTransport((router) => {
    router.rpc(listTodos, ({ pageToken }) => ({
      todos: [{ title: pageToken ? "B" : "A" }],
      nextPageToken: pageToken ? "" : "next",
    }));
  });
  const options = createInfiniteQueryOptions(
    listTodos,
    { pageToken: "" },
    {
      transport,
      pageParamKey: "pageToken",
      getNextPageParam: (page) => page.nextPageToken || undefined,
    },
  );
  try {
    const result = await cache.fetchInfiniteQuery({ ...options, pages: 2 });
    assert.deepEqual(
      result.pages.map((p) => p.todos[0].title),
      ["A", "B"],
    );
    assert.deepEqual(result.pageParams, ["", "next"]);
  } finally {
    cache.clear();
  }
});

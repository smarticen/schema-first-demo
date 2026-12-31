/** @jsxRuntime automatic */
import { createApplication, type Resource } from "./application.js";
import { idempotency, mayAccess } from "../sdk.js";
import * as rpc0 from "../todo/v1/todo-TodoService_connectquery.js";
import { TodoPage as Page0 } from "./Todo.js";

export { pageLink, useAppNavigation, useAppRoute, type NavigationEntry } from "./application.js";
export type { PageRoute } from "./controls.js";

export type ResourceName = "Todo";
export const resources: readonly Resource<ResourceName>[] = [
  {
    name: "Todo", title: "任务", parent: "", scoped: false,
    methods: { list: rpc0.listTodos, detail: rpc0.getTodo, create: rpc0.createTodo, edit: rpc0.updateTodo },
    render: route => <Page0 route={route} />,
  },
];

export const { Application, mountApp } = createApplication(resources, mayAccess, [
  idempotency,
  next => request => {
    if (["localhost", "127.0.0.1", "[::1]"].includes(location.hostname)) {
      request.header.set("X-Todo-Local", "1");
    }
    return next(request);
  },
]);

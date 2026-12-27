import { timestampNow } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, type HandlerContext } from "@connectrpc/connect";
import { Piscina } from "piscina";
import { type ServiceHandlers, serviceError } from "../src/gen/sdk.js";
import { ErrorReason, ErrorReasonSchema } from "../src/gen/todo/v1/error_reason_pb.js";
import type { Todo, UpdateTodoRequest } from "../src/gen/todo/v1/todo_pb.js";
import { deadlineKey } from "./policy.js";
import { page } from "./query.js";
import type { Action, Job } from "./store.js";

function fault(reason: ErrorReason): never {
  const descriptor = ErrorReasonSchema.value[reason];
  if (!descriptor) throw new ConnectError("unknown error reason", Code.Internal);
  throw serviceError(ErrorReasonSchema.typeName, descriptor.name, "unknown error reason", Code.Internal);
}

function insert(todo?: Todo): Action {
  if (!todo) return fault(ErrorReason.TODO_INVALID_ARGUMENT);
  const { title, content, completed } = todo;
  return { kind: "create", fields: { title: title.trim(), content, completed } };
}

function patch({ todo, updateMask }: Pick<UpdateTodoRequest, "todo" | "updateMask">): Action {
  if (!todo || !updateMask?.paths.length) return fault(ErrorReason.TODO_INVALID_ARGUMENT);
  const action: Action = { kind: "update", id: todo.id, fields: {} };
  for (const field of updateMask.paths) {
    switch (field) {
      case "title":
        action.fields.title = todo.title.trim();
        break;
      case "content":
        action.fields.content = todo.content;
        break;
      case "completed":
        action.fields.completed = todo.completed;
        break;
      default:
        return fault(ErrorReason.TODO_INVALID_ARGUMENT);
    }
  }
  return action;
}

export async function openTodoService(database: string) {
  const maxQueue = 256;
  const pool = new Piscina<Job, Todo[] | null>({
    filename: new URL("./store.js", import.meta.url).href,
    minThreads: 1,
    maxThreads: 1,
    maxQueue,
    workerData: { database },
  });
  try {
    await pool.run({ action: { kind: "open" } });
  } catch (error) {
    await pool.destroy();
    throw error;
  }

  async function run(ctx: HandlerContext, action: Action) {
    if (ctx.signal.aborted) throw new ConnectError("canceled", Code.Canceled);
    if (pool.queueSize >= maxQueue) throw new ConnectError("database busy", Code.ResourceExhausted);
    const rows = await pool.run({ action, deadline: ctx.values.get(deadlineKey) });
    if (!rows) throw new ConnectError("deadline exceeded", Code.DeadlineExceeded);
    return rows;
  }

  async function one(ctx: HandlerContext, action: Action) {
    return (await run(ctx, action))[0] ?? fault(ErrorReason.TODO_NOT_FOUND);
  }

  const service: ServiceHandlers["todo.v1.TodoService"] = {
    createTodo: (req, ctx) => one(ctx, insert(req.todo)),
    getTodo: (req, ctx) => one(ctx, { kind: "get", id: req.id }),
    updateTodo: (req, ctx) => one(ctx, patch(req)),
    async deleteTodo(req, ctx) {
      await one(ctx, { kind: "delete", id: req.id });
      return {};
    },
    async listTodos(req, ctx) {
      const { query, size, next } = page(req);
      const rows = await run(ctx, { kind: "list", query });
      return { todos: rows.slice(0, size), nextPageToken: rows.length > size ? next : "" };
    },
    async *watchTodos(req, ctx) {
      const { query, size } = page(req);
      const rows = await run(ctx, { kind: "list", query });
      for (const todo of rows.slice(0, size)) {
        yield { action: "snapshot", todo, eventTime: timestampNow() };
      }
    },
    async *syncTodos(requests, ctx) {
      for await (const req of requests) {
        const action = req.action.toLowerCase();
        let command: Action;
        switch (action) {
          case "create":
            command = insert(req.todo);
            break;
          case "update":
            command = patch(req);
            break;
          case "delete":
            command = { kind: "delete", id: req.id || req.todo?.id || "" };
            break;
          default:
            return fault(ErrorReason.TODO_INVALID_ARGUMENT);
        }
        const todo = await one(ctx, command);
        yield {
          action: `${action}d`,
          todo: action === "delete" ? { id: todo.id, status: todo.status } : todo,
          eventTime: timestampNow(),
        };
      }
    },
  };

  async function close() {
    try {
      await pool.run({ action: { kind: "close" } });
    } finally {
      await pool.close();
    }
  }
  return { service, close };
}

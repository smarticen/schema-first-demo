import { TodoService } from "../src/gen/todo/v1/todo_pb.js";

export const config = {
  database: process.env.SF_TODO_DB ?? "../data/todo.db",
  credentialService: TodoService.typeName,
  token: process.env.SF_TODO_TOKEN,
  local: process.env.SF_DEV_LOCAL === "1",
  permissions: ["todo:read", "todo:write"],
};

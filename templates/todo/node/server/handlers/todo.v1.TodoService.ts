import { openTodoService } from "../todo.js";

export async function open(options: { database: string }) {
  return openTodoService(options.database);
}

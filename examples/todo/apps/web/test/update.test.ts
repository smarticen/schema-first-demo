import assert from "node:assert/strict";
import test from "node:test";
import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import { ValidationError } from "@bufbuild/protovalidate";
import { updateTodoInput } from "@client/pages/Todo";
import { validate } from "@client/pages/controls";
import { updateTodo } from "@client/todo/v1/todo-TodoService_connectquery";
import { TodoSchema } from "@client/todo/v1/todo_pb";

const original = create(TodoSchema, {
  id: "0190815e-54ae-7ca6-a02e-d2f138da8c95",
  title: "Review",
  content: "notes",
  completed: true,
});

test("clearing a note and reopening a task survive the protobuf round trip", async () => {
  const patch = { content: "", completed: false, id: "other", status: 2 };
  const input = updateTodoInput(original, patch);
  const schema = updateTodo.input;
  const request = fromBinary(schema, toBinary(schema, input));
  await validate(schema, request);
  assert.deepEqual(request.updateMask?.paths, ["content", "completed"]);
  assert.equal(request.todo?.id, original.id);
  assert.equal(request.todo?.title, "");
  assert.equal(request.todo?.content, "");
  assert.equal(request.todo?.completed, false);
  assert.equal(request.todo?.status, 0);
  assert.equal(original.completed, true);
  assert.equal(original.content, "notes");
});

test("an empty patch and a masked blank title fail the service contract", async () => {
  for (const [patch, ruleId] of [
    [{}, "todo.update.identity"],
    [{ title: "   " }, "todo.update.title"],
  ] as const) {
    await assert.rejects(
      validate(updateTodo.input, updateTodoInput(original, patch)),
      (error: unknown) => error instanceof ValidationError && error.violations.some(v => v.ruleId === ruleId),
    );
  }
});

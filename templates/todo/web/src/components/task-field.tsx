import { getOption } from "@bufbuild/protobuf";
import { type SyntheticEvent, useState } from "react";
import { cn } from "@/lib/utils.js";
import { field } from "../gen/buf/validate/validate_pb.js";
import { TodoSchema } from "../gen/todo/v1/todo_pb.js";

type Props = { id: string; name: "title" | "content"; label: string; initial?: string; compact?: boolean };
type FieldEvent = SyntheticEvent<HTMLInputElement | HTMLTextAreaElement>;

export function TaskField({ id, name, label, initial, compact }: Props) {
  const [error, setError] = useState("");
  const rules = getOption(TodoSchema.field[name], field).type;
  const max = rules.case === "string" ? Number(rules.value.maxLen) : Infinity;

  function validate(event: FieldEvent) {
    const input = event.currentTarget;
    // Protovalidate counts Unicode code points. HTML maxlength counts UTF-16 units.
    input.setCustomValidity(Array.from(input.value).length > max ? `最多可输入 ${max} 个字符。` : "");
    return input.validity.valid
      ? ""
      : input.validity.customError
        ? input.validationMessage
        : "请输入任务标题。";
  }

  const props = {
    id,
    name,
    defaultValue: initial,
    "aria-invalid": Boolean(error),
    "aria-describedby": error ? `${id}-error` : undefined,
    onInput(event: FieldEvent) {
      const message = validate(event);
      if (error) setError(message);
    },
    onBlur(event: FieldEvent) {
      if (event.currentTarget.matches(":user-invalid")) setError(validate(event));
    },
    onInvalid(event: FieldEvent) {
      event.preventDefault();
      setError(validate(event));
      const target = event.currentTarget;
      if (target.form?.querySelector(":invalid") === target) target.focus();
    },
  };

  return (
    <div className="relative min-w-0">
      <label
        htmlFor={id}
        className={cn(
          "mb-1.5 block font-medium",
          compact && "absolute -top-2.5 start-3 bg-card px-1.5 text-sm text-muted-foreground",
        )}
      >
        {label}
      </label>
      {name === "content" ? (
        <textarea {...props} rows={4} className="task-input block resize-y" />
      ) : (
        <input
          {...props}
          type="text"
          required
          pattern={String.raw`.*\S.*`}
          enterKeyHint="done"
          className={cn("task-input", compact && "min-h-14")}
        />
      )}
      {error && (
        <p className="mt-1.5 text-sm text-destructive" id={`${id}-error`}>
          {error}
        </p>
      )}
    </div>
  );
}

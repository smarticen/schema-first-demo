import assert from "node:assert/strict";
import { test } from "node:test";
import { InvalidField, models, readForm, textFor } from "../.build/src/fields.js";

const samples = {
  string: "样例内容",
  bool: "true",
  int32: "-2147483648",
  uint32: "4294967295",
  int64: "-9223372036854775808",
  uint64: "18446744073709551615",
  float: "1.25",
  double: "-2.75",
  timestamp: "2026-01-20T00:00",
};
const id = "8ab1126c-9544-411b-9c0b-a11a8de728ff";
const other = "66a11479-a5ae-49fb-9b25-113728400e42";

for (const model of models) {
  const inputs = model.fields.filter((field) => !field.outputOnly);
  const editable = inputs.filter((field) => !field.immutable);
  function form() {
    const data = new FormData();
    for (const field of inputs) data.set(field.name, field.reference ? id : samples[field.kind]);
    return data;
  }
  const read = (data, original) => readForm(data, original, model);

  test(`${model.name} round trips without changing any field`, () => {
    const data = form();
    const { value } = read(data);
    for (const field of inputs) assert.equal(textFor(value, field, true), data.get(field.name));
    value.id = other;
    for (const field of model.fields) {
      if (field.outputOnly || field.immutable) data.set(field.name, "ignored");
    }
    const update = read(data, value);
    assert.deepEqual(update.paths, []);
    assert.equal(update.value.id, value.id);
  });

  test(`${model.name} changing a single field emits one proto mask path`, () => {
    const original = read(form()).value;
    for (const field of editable) {
      const data = form();
      const empty = ["string", "timestamp"].includes(field.kind) ? "" : "0";
      const next = field.reference && field.required ? other : empty;
      if (field.kind === "bool") data.delete(field.name);
      else data.set(field.name, next);
      const update = read(data, original);
      assert.deepEqual(update.paths, [field.name]);
      assert.equal(textFor(update.value, field, true), field.kind === "bool" ? "false" : next);
    }
  });

  for (const field of inputs) {
    const path = `${model.name}.${field.name}`;
    if (field.reference) {
      test(`${path} accepts only real identifiers or an optional blank`, () => {
        const data = form();
        data.set(field.name, "display name");
        assert.throws(() => read(data), InvalidField);
        data.delete(field.name);
        if (field.required) assert.throws(() => read(data), InvalidField);
        else assert.equal(textFor(read(data).value, field), "");
      });
    } else if (field.kind === "timestamp") {
      test(`local time (${path})`, () => {
        for (const suffix of ["00:00", "12:00", "12:34:56", "23:59:59.125"]) {
          const data = form();
          const text = `2026-07-01T${suffix}`;
          data.set(field.name, text);
          const { value } = read(data);
          assert.equal(textFor(value, field, true), text);
        }
      });
    } else if (!["string", "bool"].includes(field.kind)) {
      test(`rejects numeric overflow (${path})`, () => {
        const data = form();
        data.set(field.name, "9".repeat(320));
        assert.throws(() => read(data), InvalidField);
      });
    }
  }
}

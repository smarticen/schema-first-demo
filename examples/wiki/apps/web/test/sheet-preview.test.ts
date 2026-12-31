import assert from "node:assert/strict";
import test from "node:test";
import {
  columnLabel,
  gridRows,
  readCell,
  sheetAddress,
  sheetTarget,
} from "../src/data/sheetPreview";

test("a workbook never defaults to a mix of equally named coordinates", () => {
  const marks = [
    { anchor: "p1", locator: "sheet=A+%26+B&range=A1:B1&merge=A1:A2" },
    { anchor: "p2", locator: "sheet=%E5%88%86%E5%BA%97&range=A1:B1" },
  ];
  assert.equal(sheetTarget(marks, "").anchor, "sheet=A+%26+B");
  assert.deepEqual(sheetTarget(marks, "p1").merges, ["A1:A2"]);
  assert.equal(sheetTarget(marks, "p2").sheet, "分店");
  assert.equal(sheetTarget(marks, "sheet=A+%26+B&cell=B2").field, "B2");
  assert.equal(sheetAddress("A & B", "a9:b10"), "sheet=A+%26+B&range=A9%3AB10");
  assert.equal(sheetAddress("", "3"), "row=3");
  assert.equal(sheetAddress("", "B2"), "cell=B2");
  for (const v of [
    "B3:A4",
    "XFE1",
    "A0",
    "A2:B5:D8",
    "B0",
    "A1:",
    "A1100000",
    "A1&sheet=X",
  ])
    assert.equal(sheetAddress("", v), undefined);
});

test("the preview shows the native value and does not renumber sparse rows", () => {
  const data = gridRows(["C12==A12+B12\tD12=1=2", "D22=\tZ22=即刻"], 0, 0);
  assert.deepEqual(data.cols, [3, 4, 26]);
  assert.equal(data.rows[0]?.get(3)?.value, "=A12+B12");
  assert.equal(data.rows[0]?.get(4)?.value, "1=2");
  assert.equal(data.rows[1]?.get(4)?.address, "D22");
  assert.equal(data.rows[1]?.get(3), undefined);
  assert.equal(readCell("D22=")?.value, "");
  assert.equal(columnLabel(16384), "XFD");
  const lines = Array.from({ length: 70 }, (_, i) =>
    Array.from(
      { length: 30 },
      (_, j) => columnLabel(j + 1) + (i + 1) + "=X",
    ).join("\t"),
  );
  const page = gridRows(lines, 50, 24);
  assert.deepEqual(page.cols, [25, 26, 27, 28, 29, 30]);
  assert.equal(page.rows.length, 20);
  assert.equal(page.rowNumbers[0], 51);
  assert.equal(page.rows[0]?.size, 6);
  assert.equal(page.rows[0]?.get(1), undefined);
  const wide = Array.from(
    { length: 16384 },
    (_, i) => columnLabel(i + 1) + "1=v",
  ).join("\t");
  const final = gridRows([wide, "A2=next"], 0, 16368);
  assert.equal(final.rows[0]?.size, 16);
  assert.equal(final.rows[0]?.get(16384)?.address, "XFD1");
  assert.equal(final.rows[1]?.size, 0);
  assert.equal(final.rowNumbers[1], 2);
});

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { visible, visibleLine } from "../src/visible.ts";

const cases = JSON.parse(readFileSync(new URL("../../internal/visible/testdata/cases.json", import.meta.url), "utf8"));

test("characters that hide or reorder text are marked", () => {
  for (const { text, want } of cases.marked) assert.equal(visible(text), want);
});

test("ordinary text is unchanged", () => {
  for (const text of cases.unchanged) assert.equal(visible(text), text);
});

test("a slice is marked as it is within the whole text", () => {
  for (const { before, text, after, want } of cases.slices) {
    assert.equal(visible(before + text + after, before.length, before.length + text.length), want);
  }
});

test("a line's final carriage return is unmarked, and any other is marked", () => {
  for (const { text, want } of cases.lines) assert.equal(visibleLine(text), want);
});

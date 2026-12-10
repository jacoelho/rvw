import assert from "node:assert/strict";
import { test } from "node:test";

import { arrange, grouping } from "../src/arrangement.ts";

/** Facts for files at paths; the sets name file indexes. */
function facts(paths, { vendored = {}, generated = [], whitespace = [], hide = false, commented = [], reviewed = [] } = {}) {
  return {
    files: paths.map((path, i) => ({ path, oldPath: path, vendoredDir: vendored[i] })),
    generated: new Set(generated),
    whitespace: new Set(whitespace),
    hideWhitespace: hide,
    commentedAtStart: new Set(commented),
    reviewedUnchanged: (i) => reviewed.includes(i),
  };
}

const step = (title, files, note = "") => ({ title, note, files });

test("tree order lists directories before a directory's own files, generated files last", () => {
  const f = facts(["z.go", "a/b.go", "a/c.go", "a/gen.go"], { generated: [3] });
  assert.deepEqual(arrange(f, [], "").order, [1, 2, 3, 0]);
});

test("steps come first in the agent's order, then the tree of the rest", () => {
  const f = facts(["a.go", "b.go", "c.go", "d/e.go"]);
  const a = arrange(f, [step("Callers", [2, 0]), step("Type", [3])], "");
  assert.deepEqual(a.steps, [
    { step: 0, files: [2, 0] },
    { step: 1, files: [3] },
  ]);
  assert.deepEqual(a.order, [2, 0, 3, 1]);
});

test("rvw's grouping wins over a step, and a step left with no file is not shown", () => {
  const f = facts(["v/x.go", "gen.go", "rev.go", "ws.go", "plain.go"], {
    vendored: { 0: "v" },
    generated: [1],
    reviewed: [2],
    whitespace: [3],
    hide: true,
  });
  const a = arrange(f, [step("Grouped", [0, 1, 2, 3]), step("Plain", [4])], "");
  assert.deepEqual(a.steps, [{ step: 1, files: [4] }]);
  assert.deepEqual(
    a.rounds.map((r) => r.label),
    ["Reviewed, unchanged", "Whitespace only"],
  );
  assert.deepEqual(a.order, [4, 0, 1, 2, 3]);
});

test("a file commented at load stays out of round groups and so may stay in its step", () => {
  const f = facts(["rev.go", "gen.go"], { reviewed: [0, 1], generated: [1], commented: [0, 1] });
  assert.equal(grouping(f, 0), "plain");
  assert.equal(grouping(f, 1), "generated");
  assert.deepEqual(arrange(f, [step("S", [0, 1])], "").steps, [{ step: 0, files: [0] }]);
});

test("a filter narrows each step and hides a step with no match", () => {
  const f = facts(["api/a.go", "api/b.go", "web/c.ts"]);
  const a = arrange(f, [step("Web", [2]), step("API", [1, 0])], "api");
  assert.deepEqual(a.steps, [{ step: 1, files: [1, 0] }]);
  assert.deepEqual(a.order, [1, 0]);
});

test("every file is in exactly one place in the order", () => {
  const f = facts(["a.go", "b/c.go", "b/d.go", "gen.go", "rev.go"], { generated: [3], reviewed: [4] });
  const { order } = arrange(f, [step("S", [2, 3, 4])], "");
  assert.deepEqual([...order].sort(), [0, 1, 2, 3, 4]);
});

import assert from "node:assert/strict";
import { test } from "node:test";
import { Api, BadReply, Superseded } from "../src/api.ts";

const files = [{ oldPath: "before.go", newPath: "after.go" }];
const symbol = {
  kind: "derived", package: "example.com/p", index: 7, name: "Read", status: "modified", verdict: "breaking",
  matches: 1, messages: ["Read: changed parameter 2"],
  old: { path: "before.go", file: 0, start: 7, end: 7, changed: [true] },
  new: { path: "after.go", file: 0, start: 8, end: 8, changed: [true] },
};
const page = {
  state: "partial", scope: "go1.27.4 darwin/arm64", compared: 2, unchecked: 1, excluded: 1,
  symbols: 8, breaking_symbols: 2, diagnostics: 1, breaking: 3, all: 9, agent: 1,
  filter: "breaking", offset: 1, total: 3, next: 2, rows: [symbol],
};
const query = { filter: "breaking", offset: 1, limit: 1 };

function client(t, reply) {
  t.mock.method(globalThis, "fetch", async () => Response.json(reply));
  return (q = query) => new Api("test").derived(q, files, 1, new AbortController().signal);
}

test("a filtered page keeps original symbol indices and physical ranges independent of cause", async (t) => {
  const old = { path: "unchanged.go", start: 1, end: 1 };
  const result = await client(t, { ...page, rows: [{ ...symbol, old, old_cause: symbol.old }] })();
  assert.equal(result.rows[0].index, 7);
  assert.equal(result.rows[0].old.file, null);
  assert.equal(result.rows[0].oldCause.file, 0);
  assert.equal(result.rows[0].new.start, 8);
  assert.equal(result.next, 2);
});

test("a breaking package diagnostic has neither a location nor a status", async (t) => {
  const row = { kind: "diagnostic", index: 0, package: "example.com/p", verdict: "breaking", messages: ["not located"] };
  const result = await client(t, { ...page, offset: 2, next: null, rows: [row] })({ ...query, offset: 2 });
  assert.deepEqual(result.rows, [row]);
});

test("overlap pages retain the count and comparison for one agent entry", async (t) => {
  const row = { kind: "match", index: 0, matches: 2, different: true };
  const result = await client(t, { ...page, filter: "matches", offset: 0, total: 1, next: null, rows: [row] })({
    filter: "matches", row: 7, offset: 0, limit: 10,
  });
  assert.deepEqual(result.rows, [row]);
});

for (const [name, patch] of Object.entries({
  "a nonadvancing page": { rows: [], next: 1 },
  "a missing page": { next: null },
  "a different filter": { filter: "all" },
  "a different offset": { offset: 0 },
  "an impossible complete result": { state: "complete" },
  "a renamed file on the wrong side": { rows: [{ ...symbol, old: symbol.new }] },
  "a seed-only verdict": { rows: [{ ...symbol, verdict: "additive" }] },
  "a compatible row among breaking changes": { rows: [{ ...symbol, verdict: "compatible" }] },
  "a modified symbol without ranges": { rows: [{ ...symbol, old: undefined, new: undefined }] },
  "an invalid symbol index": { rows: [{ ...symbol, index: 8 }] },
  "an unexpected row kind": { rows: [{ kind: "agent", index: 0, matches: 0 }] },
})) {
  test(`interface pages reject ${name}`, async (t) => {
    await assert.rejects(client(t, { ...page, ...patch })(), BadReply);
  });
}

test("a superseded generation cannot supply a report or quotes", async (t) => {
  t.mock.method(globalThis, "fetch", async () => new Response("", { status: 409, headers: { "Rvw-Generation": "2" } }));
  const api = new Api("test");
  const signal = new AbortController().signal;
  await assert.rejects(api.derived(query, files, 1, signal), Superseded);
  await assert.rejects(api.derivedQuotes([7], signal), Superseded);
});

test("a quote batch cannot silently lose a row", async (t) => {
  t.mock.method(globalThis, "fetch", async () => Response.json([{}]));
  await assert.rejects(new Api("test").derivedQuotes([7, 3], new AbortController().signal), BadReply);
});

test("unchecked results distinguish directories, packages and omitted work", async (t) => {
  const rows = ["directory", "package", "summary"].map((scope, index) => ({
    kind: "unchecked", scope, subject: ["p", "example.com/p", "…"][index], reason: "limit reached", index,
  }));
  const read = client(t, { ...page, filter: "unchecked", offset: 0, next: null, unchecked: 3, total: 3, rows });
  const q = { filter: "unchecked", offset: 0, limit: 10 };
  assert.deepEqual((await read(q)).rows, rows);
  rows[0].reason = "";
  await assert.rejects(read(q), BadReply);
  rows[0].reason = "missing dependency";
  rows[0].subject = "";
  await assert.rejects(read(q), BadReply);
});

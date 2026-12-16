import assert from "node:assert/strict";
import { test } from "node:test";
import { Api, BadReply } from "../src/api.ts";

const side = { present: true, lines: 12, size: 100 };
const site = { header: [1, 2], body: [2, 12], first: 8 };
const symbol = { name: "Reader.Read", header: false, doc: false, body: true, old: site, new: site };
const reply = {
  kind: "text", scope: "all", old: side, new: side, hunks: [], large: false, highlighted: true,
  symbols: { entries: [symbol], omitted: 0 },
};

function read(t, diff) {
  t.mock.method(globalThis, "fetch", async () => Response.json(diff));
  return new Api("test").file(0, { since: false, ws: false });
}

test("a single-sided symbol carries only its real location", async (t) => {
  const symbol = { name: "A", old: site, header: false, body: false, doc: false };
  const { symbols } = await read(t, { ...reply, symbols: { entries: [symbol], omitted: 3 } });
  assert.equal(symbols.entries[0].new, undefined);
  assert.equal(symbols.entries[0].old.first, 8);
  assert.equal(symbols.omitted, 3);
});

for (const [rule, patch] of Object.entries({
  "no symbols in Since": { scope: "since" },
  "no symbols in large files": { large: true },
  "no jumps to an absent side": { old: { present: false, size: 0, lines: 0 } },
  "no jumps outside a file": { new: { ...side, lines: 8 } },
  "no changed body jump past its end": { symbols: { entries: [{ ...symbol, old: { ...site, first: 13 } }], omitted: 0 } },
  "no partial parse results": { symbols: { ...reply.symbols, unavailable: "bad syntax" } },
  "no more than 500 per file": { symbols: { entries: Array(501).fill(symbol), omitted: 0 } },
})) {
  test(rule, async (t) => {
    await assert.rejects(read(t, { ...reply, ...patch }), BadReply);
  });
}

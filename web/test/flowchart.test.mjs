import assert from "node:assert/strict";
import { test } from "node:test";

import { register, render } from "pele/core";
import flowchart from "pele/diagrams/flowchart";

import { edgeEnds, flowchartText, MAX_FLOWCHART_CHARS, nodeIndex } from "../src/flowchart.ts";

register(flowchart);

const node = (label, { files = [], note = "", id = "x" } = {}) => ({ id, label, note, files });
const edge = (from, to, label = "") => ({ from, to, label });
const draw = (d) => render(flowchartText(d), { links: false, images: false, responsive: false, limit: MAX_FLOWCHART_CHARS }).svg;

test("seed text is drawn as text, never as flowchart syntax or markup", () => {
  const hostile = [
    '<img src=x onerror=alert(1)>',
    'a"] --> b["x',
    "click n0 href \"javascript:alert(1)\"",
    "end",
    "%%{init: {}}%%",
    "|pipe| #35; &amp; 😀",
  ];
  const d = {
    title: "t",
    note: "",
    nodes: hostile.map((label) => node(label)),
    edges: [edge(0, 1, hostile[0]), edge(1, 2, hostile[1])],
  };
  const svg = draw(d);
  assert.doesNotMatch(svg, /<(img|a|script|foreignObject)[\s>]/);
  assert.equal((svg.match(/class="pele-node /g) ?? []).length, hostile.length);
  assert.equal((svg.match(/class="pele-edge"/g) ?? []).length, 2);
  assert.match(svg, /&lt;img src=x onerror=alert\(1\)&gt;/);
  assert.match(svg, /\|pipe\| #35; &amp;amp; 😀/);
});

test("each node is drawn under the id that names its index, with its file count", () => {
  const d = { title: "t", note: "", nodes: [node("A", { files: [3] }), node("B", { files: [1, 2] }), node("C")], edges: [edge(0, 1)] };
  const svg = draw(d);
  const ids = [...svg.matchAll(/class="pele-node[^"]*" data-id="([^"]+)"/g)].map((m) => nodeIndex(m[1]));
  assert.deepEqual(ids.sort(), [0, 1, 2]);
  assert.match(svg, /1 file</);
  assert.match(svg, /2 files</);
  assert.equal(nodeIndex("L_n0_n1_0"), undefined);
  assert.equal(nodeIndex(undefined), undefined);
});

test("a cycle's closing edge is drawn", () => {
  const d = { title: "t", note: "", nodes: [node("A"), node("B"), node("C")], edges: [edge(0, 1), edge(1, 2), edge(2, 0, "back")] };
  const svg = draw(d);
  assert.equal((svg.match(/class="pele-edge"/g) ?? []).length, 3);
  assert.match(svg, />back</);
});

for (const [kind, label] of [["4-byte characters", "😀".repeat(25)], ["hidden 2-byte characters", "\xad".repeat(50)]]) test(`the largest diagram the seed allows, of ${kind}, fits pele's limits and draws`, () => {
  const nodes = Array.from({ length: 60 }, () => node(label));
  const edges = [];
  for (let from = 0; from < 60 && edges.length < 150; from++) {
    for (let to = 0; to < 60 && edges.length < 150; to++) if (from !== to) edges.push(edge(from, to, label));
  }
  const d = { title: "t", note: "", nodes, edges };
  assert.ok(flowchartText(d).length <= MAX_FLOWCHART_CHARS);
  const started = performance.now();
  const svg = draw(d);
  assert.equal((svg.match(/class="pele-edge"/g) ?? []).length, 150);
  assert.ok(performance.now() - started < 5000);
});

test("each drawn edge's id names the two nodes it joins", () => {
  const d = { title: "t", note: "", nodes: [node("A"), node("B"), node("C")], edges: [edge(0, 2), edge(2, 1, "x"), edge(1, 0)] };
  const svg = draw(d);
  const ends = [...svg.matchAll(/class="pele-edge" data-id="([^"]+)"/g)].map((m) => edgeEnds(m[1]));
  assert.deepEqual(ends.map(String).sort(), ["0,2", "1,0", "2,1"]);
  assert.equal(edgeEnds("n0"), undefined);
  assert.equal(edgeEnds(undefined), undefined);
});

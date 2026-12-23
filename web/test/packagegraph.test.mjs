import assert from "node:assert/strict";
import { test } from "node:test";

import { centreOn, drawnPackages, findPackages, fitAll, layout, MAX_DRAWN, neighbours, zoomAt } from "../src/packagegraph.ts";

const pkg = (path, change = null) => ({ path, dir: path, change, files: [] });
const graph = (packages, imports, start = []) => ({ state: "complete", error: "", packages, imports, start });
const imp = (from, to, change = null) => ({ from, to, change });
const name = (p) => p.path;
const width = (text) => text.length * 7;
const range = (n) => Array.from({ length: n }, (_, i) => i);

function draw(g, drawn = range(g.packages.length)) {
  return layout(g, neighbours(g), drawn, name, width);
}

function overlaps(d) {
  return d.boxes.flatMap((a, i) => d.boxes.slice(i + 1).filter((b) => a.x < b.x + b.width && b.x < a.x + a.width && Math.abs(a.y - b.y) < 26).map((b) => [a.text, b.text]));
}

test("an importer is left of what it imports, also across columns", () => {
  const d = draw(graph(["a", "b", "c", "d"].map((p) => pkg(p)), [imp(0, 1), imp(1, 2), imp(0, 2), imp(3, 2)]));
  const x = Object.fromEntries(d.boxes.map((b) => [b.text, b.x]));
  assert.ok(x.a < x.b && x.b < x.c && x.d < x.c, JSON.stringify(x));
  assert.deepEqual(overlaps(d), []);
});

test("packages that import each other are both drawn with both arrows", () => {
  const d = draw(graph([pkg("a"), pkg("b")], [imp(0, 1), imp(1, 0)]));
  assert.deepEqual(d.arrows.map((a) => [a.from, a.to]), [[0, 1], [1, 0]]);
  assert.notEqual(d.boxes[0].x, d.boxes[1].x);
});

test("150 packages with many imports or with none do not overlap", () => {
  const packages = range(MAX_DRAWN).map((i) => pkg(`dir/package${i}`));
  const many = packages.flatMap((_, i) => [imp(i, (i * 7 + 1) % MAX_DRAWN), imp(i, (i * 13 + 5) % MAX_DRAWN)]).filter((im) => im.from !== im.to);
  assert.deepEqual(overlaps(draw(graph(packages, many))), []);
  const loose = draw(graph(packages, []));
  assert.deepEqual(overlaps(loose), []);
  assert.ok(loose.width > loose.height / 4, `${loose.width} by ${loose.height}`);
});

test("a box counts its importers and imports that are not drawn", () => {
  const g = graph([pkg("a"), pkg("b"), pkg("c"), pkg("d")], [imp(0, 1), imp(2, 1), imp(1, 3), imp(3, 1)]);
  const [a, b] = draw(g, [0, 1]).boxes;
  assert.deepEqual(a.hidden, { importers: 0, imports: 0 });
  assert.deepEqual(b.hidden, { importers: 2, imports: 1 });
});

test("neighbours list changed imports, then changed packages, then the others", () => {
  const g = graph([pkg("a"), pkg("b", "changed"), pkg("c"), pkg("hub")], [imp(0, 3), imp(1, 3), imp(2, 3, "added")]);
  assert.deepEqual(neighbours(g).importers[3].map((n) => n.package), [2, 1, 0]);
});

test("added packages take the place of the last initial ones past the limit", () => {
  const start = range(MAX_DRAWN + 1);
  assert.deepEqual(drawnPackages(start, []), { drawn: range(MAX_DRAWN), rest: 1 });
  const { drawn, rest } = drawnPackages(start, [MAX_DRAWN, 900]);
  assert.deepEqual([drawn.length, drawn[0], drawn[1], rest], [MAX_DRAWN, MAX_DRAWN, 900, 2]);
  assert.deepEqual(drawnPackages([1, 2], [2, 3]), { drawn: [2, 3, 1], rest: 0 });
});

test("a search puts the package whose last elements match first", () => {
  const g = graph([pkg("m/server/http"), pkg("m/server"), pkg("m/client")], []);
  assert.deepEqual(findPackages(g, " Server "), [1, 0]);
  assert.deepEqual(findPackages(g, ""), []);
});

test("a zoom keeps the point under the pointer, and a fit shows the whole graph", () => {
  const c = zoomAt({ x: 10, y: 20, scale: 1 }, 2, 110, 70);
  assert.deepEqual([(110 - c.x) / c.scale, (70 - c.y) / c.scale], [100, 50]);
  const d = draw(graph(range(40).map((i) => pkg(`p${i}`)), range(39).map((i) => imp(i, i + 1))));
  const f = fitAll(d, 800, 600);
  assert.ok(d.x * f.scale + f.x >= 0 && (d.x + d.width) * f.scale + f.x <= 800);
});

test("the graph opens on a package without unused room beyond the graph's edges", () => {
  const d = draw(graph(range(12).map((i) => pkg(`package${i}`)), range(11).map((i) => imp(i, i + 1))));
  const [first, , , , , middle] = d.boxes;
  const at = centreOn(d, first, 1, 400, 300);
  assert.equal(d.x + at.x, 16);
  const there = centreOn(d, middle, 1, 400, 300);
  assert.equal(middle.x + middle.width / 2 + there.x, 200);
});

test("arrows end at a package's number, not under it", () => {
  const g = graph([pkg("a"), pkg("b"), pkg("c")], [imp(0, 1), imp(2, 1)]);
  const { boxes, arrows } = draw(g, [0, 1]);
  const end = Number(/^M(\S+)/.exec(arrows[0].head)[1]);
  assert.ok(end < boxes[1].x - 20, `${end}, box at ${boxes[1].x}`);
});

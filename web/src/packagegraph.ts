// The change graph (REQ-PKG-005): which packages the browser draws, and where.

import type { GoPackage, ImportChange, PackageGraph } from "./api";

export const MAX_DRAWN = 150;
/** The most packages one number on a package adds at once; past it the human chooses from a list. */
export const MAX_ADDED = 20;

/** A side of a package in the graph: what imports it, or what it imports. */
export type Flow = "importers" | "imports";

export interface Neighbour {
  /** An index in PackageGraph.packages. */
  readonly package: number;
  /** How the import that joins the two changed. */
  readonly change: ImportChange | null;
}

/** Every package's neighbours, by package index: changed imports first, then changed packages, then by path. */
export type Neighbours = Readonly<Record<Flow, readonly (readonly Neighbour[])[]>>;

export function neighbours(g: PackageGraph): Neighbours {
  const importers: Neighbour[][] = g.packages.map(() => []);
  const imports: Neighbour[][] = g.packages.map(() => []);
  for (const { from, to, change } of g.imports) {
    importers[to]!.push({ package: from, change });
    imports[from]!.push({ package: to, change });
  }
  const rank = (n: Neighbour): number => (n.change ? 0 : g.packages[n.package]!.change ? 1 : 2);
  const order = (a: Neighbour, b: Neighbour): number => rank(a) - rank(b) || a.package - b.package;
  for (const lists of [importers, imports]) for (const l of lists) l.sort(order);
  return { importers, imports };
}

/** A package's directory, which its files share; the root package has only its import path to name it. */
export function packageName(p: GoPackage): string {
  return p.dir === "." ? p.path.slice(p.path.lastIndexOf("/") + 1) : p.dir;
}

/** The packages whose import path or directory contains text, those that end with it first. */
export function findPackages(g: PackageGraph, text: string): number[] {
  const q = text.trim().toLowerCase();
  if (q === "") return [];
  const last: number[] = [];
  const rest: number[] = [];
  g.packages.forEach((p, i) => {
    const path = p.path.toLowerCase();
    if (path === q || path.endsWith(`/${q}`)) last.push(i);
    else if (path.includes(q) || p.dir.toLowerCase().includes(q)) rest.push(i);
  });
  return [...last, ...rest];
}

/**
 * The packages to draw: those the human added, then the initial ones in their order, up to
 * MAX_DRAWN. rest is how many of both are left out.
 */
export function drawnPackages(start: readonly number[], added: readonly number[]): { drawn: number[]; rest: number } {
  const all = [...new Set([...added, ...start])];
  return { drawn: all.slice(0, MAX_DRAWN), rest: Math.max(0, all.length - MAX_DRAWN) };
}

export interface Box {
  readonly package: number;
  readonly text: string;
  readonly x: number;
  readonly y: number;
  readonly width: number;
  /** How many of the package's importers and imports are not drawn. */
  readonly hidden: Readonly<Record<Flow, number>>;
}

export interface Arrow {
  readonly from: number;
  readonly to: number;
  readonly change: ImportChange | null;
  /** SVG path data. */
  readonly line: string;
  readonly head: string;
  /** Where the arrow's sign goes. */
  readonly x: number;
  readonly y: number;
}

export interface Area {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface Drawing extends Area {
  readonly boxes: readonly Box[];
  readonly arrows: readonly Arrow[];
}

export const BOX_HEIGHT = 26;
/** The width of the number beside a package that counts n packages not drawn. */
export function numberWidth(n: number): number {
  return n === 0 ? 0 : 27 + 7.3 * n.toLocaleString("en-US").length;
}
const HEAD = 8;
const ROW = 38;
/** Past this many arrows, those that cross several columns are not led around the boxes. */
const MAX_ROUTED = 150;
/** The width the packages without a drawn import fill before they start another line. */
const LOOSE_WIDTH = 900;
const LOOSE_GAP = 24;

type End = "from" | "to";

interface Link {
  readonly from: number;
  readonly to: number;
  readonly change: ImportChange | null;
  /** The import closes a cycle, so its arrow runs from right to left. */
  back: boolean;
  /** The points that lead the arrow through the columns between its ends. */
  via: number[];
}

/** Places the drawn packages in columns, importers left of what they import. */
export function layout(g: PackageGraph, near: Neighbours, drawn: readonly number[], text: (p: GoPackage) => string, width: (text: string) => number): Drawing {
  const at = new Map(drawn.map((p, i) => [p, i]));
  const links: Link[] = [];
  const hidden = drawn.map((p) => ({ importers: near.importers[p]!.filter((n) => !at.has(n.package)).length, imports: 0 }));
  drawn.forEach((p, from) => {
    for (const n of near.imports[p]!) {
      const to = at.get(n.package);
      if (to === undefined) hidden[from]!.imports++;
      else links.push({ from, to, change: n.change, back: false, via: [] });
    }
  });
  const texts = drawn.map((p) => text(g.packages[p]!));
  const widths = texts.map((t) => Math.ceil(width(t)) + 20);
  const linked = new Set(links.flatMap((l) => [l.from, l.to]));
  const joined = drawn.map((_, i) => i).filter((i) => linked.has(i));
  const x = new Float64Array(drawn.length);
  const y = new Float64Array(drawn.length);
  const points = placeColumns(joined, links, widths, hidden, x, y);

  let bottom = joined.reduce((m, i) => Math.max(m, y[i]! + BOX_HEIGHT), -Infinity);
  for (const l of links) for (const v of l.via) bottom = Math.max(bottom, points[v]!.y + ROW / 2);
  const right = Math.max(LOOSE_WIDTH, ...joined.map((i) => x[i]! + widths[i]!));
  let nextX = 0;
  let nextY = joined.length > 0 ? bottom + 2 * ROW : 0;
  drawn.forEach((_, i) => {
    if (linked.has(i)) return;
    if (nextX > 0 && nextX + widths[i]! > right) {
      nextX = 0;
      nextY += ROW;
    }
    nextX += numberWidth(hidden[i]!.importers);
    x[i] = nextX;
    y[i] = nextY;
    nextX += widths[i]! + numberWidth(hidden[i]!.imports) + LOOSE_GAP;
  });

  const boxes = drawn.map((p, i): Box => ({ package: p, text: texts[i]!, x: x[i]!, y: y[i]!, width: widths[i]!, hidden: hidden[i]! }));
  const arrows = drawArrows(links, boxes, points);
  let [x0, y0, x1, y1] = [Infinity, Infinity, -Infinity, -Infinity];
  for (const b of boxes) {
    x0 = Math.min(x0, side(b, "importers"));
    x1 = Math.max(x1, side(b, "imports"));
    y0 = Math.min(y0, b.y);
    y1 = Math.max(y1, b.y + BOX_HEIGHT);
  }
  for (const l of links) for (const v of l.via) {
    y0 = Math.min(y0, points[v]!.y);
    y1 = Math.max(y1, points[v]!.y);
  }
  return { boxes, arrows, x: x0, y: y0, width: x1 - x0, height: y1 - y0 };
}

/** A stretch of a column that an arrow passes through, from its left edge to its right edge. */
interface Pass {
  readonly left: number;
  readonly right: number;
  readonly y: number;
}

/** Sets x and y of the packages in joined, and returns the passes that the links' via name. */
function placeColumns(joined: readonly number[], links: readonly Link[], widths: readonly number[], hidden: readonly Box["hidden"][], x: Float64Array, y: Float64Array): Pass[] {
  if (joined.length === 0) return [];
  const n = widths.length;
  const level = levels(joined, links, n);
  const columns: number[][] = [];
  for (const i of joined) (columns[level[i]!] ??= []).push(i);
  const used = columns.filter((c) => c !== undefined);
  used.forEach((c, k) => c.forEach((i) => (level[i] = k)));

  const right: number[][] = Array.from({ length: n }, () => []);
  const left: number[][] = Array.from({ length: n }, () => []);
  const join = (a: number, b: number): void => {
    right[a]!.push(b);
    left[b]!.push(a);
  };
  const routed = links.length <= MAX_ROUTED;
  for (const l of links) {
    let a = l.back ? l.to : l.from;
    const b = l.back ? l.from : l.to;
    if (routed) {
      for (let k = level[a]! + 1; k < level[b]!; k++) {
        const v = right.length;
        right.push([]);
        left.push([]);
        used[k]!.push(v);
        l.via.push(v);
        join(a, v);
        a = v;
      }
    }
    join(a, b);
  }
  orderColumns(used, left, right);
  const height = (v: number): number => (v < n ? ROW : ROW * 0.4);
  const centre = settleRows(used, left, right, height);

  const passes: Pass[] = [];
  let at = 0;
  for (const c of used) {
    const packages = c.filter((v) => v < n);
    const before = Math.max(...packages.map((v) => numberWidth(hidden[v]!.importers)));
    const wide = before + Math.max(...packages.map((v) => widths[v]! + numberWidth(hidden[v]!.imports)));
    let leaving = 0;
    for (const v of c) {
      leaving += right[v]!.length;
      if (v < n) {
        x[v] = at + before;
        y[v] = centre[v]! - BOX_HEIGHT / 2;
      } else passes[v] = { left: at, right: at + wide, y: centre[v]! };
    }
    at += wide + Math.min(180, 64 + leaving * 1.2);
  }
  return passes;
}

/** Each package's column: right of all its importers, except where an import closes a cycle. */
function levels(joined: readonly number[], links: readonly Link[], n: number): Int32Array {
  const out: Link[][] = Array.from({ length: n }, () => []);
  const importers = new Int32Array(n);
  for (const l of links) {
    out[l.from]!.push(l);
    importers[l.to]!++;
  }
  const open = new Set<number>();
  const done = new Set<number>();
  const order: number[] = [];
  const visit = (i: number): void => {
    open.add(i);
    for (const l of out[i]!) {
      if (open.has(l.to)) l.back = true;
      else if (!done.has(l.to)) visit(l.to);
    }
    open.delete(i);
    done.add(i);
    order.push(i);
  };
  for (const i of [...joined].sort((a, b) => importers[a]! - importers[b]!)) if (!done.has(i)) visit(i);
  order.reverse();

  const ends = links.map((l) => (l.back ? [l.to, l.from] : [l.from, l.to]) as [number, number]);
  const next: number[][] = Array.from({ length: n }, () => []);
  const first = new Set(joined);
  for (const [a, b] of ends) {
    next[a]!.push(b);
    first.delete(b);
  }
  const level = new Int32Array(n);
  for (const i of order) for (const j of next[i]!) level[j] = Math.max(level[j]!, level[i]! + 1);
  for (const i of first) level[i] = Math.min(...next[i]!.map((j) => level[j]!)) - 1;
  return level;
}

/** Orders each column to bring joined boxes level, so fewer arrows cross. */
function orderColumns(columns: number[][], left: readonly number[][], right: readonly number[][]): void {
  const at = new Float64Array(right.length);
  const place = (c: number[]): void => c.forEach((v, i) => (at[v] = i - (c.length - 1) / 2));
  columns.forEach(place);
  for (let round = 0; round < 30; round++) {
    const forward = round % 2 === 0;
    for (const c of forward ? columns : [...columns].reverse()) {
      const want = new Map(c.map((v) => [v, mean((forward ? left : right)[v]!, at) ?? at[v]!]));
      c.sort((a, b) => want.get(a)! - want.get(b)!);
      place(c);
    }
  }
}

/** The vertical centre of everything in the columns, close to what it is joined to and without overlap. */
function settleRows(columns: readonly number[][], left: readonly number[][], right: readonly number[][], height: (v: number) => number): Float64Array {
  const y = new Float64Array(right.length);
  const gap = (c: readonly number[], i: number): number => (height(c[i - 1]!) + height(c[i]!)) / 2;
  for (const c of columns) {
    let q = 0;
    c.forEach((v, i) => (y[v] = q += i > 0 ? gap(c, i) : 0));
    for (const v of c) y[v]! -= q / 2;
  }
  for (let round = 0; round < 20; round++) {
    for (const c of round % 2 === 0 ? columns : [...columns].reverse()) {
      const want = c.map((v) => mean([...left[v]!, ...right[v]!], y) ?? y[v]!);
      const got = [...want];
      for (let i = 1; i < got.length; i++) got[i] = Math.max(got[i]!, got[i - 1]! + gap(c, i));
      const shift = got.reduce((s, q, i) => s + q - want[i]!, 0) / got.length;
      c.forEach((v, i) => (y[v] = got[i]! - shift));
    }
  }
  return y;
}

function mean(of: readonly number[], at: Float64Array): number | null {
  return of.length === 0 ? null : of.reduce((s, v) => s + at[v]!, 0) / of.length;
}

function drawArrows(links: readonly Link[], boxes: readonly Box[], passes: readonly Pass[]): Arrow[] {
  const leave = spread(links, "from", (l) => boxes[l.to]!.y);
  const enter = spread(links, "to", (l) => boxes[l.from]!.y);
  return links.map((l, i) => {
    const a = boxes[l.from]!;
    const b = boxes[l.to]!;
    const dir = l.back ? -1 : 1;
    let x = side(a, l.back ? "importers" : "imports");
    let y = a.y + BOX_HEIGHT / 2 + leave[i]!;
    const endX = side(b, l.back ? "imports" : "importers");
    const endY = b.y + BOX_HEIGHT / 2 + enter[i]!;
    let line = `M${round(x)} ${round(y)}`;
    let middle = { x: (x + endX) / 2, y: (y + endY) / 2 };
    const curve = (toX: number, toY: number): void => {
      const half = (toX - x) / 2;
      line += `C${round(x + half)} ${round(y)} ${round(toX - half)} ${round(toY)} ${round(toX)} ${round(toY)}`;
      x = toX;
      y = toY;
    };
    const via = (l.back ? [...l.via].reverse() : l.via).map((v) => passes[v]!);
    for (const p of via) {
      curve(l.back ? p.right : p.left, p.y);
      x = l.back ? p.left : p.right;
      line += `H${round(x)}`;
    }
    const mid = via[via.length >> 1];
    if (mid) middle = { x: (mid.left + mid.right) / 2, y: mid.y };
    curve(endX - dir * HEAD, endY);
    const head = `M${round(endX)} ${round(endY)}l${-dir * HEAD} -4v8z`;
    return { from: a.package, to: b.package, change: l.change, line, head, x: middle.x, y: middle.y };
  });
}

/** Where arrows meet a box on one side: at its number when it has one there. */
function side(b: Box, flow: Flow): number {
  const number = numberWidth(b.hidden[flow]);
  return flow === "importers" ? b.x - number : b.x + b.width + number;
}

/** How far from a box's middle each arrow meets it, so that arrows of one box stay apart. */
function spread(links: readonly Link[], end: End, other: (l: Link) => number): number[] {
  const at = new Map<number, number[]>();
  links.forEach((l, i) => at.set(l[end], [...(at.get(l[end]) ?? []), i]));
  const out: number[] = [];
  for (const of of at.values()) {
    of.sort((a, b) => other(links[a]!) - other(links[b]!));
    const step = Math.min(5, 16 / Math.max(1, of.length - 1));
    of.forEach((i, k) => (out[i] = (k - (of.length - 1) / 2) * step));
  }
  return out;
}

function round(v: number): number {
  return Math.round(v * 10) / 10;
}

/** What the human sees of a drawing: a drawing point p is at p * scale + (x, y) in the view. */
export interface Camera {
  readonly x: number;
  readonly y: number;
  readonly scale: number;
}

const MIN_SCALE = 0.05;
const MAX_SCALE = 3;

/** Zooms by factor and keeps the view point (x, y) in place. */
export function zoomAt(c: Camera, factor: number, x: number, y: number): Camera {
  const scale = Math.max(MIN_SCALE, Math.min(MAX_SCALE, c.scale * factor));
  const r = scale / c.scale;
  return { x: x - (x - c.x) * r, y: y - (y - c.y) * r, scale };
}

/** Shows all of a in the middle of a view of the given size, at most at scale most. */
export function fitAll(a: Area, width: number, height: number, most = 1): Camera {
  const scale = Math.max(MIN_SCALE, Math.min(most, (width - 32) / a.width, (height - 32) / a.height));
  return { x: width / 2 - (a.x + a.width / 2) * scale, y: height / 2 - (a.y + a.height / 2) * scale, scale };
}

/** Shows box b of d as near the middle of a view as leaves no room beyond an edge of d unused. */
export function centreOn(d: Drawing, b: Box, scale: number, width: number, height: number): Camera {
  const along = (at: number, start: number, length: number, view: number): number => {
    const spare = view - length * scale;
    if (spare >= 0) return spare / 2 - start * scale;
    return Math.max(spare - 16, Math.min(16, view / 2 - (at - start) * scale)) - start * scale;
  };
  return { x: along(b.x + b.width / 2, d.x, d.width, width), y: along(b.y + BOX_HEIGHT / 2, d.y, d.height, height), scale };
}

/** The part of d that holds the given packages, or all of d when none is drawn. */
export function around(d: Drawing, packages: ReadonlySet<number>): Area {
  const boxes = d.boxes.filter((b) => packages.has(b.package));
  if (boxes.length === 0) return d;
  const x = Math.min(...boxes.map((b) => side(b, "importers")));
  const y = Math.min(...boxes.map((b) => b.y));
  const right = Math.max(...boxes.map((b) => side(b, "imports")));
  const bottom = Math.max(...boxes.map((b) => b.y + BOX_HEIGHT));
  return { x, y, width: right - x, height: bottom - y };
}

/** Whether a view of the given size shows all of a. */
export function inView(c: Camera, a: Area, width: number, height: number): boolean {
  const left = a.x * c.scale + c.x;
  const top = a.y * c.scale + c.y;
  return left >= 0 && top >= 0 && left + a.width * c.scale <= width && top + a.height * c.scale <= height;
}

/** An arrow key's direction. */
type Direction = "ArrowLeft" | "ArrowRight" | "ArrowUp" | "ArrowDown";

/** The box nearest to b in a direction, or null when none is there. */
export function nearest(d: Drawing, b: Box, dir: Direction): Box | null {
  let best: Box | null = null;
  let bestCost = Infinity;
  for (const o of d.boxes) {
    const dx = o.x + o.width / 2 - (b.x + b.width / 2);
    const dy = o.y - b.y;
    const [ahead, aside] = dir === "ArrowLeft" ? [-dx, dy] : dir === "ArrowRight" ? [dx, dy] : dir === "ArrowUp" ? [-dy, dx] : [dy, dx];
    if (ahead <= 1) continue;
    const cost = ahead + 2 * Math.abs(aside);
    if (cost < bestCost) [best, bestCost] = [o, cost];
  }
  return best;
}

// The Packages view (REQ-PKG-004 to REQ-PKG-007): the change graph over the file view, and what
// changed in it as the sidebar panel's list.

import { type Api, type GoPackage, type PackageChange, type PackageGraph, type PackageImport, Superseded } from "./api";
import { action, count, h, inShownOrder, onPress, setLabel, setText, setTitle, SVG_NS } from "./dom";
import {
  around,
  type Box,
  BOX_HEIGHT,
  type Camera,
  centreOn,
  drawnPackages,
  type Drawing,
  findPackages,
  fitAll,
  type Flow,
  inView,
  layout,
  MAX_ADDED,
  nearest,
  type Neighbours,
  neighbours,
  numberWidth,
  packageName,
  zoomAt,
} from "./packagegraph";
import { VirtualList } from "./scroller";
import type { State } from "./state";

/** The smallest scale the view opens at; its names stay readable there. */
const MIN_OPEN_SCALE = 0.6;
/** Below this scale a name is too small to read, so choosing a package zooms in. */
const MIN_READABLE_SCALE = 0.5;
const ZOOM_STEP = 1.3;
const PAN_STEP = 80;
/** How far the pointer moves before a press is a drag. */
const DRAG_START = 4;
/** How long a click waits for a second one before it moves the graph from under the pointer. */
const DOUBLE_CLICK_MS = 300;
const ROW_HEIGHT = 26;

export interface PackagesHost {
  /** Shows file i. */
  open(i: number): void;
  /** Every file index in shown order. */
  order(): readonly number[];
  /** Brings the view up, with package p chosen. */
  choose(p: number): void;
  /** Whether the open file view shows only what changed since the last review. */
  since(): boolean;
  failed(err: unknown): void;
}

/** What the pane beside the graph lists. */
type Pane =
  | { readonly kind: "none" }
  | { readonly kind: "package"; readonly package: number }
  | { readonly kind: "choose"; readonly package: number; readonly flow: Flow }
  | { readonly kind: "find"; readonly found: readonly number[] };

type PaneRow =
  | { readonly kind: "heading"; readonly text: string }
  | { readonly kind: "file"; readonly file: number }
  | { readonly kind: "add"; readonly flow: Flow; readonly hidden: number }
  | { readonly kind: "package"; readonly package: number; readonly change: PackageChange | null };

type IndexRow =
  | { readonly kind: "heading"; readonly text: string }
  | { readonly kind: "import"; readonly import: PackageImport }
  | { readonly kind: "package"; readonly package: number };

const SIGNS: Readonly<Record<PackageChange, string>> = { added: "+", removed: "−", changed: "~" };

export class PackagesView {
  readonly el = h("section", "diagram-view packages-view");
  /** The sidebar panel's list. */
  readonly index = h("div", "packages-index");
  private readonly head = h("div", "diagram-head");
  private readonly summary = h("div", "packages-summary");
  private readonly note = h("p", "diagram-note packages-note");
  private readonly tools = h("div", "packages-tools");
  private readonly find = h("input", "packages-find");
  private readonly zoomText = h("span", "packages-zoom");
  private readonly canvas = h("div", "packages-canvas");
  private readonly pane = h("aside", "packages-pane");
  private readonly paneHead = h("div", "packages-pane-head");
  private readonly paneList = new VirtualList(h("div", "packages-pane-list"), ROW_HEIGHT);
  private readonly indexList = new VirtualList(this.index, 28);
  private readonly svg = document.createElementNS(SVG_NS, "svg");
  private readonly scene = document.createElementNS(SVG_NS, "g");

  private graph: PackageGraph | null = null;
  private near: Neighbours = { importers: [], imports: [] };
  private drawing: Drawing | null = null;
  private readonly boxes = new Map<number, SVGGElement>();
  /** The packages the human added, the last one first. */
  private added: readonly number[] = [];
  private chosen: number | null = null;
  private paneShows: Pane = { kind: "none" };
  private camera: Camera = { x: 0, y: 0, scale: 1 };
  /** The camera was set for the drawing; a hidden view has no size to set it by. */
  private aimed = false;
  /** The move of the graph that a click still waits with. */
  private move = 0;
  private read: AbortController | null = null;
  private stopped = false;

  constructor(
    private readonly state: State,
    private readonly api: Pick<Api, "packages">,
    private readonly host: PackagesHost,
    /** Shows how many packages changed, as a text and in words. */
    private readonly counted: (text: string, name: string) => void,
  ) {
    this.el.hidden = true;
    this.el.tabIndex = -1;
    this.el.setAttribute("aria-label", "Packages");
    this.summary.setAttribute("role", "status");
    this.buildTools();
    this.head.append(this.summary, this.note, this.tools);
    this.svg.setAttribute("class", "packages-svg");
    this.svg.setAttribute("role", "group");
    this.svg.setAttribute("tabindex", "0");
    this.svg.setAttribute("aria-label", "Package graph. Arrow keys go from package to package, Shift and arrow keys move the graph, plus and minus zoom, 0 fits.");
    this.svg.append(this.scene);
    this.canvas.append(this.svg);
    this.pane.setAttribute("aria-label", "Package details");
    this.pane.append(this.paneHead, this.paneList.el);
    this.pane.hidden = true;
    const body = h("div", "packages-body");
    body.append(this.canvas, this.pane);
    this.el.append(this.head, body);
    this.index.setAttribute("role", "group");
    this.index.setAttribute("aria-label", "Changed packages and imports");
    this.wirePointer();
    this.el.addEventListener("keydown", (e) => this.onKey(e));
    new ResizeObserver(() => this.aim()).observe(this.canvas);
    this.counted("…", "Packages, being derived");
    this.showState("Reading the imports of the Go files…", "Being derived…");
    this.derived();
  }

  get shown(): boolean {
    return !this.el.hidden;
  }

  show(): void {
    this.el.hidden = false;
    this.scopeChanged();
    if (!this.drawing) this.draw();
  }

  hide(): void {
    clearTimeout(this.move);
    this.el.hidden = true;
  }

  stop(): void {
    this.stopped = true;
    this.read?.abort();
  }

  /** The server's derivation may have ended: reads the graph once it has. */
  derived(): void {
    if (this.state.packagesState === "running" || this.stopped || this.graph || this.read) return;
    void this.load();
  }

  private async load(): Promise<void> {
    const read = new AbortController();
    this.read = read;
    try {
      const g = await this.api.packages(this.state.files.length, read.signal);
      if (read.signal.aborted) return;
      if (g.state === "complete") this.setGraph(g);
      else this.showFailure(`There is no package graph: ${g.error || g.state}`);
    } catch (err) {
      if (read.signal.aborted) return;
      if (err instanceof Superseded) this.host.failed(err);
      else {
        this.showFailure(`Could not read the package graph: ${err instanceof Error ? err.message : String(err)} `);
        this.summary.append(action("Retry", () => void this.load()));
      }
    } finally {
      this.read = null;
    }
  }

  private showFailure(text: string): void {
    this.counted("–", "Packages, not available");
    this.showState(text, "No package graph");
  }

  private showState(text: string, heading: string): void {
    this.summary.replaceChildren(derivedMark(), h("span", "", text));
    this.tools.hidden = true;
    this.indexList.setSource(fixedRows(1, () => h("div", "packages-heading", heading)));
  }

  private setGraph(g: PackageGraph): void {
    this.graph = g;
    this.near = neighbours(g);
    this.tools.hidden = false;
    const changed = count(g.packages.filter((p) => p.change).length);
    this.counted(changed, `Packages, ${changed} changed`);
    this.drawIndex(g);
    if (this.shown) this.draw();
  }

  /** Shows package p chosen, adding it to the graph when it is not drawn. */
  reveal(p: number): void {
    if (!this.graph) return;
    this.choose(p);
    this.focusBox(p);
  }

  /** The human switched between Since last review and All changes. */
  scopeChanged(): void {
    this.note.hidden = !this.host.since();
    setText(this.note, "The graph shows the whole change, also what you reviewed last time.");
  }

  private drawIndex(g: PackageGraph): void {
    const rows: IndexRow[] = [];
    const imports = g.imports.filter((im) => im.change);
    const packages = g.packages.flatMap((p, i) => (p.change ? [i] : []));
    if (imports.length > 0) {
      rows.push({ kind: "heading", text: `Imports, ${count(imports.length)} changed` });
      let from = -1;
      for (const im of imports) {
        if (im.from !== from) rows.push({ kind: "package", package: im.from });
        from = im.from;
        rows.push({ kind: "import", import: im });
      }
    }
    rows.push({ kind: "heading", text: `Packages, ${count(packages.length)} changed` });
    for (const p of packages) rows.push({ kind: "package", package: p });
    this.indexList.setSource(fixedRows(rows.length, (i) => {
      const r = rows[i]!;
      if (r.kind === "heading") return h("div", "packages-heading", r.text);
      const p = r.kind === "import" ? r.import.to : r.package;
      const b = action("", () => this.host.choose(p), "packages-row");
      if (r.kind === "package") {
        fillRow(b, g.packages[p]!, g.packages[p]!.change);
        if (p === this.chosen) b.setAttribute("aria-current", "true");
      } else {
        const { from, change } = r.import;
        const to = packageName(g.packages[p]!);
        b.classList.add("packages-import", `mark-${change}`);
        b.append(sign(change), h("span", "packages-row-arrow", "→"), rowName(to));
        setLabel(b, `${packageName(g.packages[from]!)} imports ${to}, ${change}`);
        setTitle(b, `${packageName(g.packages[from]!)} → ${to}`);
      }
      return b;
    }));
  }

  private buildTools(): void {
    this.find.type = "search";
    this.find.placeholder = "Find a package";
    this.find.setAttribute("aria-label", "Find a package");
    this.find.addEventListener("input", () => this.findTyped());
    this.find.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const first = this.paneShows.kind === "find" ? this.paneShows.found[0] : undefined;
        if (first !== undefined) this.reveal(first);
      } else if (e.key === "ArrowDown") {
        e.preventDefault();
        this.paneList.el.querySelector<HTMLButtonElement>("button")?.focus();
      } else if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        this.setPane(this.chosenPane());
        this.svg.focus();
      }
    });
    const zoom = h("div", "packages-zooms");
    const out = action("−", () => this.zoom(1 / ZOOM_STEP));
    out.setAttribute("aria-label", "Zoom out");
    out.title = "Zoom out (−)";
    const into = action("+", () => this.zoom(ZOOM_STEP));
    into.setAttribute("aria-label", "Zoom in");
    into.title = "Zoom in (+)";
    const fit = action("Fit", () => this.fit());
    fit.title = "Show the whole graph (0)";
    const reset = action("Reset", () => this.reset());
    reset.title = "Back to the packages the graph starts with";
    zoom.title = "Drag or scroll to move, ⌘ scroll to zoom";
    zoom.append(out, this.zoomText, into, fit, reset);
    this.tools.append(this.find, zoom, legend());
  }

  private findTyped(): void {
    if (!this.graph) return;
    if (this.find.value.trim() === "") this.setPane(this.chosenPane());
    else this.setPane({ kind: "find", found: findPackages(this.graph, this.find.value) });
  }

  private chosenPane(): Pane {
    return this.chosen === null ? { kind: "none" } : { kind: "package", package: this.chosen };
  }

  /** Chooses package p, or none, and draws p when it is not drawn. */
  private choose(p: number | null, clicked = false): void {
    this.chosen = p;
    if (p !== null && !this.boxes.has(p)) this.add([p], p);
    else this.markChosen();
    this.setPane(this.chosenPane());
    clearTimeout(this.move);
    if (p === null || !this.shown) return;
    if (clicked) this.move = window.setTimeout(() => this.showNear(p), DOUBLE_CLICK_MS);
    else this.showNear(p);
  }

  /** Adds packages to the graph; keep stays drawn, and stays where it is when it was drawn. */
  private add(packages: readonly number[], keep: number): void {
    const before = this.boxOf(keep);
    this.added = [...new Set([keep, ...packages, ...this.added])];
    this.draw();
    const after = this.boxOf(keep);
    if (!before || !after) return;
    const { x, y, scale } = this.camera;
    this.setCamera({ x: x + (before.x - after.x) * scale, y: y + (before.y - after.y) * scale, scale });
  }

  private boxOf(p: number | null): Box | undefined {
    return this.drawing?.boxes.find((b) => b.package === p);
  }

  /** A package's number: adds the packages it counts, or lists them when they are many. */
  private expand(p: number, flow: Flow): void {
    const hidden = this.hidden(p, flow);
    if (hidden.length > MAX_ADDED) {
      this.choose(p);
      this.setPane({ kind: "choose", package: p, flow });
      this.paneList.el.querySelector<HTMLButtonElement>("button")?.focus();
      return;
    }
    this.add(hidden, p);
    this.choose(p);
    this.focusBox(p);
  }

  private hidden(p: number, flow: Flow): number[] {
    return this.near[flow][p]!.map((n) => n.package).filter((n) => !this.boxes.has(n));
  }

  private reset(): void {
    this.added = [];
    this.choose(null);
    this.aimed = false;
    this.draw();
  }

  private draw(): void {
    const g = this.graph;
    if (!g) return;
    const { drawn, rest } = drawnPackages(g.start, this.added);
    this.drawing = layout(g, this.near, drawn, boxText, textWidth(this.canvas));
    const arrows = this.drawing.arrows.length;
    const text = `${count(drawn.length)} of ${count(g.packages.length)} packages, ${count(arrows)} of ${count(g.imports.length)} imports`;
    this.summary.replaceChildren(derivedMark(), h("span", "", text));
    if (rest > 0) this.summary.append(h("strong", "packages-rest", `${count(rest)} not drawn: the graph shows at most ${count(drawn.length)} at a time`));

    this.boxes.clear();
    this.scene.replaceChildren();
    this.scene.classList.toggle("dense", arrows > drawn.length * 2);
    const signs: SVGGElement[] = [];
    for (const a of [...this.drawing.arrows].sort((p, q) => Number(p.change !== null) - Number(q.change !== null))) {
      const el = svgEl("g", `packages-arrow${a.change ? ` mark-${a.change}` : ""}`);
      el.dataset.from = String(a.from);
      el.dataset.to = String(a.to);
      const line = svgEl("path", "line");
      line.setAttribute("d", a.line);
      const head = svgEl("path", "head");
      head.setAttribute("d", a.head);
      el.append(line, head);
      this.scene.append(el);
      if (!a.change) continue;
      el.setAttribute("role", "img");
      setLabel(el, `${packageName(g.packages[a.from]!)} imports ${packageName(g.packages[a.to]!)}, ${a.change}`);
      const s = svgEl("g", `packages-sign mark-${a.change}`);
      s.dataset.from = String(a.from);
      s.dataset.to = String(a.to);
      s.setAttribute("transform", `translate(${a.x} ${a.y})`);
      s.setAttribute("aria-hidden", "true");
      const ring = svgEl("circle");
      ring.setAttribute("r", "8");
      const text = svgEl("text");
      text.setAttribute("y", "5");
      setText(text, SIGNS[a.change]);
      s.append(ring, text);
      signs.push(s);
    }
    this.scene.append(...signs);
    for (const b of this.drawing.boxes) this.scene.append(this.drawBox(g, b));
    this.setTabStop(drawn[0]);
    this.markChosen();
    this.aim();
  }

  private drawBox(g: PackageGraph, b: Box): SVGGElement {
    const p = g.packages[b.package]!;
    const el = svgEl("g", `packages-box${p.change ? ` mark-${p.change}` : ""}`);
    el.dataset.package = String(b.package);
    el.setAttribute("transform", `translate(${b.x} ${b.y})`);
    const body = svgEl("g", "packages-name");
    body.setAttribute("role", "button");
    body.setAttribute("tabindex", "-1");
    setLabel(body, `${p.path}${p.change ? `, ${p.change}` : ""}`);
    const tip = svgEl("title");
    setText(tip, p.path);
    const rect = svgEl("rect");
    rect.setAttribute("width", String(b.width));
    rect.setAttribute("height", String(BOX_HEIGHT));
    rect.setAttribute("rx", "6");
    const name = svgEl("text");
    name.setAttribute("x", "10");
    name.setAttribute("y", "17");
    setText(name, b.text);
    body.append(tip, rect, name);
    body.addEventListener("click", () => this.choose(b.package, true));
    body.addEventListener("dblclick", () => this.openFiles(b.package));
    onPress(body, () => {
      if (this.chosen === b.package) this.openFiles(b.package);
      else this.choose(b.package);
    });
    el.append(body);
    for (const flow of ["importers", "imports"] as const) if (b.hidden[flow] > 0) el.append(this.drawNumber(b, flow));
    this.boxes.set(b.package, el);
    return el;
  }

  private drawNumber(b: Box, flow: Flow): SVGGElement {
    const n = b.hidden[flow];
    const left = flow === "importers";
    const el = svgEl("g", "packages-number");
    el.dataset.flow = flow;
    el.setAttribute("role", "button");
    el.setAttribute("tabindex", "-1");
    const what = n > MAX_ADDED ? "Choose from" : "Add";
    const label = `${what} ${count(n)} ${n === 1 ? flow.slice(0, -1) : flow} not drawn`;
    setLabel(el, label);
    const tip = svgEl("title");
    setText(tip, label);
    const area = svgEl("rect");
    area.setAttribute("x", String(left ? -numberWidth(n) : b.width));
    area.setAttribute("y", "2");
    area.setAttribute("width", String(numberWidth(n)));
    area.setAttribute("height", String(BOX_HEIGHT - 4));
    area.setAttribute("rx", "4");
    const text = svgEl("text");
    text.setAttribute("x", String(left ? -6 : b.width + 6));
    text.setAttribute("y", "17");
    setText(text, left ? `${count(n)} ›` : `› ${count(n)}`);
    el.append(tip, area, text);
    const run = (): void => this.expand(b.package, flow);
    el.addEventListener("click", run);
    onPress(el, run);
    return el;
  }

  /** A package without changed files opens nothing; one file opens; the pane lists several. */
  private openFiles(p: number): void {
    const files = this.graph?.packages[p]?.files ?? [];
    const [only] = files;
    if (only === undefined) return;
    if (files.length === 1) this.host.open(only);
    else {
      this.setPane(this.chosenPane());
      this.paneList.el.querySelector<HTMLButtonElement>(".packages-file")?.focus();
    }
  }

  private markChosen(): void {
    const at = this.chosen;
    const near = new Set<number>();
    for (const el of this.scene.querySelectorAll<SVGElement>(".packages-arrow, .packages-sign")) {
      const from = Number(el.dataset.from);
      const to = Number(el.dataset.to);
      const on = from === at || to === at;
      el.classList.toggle("on", on);
      if (on) near.add(from).add(to);
    }
    this.scene.classList.toggle("choosing", at !== null);
    for (const [p, el] of this.boxes) {
      el.classList.toggle("on", p === at);
      el.classList.toggle("near", near.has(p));
      el.querySelector(".packages-name")?.setAttribute("aria-pressed", String(p === at));
    }
    if (at !== null) this.setTabStop(at);
    this.indexList.refresh();
  }

  /** One package takes part in the tab order, with its numbers; arrow keys go to the others. */
  private setTabStop(p: number | undefined): void {
    for (const [q, el] of this.boxes) {
      for (const stop of el.querySelectorAll("[role=button]")) stop.setAttribute("tabindex", q === p ? "0" : "-1");
    }
  }

  private focusBox(p: number): void {
    this.setTabStop(p);
    this.boxes.get(p)?.querySelector<SVGGElement>(".packages-name")?.focus({ preventScroll: true });
  }

  private setPane(pane: Pane, top = 0): void {
    if (pane.kind !== "find") this.find.value = "";
    this.paneShows = pane;
    this.pane.hidden = pane.kind === "none";
    const g = this.graph;
    if (pane.kind === "none" || !g) return;
    const title = h("div", "packages-pane-title");
    const close = action("Close", () => {
      this.choose(null);
      this.svg.focus();
    });
    title.append(this.paneTitle(g, pane), close);
    this.paneHead.replaceChildren(title);
    const rows = this.paneRows(g, pane);
    if (pane.kind === "package") {
      const p = g.packages[pane.package]!;
      this.paneHead.append(h("div", "packages-path", p.path));
      if (p.files.length === 0) this.paneHead.append(h("div", "packages-none", "No changed files"));
    }
    this.paneList.el.scrollTop = top;
    this.paneList.setSource(fixedRows(rows.length, (i) => this.paneRow(g, pane, rows[i]!)));
  }

  private paneTitle(g: PackageGraph, pane: Exclude<Pane, { kind: "none" }>): HTMLElement {
    if (pane.kind === "find") return h("h3", "", pane.found.length === 1 ? "1 package found" : `${count(pane.found.length)} packages found`);
    const p = g.packages[pane.package]!;
    if (pane.kind === "choose") {
      const hidden = count(this.hidden(pane.package, pane.flow).length);
      return h("h3", "", `${packageName(p)}: ${hidden} ${pane.flow} not drawn`);
    }
    const title = h("h3", p.change ? `mark-${p.change}` : "");
    if (p.change) title.append(sign(p.change));
    title.append(h("span", "", packageName(p)));
    if (p.change) title.append(h("span", "packages-word", p.change));
    return title;
  }

  private paneRows(g: PackageGraph, pane: Exclude<Pane, { kind: "none" }>): PaneRow[] {
    if (pane.kind === "find") return pane.found.map((p) => ({ kind: "package", package: p, change: g.packages[p]!.change }));
    if (pane.kind === "choose") {
      const hidden = new Set(this.hidden(pane.package, pane.flow));
      return this.near[pane.flow][pane.package]!.filter((n) => hidden.has(n.package)).map((n) => ({ kind: "package", package: n.package, change: n.change }));
    }
    const rows: PaneRow[] = [];
    const files = g.packages[pane.package]!.files;
    if (files.length > 0) {
      rows.push({ kind: "heading", text: `Changed files, ${count(files.length)}` });
      for (const file of inShownOrder(files, this.host.order())) rows.push({ kind: "file", file });
    }
    for (const flow of ["importers", "imports"] as const) {
      const near = this.near[flow][pane.package]!;
      rows.push({ kind: "heading", text: `${flow === "importers" ? "Imported by" : "Imports"}, ${count(near.length)}` });
      const hidden = this.hidden(pane.package, flow).length;
      if (hidden > 0) rows.push({ kind: "add", flow, hidden });
      for (const n of near) rows.push({ kind: "package", package: n.package, change: n.change });
    }
    return rows;
  }

  private paneRow(g: PackageGraph, pane: Pane, r: PaneRow): HTMLElement {
    switch (r.kind) {
      case "heading":
        return h("div", "packages-heading", r.text);
      case "file": {
        const { path, renamedFrom } = this.state.files[r.file]!;
        const b = action(path, () => this.host.open(r.file), "packages-row packages-file");
        if (renamedFrom !== undefined) b.append(h("span", "packages-word", `was ${renamedFrom}`));
        setTitle(b, renamedFrom === undefined ? path : `${path}, was ${renamedFrom}`);
        return b;
      }
      case "add": {
        const label = r.hidden > MAX_ADDED ? `Choose from ${count(r.hidden)} not drawn` : `Add ${count(r.hidden)} not drawn`;
        return action(label, () => pane.kind === "package" && this.expand(pane.package, r.flow), "packages-row packages-add");
      }
      case "package": {
        const b = action("", () => (pane.kind === "choose" ? this.addListed(pane, r.package) : this.reveal(r.package)), "packages-row");
        fillRow(b, g.packages[r.package]!, r.change);
        return b;
      }
    }
  }

  /** Adds one package of a chooser's list, which stays open for the next one. */
  private addListed(pane: Extract<Pane, { kind: "choose" }>, p: number): void {
    const at = this.hidden(pane.package, pane.flow).length;
    this.add([p], pane.package);
    if (at === 1) {
      this.choose(pane.package);
      this.focusBox(pane.package);
      return;
    }
    this.setPane(pane, this.paneList.el.scrollTop);
    this.paneList.el.querySelector<HTMLButtonElement>("button")?.focus({ preventScroll: true });
  }

  private onKey(e: KeyboardEvent): void {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === "Escape" && this.paneShows.kind !== "none") {
      this.choose(null);
      this.svg.focus();
    } else if (e.target instanceof HTMLInputElement) {
      return;
    } else if (e.key === "+" || e.key === "=") {
      this.zoom(ZOOM_STEP);
    } else if (e.key === "-") {
      this.zoom(1 / ZOOM_STEP);
    } else if (e.key === "0") {
      this.fit();
    } else if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "ArrowUp" || e.key === "ArrowDown") {
      if (e.target instanceof Element && this.pane.contains(e.target)) {
        this.stepPane(e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0);
      } else if (e.shiftKey) {
        const { x, y, scale } = this.camera;
        const dx = e.key === "ArrowLeft" ? PAN_STEP : e.key === "ArrowRight" ? -PAN_STEP : 0;
        const dy = e.key === "ArrowUp" ? PAN_STEP : e.key === "ArrowDown" ? -PAN_STEP : 0;
        this.setCamera({ x: x + dx, y: y + dy, scale });
      } else if (this.drawing) {
        const at = e.target instanceof Element ? e.target.closest<SVGGElement>(".packages-box") : null;
        const from = at ? this.boxOf(Number(at.dataset.package)) : undefined;
        const to = from ? nearest(this.drawing, from, e.key) : this.boxOf(this.chosen) ?? this.drawing.boxes[0];
        if (to) {
          this.focusBox(to.package);
          this.bringIn(to);
        }
      }
    } else {
      return;
    }
    e.preventDefault();
    e.stopPropagation();
  }

  private stepPane(by: number): void {
    const rows = [...this.paneList.el.querySelectorAll<HTMLButtonElement>("button")].sort((a, b) => a.offsetTop - b.offsetTop);
    rows[rows.indexOf(document.activeElement as HTMLButtonElement) + by]?.focus();
  }

  /** Moves the graph only when package p and the packages joined to it are not all in view at a readable size. */
  private showNear(p: number): void {
    const [d, box] = [this.drawing, this.boxOf(p)];
    if (!d || !box) return;
    const near = around(d, new Set([p, ...this.near.importers[p]!.map((n) => n.package), ...this.near.imports[p]!.map((n) => n.package)]));
    const [width, height] = [this.canvas.clientWidth, this.canvas.clientHeight];
    if (this.camera.scale >= MIN_READABLE_SCALE && inView(this.camera, near, width, height)) return;
    const all = fitAll(near, width, height, Math.max(this.camera.scale, MIN_OPEN_SCALE));
    this.setCamera(all.scale >= MIN_OPEN_SCALE ? all : centreOn(d, box, MIN_OPEN_SCALE, width, height));
  }

  /** Moves the graph only when b is not in full view at a readable size. */
  private bringIn(b: Box): void {
    const { scale } = this.camera;
    const [width, height] = [this.canvas.clientWidth, this.canvas.clientHeight];
    const whole = inView(this.camera, { ...b, height: BOX_HEIGHT }, width, height);
    if (!this.drawing || (whole && scale >= MIN_READABLE_SCALE)) return;
    this.setCamera(centreOn(this.drawing, b, Math.max(scale, MIN_OPEN_SCALE), width, height));
  }

  private zoom(factor: number): void {
    this.setCamera(zoomAt(this.camera, factor, this.canvas.clientWidth / 2, this.canvas.clientHeight / 2));
  }

  private fit(): void {
    if (this.drawing) this.setCamera(fitAll(this.drawing, this.canvas.clientWidth, this.canvas.clientHeight));
  }

  /** Points the camera at a new drawing once the canvas has a size: all of it, or a readable part. */
  private aim(): void {
    const d = this.drawing;
    const [width, height] = [this.canvas.clientWidth, this.canvas.clientHeight];
    if (this.aimed || !d || width === 0 || height === 0) return;
    this.aimed = true;
    const all = fitAll(d, width, height);
    const first = this.boxOf(this.chosen) ?? d.boxes[0];
    this.setCamera(all.scale >= MIN_OPEN_SCALE || !first ? all : centreOn(d, first, MIN_OPEN_SCALE, width, height));
  }

  private setCamera(c: Camera): void {
    clearTimeout(this.move);
    this.camera = c;
    this.scene.setAttribute("transform", `translate(${c.x} ${c.y}) scale(${c.scale})`);
    setText(this.zoomText, `${Math.round(c.scale * 100)}%`);
  }

  private wirePointer(): void {
    let press: { id: number; x: number; y: number; from: Camera; dragging: boolean } | null = null;
    this.svg.addEventListener("pointerdown", (e) => {
      if (e.button === 0) press = { id: e.pointerId, x: e.clientX, y: e.clientY, from: this.camera, dragging: false };
    });
    this.svg.addEventListener("pointermove", (e) => {
      if (press?.id !== e.pointerId) return;
      const dx = e.clientX - press.x;
      const dy = e.clientY - press.y;
      if (!press.dragging && Math.hypot(dx, dy) > DRAG_START) {
        press.dragging = true;
        this.svg.setPointerCapture(e.pointerId);
        this.svg.classList.add("dragging");
      }
      if (press.dragging) this.setCamera({ x: press.from.x + dx, y: press.from.y + dy, scale: press.from.scale });
    });
    let dragged = false;
    const release = (): void => {
      dragged = press?.dragging ?? false;
      press = null;
      this.svg.classList.remove("dragging");
    };
    // The button can be released outside the graph before a drag captures the pointer.
    window.addEventListener("pointerup", release);
    window.addEventListener("pointercancel", release);
    // The click that ends a drag chooses nothing.
    this.svg.addEventListener("click", (e) => {
      if (dragged) e.stopPropagation();
      else if (e.target === this.svg) this.choose(null);
      dragged = false;
    }, { capture: true });
    this.svg.addEventListener("wheel", (e) => {
      e.preventDefault();
      if (e.ctrlKey || e.metaKey) {
        const r = this.svg.getBoundingClientRect();
        this.setCamera(zoomAt(this.camera, Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0025)), e.clientX - r.left, e.clientY - r.top));
      } else {
        const { x, y, scale } = this.camera;
        this.setCamera({ x: x - e.deltaX, y: y - e.deltaY, scale });
      }
    }, { passive: false });
  }
}

function svgEl<K extends keyof SVGElementTagNameMap>(tag: K, cls = ""): SVGElementTagNameMap[K] {
  const el = document.createElementNS(SVG_NS, tag);
  if (cls) el.setAttribute("class", cls);
  return el;
}

function boxText(p: GoPackage): string {
  return (p.change ? `${SIGNS[p.change]} ` : "") + packageName(p);
}

function textWidth(el: HTMLElement): (text: string) => number {
  const cx = document.createElement("canvas").getContext("2d")!;
  cx.font = `12px ${getComputedStyle(el).getPropertyValue("--mono")}`;
  return (text) => cx.measureText(text).width;
}

function sign(change: PackageChange | null): HTMLElement {
  const el = h("span", "packages-row-sign", change ? SIGNS[change] : "");
  el.setAttribute("aria-hidden", "true");
  return el;
}

function fillRow(b: HTMLElement, p: GoPackage, change: PackageChange | null): void {
  if (change) b.classList.add(`mark-${change}`);
  b.append(sign(change), rowName(packageName(p)));
  setLabel(b, `${p.path}${change ? `, ${change}` : ""}`);
  setTitle(b, p.path);
}

/** A name that loses the end of its directory, never its last element, when there is no room for all of it. */
function rowName(name: string): HTMLElement {
  const at = name.lastIndexOf("/") + 1;
  const el = h("span", "packages-row-name");
  el.append(h("span", "packages-row-dir", name.slice(0, at)), h("span", "packages-row-last", name.slice(at)));
  return el;
}

function derivedMark(): HTMLElement {
  const el = h("span", "badge rvw", "Derived by rvw");
  el.title = "Read from the Go files of the snapshot, not claimed by the agent";
  return el;
}

function fixedRows(n: number, render: (i: number) => HTMLElement): Parameters<VirtualList["setSource"]>[0] {
  return { count: () => n, variable: () => false, key: String, id: String, render };
}

function legend(): HTMLElement {
  const el = h("div", "packages-legend");
  el.setAttribute("aria-label", "Signs");
  for (const c of ["added", "removed", "changed"] as const) {
    const item = h("span", `packages-legend-item mark-${c}`);
    item.append(sign(c), h("span", "", c));
    el.append(item);
  }
  const numbers = h("span", "packages-legend-item");
  numbers.append(h("span", "packages-legend-number", "2 ›"), "importers", h("span", "packages-legend-number", "› 5"), "imports to add");
  el.append(h("span", "", "importer → imported"), numbers);
  return el;
}

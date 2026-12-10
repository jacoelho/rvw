// The agent's diagrams (REQ-NAV-014 to REQ-NAV-016): pele draws each one over the file view, and
// its nodes open the files they name.

import { register, render } from "pele/core";
import flowchart from "pele/diagrams/flowchart";

import type { Diagram, DiagramEdge, DiagramNode } from "./api";
import { agentMark, h } from "./dom";
import { edgeEnds, fileCount, flowchartText, MAX_FLOWCHART_CHARS, nodeIndex } from "./flowchart";
import type { State } from "./state";

register(flowchart);

const SVG_NS = "http://www.w3.org/2000/svg";

/**
 * The smallest scale a wide diagram is drawn at to fit the sheet, which keeps its 13px labels at
 * 11px or more; past it, the canvas scrolls.
 */
const MIN_FIT_SCALE = 0.85;

export interface DiagramHost {
  /** Shows file i. */
  open(i: number): void;
  /** Every file index in shown order. */
  order(): readonly number[];
}

export class DiagramView {
  readonly el: HTMLElement;
  private readonly head: HTMLElement;
  private readonly canvas: HTMLElement;
  private readonly files: HTMLElement;
  private shownIndex = -1;

  constructor(
    private readonly state: State,
    private readonly host: DiagramHost,
  ) {
    this.el = h("section", "diagram-view");
    this.el.hidden = true;
    this.el.tabIndex = -1;
    this.el.setAttribute("aria-label", "Diagram");
    this.head = h("div", "diagram-head");
    this.canvas = h("div", "diagram-canvas");
    this.files = h("div", "diagram-files");
    this.files.hidden = true;
    this.el.append(this.head, this.files, this.canvas);
    new ResizeObserver(() => this.fit()).observe(this.canvas);
  }

  /** The index of the diagram shown, or -1 while the file view shows. */
  get shown(): number {
    return this.el.hidden ? -1 : this.shownIndex;
  }

  /** The index of the diagram shown last, or 0 before any was. */
  get last(): number {
    return Math.max(this.shownIndex, 0);
  }

  show(k: number): void {
    const d = this.state.diagrams[k];
    if (!d) return;
    this.el.hidden = false;
    if (k === this.shownIndex) return;
    this.shownIndex = k;
    this.drawHead(d);
    this.files.hidden = true;
    this.files.replaceChildren();
    this.draw(d);
    this.el.scrollTop = 0;
  }

  hide(): void {
    this.el.hidden = true;
  }

  private drawHead(d: Diagram): void {
    const title = h("h2", "diagram-title", d.title);
    const by = h("span", "badge agent step-agent", "Agent");
    by.title = "Drawn by the agent: its account of the change, not checked by rvw";
    const line = h("div", "diagram-title-line");
    line.append(by, title);
    this.head.replaceChildren(line);
    if (d.note) this.head.append(h("p", "diagram-note", d.note));
    if (d.nodes.some((n) => n.change) || d.edges.some((e) => e.change)) this.head.append(legend());
  }

  private draw(d: Diagram): void {
    const font = getComputedStyle(document.documentElement).getPropertyValue("--sans").trim() || "sans-serif";
    let svg: string;
    try {
      svg = render(flowchartText(d), {
        links: false,
        images: false,
        responsive: false,
        fontFamily: font,
        fontSize: 13,
        limit: MAX_FLOWCHART_CHARS,
      }).svg;
    } catch (err) {
      this.canvas.replaceChildren(h("p", "diagram-error", `The diagram could not be drawn: ${err instanceof Error ? err.message : String(err)}`));
      return;
    }
    const drawn = adopt(svg);
    if (!drawn) {
      this.canvas.replaceChildren(h("p", "diagram-error", "The diagram could not be drawn: pele returned malformed SVG."));
      return;
    }
    this.canvas.replaceChildren(drawn);
    this.fit();
    for (const g of this.canvas.querySelectorAll<SVGGElement>("g.pele-node")) {
      const k = nodeIndex(g.dataset["id"]);
      const node = k === undefined ? undefined : d.nodes[k];
      if (node) this.wire(g, node);
    }
    for (const g of this.canvas.querySelectorAll<SVGGElement>("g.pele-edge")) {
      const ends = edgeEnds(g.dataset["id"]);
      const edge = ends && d.edges.find((e) => e.from === ends[0] && e.to === ends[1]);
      if (edge?.change) markEdge(g, edge, d);
    }
  }

  /** Scales the drawing down to the canvas width, no smaller than MIN_FIT_SCALE. */
  private fit(): void {
    const svg = this.canvas.firstElementChild;
    if (!(svg instanceof SVGSVGElement)) return;
    const box = svg.viewBox.baseVal;
    const style = getComputedStyle(this.canvas);
    const room = this.canvas.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    if (!box || box.width === 0 || room <= 0) return;
    const scale = Math.min(1, Math.max(MIN_FIT_SCALE, room / box.width));
    svg.setAttribute("width", String(box.width * scale));
    svg.setAttribute("height", String(box.height * scale));
  }

  private wire(g: SVGGElement, node: DiagramNode): void {
    const files = node.files.length > 0 ? `, ${fileCount(node.files.length)}` : "";
    const change = node.change ? `, ${node.change}` : "";
    if (node.change) g.classList.add(`mark-${node.change}`);
    g.setAttribute("tabindex", "0");
    g.setAttribute("aria-label", node.label + change + files + (node.note ? `. ${node.note}` : ""));
    if (node.note) {
      const tip = document.createElementNS(SVG_NS, "title");
      tip.textContent = node.note;
      g.prepend(tip);
    }
    if (node.files.length === 0) {
      g.setAttribute("role", "img");
      return;
    }
    g.setAttribute("role", "button");
    g.classList.add("diagram-link");
    const activate = (): void => this.activate(node);
    g.addEventListener("click", activate);
    g.addEventListener("keydown", (e) => {
      if (e.key !== "Enter" && e.key !== " ") return;
      e.preventDefault();
      e.stopPropagation();
      activate();
    });
  }

  /** One file opens; several are listed in shown order, each opening its file (REQ-NAV-016). */
  private activate(node: DiagramNode): void {
    const [only] = node.files;
    if (node.files.length === 1 && only !== undefined) {
      this.host.open(only);
      return;
    }
    const rank = new Map(this.host.order().map((i, n) => [i, n]));
    const files = [...node.files].sort((a, b) => (rank.get(a) ?? Infinity) - (rank.get(b) ?? Infinity) || a - b);
    const list = h("ul", "diagram-file-list");
    for (const i of files) {
      const b = h("button", "diagram-file", this.state.files[i]!.path);
      b.addEventListener("click", () => this.host.open(i));
      const li = h("li");
      li.append(b);
      list.append(li);
    }
    const close = h("button", "btn diagram-files-close", "Close");
    close.addEventListener("click", () => {
      this.files.hidden = true;
      this.files.replaceChildren();
    });
    const head = h("div", "diagram-files-head");
    head.append(h("span", "", `Files in “${node.label}”`), close);
    this.files.replaceChildren(head, list);
    this.files.hidden = false;
    list.querySelector("button")?.focus();
  }
}

/**
 * Brings pele's SVG into the page. The page's Content Security Policy refuses style attributes in
 * markup, so the SVG is parsed in an inert document and its styles are applied through the DOM,
 * which the policy allows; the markup never runs, and pele escapes the text it draws.
 */
function adopt(svg: string): Element | null {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (root.namespaceURI !== SVG_NS || doc.querySelector("parsererror")) return null;
  const styles = [root, ...root.querySelectorAll("*")].map((el) => {
    const style = el.getAttribute("style");
    el.removeAttribute("style");
    return style;
  });
  const adopted = document.importNode(root, true);
  [adopted, ...adopted.querySelectorAll("*")].forEach((el, k) => {
    const style = styles[k];
    if (style && (el instanceof SVGElement)) el.style.cssText = style;
  });
  return adopted;
}

/** Styles an edge the agent marked and names the mark in its accessible name (REQ-NAV-018). */
function markEdge(g: SVGGElement, edge: DiagramEdge, d: Diagram): void {
  g.classList.add(`mark-${edge.change}`);
  g.setAttribute("role", "img");
  const label = edge.label ? ` "${edge.label}"` : "";
  g.setAttribute("aria-label", `Edge${label} from ${d.nodes[edge.from]!.label} to ${d.nodes[edge.to]!.label}, ${edge.change}`);
}

/** The key to the agent's marks: the three node styles and the two edge styles (REQ-NAV-018). */
function legend(): HTMLElement {
  const el = h("div", "diagram-legend");
  el.setAttribute("aria-label", "Change marks, as the agent claims them");
  const by = agentMark("Marks the agent drew; rvw does not check them");
  el.append(by);
  const item = (kind: string, word: string, swatch: SVGSVGElement): void => {
    const s = h("span", `diagram-legend-item mark-${kind}`);
    s.append(swatch, h("span", "", word));
    el.append(s);
  };
  for (const c of ["added", "removed", "modified"] as const) item(c, c, legendSwatch("node"));
  for (const c of ["added", "removed"] as const) item(c, `${c} link`, legendSwatch("edge"));
  return el;
}

/** What a legend swatch draws: a node's box or an edge's line. */
type SwatchKind = "node" | "edge";

function legendSwatch(kind: SwatchKind): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", `diagram-legend-swatch ${kind}`);
  svg.setAttribute("viewBox", "0 0 20 12");
  svg.setAttribute("aria-hidden", "true");
  if (kind === "node") {
    const box = document.createElementNS(SVG_NS, "rect");
    box.setAttribute("x", "1");
    box.setAttribute("y", "1");
    box.setAttribute("width", "18");
    box.setAttribute("height", "10");
    box.setAttribute("rx", "2");
    svg.append(box);
  } else {
    const line = document.createElementNS(SVG_NS, "path");
    line.setAttribute("d", "M1 6H19");
    svg.append(line);
  }
  return svg;
}

function flowIcon(): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", "diagram-icon");
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("aria-hidden", "true");
  for (const [x, y] of [[1.5, 2], [10.5, 2], [6, 10.5]] as const) {
    const box = document.createElementNS(SVG_NS, "rect");
    box.setAttribute("x", String(x));
    box.setAttribute("y", String(y));
    box.setAttribute("width", "4");
    box.setAttribute("height", "3.5");
    box.setAttribute("rx", "1");
    svg.append(box);
  }
  const path = document.createElementNS(SVG_NS, "path");
  path.setAttribute("d", "M5.5 3.75h5M3.5 5.5v2.5h4.5v2.5M12.5 5.5v2.5H8");
  svg.append(path);
  return svg;
}

/** The sidebar list of diagrams, above the file list in either order (REQ-NAV-014). */
export function diagramList(diagrams: readonly Diagram[], choose: (k: number) => void): { el: HTMLElement; mark: (k: number) => void } {
  const nav = h("nav", "diagram-list");
  nav.setAttribute("aria-label", "Diagrams");
  nav.append(h("div", "sidebar-group-head", "Diagrams"));
  const buttons = diagrams.map((d, k) => {
    const b = h("button", "diagram-item");
    b.append(flowIcon(), h("span", "diagram-item-title", d.title));
    b.title = d.note || d.title;
    b.addEventListener("click", () => choose(k));
    nav.append(b);
    return b;
  });
  const mark = (k: number): void => {
    buttons.forEach((b, n) => {
      if (n === k) b.setAttribute("aria-current", "true");
      else b.removeAttribute("aria-current");
    });
  };
  return { el: nav, mark };
}

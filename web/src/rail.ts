// The sidebar's views (the contract's Sidebar view): a rail of one button per view beside the panel
// of the chosen one. Which view is chosen is the page's to decide; the rail only shows it.

import { h, setLabel, setText, setTitle } from "./dom";

/** A sidebar view: the agent's diagrams, the interface changes, the package graph, or the changed files. */
export type SidebarView = "diagrams" | "interface" | "packages" | "files";

export interface RailEntry {
  readonly view: SidebarView;
  readonly label: string;
  readonly icon: SVGSVGElement;
  /** The view's panel; the rail hides every panel but the chosen one's. */
  readonly panel: HTMLElement;
}

export class Rail {
  readonly el: HTMLElement;
  private readonly tabs = new Map<SidebarView, { button: HTMLButtonElement; count: HTMLElement; panel: HTMLElement; label: string }>();

  constructor(entries: readonly RailEntry[], choose: (v: SidebarView) => void) {
    this.el = h("nav", "rail");
    this.el.setAttribute("role", "tablist");
    this.el.setAttribute("aria-label", "Sidebar views");
    this.el.setAttribute("aria-orientation", "vertical");
    for (const e of entries) {
      const button = h("button", "rail-item");
      button.setAttribute("role", "tab");
      button.dataset.view = e.view;
      setTitle(button, e.label);
      setLabel(button, e.label);
      e.panel.id = `panel-${e.view}`;
      e.panel.setAttribute("role", "tabpanel");
      setLabel(e.panel, e.label);
      button.setAttribute("aria-controls", e.panel.id);
      const count = h("span", "rail-count");
      count.setAttribute("aria-hidden", "true");
      e.icon.setAttribute("class", "rail-icon");
      e.icon.setAttribute("aria-hidden", "true");
      button.append(e.icon, count);
      button.addEventListener("click", () => choose(e.view));
      this.el.append(button);
      this.tabs.set(e.view, { button, count, panel: e.panel, label: e.label });
    }
    this.el.addEventListener("keydown", (ev) => {
      if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") return;
      const buttons = [...this.tabs.values()].map((t) => t.button);
      const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
      if (at < 0) return;
      ev.preventDefault();
      buttons[(at + (ev.key === "ArrowDown" ? 1 : buttons.length - 1)) % buttons.length]!.focus();
    });
  }

  /** Marks v chosen and shows its panel alone. */
  show(v: SidebarView): void {
    for (const [view, t] of this.tabs) {
      const on = view === v;
      t.button.setAttribute("aria-selected", String(on));
      t.button.tabIndex = on ? 0 : -1;
      t.panel.hidden = !on;
    }
  }

  /** Sets v's count, as shown under its icon, and its accessible name. */
  count(v: SidebarView, text: string, name: string): void {
    const t = this.tabs.get(v);
    if (!t) return;
    setText(t.count, text);
    setLabel(t.button, name);
  }

  /** The chosen view's button, which takes focus when the sidebar opens over the diff. */
  get current(): HTMLButtonElement | null {
    return [...this.tabs.values()].find((t) => t.button.getAttribute("aria-selected") === "true")?.button ?? null;
  }
}

const SVG_NS = "http://www.w3.org/2000/svg";

/** An outline icon drawn from one path, as the rail's icons are. */
export function pathIcon(d: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 16 16");
  const path = document.createElementNS(SVG_NS, "path");
  path.setAttribute("d", d);
  svg.append(path);
  return svg;
}

/** Braces: what callers of the code see. */
export const INTERFACE_ICON = "M5.5 2.5C4 2.5 4 3.5 4 5s-.5 2.5-1.5 3c1 .5 1.5 1.5 1.5 3s0 2.5 1.5 2.5M10.5 2.5c1.5 0 1.5 1 1.5 2.5s.5 2.5 1.5 3c-1 .5-1.5 1.5-1.5 3s0 2.5-1.5 2.5";
/** Two packages that a third one imports. */
export const PACKAGES_ICON = "M1.5 6h4.5v4h-4.5zM10 2h4.5v4H10zM10 10h4.5v4H10zM6 8c2.5 0 1.5-4 4-4M6 8c2.5 0 1.5 4 4 4";
/** A page with a folded corner. */
export const FILES_ICON = "M3.5 1.5h6l3 3v10h-9zM9.5 1.5v3h3M5.5 8h5M5.5 10.5h5";

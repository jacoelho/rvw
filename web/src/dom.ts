// Element construction and figure formatting shared by every view.

import { visible, visibleLine } from "./visible";

/** Sets el's text, with hidden characters marked; text is only ever set as text. */
export function setText(el: Element, text: string): void {
  el.textContent = visible(text);
}

/** A div showing one line of a file. */
export function codeLine(cls: string, line: string): HTMLDivElement {
  const el = h("div", cls);
  el.textContent = visibleLine(line) || " ";
  return el;
}

/** Appends text[from, to) to el, with hidden characters marked as they are within the whole text. */
export function appendText(el: Element, text: string, from?: number, to?: number): void {
  el.append(visible(text, from, to));
}

/** Sets el's tooltip, with hidden characters marked. */
export function setTitle(el: HTMLElement, text: string): void {
  el.title = visible(text);
}

/** Sets el's accessible name, with hidden characters marked. */
export function setLabel(el: Element, text: string): void {
  el.setAttribute("aria-label", visible(text));
}

/** A new element with an optional class and text. */
export function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text !== undefined) setText(el, text);
  return el;
}

/** A count with thousands separators, as every figure on the page shows it. */
export function count(n: number): string {
  return n.toLocaleString("en-US");
}

export const SVG_NS = "http://www.w3.org/2000/svg";

/**
 * The agent's mark: a sparkle on the agent's identity tint. It labels what the agent authored, such
 * as a review step, wherever a written chip would crowd a row. Without a label it is decoration
 * beside text that already names the agent.
 */
export function agentMark(label?: string): SVGSVGElement {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("class", "agent-mark");
  svg.setAttribute("viewBox", "0 0 16 16");
  if (label === undefined) {
    svg.setAttribute("aria-hidden", "true");
  } else {
    svg.setAttribute("role", "img");
    setLabel(svg, label);
    const title = document.createElementNS(SVG_NS, "title");
    setText(title, label);
    svg.append(title);
  }
  const box = document.createElementNS(SVG_NS, "rect");
  box.setAttribute("width", "16");
  box.setAttribute("height", "16");
  box.setAttribute("rx", "4");
  const star = document.createElementNS(SVG_NS, "path");
  star.setAttribute("d", "M8 3.5C8.5 6.2 9.8 7.5 12.5 8 9.8 8.5 8.5 9.8 8 12.5 7.5 9.8 6.2 8.5 3.5 8 6.2 7.5 7.5 6.2 8 3.5Z");
  svg.append(box, star);
  return svg;
}

/** A button that runs an action. */
export function action(label: string, run: () => void, cls = "btn"): HTMLButtonElement {
  const button = h("button", cls, label);
  button.addEventListener("click", run);
  return button;
}

/** Makes Enter and Space run what a click on el runs. */
export function onPress(el: SVGElement, run: () => void): void {
  el.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault();
    e.stopPropagation();
    run();
  });
}

/** Files in the order the file list shows them; those it leaves out come last. */
export function inShownOrder(files: readonly number[], order: readonly number[]): number[] {
  const rank = new Map(order.map((i, n) => [i, n]));
  return [...files].sort((a, b) => (rank.get(a) ?? Infinity) - (rank.get(b) ?? Infinity) || a - b);
}

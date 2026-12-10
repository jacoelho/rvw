// Element construction and figure formatting shared by every view.

/** A new element with an optional class and text; text is only ever set as text. */
export function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  if (text !== undefined) el.textContent = text;
  return el;
}

/** A count with thousands separators, as every figure on the page shows it. */
export function count(n: number): string {
  return n.toLocaleString("en-US");
}

const SVG_NS = "http://www.w3.org/2000/svg";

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
    svg.setAttribute("aria-label", label);
    const title = document.createElementNS(SVG_NS, "title");
    title.textContent = label;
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

import type { Diagram } from "./api";
import { visible } from "./visible.ts";

/**
 * The longest flowchart text a diagram can make: 60 nodes and 150 edges whose labels hold 100
 * bytes (REQ-CMT-017), each at most 17 entity characters: a hidden character of 2 bytes is written as
 * the 8 characters of its mark. The rest is room for the syntax around them.
 */
export const MAX_FLOWCHART_CHARS = 400_000;

/**
 * Writes d as the Mermaid flowchart pele draws (REQ-NAV-015). Node k is n<k>, whatever the seed
 * named it, and every character of seed text is a character entity, so no seed text is read as
 * flowchart syntax.
 */
export function flowchartText(d: Diagram): string {
  const lines = ["flowchart LR"];
  d.nodes.forEach((n, k) => {
    const files = n.files.length === 0 ? "" : `<br>${entities(fileCount(n.files.length))}`;
    lines.push(`  n${k}["${entities(n.label)}${files}"]`);
  });
  for (const e of d.edges) {
    const label = e.label === "" ? "" : `|"${entities(e.label)}"|`;
    lines.push(`  n${e.from} -->${label} n${e.to}`);
  }
  return lines.join("\n");
}

/**
 * The node indexes an edge joins, from a drawn edge's data-id, or undefined for any other element.
 * A diagram joins two nodes at most once (REQ-CMT-017), so the pair names one edge.
 */
export function edgeEnds(dataId: string | undefined): readonly [number, number] | undefined {
  const m = /^L_n(\d+)_n(\d+)_\d+$/.exec(dataId ?? "");
  return m ? [Number(m[1]), Number(m[2])] : undefined;
}

/** The node index of a drawn node's data-id, or undefined for any other element. */
export function nodeIndex(dataId: string | undefined): number | undefined {
  const m = /^n(\d+)$/.exec(dataId ?? "");
  return m ? Number(m[1]) : undefined;
}

export function fileCount(n: number): string {
  return n === 1 ? "1 file" : `${n} files`;
}

function entities(s: string): string {
  let out = "";
  for (const c of visible(s)) out += `#${c.codePointAt(0)};`;
  return out;
}

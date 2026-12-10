// The changed-file list as rows: in Agent order the agent's review steps, then "Other changes";
// the tree with its filter, vendored directories, generated-file groups and the round groups
// (reviewed unchanged, whitespace only) last. arrangement.ts decides what goes where and the order;
// this renders it. Rows are virtual.

import { arrange, type Dir, type FileOrder } from "./arrangement";
import { agentMark, count as fmt, h } from "./dom";
import { fileIcon, folderIcon } from "./fileicon";
import { VirtualList } from "./scroller";
import type { State } from "./state";

const ROW_HEIGHT = 28;

type TreeRow =
  | { kind: "dir"; key: string; name: string; depth: number; collapsed: boolean; vendored: boolean; count: number }
  /** A directory's generated files, collapsed into one row. */
  | { kind: "generated"; key: string; depth: number; collapsed: boolean; count: number }
  /** A round group: files set apart at the end of the tree, with their directories. */
  | { kind: "round"; key: string; label: string; depth: number; collapsed: boolean; count: number }
  | { kind: "step"; key: string; step: number; depth: number; count: number }
  /** A step's note, on the line below its title; not a tree-row, it is not selectable. */
  | { kind: "note"; step: number; depth: number }
  | { kind: "other"; depth: number }
  /** The rule between the tree and the round groups; not a tree-row, it is not selectable. */
  | { kind: "sep"; depth: number }
  | { kind: "file"; i: number; name: string; depth: number };

/** Key suffix of a generated group row; a NUL never occurs in a path, so it cannot collide. */
const GENERATED_KEY = "\0generated";

/** Key prefix of a step row; a NUL never occurs in a path, so it cannot collide. */
const STEP_KEY = "\0step";

export class FileTree {
  private readonly list: VirtualList;
  private rows: TreeRow[] = [];
  private filter = "";
  /** The human's collapse choice per directory key; a directory without one follows its default. */
  private readonly toggled = new Map<string, boolean>();
  /** The same for vendored and generated rows while filtering; a new filter clears it, so matches show. */
  private filterToggled = new Map<string, boolean>();
  private selected = -1;
  private ordering: FileOrder;
  private fileOrder: readonly number[] = [];
  /** Every file in shown order, whatever the filter. */
  private allOrder: readonly number[] = [];
  /** Files below a collapsed vendored directory or generated group. */
  private folded = new Set<number>();
  /** Each file's directory keys, outermost first. */
  private dirsOf = new Map<number, string[]>();
  /** The files below each directory or generated group row, by row key. */
  private members = new Map<string, number[]>();
  /** Comment counts by file index, recomputed on each render pass. */
  private comments = new Map<number, number>();

  constructor(
    private readonly el: HTMLElement,
    private readonly state: State,
    private readonly onSelect: (i: number) => void,
    /** Sets the viewed mark of files below a directory or group row, as one change. */
    private readonly onViewed: (files: number[], viewed: boolean) => void,
    order: FileOrder,
  ) {
    this.ordering = state.steps.length > 0 ? order : "tree";
    this.list = new VirtualList(el, ROW_HEIGHT);
    el.addEventListener("click", (e) => {
      const row = e.target instanceof Element ? e.target.closest<HTMLElement>("[data-row]") : null;
      if (!row) return;
      const r = this.rows[Number(row.dataset["row"])];
      if (!r || r.kind === "sep" || r.kind === "other" || r.kind === "note") return;
      if (e.target instanceof HTMLInputElement) {
        // The box shows the state the server saved; it changes when the save lands.
        e.preventDefault();
        const files = r.kind === "file" ? [r.i] : (this.members.get(r.key) ?? []);
        const anyClear = files.some((i) => !this.state.viewed.has(i));
        if (files.length > 0) this.onViewed(files, anyClear);
        return;
      }
      if (r.kind === "step") return;
      if (r.kind !== "file") {
        const hides = r.kind !== "dir" || r.vendored;
        (hides && this.filter ? this.filterToggled : this.toggled).set(r.key, !r.collapsed);
        this.rebuild();
      } else {
        this.onSelect(r.i);
      }
    });
    this.rebuild();
  }

  setFilter(text: string): void {
    this.filter = text.toLowerCase();
    this.filterToggled = new Map();
    this.rebuild();
  }

  /** Selects file i; with reveal, it also expands the directories that hide it. */
  select(i: number, reveal = true): void {
    this.selected = i;
    if (reveal && !this.rows.some((r) => r.kind === "file" && r.i === i)) {
      for (const key of this.dirsOf.get(i) ?? []) {
        this.toggled.set(key, false);
        this.filterToggled.set(key, false);
      }
      this.rebuild();
    }
    this.list.refresh();
    const at = this.rows.findIndex((r) => r.kind === "file" && r.i === i);
    if (at >= 0) this.list.scrollToIndex(at);
  }

  /** Shows the agent's review steps or the tree; the selected file keeps its place on screen. */
  setOrder(order: FileOrder): void {
    this.ordering = this.state.steps.length > 0 ? order : "tree";
    this.regroup(true);
  }

  /** File indexes in shown order, honouring the filter but not collapsed directories. */
  order(): readonly number[] {
    return this.fileOrder;
  }

  /** Every file index in shown order, ignoring the filter. */
  fullOrder(): readonly number[] {
    return this.allOrder;
  }

  /** Reports whether file i is below a collapsed vendored directory, generated group or round group; next and previous file skip it. */
  isFolded(i: number): boolean {
    return this.folded.has(i);
  }

  refresh(): void {
    this.countComments();
    this.list.refresh();
  }

  private countComments(): void {
    this.comments = this.state.commentsByFile();
    this.el.classList.toggle("no-comments", this.comments.size === 0);
  }

  /**
   * Rebuilds the rows after the generated or whitespace marks arrive, or the round groups change. The selected file keeps its place on screen
   * while rows around it regroup; with reveal, a selected file in a collapsed group expands it.
   */
  regroup(reveal: boolean): void {
    const rowOf = (): number => this.rows.findIndex((r) => r.kind === "file" && r.i === this.selected);
    const before = rowOf();
    const offset = before * ROW_HEIGHT - this.el.scrollTop;
    this.rebuild();
    if (this.selected < 0) return;
    if (reveal && rowOf() < 0) {
      for (const key of this.dirsOf.get(this.selected) ?? []) {
        this.toggled.set(key, false);
        this.filterToggled.set(key, false);
      }
      this.rebuild();
    }
    const after = rowOf();
    if (before >= 0 && after >= 0) this.el.scrollTop = Math.max(0, after * ROW_HEIGHT - offset);
    else if (after >= 0) this.list.scrollToIndex(after);
    this.list.refresh();
  }

  private rebuild(): void {
    const steps = this.ordering === "agent" ? this.state.steps : [];
    const a = arrange(this.state, steps, this.filter);
    const rows: TreeRow[] = [];
    const folded = new Set<number>();
    const dirsOf = new Map<number, string[]>();
    const walk = (d: Dir, depth: number, prefix: string, dirs: string[], shown: boolean, inFolded: boolean): void => {
      for (const sub of d.dirs.values()) {
        // Collapse chains of single-child directories into one row. A vendored directory is a row
        // of its own: a chain neither runs into it nor out of it, so its key is its path.
        let name = sub.name;
        let node = sub;
        while (!node.vendored && node.files.length === 0 && node.generated.length === 0 && node.dirs.size === 1) {
          const [next] = node.dirs.values();
          if (!next || next.vendored) break;
          node = next;
          name += "/" + node.name;
        }
        const key = prefix + name;
        // A vendored directory starts collapsed. While filtering it starts expanded whatever the
        // human chose before, so matches stay visible.
        const collapsed =
          node.vendored && this.filter ? (this.filterToggled.get(key) ?? false) : (this.toggled.get(key) ?? node.vendored);
        if (shown) rows.push({ kind: "dir", key, name, depth, collapsed, vendored: node.vendored, count: node.count });
        walk(node, depth + 1, key + "/", [...dirs, key], shown && !collapsed, inFolded || (collapsed && node.vendored));
      }
      const file = (f: { i: number; name: string }, fileDepth: number, fileDirs: string[], fileShown: boolean, fileFolded: boolean): void => {
        dirsOf.set(f.i, fileDirs);
        if (fileFolded) folded.add(f.i);
        if (fileShown) rows.push({ kind: "file", i: f.i, name: f.name, depth: fileDepth });
      };
      for (const f of d.files) file(f, depth, dirs, shown, inFolded);
      if (d.generated.length > 0) {
        // Same defaults as a vendored directory: collapsed, but expanded while filtering.
        const key = prefix + GENERATED_KEY;
        const collapsed = this.filter ? (this.filterToggled.get(key) ?? false) : (this.toggled.get(key) ?? true);
        if (shown) rows.push({ kind: "generated", key, depth, collapsed, count: d.generated.length });
        for (const f of d.generated) file(f, depth + 1, [...dirs, key], shown && !collapsed, inFolded || collapsed);
      }
    };
    for (const s of a.steps) {
      const key = `${STEP_KEY}${s.step}`;
      rows.push({ kind: "step", key, step: s.step, depth: 0, count: s.files.length });
      if (this.state.steps[s.step]!.note) rows.push({ kind: "note", step: s.step, depth: 0 });
      for (const i of s.files) {
        dirsOf.set(i, [key]);
        rows.push({ kind: "file", i, name: this.state.files[i]!.path, depth: 0 });
      }
    }
    if (a.steps.length > 0 && (a.tree.dirs.size > 0 || a.tree.files.length > 0 || a.tree.generated.length > 0 || a.rounds.length > 0)) {
      rows.push({ kind: "other", depth: 0 });
    }
    walk(a.tree, 0, "", [], true, false);
    a.rounds.forEach(({ key, label, dir, count }, g) => {
      if (g === 0) rows.push({ kind: "sep", depth: 0 });
      // Collapsed by default, expanded while filtering (REQ-NAV-008), like a generated group.
      const collapsed = this.filter ? (this.filterToggled.get(key) ?? false) : (this.toggled.get(key) ?? true);
      rows.push({ kind: "round", key, label, depth: 0, collapsed, count });
      walk(dir, 1, key + "/", [key], !collapsed, collapsed);
    });
    this.rows = rows;
    this.fileOrder = a.order;
    this.allOrder = this.filter ? arrange(this.state, steps, "").order : a.order;
    this.folded = folded;
    this.dirsOf = dirsOf;
    const members = new Map<string, number[]>();
    for (const [i, keys] of dirsOf) {
      for (const k of keys) {
        const m = members.get(k);
        if (m) m.push(i);
        else members.set(k, [i]);
      }
    }
    this.members = members;
    this.countComments();
    this.list.setSource({
      count: () => this.rows.length,
      variable: () => false,
      key: (i) => String(i),
      // The tree keeps the selected row in place itself (regroup).
      id: (i) => String(i),
      render: (i) => this.renderRow(i),
    });
  }

  private renderRow(n: number): HTMLElement {
    const r = this.rows[n]!;
    if (r.kind === "sep") {
      const sep = h("div", "tree-sep");
      sep.setAttribute("role", "separator");
      return sep;
    }
    if (r.kind === "note") {
      const note = h("div", "tree-note");
      const text = this.state.steps[r.step]!.note;
      note.append(h("span", "step-note", text));
      note.title = text;
      return note;
    }
    if (r.kind === "other") {
      const other = h("div", "tree-row tree-other");
      other.append(h("span", "tree-name tree-hidden-label", "Other changes"));
      other.title = "Files no review step shows, in the tree";
      return other;
    }
    const row = h("div", "tree-row");
    row.dataset["row"] = String(n);
    row.style.paddingLeft = `${8 + r.depth * 14}px`;
    if (r.kind !== "file") {
      row.classList.add("tree-dir");
      const twisty = h("span", r.kind !== "step" && r.collapsed ? "tree-twisty collapsed" : "tree-twisty");
      const label = (kind: string): string => `${kind} · ${r.count} ${r.count === 1 ? "file" : "files"}`;
      // The title carries the full text of a name or label truncated by a narrow sidebar.
      if (r.kind === "step") {
        const step = this.state.steps[r.step]!;
        row.classList.add("tree-step");
        row.title = step.title;
        const mark = agentMark("Agent's review step");
        mark.classList.add("step-agent");
        row.append(mark, h("span", "tree-name step-title", step.title));
      } else if (r.kind === "generated") {
        row.classList.add("tree-group");
        row.title = label("generated");
        row.append(twisty, h("span", "tree-name tree-hidden-label", row.title));
      } else if (r.kind === "round") {
        row.classList.add("tree-round");
        row.title = `${r.label} (${r.count})`;
        row.append(twisty, h("span", "tree-name tree-hidden-label", row.title));
      } else {
        row.title = r.vendored ? `${r.key}/ · ${label("vendored")}` : `${r.key}/`;
        row.append(twisty, folderIcon(!r.collapsed), h("span", "tree-name", r.name + "/"));
        if (r.vendored) row.append(h("span", "tree-meta tree-hidden-label", label("vendored")));
      }
      // A collapsed row shows its hidden files' comments in the file rows' comment column. The
      // slots are always present, so the row's label does not shift when it is toggled.
      let n = 0;
      if (r.kind !== "step" && r.collapsed) for (const i of this.members.get(r.key) ?? []) n += this.comments.get(i) ?? 0;
      const files = this.members.get(r.key) ?? [];
      const all = files.length > 0 && files.every((i) => this.state.viewed.has(i));
      const meta = h("span", "tree-meta");
      if (this.state.lastReviewAt !== undefined) meta.append(h("span", "rtag"));
      meta.append(commentSlot(n), viewedBox(all, all ? "Clear viewed below" : "Mark viewed below", row.title));
      row.append(meta);
      return row;
    }
    const f = this.state.files[r.i]!;
    if (r.i === this.selected) row.classList.add("selected");
    if (this.state.viewed.has(r.i)) row.classList.add("viewed");
    row.title = f.renamedFrom !== undefined ? `${f.renamedFrom} → ${f.path}` : f.path;
    // A modification is the ordinary case; only the other change letters are worth a mark.
    row.append(h("span", `tree-status st-${f.status}`, f.status === "M" ? "" : f.status), fileIcon(f.path));
    const slash = r.name.lastIndexOf("/");
    row.append(h("span", "tree-name", r.name.slice(slash + 1)));
    if (slash >= 0) row.append(h("span", "tree-path", r.name.slice(0, slash)));
    // Every slot is always rendered, empty when it has nothing to show, so columns line up across rows.
    const meta = h("span", "tree-meta");
    const add = h("span", "cnt add");
    const del = h("span", "cnt del");
    const count = this.state.counts.get(r.i);
    if (count && (count.binary || (count.added === 0 && count.deleted === 0))) {
      add.textContent = count.binary ? "bin" : "0";
      add.classList.add("plain");
    } else if (count) {
      if (count.added > 0) add.textContent = `+${fmt(count.added)}`;
      if (count.deleted > 0) del.textContent = `−${fmt(count.deleted)}`;
    }
    // The state-tag column shows only once there was an earlier review.
    if (this.state.lastReviewAt !== undefined) meta.append(roundTag(this.state, r.i));
    meta.append(add, del, commentSlot(this.comments.get(r.i) ?? 0));
    const viewed = this.state.viewed.has(r.i);
    meta.append(viewedBox(viewed, viewed ? "Clear viewed" : "Mark viewed", row.title));
    row.append(meta);
    return row;
  }
}

/** A row's viewed checkbox; one control for file and directory rows, so both read alike. */
function viewedBox(checked: boolean, title: string, name: string): HTMLElement {
  const box = document.createElement("input");
  box.type = "checkbox";
  box.className = "view-check";
  box.checked = checked;
  box.title = title;
  box.setAttribute("aria-label", `${title}: ${name}`);
  const slot = h("span", "tree-viewed");
  slot.append(box);
  return slot;
}

/** File i's round tag: what changed since the last review, or why it is grouped as it is. */
function roundTag(s: State, i: number): HTMLElement {
  const tag = h("span", "rtag");
  if (!s.files[i]?.round) return tag;
  const set = (text: string, title: string): HTMLElement => {
    tag.textContent = text;
    tag.title = title;
    return tag;
  };
  const base = s.baseChanged(i);
  if (s.changedSince(i)) {
    return base ? set("Δ base", "Changed since review; base changed") : set("Δ", "Changed since review");
  }
  if (base) return set("base", "Base changed");
  if (s.reviewedWithWhitespaceHidden(i)) return set("ws", "Reviewed with whitespace hidden");
  return tag;
}

const SVG_NS = "http://www.w3.org/2000/svg";

/** The comment-count slot: a monochrome bubble and the count, or empty when there are none. */
function commentSlot(n: number): HTMLElement {
  const slot = h("span", "tree-comments");
  if (n === 0) return slot;
  slot.setAttribute("role", "img");
  slot.setAttribute("aria-label", `${n} ${n === 1 ? "comment" : "comments"}`);
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("aria-hidden", "true");
  const path = document.createElementNS(SVG_NS, "path");
  path.setAttribute("d", "M2 2.5h12a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1H7l-3 3v-3H2a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1z");
  svg.append(path);
  const count = h("span", "", String(n));
  count.setAttribute("aria-hidden", "true");
  slot.append(svg, count);
  return slot;
}

// The changed-file list as rows. The server decides what goes where and in which order
// (REQ-NAV-011, REQ-NAV-013); this renders its rows, adds a step's note and the rule over the round
// groups, and keeps what the human collapsed. Rows are virtual.

import type { Arrangement, GroupKind } from "./api";
import { agentMark, count as fmt, h, setLabel, setText, setTitle } from "./dom";
import { fileIcon, folderIcon } from "./fileicon";
import { VirtualList } from "./scroller";
import type { State } from "./state";

const ROW_HEIGHT = 28;

type FoldKind = "dir" | GroupKind;

/** A row the human can collapse. */
interface FoldRow {
  readonly kind: FoldKind;
  readonly key: string;
  readonly label: string;
  /** The directories from the root to this row: a directory's label names only its own part. */
  readonly path: string;
  readonly depth: number;
  readonly count: number;
  readonly collapsed: boolean;
}

interface StepRow {
  readonly kind: "step";
  readonly key: string;
  readonly label: string;
  readonly depth: number;
  /** The index in the session's steps. */
  readonly step: number;
}

/** A row that contains the deeper rows after it. */
type HoldingRow = FoldRow | StepRow;

type TreeRow =
  | HoldingRow
  /** A step's note, on the line below its title; not a tree-row, it is not selectable. */
  | { kind: "note"; step: number }
  | { kind: "other"; label: string }
  /** The rule between the tree and the round groups; not a tree-row, it is not selectable. */
  | { kind: "sep" }
  | { kind: "file"; i: number; name: string; depth: number };

export class FileTree {
  private readonly list: VirtualList;
  private rows: TreeRow[] = [];
  private filter = "";
  /** The human's collapse choice per directory key; a directory without one follows its default. */
  private readonly toggled = new Map<string, boolean>();
  /** The same for vendored and generated rows while filtering; a new filter clears it, so matches show. */
  private filterToggled = new Map<string, boolean>();
  private selected = -1;
  private fileOrder: readonly number[] = [];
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
    private arrangement: Arrangement,
  ) {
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
        (r.kind !== "dir" && this.filter ? this.filterToggled : this.toggled).set(r.key, !r.collapsed);
        this.rebuild();
      } else {
        this.onSelect(r.i);
      }
    });
    this.rebuild();
  }

  /** Shows the arrangement the server made for filter. */
  showFiltered(a: Arrangement, filter: string): void {
    this.take(a, filter);
    this.rebuild();
  }

  private take(a: Arrangement, filter: string): void {
    if (filter !== this.filter) this.filterToggled = new Map();
    this.filter = filter;
    this.arrangement = a;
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

  /** File indexes in shown order, honouring the filter but not collapsed directories. */
  order(): readonly number[] {
    return this.fileOrder;
  }

  /** Every file index in shown order, ignoring the filter. */
  fullOrder(): readonly number[] {
    return this.arrangement.order;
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
   * Shows an arrangement that places files otherwise, made for filter. The selected file keeps its
   * place on screen while rows around it regroup; with reveal, a selected file in a collapsed group
   * expands it.
   */
  regroup(a: Arrangement, filter: string, reveal: boolean): void {
    const rowOf = (): number => this.rows.findIndex((r) => r.kind === "file" && r.i === this.selected);
    const before = rowOf();
    const offset = before * ROW_HEIGHT - this.el.scrollTop;
    this.take(a, filter);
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
    const rows: TreeRow[] = [];
    const order: number[] = [];
    const folded = new Set<number>();
    const dirsOf = new Map<number, string[]>();
    /** The rows that contain the one at hand, outermost first. */
    let within: HoldingRow[] = [];
    let rounds = false;
    for (const r of this.arrangement.rows) {
      within = within.filter((w) => w.depth < r.depth);
      const shown = !within.some((w) => w.kind !== "step" && w.collapsed);
      switch (r.kind) {
        case "step": {
          const row: StepRow = { kind: r.kind, key: r.key, label: r.label, depth: r.depth, step: r.step };
          rows.push(row);
          if (this.state.steps[r.step]!.note) rows.push({ kind: "note", step: r.step });
          within.push(row);
          break;
        }
        case "other":
          rows.push({ kind: r.kind, label: r.label });
          break;
        case "file": {
          order.push(r.file);
          dirsOf.set(r.file, within.map((w) => w.key));
          if (within.some((w) => w.kind !== "step" && w.kind !== "dir" && w.collapsed)) folded.add(r.file);
          // A step's files line up with its title.
          if (shown) rows.push({ kind: r.kind, i: r.file, name: r.label, depth: within[0]?.kind === "step" ? 0 : r.depth });
          break;
        }
        default: {
          const { kind, key, label, depth, count } = r;
          // A group starts collapsed, and expanded under a filter whatever the human chose before, so
          // matches stay visible.
          const toggled = kind !== "dir" && this.filter ? this.filterToggled : this.toggled;
          const collapsed = toggled.get(key) ?? (r.kind !== "dir" && r.collapsed);
          const dirs = within.filter((w) => w.kind === "dir" || w.kind === "vendored").map((w) => w.label);
          const row: FoldRow = { kind, key, label, path: [...dirs, label].join("/"), depth, count, collapsed };
          if (kind === "round" && !rounds) {
            rounds = true;
            rows.push({ kind: "sep" });
          }
          if (shown) rows.push(row);
          within.push(row);
        }
      }
    }
    this.rows = rows;
    this.fileOrder = order;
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
      setTitle(note, text);
      return note;
    }
    if (r.kind === "other") {
      const other = h("div", "tree-row tree-other");
      other.append(h("span", "tree-name tree-hidden-label", r.label));
      other.title = "Files no review step shows, in the tree";
      return other;
    }
    const row = h("div", "tree-row");
    row.dataset["row"] = String(n);
    row.style.paddingLeft = `${8 + r.depth * 14}px`;
    if (r.kind !== "file") {
      row.classList.add("tree-dir");
      const twisty = h("span", r.kind !== "step" && r.collapsed ? "tree-twisty collapsed" : "tree-twisty");
      // The title carries the full text of a name or label truncated by a narrow sidebar.
      if (r.kind === "step") {
        row.classList.add("tree-step");
        setTitle(row, r.label);
        const mark = agentMark("Agent's review step");
        mark.classList.add("step-agent");
        row.append(mark, h("span", "tree-name step-title", r.label));
      } else if (r.kind === "generated") {
        row.classList.add("tree-group");
        setTitle(row, `generated · ${filesIn(r.count)}`);
        row.append(twisty, h("span", "tree-name tree-hidden-label", row.title));
      } else if (r.kind === "round") {
        row.classList.add("tree-round");
        setTitle(row, `${r.label} (${r.count})`);
        row.append(twisty, h("span", "tree-name tree-hidden-label", row.title));
      } else {
        setTitle(row, r.kind === "vendored" ? `${r.path}/ · vendored · ${filesIn(r.count)}` : `${r.path}/`);
        row.append(twisty, folderIcon(!r.collapsed), h("span", "tree-name", r.label + "/"));
        if (r.kind === "vendored") row.append(h("span", "tree-meta tree-hidden-label", `vendored · ${filesIn(r.count)}`));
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
    setTitle(row, f.renamedFrom !== undefined ? `${f.renamedFrom} → ${f.path}` : f.path);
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
      setText(add, count.binary ? "bin" : "0");
      add.classList.add("plain");
    } else if (count) {
      if (count.added > 0) setText(add, `+${fmt(count.added)}`);
      if (count.deleted > 0) setText(del, `−${fmt(count.deleted)}`);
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

function filesIn(n: number): string {
  return `${n} ${n === 1 ? "file" : "files"}`;
}

/** A row's viewed checkbox; one control for file and directory rows, so both read alike. */
function viewedBox(checked: boolean, title: string, name: string): HTMLElement {
  const box = document.createElement("input");
  box.type = "checkbox";
  box.className = "view-check";
  box.checked = checked;
  setTitle(box, title);
  setLabel(box, `${title}: ${name}`);
  const slot = h("span", "tree-viewed");
  slot.append(box);
  return slot;
}

/** File i's round tag: what changed since the last review, or why it is grouped as it is. */
function roundTag(s: State, i: number): HTMLElement {
  const tag = h("span", "rtag");
  if (!s.files[i]?.round) return tag;
  const set = (text: string, title: string): HTMLElement => {
    setText(tag, text);
    setTitle(tag, title);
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
  setLabel(slot, `${n} ${n === 1 ? "comment" : "comments"}`);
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

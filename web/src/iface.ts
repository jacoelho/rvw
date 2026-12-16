import { Superseded, type Api, type Association, type Derivation, type DetailQuery, type DerivedChange, type Impact, type InterfaceQuote, type InterfaceRange, type InterfaceRow, type InterfaceStatus, type PageQuery, type ReportFilter, type ScopeFilter, type Side } from "./api";
import { agentMark, count, h } from "./dom";
import type { Step } from "./fileview";
import { VirtualList } from "./scroller";
import type { State } from "./state";

export type InterfaceApi = Pick<Api, "interfaceQuotes" | "derived" | "derivedQuotes">;

export interface InterfaceHost {
  open(file: number, side: Side, line: number): void;
  choose(key: InterfaceKey): void;
  failed(err: unknown): void;
}

type QuoteState = InterfaceQuote | "failed";
type QuotedBlock = { side: Side; range: InterfaceRange; el: HTMLElement };
type QuoteRead = { body: HTMLElement; index: number; agent: boolean; blocks: QuotedBlock[] };
type Slot = "rows" | "matches" | ScopeFilter;
type PageRead = { slot: Slot; query: PageQuery; target: HTMLElement; publish(page: Derivation): void };
export type InterfaceKey = `${InterfaceRow["kind"]}:${number}`;
type Jump = "first" | "last";

const STATUSES: readonly InterfaceStatus[] = ["added", "removed", "modified"];
const IMPACTS: readonly Impact[] = ["breaking", "additive", "compatible"];
const PAGE_SIZE = 40;

function action(label: string, run: () => void, cls = "btn"): HTMLButtonElement {
  const button = h("button", cls, label);
  button.addEventListener("click", run);
  return button;
}

function rowKey(r: InterfaceRow): InterfaceKey {
  return `${r.kind}:${r.index}`;
}

function matchCount(n: number): string {
  return n === 1 ? "1 matching declaration" : `${count(n)} matching declarations`;
}

export class InterfaceView {
  readonly el = h("section", "diagram-view interface-view");
  readonly index = h("div", "interface-index");
  private readonly head = h("div", "diagram-head interface-head");
  private readonly summary = h("div", "interface-summary");
  private readonly controls = h("div", "interface-controls");
  private readonly notice = h("div", "interface-notice");
  private readonly list = new VirtualList(h("div", "interface-rows"), 0, 160);
  private readonly indexList = new VirtualList(this.index, 28);
  private readonly pending = new Map<Slot, PageRead>();
  private readonly quotes = new WeakMap<HTMLElement, QuoteRead>();
  private pageRead: { slot: Slot; ctl: AbortController } | null = null;
  private quoteRead: AbortController | null = null;
  private stopped = false;
  private rows: readonly InterfaceRow[];
  private page: Derivation | null = null;
  private filter: ReportFilter = "all";
  private pkg = "";
  private previous: readonly number[] = [];
  private chosen: InterfaceKey | null = null;
  private readonly keys = new WeakMap<Element, InterfaceKey>();
  private drawn = false;
  private back: { key: InterfaceKey; button: number; scroll: number; index: number } | null = null;

  constructor(
    private readonly state: State,
    private readonly api: InterfaceApi,
    private readonly host: InterfaceHost,
    private readonly counted: (n: number | null) => void,
  ) {
    this.el.hidden = true;
    this.el.tabIndex = -1;
    this.el.setAttribute("aria-label", "Interface changes");
    this.list.el.setAttribute("role", "list");
    this.notice.setAttribute("role", "status");
    this.head.append(this.summary, this.controls, this.notice);
    this.el.append(this.head, this.list.el);
    this.index.setAttribute("role", "group");
    this.index.setAttribute("aria-label", "Interface changes by name");
    this.rows = state.interfaceChanges.map((_, index) => ({ kind: "agent", index, matches: 0 }));
    this.drawIndex();
    this.counted(state.derives ? null : this.rows.length);
    this.drawSummary(null);
    this.derivationChanged();
  }

  get shown(): boolean {
    return !this.el.hidden;
  }

  show(): void {
    this.el.hidden = false;
    if (!this.drawn) this.drawRows();
    this.fetchQuotes();
  }

  hide(): void {
    this.el.hidden = true;
    this.quoteRead?.abort();
  }

  stop(): void {
    this.stopped = true;
    this.pending.clear();
    this.pageRead?.ctl.abort();
    this.quoteRead?.abort();
  }

  restore(): void {
    const back = this.back;
    if (!back) return;
    this.back = null;
    const i = this.rows.findIndex((r) => rowKey(r) === back.key);
    if (i < 0) return;
    this.list.scrollToIndex(i);
    this.list.el.scrollTop = back.scroll;
    this.index.scrollTop = back.index;
    const row = this.list.element(i);
    (row?.querySelectorAll<HTMLButtonElement>("button.interface-open")[back.button] ?? row)?.focus({ preventScroll: true });
  }

  reveal(key: InterfaceKey): void {
    this.show();
    const i = this.rows.findIndex((r) => rowKey(r) === key);
    if (i < 0) return;
    this.chosen = key;
    this.indexList.refresh();
    this.indexList.scrollToIndex(i);
    this.list.scrollToIndex(i, "start");
    requestAnimationFrame(() => {
      if (this.shown && this.rows[i] && rowKey(this.rows[i]) === key) this.list.element(i)?.focus({ preventScroll: true });
    });
  }

  private drawIndex(): void {
    const rows = this.rows;
    this.indexList.setSource({
      count: () => rows.length,
      variable: () => false,
      key: (i) => rowKey(rows[i]!),
      id: (i) => rowKey(rows[i]!),
      render: (i) => {
        const r = rows[i]!;
        const c = r.kind === "agent" ? this.state.interfaceChanges[r.index]! : r;
        const name = "name" in c ? c.name : c.package;
        const status = "status" in c ? c.status : "diagnostic";
        const label = r.kind === "derived" ? `${name} in ${r.package}` : name;
        const b = action("", () => this.host.choose(rowKey(r)), "interface-index-item");
        this.keys.set(b, rowKey(r));
        b.setAttribute("aria-label", `${label}, ${status}${r.kind === "agent" ? "" : ", " + r.verdict}`);
        b.title = label;
        if (rowKey(r) === this.chosen) b.setAttribute("aria-current", "true");
        b.append(h("code", "", name));
        if (r.kind === "agent" && this.state.derives) b.append(agentMark("Agent's entry"));
        b.append(h("span", "interface-index-status", status));
        if (r.kind !== "agent" && r.verdict === "breaking") b.append(h("span", "interface-index-breaking", "breaking"));
        return b;
      },
    });
  }

  derivationChanged(): void {
    if (!this.state.derives || this.state.derivation === "running" || this.stopped) return;
    this.select("all");
  }

  private cancel(slot: Slot): void {
    this.pending.delete(slot);
    if (this.pageRead?.slot === slot) this.pageRead.ctl.abort();
  }

  private request(read: PageRead): void {
    this.cancel(read.slot);
    this.pending.set(read.slot, read);
    void this.fetchPage();
  }

  private async fetchPage(): Promise<void> {
    if (this.pageRead || this.stopped) return;
    for (const [slot, read] of this.pending) {
      this.pending.delete(slot);
      const { target, query } = read;
      if (slot === "matches" && !target.isConnected) continue;
      const ctl = new AbortController();
      this.pageRead = { slot, ctl };
      target.replaceChildren("Loading…");
      try {
        const result = await this.api.derived(query, this.state.files, this.state.interfaceChanges.length, ctl.signal);
        if (!ctl.signal.aborted && target.isConnected) {
          target.replaceChildren();
          read.publish(result);
        }
      } catch (err) {
        if (!ctl.signal.aborted && target.isConnected) {
          if (err instanceof Superseded) this.host.failed(err);
          else {
            const why = err instanceof Error ? err.message : String(err);
            target.replaceChildren(`Could not read this page. ${why} `, action("Retry", () => this.request(read)));
          }
        }
      } finally {
        this.pageRead = null;
        this.fetchQuotes();
      }
    }
  }

  private select(filter: ReportFilter, pkg = "", previous: readonly number[] = [], offset = 0, jump?: Jump): void {
    this.collapseMatches();
    this.quoteRead?.abort();
    this.request({
      slot: "rows", target: this.notice,
      query: filter === "agent" ? { filter, offset, limit: PAGE_SIZE } : { filter, package: pkg, offset, limit: PAGE_SIZE },
      publish: (page) => {
        const active = document.activeElement;
        const focusedRow = active?.closest(".interface-row, .interface-index-item");
        const focus = focusedRow ? this.keys.get(focusedRow) : undefined;
        const keep = this.page === null && page.compared && (focus ?? this.back?.key);
        const focusedRange = active?.classList.contains("interface-open")
          ? [...active.closest(".interface-row")!.querySelectorAll("button.interface-open")].indexOf(active)
          : -1;
        if (!this.page) {
          this.counted(page.all);
          this.drawSummary(page);
        }
        this.page = page;
        if (!page.compared) {
          if (page.agent) this.drawControls(page);
          return;
        }
        if (keep) {
          const index = this.rows.findIndex((r) => rowKey(r) === keep);
          if (index >= 0) {
            const offset = Math.floor(index / PAGE_SIZE) * PAGE_SIZE;
            this.select("agent", "", Array.from({ length: offset / PAGE_SIZE }, (_, i) => PAGE_SIZE * i), offset);
            return;
          }
        }
        const trigger = this.controls.contains(active) ? active?.textContent : null;
        const indexFocus = this.index.contains(active);
        this.filter = filter;
        this.pkg = pkg;
        this.previous = previous;
        this.rows = page.rows.filter((r): r is InterfaceRow => r.kind === "derived" || r.kind === "diagnostic" || r.kind === "agent");
        this.chosen = null;
        this.drawControls(page);
        this.drawIndex();
        this.index.scrollTop = 0;
        this.drawn = false;
        if (this.shown) this.drawRows();
        this.list.el.scrollTop = 0;
        const row = this.rows[jump === "last" ? this.rows.length - 1 : 0];
        if (jump && this.shown && row && trigger) {
          this.reveal(rowKey(row));
        } else if (trigger) {
          ([...this.controls.querySelectorAll("button")].find((b) => b.textContent === trigger && !b.disabled) ??
            this.controls.querySelector<HTMLButtonElement>("[aria-pressed=true]"))?.focus({ preventScroll: true });
        } else if (focus && this.shown) {
          const i = this.rows.findIndex((r) => rowKey(r) === focus);
          if (i < 0) {
            this.controls.querySelector<HTMLButtonElement>("[aria-pressed=true]")?.focus();
            return;
          }
          const list = indexFocus ? this.indexList : this.list;
          list.scrollToIndex(i);
          const el = list.element(i);
          (el?.querySelectorAll<HTMLButtonElement>("button.interface-open")[focusedRange] ?? el)?.focus({ preventScroll: true });
        }
      },
    });
  }

  private drawRows(): void {
    this.drawn = true;
    const rows = this.rows;
    this.list.setSource({
      count: () => rows.length,
      variable: () => true,
      key: (i) => rowKey(rows[i]!),
      id: (i) => rowKey(rows[i]!),
      render: (i) => {
        const r = rows[i]!;
        const el = r.kind === "agent" ? this.agentRow(r.index, r.matches) : this.finding(r);
        this.keys.set(el, rowKey(r));
        el.tabIndex = 0;
        el.setAttribute("role", "listitem");
        return el;
      },
    });
  }

  private drawControls(page: Derivation): void {
    const tabs = h("div", "seg compact interface-filter");
    tabs.setAttribute("role", "group");
    tabs.setAttribute("aria-label", "Filter interface changes");
    for (const filter of ["all", "breaking", "agent"] as const) {
      if (filter === "breaking" && !page.compared) continue;
      const b = action({ all: "All", breaking: "Breaking", agent: "Agent" }[filter],
        () => {
          if (page.compared) this.select(filter, filter === "agent" ? "" : this.pkg);
          else {
            this.filter = filter;
            for (const item of tabs.querySelectorAll("button")) item.setAttribute("aria-pressed", String(item === b));
          }
        }, "");
      b.setAttribute("aria-pressed", String(filter === this.filter));
      tabs.append(b);
    }
    this.controls.replaceChildren(tabs);
    if (!page.compared) return;
    if (this.pkg) {
      const clear = action(`${this.pkg} ×`, () => this.select(this.filter), "btn interface-clear");
      clear.title = `Clear package filter for ${this.pkg}`;
      clear.setAttribute("aria-label", clear.title);
      this.controls.append(clear);
    }
    if (this.filter !== "agent" && page.breaking > 0 && page.total) {
      if (this.filter === "breaking") this.controls.append(action("Previous breaking", () => this.moveBreaking(-1)));
      this.controls.append(action(this.filter === "breaking" ? "Next breaking" : "First breaking", () => this.moveBreaking(1)));
    }
    if (page.offset || page.next !== null) {
      const prev = action("Previous page", () => this.turn(false));
      const next = action("Next page", () => this.turn(true));
      prev.disabled = page.offset === 0;
      next.disabled = page.next === null;
      this.controls.append(prev, h("span", "", `${count(page.offset + 1)}–${count(page.offset + page.rows.length)} of ${count(page.total)}`), next);
    } else if (!page.total) this.controls.append(h("span", "", "No matching rows"));
  }

  private turn(forward: boolean, jump?: Jump): void {
    const p = this.page!;
    const offset = forward ? p.next : this.previous.at(-1);
    if (offset === undefined || offset === null) return;
    this.select(this.filter, this.pkg, forward ? [...this.previous, p.offset] : this.previous.slice(0, -1), offset, jump);
  }

  private moveBreaking(dir: Step): void {
    if (this.filter !== "breaking") {
      this.select("breaking", this.pkg, [], 0, "first");
      return;
    }
    const at = this.rows.findIndex((r) => rowKey(r) === this.chosen);
    const row = this.rows[(at < 0 && dir < 0 ? this.rows.length : at) + dir];
    if (row) this.reveal(rowKey(row));
    else this.turn(dir > 0, dir > 0 ? "first" : "last");
  }

  private drawSummary(d: Derivation | null): void {
    const seed = this.state.interfaceChanges;
    const heading = h("div", "interface-title");
    heading.append(h("h2", "diagram-title", "Interface changes"));
    const parts: HTMLElement[] = [heading];
    if (this.state.derives) {
      const api = h("p", "interface-claims");
      api.setAttribute("aria-live", "polite");
      api.append(h("span", "badge rvw", "Go API"));
      if (!d || d.state === "running") {
        api.classList.add("busy");
        api.append("Checking changed Go libraries…");
      } else if (d.state === "failed") {
        api.append(h("span", "interface-failed", `Analysis failed. ${d.error}`));
      } else if (d.state === "unavailable") {
        api.append("Unavailable. No packages compared.");
      } else if (d.state === "excluded") {
        api.append("No applicable libraries. All candidates excluded.");
      } else if (d.state === "none") {
        api.append("No changed Go libraries to compare.");
      } else {
        const result = d.state === "partial" ? "Partial" : "Complete within scope";
        heading.append(h("span", "interface-state", `${result} · ${count(d.compared)} ${d.compared === 1 ? "package" : "packages"} compared`));
        const diagnostics = `${count(d.diagnostics)} package ${d.diagnostics === 1 ? "diagnostic" : "diagnostics"}`;
        api.append(
          h("span", "", `${count(d.symbols)} ${d.symbols === 1 ? "symbol" : "symbols"}`),
          h("strong", d.breakingSymbols ? "interface-breaking" : "", `${count(d.breakingSymbols)} breaking`),
          h("span", "", `${count(d.symbols - d.breakingSymbols)} compatible by apidiff`),
          h("span", "", d.diagnostics ? `${diagnostics} (${count(d.breaking - d.breakingSymbols)} breaking)` : diagnostics),
        );
      }
      parts.push(api);
    }
    if (seed.length > 0) {
      if (!d?.compared) {
        const statuses = STATUSES.map((s) => `${count(seed.filter((r) => r.status === s).length)} ${s}`);
        parts.push(h("p", "interface-counts", statuses.join(", ")));
      }
      const claims = h("p", "interface-claims");
      const impacts = IMPACTS.map((i) => [i, seed.filter((c) => c.impact === i).length] as const)
        .filter(([, n]) => n > 0)
        .map(([i, n]) => `${count(n)} ${i}`);
      claims.append(h("span", "badge agent", "Agent"), h("span", "", [`${count(seed.length)} listed`, ...impacts].join(", ")));
      claims.title = "The agent describes these changes. rvw verifies the placement of each range.";
      parts.push(claims);
    }
    if (d?.scope) {
      const scope = h("details", "interface-scope");
      scope.append(h("summary", "", "Analysis scope"), h("p", "", d.scope));
      heading.append(scope);
    }
    this.summary.replaceChildren(...parts);
    if (!d) return;
    if (d.unchecked) this.scopeDetails("unchecked", d.unchecked);
    if (d.excluded) this.scopeDetails("excluded", d.excluded);
  }

  private scopeDetails(filter: ScopeFilter, n: number): void {
    const box = h("details", `interface-not-derived interface-${filter}`);
    const output = h("div");
    const label = filter === "unchecked" ? `Unchecked (${count(n)})` : `${count(n)} ${n === 1 ? "directory" : "directories"} excluded`;
    box.append(h("summary", "", label), output);
    this.summary.append(box);
    box.addEventListener("toggle", () => {
      if (box.open && !output.childElementCount) this.details({ filter }, output);
      else if (!box.open) {
        this.cancel(filter);
        output.replaceChildren();
      }
    });
    box.open = filter === "unchecked" && n <= 3;
  }

  private details(query: DetailQuery, target: HTMLElement, offset = 0, previous: readonly number[] = []): void {
    this.request({
      slot: query.filter, target, query: { ...query, offset, limit: 10 },
      publish: (p) => {
        const ul = h("ul", "interface-details");
        for (const item of p.rows) {
          const li = h("li");
          if (item.kind === "match") li.append(this.agentClaim(item));
          if (item.kind === "unchecked") {
            const label = item.scope === "package" ? "Package " + item.subject : item.subject;
            li.append(h("code", "", label), h("span", "", item.reason));
          }
          if (item.kind === "excluded") li.append(h("span", "", item.reason));
          ul.append(li);
        }
        const prev = previous.at(-1);
        const next = p.next;
        if (prev !== undefined) target.append(action("Previous", () => this.details(query, target, prev, previous.slice(0, -1))));
        if (prev !== undefined || next !== null) {
          target.append(h("span", "interface-page", `${count(offset + 1)}–${count(offset + p.rows.length)} of ${count(p.total)}`));
        }
        if (next !== null) target.append(action("Next", () => this.details(query, target, next, [...previous, offset])));
        target.append(ul);
      },
    });
  }

  private finding(d: Exclude<InterfaceRow, { kind: "agent" }>): HTMLElement {
    const el = h("article", "interface-row");
    const line = h("div", "interface-row-head");
    const verdict = d.verdict === "breaking" ? d.verdict : "compatible by apidiff";
    const name = d.kind === "derived" ? d.name : "Package diagnostic";
    line.append(h("code", "interface-name", name));
    if (d.kind === "derived") {
      el.classList.add("status-" + d.status);
      line.append(h("span", `interface-status status-${d.status}`, d.status));
    }
    const pkg = action(d.package, () => this.select(this.filter, d.package), "interface-package");
    pkg.title = `Filter to ${d.package}`;
    pkg.setAttribute("aria-label", pkg.title);
    line.append(h("span", `badge rvw interface-impact impact-${d.verdict}`, verdict), pkg);
    const body = card(el, line);
    const reasons = h("ul", "interface-messages");
    reasons.setAttribute("aria-label", "Go API comparison");
    for (const m of d.messages) reasons.append(h("li", "", m));
    body.append(reasons);
    const label = [`${name} in ${d.package}`, verdict];
    if (d.kind === "derived") {
      label.push(d.status);
      this.relationship(d, body, label);
      this.ranges(body, d.index, false, d.old, d.new);
      if (d.oldCause) this.range(body, d.oldCause, "old", true);
      if (d.newCause) this.range(body, d.newCause, "new", true);
    }
    el.setAttribute("aria-label", label.join(", "));
    return el;
  }

  private collapseMatches(): void {
    this.cancel("matches");
    const expanded = this.list.el.querySelector(".interface-overlap[aria-expanded=true]");
    expanded?.setAttribute("aria-expanded", "false");
    expanded?.nextElementSibling!.replaceChildren();
  }

  private relationship(d: DerivedChange, body: HTMLElement, label: string[]): void {
    if (d.old?.file == null && d.new?.file == null) {
      label.push("declaration outside changed files");
    } else if (!this.state.interfaceChanges.length) return;
    else if (!d.matches) label.push("no overlapping range");
    else {
      const text = d.matches === 1 ? "1 overlapping agent range" : `${count(d.matches)} overlapping agent ranges`;
      const details = h("div");
      const button = action(text, () => {
        const wasExpanded = button.getAttribute("aria-expanded") === "true";
        this.collapseMatches();
        if (!wasExpanded) {
          button.setAttribute("aria-expanded", "true");
          this.details({ filter: "matches", row: d.index }, details);
        }
      }, "interface-overlap");
      button.setAttribute("aria-expanded", "false");
      body.append(button, details);
      label.push(text);
      return;
    }
    body.append(h("span", "interface-relationship", label.at(-1)!));
  }

  private agentClaim(a: Association): HTMLElement {
    const c = this.state.interfaceChanges[a.index]!;
    const el = h("div", "interface-agent");
    el.append(agentMark("Agent's entry"), h("code", "", c.name), h("span", "", matchCount(a.matches)));
    if (c.impact) el.append(h("span", `badge agent interface-impact impact-${c.impact}`, c.impact));
    if (a.different) el.append(h("span", "interface-different", "different impact"));
    if (c.note) el.append(h("span", "interface-agent-note", c.note));
    return el;
  }

  private agentRow(j: number, matches: number): HTMLElement {
    const c = this.state.interfaceChanges[j]!;
    const el = h("article", `interface-row status-${c.status}`);
    el.setAttribute("aria-label", `${c.name}, ${c.status}${c.impact ? `, ${c.impact} as the agent claims` : ""}`);
    const line = h("div", "interface-row-head");
    line.append(agentMark("Agent's entry"), h("code", "interface-name", c.name), h("span", `interface-status status-${c.status}`, c.status));
    if (c.impact) line.append(h("span", `badge agent interface-impact impact-${c.impact}`, c.impact));
    const body = card(el, line);
    if (this.page?.compared) body.append(h("span", "interface-relationship", matches ? matchCount(matches) : "no overlapping range"));
    if (c.note) {
      const note = h("p", "interface-note");
      note.append(h("span", "", c.note));
      body.append(note);
    }
    this.ranges(body, j, true, c.old, c.new);
    return el;
  }

  private ranges(el: HTMLElement, index: number, agent: boolean, old: InterfaceRange | null, nw: InterfaceRange | null): void {
    const pair = h("div", "interface-comparison");
    el.append(pair);
    const blocks = [];
    if (old) blocks.push(this.range(pair, old, "old"));
    if (nw) blocks.push(this.range(pair, nw, "new"));
    const quoted = blocks.filter((b) => b.range.file !== null);
    if (!quoted.length) return;
    this.quotes.set(el, { body: el, index, agent, blocks: quoted });
    queueMicrotask(() => this.fetchQuotes());
  }

  private range(row: HTMLElement, r: InterfaceRange, side: Side, cause = false): QuotedBlock {
    const where = r.start === r.end ? `${r.path}:${r.start}` : `${r.path}:${r.start}-${r.end}`;
    const block = h("div", "interface-range");
    row.append(block);
    const top = h("div", "interface-range-head");
    const which = side === "old" ? "Before" : "After";
    top.append(h("span", "interface-side", cause ? `Cause · ${which}` : which));
    const code = h("div", "interface-code");
    const file = r.file;
    if (file === null) {
      top.append(h("span", "interface-where", where), h("span", "interface-untouched", "in an unchanged file"));
      block.append(top);
    } else {
      const open = action(where, () => {
        const article = row.closest<HTMLElement>(".interface-row")!;
        this.back = {
          key: this.keys.get(article)!, button: [...article.querySelectorAll("button.interface-open")].indexOf(open),
          scroll: this.list.el.scrollTop, index: this.index.scrollTop,
        };
        this.host.open(file, side, r.start);
      }, "interface-open");
      open.title = `Show ${side} lines ${where}`;
      open.setAttribute("aria-label", cause ? `Cause. ${open.title}` : open.title);
      top.append(open);
      block.append(top);
      if (!cause) {
        code.style.setProperty("--lines", String(r.changed.length));
        block.append(code);
      }
    }
    return { side, range: r, el: code };
  }

  private fetchQuotes(): void {
    if (this.stopped || !this.shown || this.quoteRead || this.pageRead?.slot === "rows" || this.pending.has("rows")) return;
    const batch: QuoteRead[] = [];
    for (const el of this.list.el.querySelectorAll<HTMLElement>(".interface-body")) {
      const q = this.quotes.get(el);
      if (!q || (batch.length && batch[0]!.agent !== q.agent)) continue;
      batch.push(q);
      if (batch.length === this.state.quoteLimits.maxIds) break;
    }
    if (!batch.length) return;
    this.quoteRead = new AbortController();
    void this.readBatch(batch, this.quoteRead.signal);
  }

  private async readBatch(batch: QuoteRead[], signal: AbortSignal): Promise<void> {
    const ids = batch.map((q) => q.index);
    let got: InterfaceQuote[] | undefined;
    try {
      got = batch[0]!.agent ? await this.api.interfaceQuotes(ids, signal) : await this.api.derivedQuotes(ids, signal);
    } catch (err) {
      if (!signal.aborted && err instanceof Superseded) this.host.failed(err);
    } finally {
      if (!signal.aborted) {
        batch.forEach((q, n) => {
          const body = q.body;
          if (!body.isConnected) return;
          this.quotes.delete(body);
          for (const b of q.blocks) fill(b.el, b.range, b.side, got?.[n] ?? "failed");
          if (!got) {
            const retry = action("Retry quotes", () => {
              retry.remove();
              this.quotes.set(body, q);
              this.fetchQuotes();
            });
            body.append(retry);
          }
        });
      }
      this.quoteRead = null;
      this.fetchQuotes();
    }
  }
}

function card(row: HTMLElement, head: HTMLElement): HTMLElement {
  const box = h("div", "interface-card");
  const body = h("div", "interface-body");
  box.append(head, body);
  row.append(box);
  return body;
}

/** Fills a range's code block with its quoted lines, each changed one marked - or +. */
function fill(code: HTMLElement, r: InterfaceRange, side: Side, q: QuoteState): void {
  code.classList.toggle("failed", q === "failed");
  if (q === "failed") {
    code.replaceChildren(h("div", "interface-line", "Could not load the code."));
    return;
  }
  const quote = q[side];
  if (!quote) return;
  const mark = side === "old" ? "-" : "+";
  const lines = quote.code.map((text, n) => {
    const changed = r.changed[n] === true;
    const l = h("div", changed ? `interface-line ${side === "old" ? "del" : "add"}` : "interface-line");
    l.append(h("span", "interface-mark", changed ? mark : " "), h("span", "interface-text", text === "" ? " " : text));
    return l;
  });
  code.replaceChildren(...lines);
  if (quote.note) code.append(h("div", "interface-line interface-cut", quote.note));
}

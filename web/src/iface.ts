// The Interface changes view (REQ-NAV-017, REQ-NAV-019): rvw's derived changes joined with the
// agent's list, one row per change, whose quotes are read only for the rows the virtual list mounts.

import type { Api, Derivation, DerivedChange, Impact, InterfaceChange, InterfaceQuote, InterfaceRange, InterfaceRow, InterfaceStatus, Side } from "./api";
import { agentMark, count, h } from "./dom";
import { VirtualList } from "./scroller";
import type { State } from "./state";

export type InterfaceApi = Pick<Api, "interfaceQuotes" | "derived" | "derivedQuotes">;

export interface InterfaceHost {
  /** Shows file at line on side. */
  open(file: number, side: Side, line: number): void;
  /** Shows the view at row k, chosen in the panel's index. */
  choose(key: string): void;
  failed(err: unknown): void;
}

/** A change's quotes: read, being read, or failed to read. */
type QuoteState = InterfaceQuote | "loading" | "failed";

/** Whose ranges a quote is of: an agent entry's or a derived change's. */
type QuoteOwner = "agent" | "derived";

const STATUSES: readonly InterfaceStatus[] = ["added", "removed", "modified"];
const IMPACTS: readonly Impact[] = ["breaking", "additive", "compatible"];

/** The agent's entries as rows, for a change rvw does not derive or while it derives. */
function agentRows(changes: readonly InterfaceChange[]): InterfaceRow[] {
  return changes.map((_, j) => ({ derived: null, index: -1, agent: [j], disagrees: [] }));
}

export class InterfaceView {
  readonly el: HTMLElement;
  private readonly headEl: HTMLElement;
  private readonly list: VirtualList;
  /** The Interface changes panel: each row by name, in the view's order. */
  readonly index: HTMLElement;
  private readonly indexList: VirtualList;
  /** The key of the row chosen last in the index, marked there. */
  private chosen = "";
  private readonly quotes = new Map<string, QuoteState>();
  private readonly wanted: Record<QuoteOwner, Set<number>> = { agent: new Set(), derived: new Set() };
  /** The mounted code blocks of each quote key, filled in place when its quotes arrive. */
  private readonly codeEls = new Map<string, { side: Side; range: InterfaceRange; el: HTMLElement }[]>();
  private rows: InterfaceRow[];
  private derivation: Derivation | null = null;
  private loading: Promise<void> | null = null;
  private fetchQueued = false;
  private drawn = false;

  constructor(
    private readonly state: State,
    private readonly api: InterfaceApi,
    private readonly host: InterfaceHost,
    /** Called with the row count once it is known. */
    private readonly counted: (n: number | null) => void,
  ) {
    this.el = h("section", "diagram-view interface-view");
    this.el.hidden = true;
    this.el.tabIndex = -1;
    this.el.setAttribute("aria-label", "Interface changes");
    this.headEl = h("div", "diagram-head interface-head");
    const listEl = h("div", "interface-rows");
    listEl.setAttribute("role", "list");
    this.el.append(this.headEl, listEl);
    this.list = new VirtualList(listEl, 0, 140);
    this.index = h("div", "interface-index");
    this.index.setAttribute("role", "group");
    this.index.setAttribute("aria-label", "Interface changes by name");
    this.indexList = new VirtualList(this.index, 28);
    this.rows = agentRows(state.interfaceChanges);
    this.drawIndex();
    this.counted(state.derives ? null : this.rows.length);
    this.drawHead();
    if (state.derives && state.derivation !== "running") void this.load();
  }

  get shown(): boolean {
    return !this.el.hidden;
  }

  show(): void {
    this.el.hidden = false;
    if (this.drawn) return;
    this.drawn = true;
    this.drawRows();
  }

  hide(): void {
    this.el.hidden = true;
  }

  /** Shows the view with the row of key at its top and focused; the view alone once no row has it. */
  reveal(key: string): void {
    this.show();
    const k = this.rows.findIndex((r) => rowKey(r) === key);
    if (k < 0) return;
    this.chosen = key;
    this.indexList.refresh();
    this.list.scrollToIndex(k, "start");
    requestAnimationFrame(() => this.list.element(k)?.focus());
  }

  private drawIndex(): void {
    const rows = this.rows;
    this.indexList.setSource({
      count: () => rows.length,
      variable: () => false,
      key: (k) => rowKey(rows[k]!),
      id: (k) => rowKey(rows[k]!),
      render: (k) => {
        const r = rows[k]!;
        const name = r.derived?.name ?? this.state.interfaceChanges[r.agent[0]!]!.name;
        const status = this.status(r);
        const b = h("button", "interface-index-item");
        b.setAttribute("aria-label", r.derived ? `${name} in ${r.derived.package}, ${status}` : `${name}, ${status}`);
        b.title = r.derived ? `${name} in ${r.derived.package}` : name;
        if (rowKey(r) === this.chosen) b.setAttribute("aria-current", "true");
        b.append(h("code", "", name), h("span", `interface-index-status status-${status}`, status));
        b.addEventListener("click", () => this.host.choose(rowKey(r)));
        return b;
      },
    });
  }

  /** Reads the derivation again once it has ended; the status poll calls it when it does. */
  derivationChanged(): void {
    if (this.state.derivation !== "running") void this.load();
  }

  private load(): Promise<void> {
    this.loading ??= (async () => {
      try {
        const d = await this.api.derived(this.state.files.length, this.state.interfaceChanges.length);
        this.derivation = d;
        this.rows = [...d.rows];
        for (const k of [...this.quotes.keys()]) if (k.startsWith("d")) this.quotes.delete(k);
        this.counted(d.state === "running" ? null : this.rows.length);
        this.drawHead();
        this.drawIndex();
        if (this.drawn) this.drawRows();
      } catch (err) {
        this.host.failed(err);
      } finally {
        this.loading = null;
      }
    })();
    return this.loading;
  }

  private drawRows(): void {
    const rows = this.rows;
    this.list.setSource({
      count: () => rows.length,
      variable: () => true,
      key: (k) => rowKey(rows[k]!),
      id: (k) => rowKey(rows[k]!),
      estimate: (k) => this.estimate(rows[k]!),
      render: (k) => this.row(rows[k]!),
    });
  }

  private status(r: InterfaceRow): InterfaceStatus {
    return r.derived?.status ?? this.state.interfaceChanges[r.agent[0]!]!.status;
  }

  private drawHead(): void {
    const changes = this.state.interfaceChanges;
    const d = this.derivation;
    const title = h("h2", "diagram-title", "Interface changes");
    const statuses = STATUSES.map((s) => `${count(this.rows.filter((r) => this.status(r) === s).length)} ${s}`).join(", ");
    const parts: HTMLElement[] = [title, h("p", "interface-counts", statuses)];
    if (this.state.derives) {
      const rvw = h("p", "interface-claims");
      const by = h("span", "badge rvw", "rvw");
      by.title = "rvw type-checks both sides of each changed Go package and compares their exported API by Go's compatibility rules";
      rvw.append(by);
      if (d === null || d.state === "running") {
        rvw.classList.add("busy");
        rvw.append(h("span", "", "Deriving the Go interface changes…"));
      } else if (d.state === "failed") {
        rvw.append(h("span", "interface-failed", `Could not derive: ${d.error}`));
      } else {
        const derived = this.rows.filter((r) => r.derived !== null);
        const impacts = IMPACTS.map((i) => [i, derived.filter((r) => r.derived!.impact === i).length] as const)
          .filter(([, n]) => n > 0)
          .map(([i, n]) => `${count(n)} ${i}`);
        const unlisted = derived.filter((r) => r.agent.length === 0).length;
        const text = [`${count(derived.length)} found`, ...impacts];
        if (changes.length > 0 && unlisted > 0) text.push(`${count(unlisted)} not in the agent's list`);
        rvw.append(h("span", "", text.join(", ")));
      }
      parts.push(rvw);
    }
    if (changes.length > 0) {
      const claims = h("p", "interface-claims");
      const impacts = IMPACTS.map((i) => [i, changes.filter((c) => c.impact === i).length] as const)
        .filter(([, n]) => n > 0)
        .map(([i, n]) => `${count(n)} ${i}`);
      const by = h("span", "badge agent", "Agent");
      by.title = "The agent lists the changes and claims their impact; rvw checks only that each range holds changed lines";
      const text = [`${count(changes.length)} listed`, ...impacts];
      const disagree = new Set(this.rows.flatMap((r) => r.disagrees)).size;
      if (disagree > 0) text.push(`${count(disagree)} disagreeing with rvw`);
      claims.append(by, h("span", "", text.join(", ")));
      parts.push(claims);
    }
    if (d !== null && d.notDerived.length > 0) {
      const box = h("details", "interface-not-derived");
      box.open = d.notDerived.length <= 3;
      box.append(h("summary", "", `${count(d.notDerived.length)} ${d.notDerived.length === 1 ? "package" : "packages"} not derived`));
      const ul = h("ul", "");
      for (const n of d.notDerived) {
        const li = h("li", "");
        li.append(h("code", "", n.package), h("span", "", n.reason));
        ul.append(li);
      }
      box.append(ul);
      parts.push(box);
    }
    this.headEl.replaceChildren(...parts);
  }

  private row(r: InterfaceRow): HTMLElement {
    return r.derived ? this.derivedRow(r, r.derived) : this.agentRow(r.agent[0]!);
  }

  private derivedRow(r: InterfaceRow, d: DerivedChange): HTMLElement {
    const el = h("article", `interface-row status-${d.status}`);
    el.tabIndex = 0;
    el.setAttribute("role", "listitem");
    const unlisted = r.agent.length === 0 && this.state.interfaceChanges.length > 0;
    el.setAttribute("aria-label", `${d.name} in ${d.package}, ${d.status}, ${d.impact}${unlisted ? ", not in the agent's list" : ""}`);
    const line = h("div", "interface-row-head");
    const impact = h("span", `badge rvw interface-impact impact-${d.impact}`, d.impact);
    impact.title = "rvw's finding by Go's compatibility rules";
    line.append(h("code", "interface-name", d.name), h("span", `interface-status status-${d.status}`, d.status), impact);
    if (unlisted) line.append(h("span", "interface-unlisted", "Not in the agent's list"));
    line.append(h("span", "interface-package", d.package));
    const body = card(el, line);
    if (d.messages.length > 0) {
      const ul = h("ul", "interface-messages");
      ul.setAttribute("aria-label", "Go's description");
      for (const m of d.messages) ul.append(h("li", "", m));
      body.append(ul);
    }
    for (const j of r.agent) body.append(this.agentClaim(j, r.disagrees.includes(j)));
    this.ranges(body, `d${r.index}`, d.old, d.new);
    return el;
  }

  /** An agent entry on a derived row: its name, its claim and note. */
  private agentClaim(j: number, disagrees: boolean): HTMLElement {
    const c = this.state.interfaceChanges[j]!;
    const el = h("div", "interface-agent");
    el.append(agentMark("Agent's entry"), h("code", "", c.name));
    if (c.impact) {
      const impact = h("span", `badge agent interface-impact impact-${c.impact}`, c.impact);
      impact.title = "The agent's claim of what this does to callers";
      el.append(impact);
    }
    if (disagrees) el.append(h("span", "interface-disagrees", "Disagrees with rvw"));
    if (c.note) el.append(h("span", "interface-agent-note", c.note));
    return el;
  }

  private agentRow(j: number): HTMLElement {
    const c = this.state.interfaceChanges[j]!;
    const el = h("article", `interface-row status-${c.status}`);
    el.tabIndex = 0;
    el.setAttribute("role", "listitem");
    el.setAttribute("aria-label", `${c.name}, ${c.status}${c.impact ? `, ${c.impact} as the agent claims` : ""}`);
    const line = h("div", "interface-row-head");
    line.append(agentMark("Agent's entry"), h("code", "interface-name", c.name), h("span", `interface-status status-${c.status}`, c.status));
    if (c.impact) {
      const impact = h("span", `badge agent interface-impact impact-${c.impact}`, c.impact);
      impact.title = "The agent's claim of what this does to callers";
      line.append(impact);
    }
    const body = card(el, line);
    if (c.note) {
      const note = h("p", "interface-note");
      note.append(h("span", "", c.note));
      body.append(note);
    }
    this.ranges(body, `a${j}`, c.old, c.new);
    return el;
  }

  /** Appends a row's ranges and asks for their quotes, once per key. */
  private ranges(el: HTMLElement, key: string, old: InterfaceRange | null, nw: InterfaceRange | null): void {
    const blocks = [];
    if (old) blocks.push(this.range(el, old, "old"));
    if (nw) blocks.push(this.range(el, nw, "new"));
    const quoted = blocks.filter((b) => b.range.file !== null);
    this.codeEls.set(key, quoted);
    if (quoted.length === 0) return;
    const q = this.quotes.get(key);
    if (q !== undefined) {
      for (const b of quoted) fill(b.el, b.range, b.side, q);
      return;
    }
    this.quotes.set(key, "loading");
    this.wanted[key[0] === "a" ? "agent" : "derived"].add(Number(key.slice(1)));
    if (!this.fetchQueued) {
      this.fetchQueued = true;
      // One request for every row mounted in this pass.
      queueMicrotask(() => void this.fetchQuotes());
    }
  }

  private range(row: HTMLElement, r: InterfaceRange, side: Side): { side: Side; range: InterfaceRange; el: HTMLElement } {
    const where = r.start === r.end ? `${r.path}:${r.start}` : `${r.path}:${r.start}-${r.end}`;
    const version = side === "old" ? "old" : "new";
    const top = h("div", "interface-range-head");
    top.append(h("span", "interface-side", side === "old" ? "Before" : "After"));
    const code = h("div", "interface-code");
    const file = r.file;
    if (file === null) {
      top.append(h("span", "interface-where", where), h("span", "interface-untouched", "in a file this change does not touch"));
      row.append(top);
      return { side, range: r, el: code };
    }
    const open = h("button", "interface-open", where);
    open.title = `Show ${where} in the ${version} version`;
    open.setAttribute("aria-label", `Show ${version} lines ${where}`);
    open.addEventListener("click", () => this.host.open(file, side, r.start));
    top.append(open);
    code.style.setProperty("--lines", String(r.changed.length));
    row.append(top, code);
    return { side, range: r, el: code };
  }

  private async fetchQuotes(): Promise<void> {
    this.fetchQueued = false;
    const { maxIds } = this.state.quoteLimits;
    for (const owner of ["agent", "derived"] as const) {
      const ks = [...this.wanted[owner]];
      this.wanted[owner].clear();
      const prefix = owner === "agent" ? "a" : "d";
      for (let at = 0; at < ks.length; at += maxIds) {
        const batch = ks.slice(at, at + maxIds);
        let got: InterfaceQuote[] | null = null;
        try {
          got = owner === "agent" ? await this.api.interfaceQuotes(batch) : await this.api.derivedQuotes(batch);
        } catch (err) {
          this.host.failed(err);
        }
        batch.forEach((k, n) => {
          const q = got?.[n] ?? "failed";
          // A failed request is not the server's answer, so the next render asks again.
          if (got) this.quotes.set(prefix + k, q);
          else this.quotes.delete(prefix + k);
          for (const b of this.codeEls.get(prefix + k) ?? []) if (b.el.isConnected) fill(b.el, b.range, b.side, q);
        });
      }
    }
  }

  /** A row's height before it is measured: its head, messages, agent entries and each range. */
  private estimate(r: InterfaceRow): number {
    const ROW = 20;
    const ranges = (c: { old: InterfaceRange | null; new: InterfaceRange | null }): number =>
      [c.old, c.new].reduce((n, x) => n + (x ? 30 + x.changed.length * ROW : 0), 0);
    if (r.derived) return 68 + r.derived.messages.length * ROW + r.agent.length * 24 + ranges(r.derived);
    const c = this.state.interfaceChanges[r.agent[0]!]!;
    return 68 + (c.note ? 24 : 0) + ranges(c);
  }
}

/**
 * Puts a row's content on a card, head over body, so each change reads as one bounded block; the
 * row keeps the space between cards, since the list measures rows by their offset height.
 */
function card(row: HTMLElement, head: HTMLElement): HTMLElement {
  const box = h("div", "interface-card");
  const body = h("div", "interface-body");
  box.append(head, body);
  row.append(box);
  return body;
}

function rowKey(r: InterfaceRow): string {
  return r.derived ? `d${r.index}` : `a${r.agent[0]!}`;
}

/** Fills a range's code block with its quoted lines, each changed one marked - or +. */
function fill(code: HTMLElement, r: InterfaceRange, side: Side, q: QuoteState): void {
  if (q === "loading") return;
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

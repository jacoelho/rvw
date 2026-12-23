// The rvw JSON API (internal/server): the UI's types for its replies, and the one client that
// calls it. Every call carries the session token as a bearer token.

type HttpMethod = "GET" | "POST" | "PUT" | "DELETE";
const FILE_MODES = ["000000", "100644", "100755", "120000", "160000"] as const;
type FileMode = typeof FILE_MODES[number];
export type HighlightClass = "" | "k" | "s" | "c" | "m" | "f" | "t" | "o";

export type Side = "old" | "new";
export type Author = "human" | "agent";

/** A saved comment's target. The path is the server's choice for the target's side, shown and never sent. */
export type Target =
  | { target: "review" }
  | { target: "file"; path: string }
  | { target: "line"; path: string; side: Side; line: number }
  | { target: "range"; path: string; side: Side; start: number; end: number };

/** Where a new comment goes: a changed file by index, never a path. */
export type Placement =
  | { target: "review" }
  | { target: "file"; file: number }
  | { target: "line"; file: number; side: Side; line: number }
  | { target: "range"; file: number; side: Side; start: number; end: number };

/** Where a comment is: a saved comment's target, or a new comment's placement. */
export type CommentSite = Target | Placement;

export interface Comment {
  readonly id: string;
  /** The comment's entity tag: an edit names it, so it never overwrites text it did not load. */
  readonly version: number;
  readonly author: Author;
  readonly target: Target;
  readonly body: string;
  /** The changed file the comment targets, or null for a review comment. */
  readonly file: number | null;
  /** The server's result-order key; compare with compareOrder and never interpret it. */
  readonly order: readonly number[];
  /** The earlier comment this one was copied from by Still applies (REQ-CMT-011). */
  readonly copiedFrom: string | undefined;
}

/** Orders comments as the result does, by the server's keys. */
export function compareOrder(a: Comment, b: Comment): number {
  for (let k = 0; k < Math.min(a.order.length, b.order.length); k++) {
    const d = a.order[k]! - b.order[k]!;
    if (d !== 0) return d;
  }
  return a.order.length - b.order.length;
}

/** Git's change letter; the UI shows it as is. */
export type Status = "A" | "D" | "M" | "R" | "T";

/** One changed file, as the UI uses it. */
export interface ChangedFile {
  readonly status: Status;
  /** The path that names the file in the tree and in file comments: the new path, else the old. */
  readonly path: string;
  readonly oldPath: string | undefined;
  readonly newPath: string | undefined;
  /** The old path when the file was renamed, else undefined. */
  readonly renamedFrom: string | undefined;
  readonly oldMode: FileMode | undefined;
  readonly newMode: FileMode | undefined;
  readonly commentable: boolean;
  /** The outermost vendored directory holding the file. */
  readonly vendoredDir: string | undefined;
  /** How the file relates to its last reviewed version; undefined when it was never reviewed. */
  readonly round: FileRound | undefined;
}

/**
 * A file's round state at session start (REQ-RND-008):
 * - changed: its new side differs from the reviewed version's;
 * - base: only its old side differs;
 * - changed_base: both differ;
 * - same: it equals the reviewed version.
 */
export type RoundState = "changed" | "base" | "changed_base" | "same";

export interface FileRound {
  readonly state: RoundState;
  /** The reviewed version was reviewed with whitespace hidden. */
  readonly reviewedWs: boolean;
  readonly reviewedAt: Date;
}

/** Where an earlier comment stands in this snapshot; null until its file is requested. */
export type EarlierStatus = "current" | "outdated" | "unplaced";

/** A comment from the last delivered review: read-only context, never part of this review's result. */
export interface EarlierComment {
  readonly id: string;
  readonly author: Author;
  readonly body: string;
  readonly at: Date;
  /** The target as it was delivered; paths and lines are the reviewed snapshot's. */
  readonly target: Target;
  /** The changed file with the comment's file key, or null. */
  readonly file: number | null;
  /** Known without Git for review and file comments; null for line and range comments of a changed file. */
  readonly status: EarlierStatus | null;
}

/**
 * An earlier line or range comment as the file request places it. Current: start..end are the
 * placed lines on side. Outdated: start..end are the original lines, quoted from the comment's blob.
 */
export interface EarlierPlacement {
  readonly id: string;
  readonly status: EarlierStatus;
  readonly side: Side;
  readonly start: number;
  readonly end: number;
  readonly quote: readonly string[];
  readonly quoteNote: string;
}

/** How far rename detection ran for the changed-file list. */
export type RenameDetection = "full" | "missing_blobs" | "limit_exceeded";

/** The part of a review that its pages and terminals change. */
export interface DraftFields {
  readonly comments: readonly Comment[];
  readonly summary: string;
  readonly viewed: readonly number[];
  /** The draft's Hide whitespace setting (REQ-DIFF-012). */
  readonly hideWhitespace: boolean;
}

export interface Draft extends DraftFields {
  /** StatusReply.draft for this content. */
  readonly revision: number;
}

export interface Session extends DraftFields {
  readonly source: string;
  readonly renameDetection: RenameDetection;
  readonly files: readonly ChangedFile[];
  readonly quoteLimits: QuoteLimits;
  readonly searchLimits: SearchLimits;
  /** How often to poll GET /api/status, in milliseconds; the server derives it from its close grace (Q-42). */
  readonly statusIntervalMs: number;
  /** The newest delivery the review ledger records, or undefined when it records none. */
  readonly lastReviewAt: Date | undefined;
  readonly earlier: readonly EarlierComment[];
  /** The generation this document shows; every request names it (REQ-SES-015). */
  readonly generation: number;
  /** The comments the refresh that made this generation moved to a wider target (REQ-DRF-006). */
  readonly moved: readonly MovedComment[];
  /** The agent's review steps (REQ-NAV-011); empty when the session has none. */
  readonly steps: readonly ReviewStep[];
  /** The agent's diagrams (REQ-NAV-014); empty when the session has none. */
  readonly diagrams: readonly Diagram[];
  /** The agent's interface changes (REQ-NAV-017); empty when the session has none. */
  readonly interfaceChanges: readonly InterfaceChange[];
  /** rvw derives this change's interface changes (REQ-NAV-019). */
  readonly derives: boolean;
  /** rvw derives this change's package graph (REQ-PKG-001). */
  readonly packages: boolean;
}

/** How far the derivation of the package graph got; "none" means that no Go package changes. */
export type PackagesState = "none" | "running" | "complete" | "failed";
/** How a package differs between the snapshot's trees. */
export type PackageChange = "added" | "removed" | "changed";
/** How an import differs between the snapshot's trees. */
export type ImportChange = "added" | "removed";

/** A directory with Go files; files are its changed Go files, tests included, by index. */
export interface GoPackage {
  readonly path: string;
  /** "." is the repository's root. */
  readonly dir: string;
  readonly change: PackageChange | null;
  readonly files: readonly number[];
}

/** Package from imports package to, both by index in PackageGraph.packages. */
export interface PackageImport {
  readonly from: number;
  readonly to: number;
  readonly change: ImportChange | null;
}

export interface PackageGraph {
  readonly state: PackagesState;
  /** Why a failed graph has no packages. */
  readonly error: string;
  readonly packages: readonly GoPackage[];
  readonly imports: readonly PackageImport[];
  /** The packages to draw at first, those at a changed import first (REQ-PKG-005). */
  readonly start: readonly number[];
}

/** How the agent says a diagram node changed (REQ-CMT-017). */
export type NodeChange = "added" | "removed" | "modified";
/** How the agent says a diagram edge changed; an edge is never modified (REQ-CMT-017). */
export type EdgeChange = "added" | "removed";

/** An interface change's status, which rvw derives from its ranges (Definitions: interface change). */
export type InterfaceStatus = "added" | "removed" | "modified";
/** The agent's claim of what an interface change does to callers (REQ-CMT-018). */
export type Impact = "breaking" | "additive" | "compatible";

/**
 * One side's lines of an interface change in changed file `file`; changed[k] marks its k-th line
 * removed (old) or added (new), over the lines its quote shows. A derived range in a file the change
 * does not touch has a null file and no marks.
 */
export interface InterfaceRange {
  readonly file: number | null;
  readonly path: string;
  readonly start: number;
  readonly end: number;
  readonly changed: readonly boolean[];
}

/** An entry of the agent's interface changes; at least one of old and new is set. */
export interface InterfaceChange {
  readonly name: string;
  readonly status: InterfaceStatus;
  readonly impact: Impact | null;
  /** "" when there is none. */
  readonly note: string;
  readonly old: InterfaceRange | null;
  readonly new: InterfaceRange | null;
}

/** How far rvw's interface derivation is (REQ-NAV-019). */
export type DeriveState = "running" | "none" | "excluded" | "complete" | "partial" | "unavailable" | "failed";
export type Verdict = "breaking" | "compatible";
type FindingFilter = "all" | "breaking";
export type ReportFilter = FindingFilter | "agent";
export type ScopeFilter = "unchecked" | "excluded";
const SCOPE_KINDS = ["directory", "package", "summary"] as const;
type ScopeKind = typeof SCOPE_KINDS[number];
export type DetailQuery =
  | { readonly filter: ScopeFilter }
  | { readonly filter: "matches"; readonly row: number };
type ReportQuery =
  | { readonly filter: FindingFilter; readonly package?: string }
  | { readonly filter: "agent" };
type ListQuery = ReportQuery | DetailQuery;
export type PageFilter = ListQuery["filter"];
export type PageQuery = ListQuery & { readonly offset: number; readonly limit: number };

interface Finding {
  readonly index: number;
  readonly package: string;
  readonly verdict: Verdict;
  readonly messages: readonly string[];
}

export interface DerivedChange extends Finding {
  readonly kind: "derived";
  readonly name: string;
  readonly status: InterfaceStatus;
  readonly matches: number;
  readonly old: InterfaceRange | null;
  readonly new: InterfaceRange | null;
  readonly oldCause: InterfaceRange | null;
  readonly newCause: InterfaceRange | null;
}

interface Diagnostic extends Finding {
  readonly kind: "diagnostic";
}

interface AgentEntry {
  readonly kind: "agent";
  readonly index: number;
  readonly matches: number;
}

export interface Association {
  readonly kind: "match";
  readonly index: number;
  readonly matches: number;
  readonly different: boolean;
}

export type InterfaceRow = DerivedChange | Diagnostic | AgentEntry;
export type PageRow = InterfaceRow | Association
  | { readonly kind: "unchecked"; readonly index: number; readonly scope: ScopeKind; readonly subject: string; readonly reason: string }
  | { readonly kind: "excluded"; readonly index: number; readonly reason: string };

export interface Derivation {
  readonly state: DeriveState;
  readonly error: string;
  readonly scope: string;
  readonly compared: number;
  readonly unchecked: number;
  readonly excluded: number;
  readonly symbols: number;
  readonly breakingSymbols: number;
  readonly diagnostics: number;
  readonly breaking: number;
  readonly all: number;
  readonly agent: number;
  readonly filter: PageFilter;
  readonly offset: number;
  readonly total: number;
  readonly next: number | null;
  readonly rows: readonly PageRow[];
}

/** The code of an interface change's ranges; a side without a range is null. */
export interface InterfaceQuote {
  readonly old: Quote | null;
  readonly new: Quote | null;
}

/** An agent's diagram of the change (REQ-CMT-017); a note is "" when there is none. */
export interface Diagram {
  readonly title: string;
  readonly note: string;
  readonly nodes: readonly DiagramNode[];
  readonly edges: readonly DiagramEdge[];
}

/** A diagram's box and the changed files it names, in the seed's order. */
export interface DiagramNode {
  readonly id: string;
  readonly label: string;
  readonly note: string;
  readonly change: NodeChange | null;
  readonly files: readonly number[];
}

/** An edge from node index from to node index to; label is "" when there is none. */
export interface DiagramEdge {
  readonly from: number;
  readonly to: number;
  readonly label: string;
  readonly change: EdgeChange | null;
}

/** An agent's review step: its title, its note ("" when none) and its files in the agent's order. */
export interface ReviewStep {
  readonly title: string;
  readonly note: string;
  readonly files: readonly number[];
}

/** A draft comment a refresh moved: its target did not survive the new snapshot. */
export interface MovedComment {
  readonly id: string;
  readonly from: Target;
  readonly to: Target;
}

/** What a refresh did: unchanged keeps the generation; otherwise the page loads the new one. */
export interface RefreshReply {
  readonly unchanged: boolean;
  readonly generation: number;
}

/** How much of a target a quote shows, and how many IDs one quotes request takes. */
export interface QuoteLimits {
  readonly maxLines: number;
  readonly maxIds: number;
}

/** The length rules of search text (REQ-NAV-007); the server owns them and refuses other text. */
export interface SearchLimits {
  readonly minChars: number;
  readonly maxBytes: number;
}

export interface LineCount {
  readonly added: number;
  readonly deleted: number;
  readonly binary: boolean;
}

/** How the file list is ordered: by the agent's review steps or by directory (REQ-NAV-012). */
export type FileOrder = "agent" | "tree";

/** A row that groups files apart from the tree; it starts collapsed unless a filter is set. */
export type GroupKind = "vendored" | "generated" | "round";

interface RowPlace {
  readonly key: string;
  readonly label: string;
  readonly depth: number;
}

interface HoldingRow extends RowPlace {
  readonly count: number;
}

export type ArrangementRow =
  | ({ readonly kind: "step"; readonly step: number } & HoldingRow)
  /** The heading over the files outside every step; it contains nothing. */
  | ({ readonly kind: "other" } & RowPlace)
  | ({ readonly kind: "dir" } & HoldingRow)
  | ({ readonly kind: GroupKind; readonly collapsed: boolean } & HoldingRow)
  | ({ readonly kind: "file"; readonly file: number } & RowPlace);

/** The file list the server arranged (REQ-NAV-011, REQ-NAV-013). */
export interface Arrangement {
  /** The status poll's arrangement counter this reflects. */
  readonly version: number;
  /** Every file index in shown order, whatever the filter. */
  readonly order: readonly number[];
  /** Every row the filter leaves, top to bottom, those below collapsed rows too. */
  readonly rows: readonly ArrangementRow[];
}

/** A file the file search found. */
export interface RankedFile {
  readonly file: number;
  /** Whether the query matched the file's old path rather than its path. */
  readonly old: boolean;
  /** The matched parts of that path: UTF-16 offsets, each a start and an exclusive end. */
  readonly ranges: readonly (readonly [number, number])[];
}

/** One reply of the status poll. */
export interface StatusReply {
  /** The current generation; a page showing another reloads. */
  readonly generation: number;
  /** The change under review changed since this generation's snapshot (REQ-SES-010). */
  readonly changed: boolean;
  /** Line counts by file index, published since the requested cursor. */
  readonly counts: ReadonlyMap<number, LineCount>;
  /** The cursor for the next poll. */
  readonly next: number;
  readonly countsDone: boolean;
  readonly countsError: string;
  /** Generated Go files' indexes once they are known, else null; every count is published after them. */
  readonly generated: readonly number[] | null;
  readonly generatedError: string;
  /** Whitespace-only files once they are known, else null; absent from replies to a poll that already has them. */
  readonly whitespace: readonly number[] | null;
  readonly whitespaceError: string;
  readonly derivation: DeriveState;
  readonly packages: PackagesState;
  /** Rises when the arrangement may have changed. */
  readonly arrangement: number;
  /** Rises when a client changes the draft. */
  readonly draft: number;
}

/**
 * One matched line of a content search. before, match and after are the line's text around the
 * match; cutStart and cutEnd report that the line goes on beyond them.
 */
export interface SearchMatch {
  /** The changed file's index. */
  readonly file: number;
  readonly side: Side;
  readonly line: number;
  readonly before: string;
  readonly match: string;
  readonly after: string;
  readonly cutStart: boolean;
  readonly cutEnd: boolean;
}

/** A content search's matches, by file index then line; truncated when the search stopped early. */
export interface SearchReply {
  readonly matches: readonly SearchMatch[];
  readonly truncated: boolean;
}

export type FinishReply = { readonly delivered: true; readonly markdown: string } | { readonly delivered: false; readonly error: string };

// Diff payloads keep their compact wire shape: they are the bulk of the traffic and FileView lays
// them out directly.

export interface Span {
  c?: HighlightClass;
  t: string;
}

/** A changed span [start, end) in UTF-16 code units. */
export type Range = [number, number];

/** One shown line; old or new is absent when the line has no number on that side. */
export interface Line {
  old?: number;
  new?: number;
  t: string;
  n?: boolean;
  s?: Span[];
  w?: Range[];
}

/** Context lines, or a change whose del[k] pairs with add[k]. */
export interface Block {
  ctx?: Line[];
  del?: Line[];
  add?: Line[];
}

/** Unchanged new-side lines from..to, which are old-side lines old_from onwards. */
export interface Gap {
  from: number;
  to: number;
  old_from: number;
}

export interface Hunk {
  header: string;
  gap_before?: Gap;
  blocks: Block[];
}

export interface SideInfo {
  present: boolean;
  lines: number;
  size: number;
}

export type FileKind = "text" | "binary" | "submodule" | "mode" | "unavailable";

/** A file with a line diff. A text file without hunks (a pure rename) has one gap: gap_after. */
export interface TextDiff {
  readonly kind: "text";
  readonly large: boolean;
  readonly highlighted: boolean;
  readonly old: SideInfo;
  readonly new: SideInfo;
  readonly hunks: readonly Hunk[];
  readonly gap_after?: Gap;
}

/** A file without a line diff. */
export interface OtherDiff {
  readonly kind: Exclude<FileKind, "text">;
  readonly old: SideInfo;
  readonly new: SideInfo;
}

export type FileDiff = TextDiff | OtherDiff;

/** Which changes a file is shown as: since, the interdiff from the reviewed version (REQ-RND-010); all, the snapshot's. */
export type Scope = "since" | "all";

type SymbolSpan = readonly [number, number];

interface SymbolSite {
  readonly header: SymbolSpan;
  readonly body: SymbolSpan | undefined;
  readonly doc: SymbolSpan | undefined;
  readonly first: number | undefined;
}

export interface ChangedSymbol {
  readonly name: string;
  readonly old: SymbolSite | undefined;
  readonly new: SymbolSite | undefined;
  readonly header: boolean;
  readonly body: boolean;
  readonly doc: boolean;
}

export type SymbolOutline =
  | { readonly kind: "unavailable"; readonly reason: string }
  | { readonly kind: "compared"; readonly entries: readonly ChangedSymbol[]; readonly omitted: number };

/** What a file request served: the diff, and the round facts that go with it. */
export interface FileReply {
  readonly symbols: SymbolOutline | undefined;
  readonly diff: FileDiff;
  readonly scope: Scope;
  /** Why an interdiff was asked for and not served: "missing" (REQ-RND-012) or another server reason. */
  readonly sinceUnavailable: string | undefined;
  /** Per hunk, whether it changes only whitespace; undefined unless asked for. */
  readonly wsOnly: readonly boolean[] | undefined;
  /** New-side line ranges [from, to] the interdiff adds, for All changes (REQ-RND-013). */
  readonly sinceAdded: readonly (readonly [number, number])[];
  readonly earlier: readonly EarlierPlacement[];
}

/** Which diff a file request asks for. */
export interface FileQuery {
  readonly since: boolean;
  readonly ws: boolean;
}

/** Unchanged lines, each numbered on both sides. */
export interface ContextLines {
  lines: Line[];
  highlighted: boolean;
}

/** The code the result quotes for a line or range comment. */
export interface Quote {
  readonly code: readonly string[];
  /** The result's note on what the quote leaves out; "" when it leaves out nothing. */
  readonly note: string;
}

export class HttpError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/** The server has stopped or the session ended: no further request can succeed. */
export class ServerGone extends Error {
  constructor(message = "rvw is no longer running") {
    super(message);
  }
}

/**
 * No reply arrived: rvw exited, or the connection failed. Whether the request took effect is
 * unknown, so a caller that can resend it unchanged may; to every other caller it is ServerGone.
 */
export class NoReply extends ServerGone {}

/**
 * The request named a generation the review has left: another page refreshed it (REQ-SES-015).
 * Nothing was done; the page reloads to show the current generation.
 */
export class Superseded extends Error {
  constructor() {
    super("The review moved to a new snapshot; reload the page.");
  }
}

export function isGone(err: unknown): err is ServerGone {
  return err instanceof ServerGone;
}

/**
 * The one client of the rvw server. Every reply is checked and converted here; the diff lines
 * (hunk blocks, context lines) are the exception, cast unchecked because they come from the binary that embeds
 * this page and checking them would cost a pass over every shown line.
 */
export class Api {
  /** The generation the loaded session document shows; 0 until it is loaded. */
  private generation = 0;
  /**
   * This page's id, sent on every request (Q-42). A close notice marks it closed, so a request it
   * had in flight then is no presence; a page restored from the back/forward cache takes a new one.
   */
  private page = crypto.randomUUID();

  private readonly token: string;

  constructor(token: string) {
    this.token = token;
  }

  /** Takes a new page id, for a page restored from the back/forward cache after its close notice. */
  renewPage(): void {
    this.page = crypto.randomUUID();
  }

  /** Loads the session document; every later request names its generation. */
  async session(): Promise<Session> {
    const s = toSession(await this.json("GET", "/api/session"));
    this.generation = s.generation;
    return s;
  }

  /**
   * Takes a new snapshot of the same source and carries the draft over (REQ-SES-013). A reply that
   * is not unchanged means the page shows a generation the review has left.
   */
  async refresh(): Promise<RefreshReply> {
    const o = obj(await this.json("POST", "/api/refresh"), "refresh");
    return { unchanged: bool(o["unchanged"], "unchanged"), generation: num(o["generation"], "generation") };
  }

  async file(i: number, q: FileQuery, signal?: AbortSignal): Promise<FileReply> {
    const query = `i=${i}${q.since ? "&scope=since" : ""}${q.ws ? "&ws=1" : ""}`;
    return toFileReply(await this.json("GET", `/api/file?${query}`, undefined, signal));
  }

  /** The file list in order, for the files among files whose path or old path contains filter. */
  async arrangement(order: FileOrder, filter: string, files: readonly ChangedFile[], signal?: AbortSignal): Promise<Arrangement> {
    const params = new URLSearchParams({ order, filter });
    return toArrangement(await this.json("GET", `/api/arrangement?${params}`, undefined, signal), files.length);
  }

  /** Unchanged lines from..to of a gap; since asks for a gap of the interdiff. */
  async context(i: number, from: number, to: number, since: boolean, signal?: AbortSignal): Promise<ContextLines> {
    return toContextLines(await this.json("GET", `/api/file/context?i=${i}&from=${from}&to=${to}${since ? "&scope=since" : ""}`, undefined, signal));
  }

  /** The draft as it is now. */
  async draft(): Promise<Draft> {
    const o = obj(await this.json("GET", "/api/draft"), "draft");
    return { ...toDraftFields(o), revision: num(o["draft"], "draft counter") };
  }

  /**
   * Creates comment id at target. One stored with this target and body is returned unchanged, so a
   * create whose reply was lost can be resent; any other comment with this id fails with 412.
   */
  async createComment(id: string, target: Placement, body: string): Promise<Comment> {
    const res = await this.send("PUT", `/api/comments/${encodeURIComponent(id)}`, { target, body }, undefined, { "If-None-Match": "*" });
    return toComment(await res.json());
  }

  /**
   * Edits the body of comment id at version. A stored body equal to body is returned unchanged at
   * any version; a comment deleted, or saved with other text since version, fails with 412.
   */
  async editComment(id: string, version: number, body: string): Promise<Comment> {
    const res = await this.send("PUT", `/api/comments/${encodeURIComponent(id)}`, { body }, undefined, { "If-Match": `"${version}"` });
    return toComment(await res.json());
  }

  /** Deletes comment id at version. A comment saved since version fails with 412; an absent one succeeds. */
  async deleteComment(id: string, version: number): Promise<void> {
    await this.send("DELETE", `/api/comments/${encodeURIComponent(id)}`, undefined, undefined, { "If-Match": `"${version}"` });
  }

  /**
   * Deletes each comment in comments at the version given, all or none (REQ-CMT-013). A comment
   * saved since its version fails the whole delete with 412; an absent one succeeds.
   */
  async deleteComments(comments: readonly Pick<Comment, "id" | "version">[]): Promise<void> {
    await this.send("POST", "/api/comments/delete", { comments: comments.map((c) => ({ id: c.id, version: c.version })) });
  }

  /** Sets the viewed mark of every file in files, in one draft change (REQ-NAV-010). */
  async setViewed(files: readonly number[], viewed: boolean): Promise<void> {
    await this.send("PUT", "/api/viewed", { files, viewed });
  }

  async setHideWhitespace(hide: boolean): Promise<void> {
    await this.send("PUT", "/api/hide-whitespace", { hide });
  }

  /**
   * Copies earlier comment eid into the draft as comment id (REQ-CMT-011). An earlier comment
   * already copied returns its existing copy, so a lost reply can be resent.
   */
  async copyEarlier(eid: string, id: string): Promise<Comment> {
    return toComment(await this.json("POST", `/api/earlier/${encodeURIComponent(eid)}/copy`, { id }));
  }

  async setSummary(summary: string): Promise<void> {
    await this.send("PUT", "/api/summary", { summary });
  }

  /** The quotes of the line and range comments among ids, at most QuoteLimits.maxIds of them. */
  async quotes(ids: readonly string[]): Promise<Map<string, Quote>> {
    const query = ids.map((id) => `id=${encodeURIComponent(id)}`).join("&");
    return toQuotes(await this.json("GET", `/api/quotes?${query}`));
  }

  /** The quotes of the interface changes at indexes, in that order, at most QuoteLimits.maxIds of them. */
  async interfaceQuotes(indexes: readonly number[], signal: AbortSignal): Promise<InterfaceQuote[]> {
    const query = indexes.map((i) => `i=${i}`).join("&");
    return toInterfaceQuotes(await this.json("GET", `/api/interface/quotes?${query}`, undefined, signal), indexes.length);
  }

  async derived(query: PageQuery, files: readonly ChangedFile[], agent: number, signal: AbortSignal): Promise<Derivation> {
    const params = new URLSearchParams({ filter: query.filter, offset: String(query.offset), limit: String(query.limit) });
    if ("package" in query && query.package) params.set("package", query.package);
    if (query.filter === "matches") params.set("row", String(query.row));
    return toDerivation(await this.json("GET", `/api/interface/derived?${params}`, undefined, signal), query, files, agent);
  }

  /** The package graph; files is how many changed files the session has. */
  async packages(files: number, signal: AbortSignal): Promise<PackageGraph> {
    return toPackageGraph(await this.json("GET", "/api/packages", undefined, signal), files);
  }

  /** The quotes of the derived changes at indexes, in that order, at most QuoteLimits.maxIds of them. */
  async derivedQuotes(indexes: readonly number[], signal: AbortSignal): Promise<InterfaceQuote[]> {
    const query = indexes.map((i) => `d=${i}`).join("&");
    return toInterfaceQuotes(await this.json("GET", `/api/interface/derived/quotes?${query}`, undefined, signal), indexes.length);
  }

  async resultMarkdown(): Promise<Blob> {
    const res = await this.send("GET", "/api/result.md");
    return new Blob([await res.text()], { type: "text/plain" });
  }

  async finish(): Promise<FinishReply> {
    return toFinishReply(await this.json("POST", "/api/finish"));
  }

  async cancel(): Promise<void> {
    await this.send("POST", "/api/cancel");
  }

  /**
   * The files a query matches, best first; order puts equal matches and an empty query's files in
   * their shown order.
   */
  async rankFiles(query: string, order: FileOrder, files: readonly ChangedFile[], signal: AbortSignal): Promise<RankedFile[]> {
    const params = new URLSearchParams({ q: query, order });
    const o = obj(await this.json("GET", `/api/files?${params}`, undefined, signal), "file search");
    return arr(o["files"], "ranked files").map((v) => toRankedFile(v, files));
  }

  /**
   * Searches the changed files' shown sides for text (REQ-NAV-007). files are the session's changed
   * files: every match must name one of them and a side it has.
   */
  async search(text: string, files: readonly ChangedFile[], signal: AbortSignal): Promise<SearchReply> {
    return toSearchReply(await this.json("GET", `/api/search?q=${encodeURIComponent(text)}`, undefined, signal), files);
  }

  /**
   * The status since the counts cursor; wsKnown leaves out the whitespace-only marks already
   * received. check asks for the change check, which only a visible page does (REQ-SES-014).
   */
  async status(since: number, wsKnown: boolean, check: boolean): Promise<StatusReply> {
    return toStatus(await this.json("GET", `/api/status?since=${since}${wsKnown ? "&ws_known=1" : ""}${check ? "&check=1" : ""}`));
  }

  /**
   * Tells rvw this page is going away (Q-42). Fire-and-forget: it is sent from pagehide, where the
   * page may be gone before any reply, so keepalive lets the request outlive the page and nothing
   * waits on or reports its result. A lost notice leaves the session running, as before Q-42.
   */
  pageClosed(): void {
    void fetch("/api/page-closed", {
      method: "POST",
      headers: { Authorization: `Bearer ${this.token}`, "Rvw-Page": this.page },
      cache: "no-store",
      keepalive: true,
    }).catch(() => undefined);
  }

  private async json(method: HttpMethod, path: string, body?: unknown, signal?: AbortSignal): Promise<unknown> {
    const res = await this.send(method, path, body, signal);
    return res.json();
  }

  private async send(method: HttpMethod, path: string, body?: unknown, signal?: AbortSignal, extra?: Record<string, string>): Promise<Response> {
    const headers: Record<string, string> = { ...extra, Authorization: `Bearer ${this.token}`, "Rvw-Page": this.page };
    if (this.generation > 0) headers["Rvw-Generation"] = String(this.generation);
    const init: RequestInit = { method, headers, cache: "no-store" };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    if (signal) init.signal = signal;
    let res: Response;
    try {
      res = await fetch(path, init);
    } catch (err) {
      if (signal?.aborted) throw err;
      // No reply at all: the session ended in another tab, rvw exited, or the connection failed.
      throw new NoReply();
    }
    if (!res.ok) {
      const text = (await res.text()).trim();
      if (res.status === 410) throw new ServerGone(text || undefined);
      // Only the generation check sends the header with 409.
      if (res.status === 409 && res.headers.has("Rvw-Generation")) throw new Superseded();
      throw new HttpError(res.status, text || `${res.status} ${res.statusText}`);
    }
    return res;
  }
}

// Reply decoders. A reply that does not match its shape is a server bug, reported as such.

type Obj = Record<string, unknown>;

export class BadReply extends Error {
  constructor(what: string) {
    super(`unexpected server reply: ${what}`);
  }
}

function obj(v: unknown, what: string): Obj {
  if (typeof v !== "object" || v === null || Array.isArray(v)) throw new BadReply(what);
  return v as Obj;
}

function arr(v: unknown, what: string): unknown[] {
  if (!Array.isArray(v)) throw new BadReply(what);
  return v;
}

function str(v: unknown, what: string): string {
  if (typeof v !== "string") throw new BadReply(what);
  return v;
}

function optStr(v: unknown, what: string): string | undefined {
  return v === undefined ? undefined : str(v, what);
}

function num(v: unknown, what: string): number {
  if (typeof v !== "number" || !Number.isInteger(v)) throw new BadReply(what);
  return v;
}

function bool(v: unknown, what: string): boolean {
  if (typeof v !== "boolean") throw new BadReply(what);
  return v;
}

function oneOf<T extends string>(v: unknown, values: readonly T[], what: string): T {
  const found = values.find((x) => x === v);
  if (found === undefined) throw new BadReply(what);
  return found;
}

const SIDES = ["old", "new"] as const;

function toTarget(v: unknown): Target {
  const o = obj(v, "comment target");
  switch (o["target"]) {
    case "review":
      return { target: "review" };
    case "file":
      return { target: "file", path: str(o["path"], "target path") };
    case "line":
      return { target: "line", path: str(o["path"], "target path"), side: oneOf(o["side"], SIDES, "target side"), line: num(o["line"], "target line") };
    case "range":
      return {
        target: "range",
        path: str(o["path"], "target path"),
        side: oneOf(o["side"], SIDES, "target side"),
        start: num(o["start"], "target start"),
        end: num(o["end"], "target end"),
      };
    default:
      throw new BadReply("comment target");
  }
}

function toComment(v: unknown): Comment {
  const o = obj(v, "comment");
  return {
    id: str(o["id"], "comment id"),
    version: num(o["version"], "comment version"),
    author: oneOf(o["author"], AUTHORS, "comment author"),
    target: toTarget(o["target"]),
    body: str(o["body"], "comment body"),
    file: o["file"] === null ? null : num(o["file"], "comment file"),
    order: arr(o["order"], "comment order").map((n) => num(n, "comment order")),
    copiedFrom: optStr(o["copied_from"], "copied_from"),
  };
}

const AUTHORS = ["human", "agent"] as const;
const ROUND_STATES = ["changed", "base", "changed_base", "same"] as const;
const EARLIER_STATUSES = ["current", "outdated", "unplaced"] as const;

function date(v: unknown, what: string): Date {
  const d = new Date(str(v, what));
  if (Number.isNaN(d.getTime())) throw new BadReply(what);
  return d;
}

function toRound(v: unknown): FileRound | undefined {
  if (v === undefined) return undefined;
  const o = obj(v, "file round");
  return {
    state: oneOf(o["state"], ROUND_STATES, "round state"),
    reviewedWs: bool(o["reviewed_ws"], "reviewed_ws"),
    reviewedAt: date(o["reviewed_at"], "reviewed_at"),
  };
}

function toEarlier(v: unknown, files: number): EarlierComment {
  const o = obj(v, "earlier comment");
  const file = o["file"] === null ? null : num(o["file"], "earlier file");
  if (file !== null && (file < 0 || file >= files)) throw new BadReply(`earlier file ${file}`);
  return {
    id: str(o["id"], "earlier id"),
    author: oneOf(o["author"], AUTHORS, "earlier author"),
    body: str(o["body"], "earlier body"),
    at: date(o["at"], "earlier at"),
    target: toTarget(o["target"]),
    file,
    status: o["status"] === null || o["status"] === undefined ? null : oneOf(o["status"], EARLIER_STATUSES, "earlier status"),
  };
}

function toPlacement(v: unknown): EarlierPlacement {
  const o = obj(v, "earlier placement");
  return {
    id: str(o["id"], "placement id"),
    status: oneOf(o["status"], EARLIER_STATUSES, "placement status"),
    side: oneOf(o["side"], SIDES, "placement side"),
    start: num(o["start"], "placement start"),
    end: num(o["end"], "placement end"),
    quote: o["quote"] === undefined ? [] : arr(o["quote"], "placement quote").map((l) => str(l, "placement quote line")),
    quoteNote: optStr(o["quote_note"], "quote_note") ?? "",
  };
}

function toFile(v: unknown): ChangedFile {
  const o = obj(v, "file");
  const oldPath = optStr(o["old_path"], "old_path");
  const newPath = optStr(o["new_path"], "new_path");
  const path = newPath ?? oldPath;
  if (path === undefined) throw new BadReply("file without a path");
  return {
    status: oneOf(o["status"], ["A", "D", "M", "R", "T"] as const, "file status"),
    path,
    oldPath,
    newPath,
    renamedFrom: oldPath !== undefined && newPath !== undefined && oldPath !== newPath ? oldPath : undefined,
    oldMode: o["old_mode"] === undefined ? undefined : oneOf(o["old_mode"], FILE_MODES, "old_mode"),
    newMode: o["new_mode"] === undefined ? undefined : oneOf(o["new_mode"], FILE_MODES, "new_mode"),
    commentable: bool(o["commentable"], "commentable"),
    vendoredDir: optStr(o["vendored_dir"], "vendored_dir"),
    round: toRound(o["round"]),
  };
}

function toDraftFields(o: Record<string, unknown>): DraftFields {
  return {
    comments: arr(o["comments"], "comments").map(toComment),
    summary: str(o["summary"], "summary"),
    viewed: arr(o["viewed"], "viewed").map((i) => num(i, "viewed index")),
    hideWhitespace: bool(o["hide_whitespace"], "hide_whitespace"),
  };
}

function toSession(v: unknown): Session {
  const o = obj(v, "session");
  const files = arr(o["files"], "files").map(toFile);
  return {
    ...toDraftFields(o),
    source: str(o["source"], "source"),
    renameDetection: oneOf(o["rename_detection"], ["full", "missing_blobs", "limit_exceeded"] as const, "rename_detection"),
    files,
    quoteLimits: toQuoteLimits(o["quotes"]),
    searchLimits: toSearchLimits(o["search"]),
    statusIntervalMs: toStatusInterval(o["status_interval_ms"]),
    lastReviewAt: o["last_review_at"] === undefined ? undefined : date(o["last_review_at"], "last_review_at"),
    earlier: o["earlier"] === undefined ? [] : arr(o["earlier"], "earlier").map((e) => toEarlier(e, files.length)),
    generation: toGeneration(o["generation"]),
    moved: arr(o["moved"], "moved").map(toMoved),
    steps: o["steps"] === undefined ? [] : toSteps(o["steps"], files.length),
    diagrams: o["diagrams"] === undefined ? [] : arr(o["diagrams"], "diagrams").map((d) => toDiagram(d, files.length)),
    interfaceChanges: o["interface"] === undefined ? [] : arr(o["interface"], "interface").map((c) => toInterfaceChange(c, files.length)),
    derives: o["derives"] === undefined ? false : bool(o["derives"], "derives"),
    packages: o["packages"] === undefined ? false : bool(o["packages"], "packages"),
  };
}

const PACKAGES_STATES: readonly PackagesState[] = ["none", "running", "complete", "failed"];
const PACKAGE_CHANGES: readonly PackageChange[] = ["added", "removed", "changed"];
const IMPORT_CHANGES: readonly ImportChange[] = ["added", "removed"];

function index(v: unknown, what: string, length: number): number {
  const i = num(v, what);
  if (!Number.isInteger(i) || i < 0 || i >= length) throw new BadReply(`${what} ${i}`);
  return i;
}

function toPackageGraph(v: unknown, files: number): PackageGraph {
  const o = obj(v, "package graph");
  const packages = arr(o["packages"], "packages").map((p): GoPackage => {
    const po = obj(p, "package");
    return {
      path: str(po["path"], "package path"),
      dir: str(po["dir"], "package directory"),
      change: po["change"] === undefined ? null : oneOf(po["change"], PACKAGE_CHANGES, "package change"),
      files: po["files"] === undefined ? [] : arr(po["files"], "package files").map((i) => index(i, "package file", files)),
    };
  });
  return {
    state: oneOf(o["state"], PACKAGES_STATES, "package graph state"),
    error: optStr(o["error"], "package graph error") ?? "",
    packages,
    imports: arr(o["imports"], "imports").map((im): PackageImport => {
      const io = obj(im, "import");
      return {
        from: index(io["from"], "importer", packages.length),
        to: index(io["to"], "imported package", packages.length),
        change: io["change"] === undefined ? null : oneOf(io["change"], IMPORT_CHANGES, "import change"),
      };
    }),
    start: arr(o["start"], "start").map((i) => index(i, "start package", packages.length)),
  };
}

const NODE_CHANGES: readonly NodeChange[] = ["added", "removed", "modified"];
const EDGE_CHANGES: readonly EdgeChange[] = ["added", "removed"];
const STATUSES: readonly InterfaceStatus[] = ["added", "removed", "modified"];
const IMPACTS: readonly Impact[] = ["breaking", "additive", "compatible"];

/**
 * An interface range of a reply; an agent's range is always in a changed file and marks every one
 * of its lines, a derived one may be outside the changed files and marks the lines its quote shows.
 */
function toInterfaceRange(r: unknown, what: string, files: number, derived: boolean): InterfaceRange | null {
  if (r === undefined) return null;
  const ro = obj(r, what);
  const start = num(ro["start"], `${what} start`);
  const end = num(ro["end"], `${what} end`);
  if (!Number.isInteger(start) || start < 1 || end < start) throw new BadReply(`${what} ${start}-${end}`);
  const path = str(ro["path"], `${what} path`);
  if (derived && ro["file"] === undefined) return { file: null, path, start, end, changed: [] };
  const file = index(ro["file"], `${what} file`, files);
  const changed = arr(ro["changed"], `${what} changed`).map((c) => bool(c, `${what} changed line`));
  const lines = end - start + 1;
  if (derived ? changed.length > lines : changed.length !== lines) throw new BadReply(`${what} ${start}-${end} marks ${changed.length} lines`);
  return { file, path, start, end, changed };
}

function toInterfaceQuotes(v: unknown, expected: number): InterfaceQuote[] {
  const rows = arr(v, "interface quotes");
  if (rows.length !== expected) throw new BadReply("interface quote count");
  return rows.map((q) => {
    const o = obj(q, "interface quote");
    return { old: o["old"] === undefined ? null : toQuote(o["old"]), new: o["new"] === undefined ? null : toQuote(o["new"]) };
  });
}

const DERIVE_STATES: readonly DeriveState[] = ["running", "none", "excluded", "complete", "partial", "unavailable", "failed"];

function quantity(v: unknown, label: string, max = Number.MAX_SAFE_INTEGER): number {
  const n = num(v, label);
  if (n < 0 || n > max) throw new BadReply(label);
  return n;
}

function toDerivation(v: unknown, query: PageQuery, files: readonly ChangedFile[], agent: number): Derivation {
  const o = obj(v, "derivation");
  const state = oneOf(o["state"], DERIVE_STATES, "derivation state");
  const compared = quantity(o["compared"], "compared");
  const unchecked = quantity(o["unchecked"], "unchecked");
  const excluded = quantity(o["excluded"], "excluded");
  const symbols = quantity(o["symbols"], "symbols");
  const diagnostics = quantity(o["diagnostics"], "diagnostics");
  const breakingSymbols = quantity(o["breaking_symbols"], "breaking symbols", symbols);
  const breaking = quantity(o["breaking"], "breaking", breakingSymbols + diagnostics);
  const all = quantity(o["all"], "all rows", symbols + diagnostics + agent);
  const error = optStr(o["error"], "derivation error") ?? "";
  if (agent !== o["agent"] || breaking < breakingSymbols || all < symbols + diagnostics || (state === "failed" && !error) ||
      (state === "complete" && (!compared || unchecked)) || (state === "partial" && (!compared || !unchecked)) ||
      (state === "unavailable" && (compared || !unchecked)) || (state === "excluded" && (!excluded || unchecked)) ||
      ((state === "complete" || state === "partial") !== (compared > 0)) ||
      (!compared && (symbols || diagnostics || all !== agent))) throw new BadReply("inconsistent derivation summary");

  const selectedPackage = "package" in query ? query.package : undefined;
  const { filter, offset } = query;
  const size = { all, breaking, agent, unchecked, excluded, matches: agent }[filter];
  const total = quantity(o["total"], "page total", size);
  if (!selectedPackage && filter !== "matches" && total !== size) throw new BadReply("page total");
  const raw = arr(o["rows"], "page rows");
  const end = offset + raw.length;
  const next = end === total ? null : end;
  if (filter !== o["filter"] || offset !== o["offset"] || end > total || next !== o["next"] ||
      (next !== null && next === offset) || raw.length > query.limit) throw new BadReply("interface page bounds");

  const ids = new Set<string>();
  const rows = raw.map((r, pos): PageRow => {
    const row = obj(r, "interface row");
    const kind = oneOf(row["kind"], ["agent", "match", "derived", "diagnostic", "unchecked", "excluded"] as const, "row kind");
    const limit = { agent, match: agent, derived: symbols, diagnostic: diagnostics, unchecked, excluded }[kind];
    const index = quantity(row["index"], "row index", limit - 1);
    const id = kind + index;
    if (ids.has(id)) throw new BadReply("duplicate interface row");
    ids.add(id);
    switch (kind) {
      case "unchecked":
      case "excluded": {
        if (filter !== kind) throw new BadReply("scope filter");
        const reason = str(row["reason"], "scope reason");
        if (!reason.trim()) throw new BadReply("empty scope reason");
        if (kind === "excluded") return { kind, index, reason };
        const scope = oneOf(row["scope"], SCOPE_KINDS, "unchecked scope");
        const subject = str(row["subject"], "unchecked subject");
        if (!subject) throw new BadReply("empty unchecked subject");
        return { kind, index, reason, scope, subject };
      }
      case "match":
      case "agent": {
        const matches = quantity(row["matches"], "matching symbols", symbols);
        if (kind === "match") {
          if (filter !== "matches" || !matches) throw new BadReply("agent overlap");
          return { kind, index, matches, different: bool(row["different"], "different impact") };
        }
        if (!(filter === "agent" && index === offset + pos) && !(filter === "all" && !selectedPackage && matches === 0)) throw new BadReply("agent order or overlap");
        return { kind, index, matches };
      }
      case "derived":
      case "diagnostic": {
        const verdict = oneOf(row["verdict"], ["breaking", "compatible"] as const, "verdict");
        const pkg = str(row["package"], "package");
        if (!pkg) throw new BadReply("empty package");
        if ((filter !== "all" && !(filter === "breaking" && verdict === "breaking")) ||
            (selectedPackage && selectedPackage !== pkg)) throw new BadReply("finding filter");
        const messages = arr(row["messages"], "messages").map((x) => str(x, "reason"));
        if (kind === "diagnostic") return { kind, index, package: pkg, verdict, messages };
        const range = (side: Side, cause = false): InterfaceRange | null => {
          const key = cause ? side + "_cause" : side;
          const result = toInterfaceRange(row[key], key, files.length, true);
          if (result && result.file !== null && files[result.file]![side === "old" ? "oldPath" : "newPath"] !== result.path) {
            throw new BadReply(key + " file path");
          }
          return result;
        };
        const old = range("old");
        const nw = range("new");
        const status = oneOf(row["status"], STATUSES, "status");
        if ((!old && !nw) || status !== (old ? (nw ? "modified" : "removed") : "added")) throw new BadReply("declaration ranges");
        return {
          kind, index, package: pkg, verdict, messages, status, name: str(row["name"], "symbol"),
          matches: quantity(row["matches"], "agent matches", agent), old, new: nw, oldCause: range("old", true), newCause: range("new", true),
        };
      }
    }
  });
  return {
    state, error, scope: str(o["scope"], "analysis scope"), compared, unchecked, excluded,
    symbols, diagnostics, breakingSymbols, breaking, all, agent, filter, offset, total, next, rows,
  };
}

function toInterfaceChange(v: unknown, files: number): InterfaceChange {
  const o = obj(v, "interface change");
  const old = toInterfaceRange(o["old"], "old range", files, false);
  const nw = toInterfaceRange(o["new"], "new range", files, false);
  if (!old && !nw) throw new BadReply("interface change without a range");
  return {
    name: str(o["name"], "interface name"),
    status: oneOf(o["status"], STATUSES, "interface status"),
    impact: o["impact"] === undefined ? null : oneOf(o["impact"], IMPACTS, "interface impact"),
    note: optStr(o["note"], "interface note") ?? "",
    old,
    new: nw,
  };
}

function toDiagram(v: unknown, files: number): Diagram {
  const o = obj(v, "diagram");
  const nodes = arr(o["nodes"], "diagram nodes").map((n): DiagramNode => {
    const no = obj(n, "diagram node");
    const nodeFiles = arr(no["files"], "node files").map((i) => index(i, "node file", files));
    return {
      id: str(no["id"], "node id"),
      label: str(no["label"], "node label"),
      note: optStr(no["note"], "node note") ?? "",
      change: no["change"] === undefined ? null : oneOf(no["change"], NODE_CHANGES, "node change"),
      files: nodeFiles,
    };
  });
  if (nodes.length === 0) throw new BadReply("diagram without nodes");
  const edges = arr(o["edges"], "diagram edges").map((e): DiagramEdge => {
    const eo = obj(e, "diagram edge");
    return {
      from: index(eo["from"], "edge from", nodes.length),
      to: index(eo["to"], "edge to", nodes.length),
      label: optStr(eo["label"], "edge label") ?? "",
      change: eo["change"] === undefined ? null : oneOf(eo["change"], EDGE_CHANGES, "edge change"),
    };
  });
  return { title: str(o["title"], "diagram title"), note: optStr(o["note"], "diagram note") ?? "", nodes, edges };
}

/** The review steps; the server keeps each file in at most one step and drops empty steps. */
function toSteps(v: unknown, files: number): ReviewStep[] {
  const seen = new Set<number>();
  return arr(v, "steps").map((s) => {
    const o = obj(s, "step");
    const stepFiles = arr(o["files"], "step files").map((i) => {
      const n = index(i, "step file", files);
      if (seen.has(n)) throw new BadReply(`step file ${n}`);
      seen.add(n);
      return n;
    });
    if (stepFiles.length === 0) throw new BadReply("step without files");
    return { title: str(o["title"], "step title"), note: optStr(o["note"], "step note") ?? "", files: stepFiles };
  });
}

function toRankedFile(v: unknown, files: readonly ChangedFile[]): RankedFile {
  const o = obj(v, "ranked file");
  const file = index(o["file"], "file index", files.length);
  const old = o["old"] !== undefined && bool(o["old"], "ranked old path");
  const path = old ? files[file]!.renamedFrom : files[file]!.path;
  if (path === undefined) throw new BadReply(`file ${file} has no old path`);
  let at = 0;
  const ranges = arr(o["ranges"], "ranked ranges").map((r): [number, number] => {
    const pair = arr(r, "ranked range");
    const start = num(pair[0], "range start");
    const end = num(pair[1], "range end");
    if (start < at || end <= start || end > path.length) throw new BadReply(`ranked range ${start}, ${end}`);
    at = end;
    return [start, end];
  });
  return { file, old, ranges };
}

function toArrangement(v: unknown, files: number): Arrangement {
  const o = obj(v, "arrangement");
  const file = (f: unknown): number => index(f, "file index", files);
  return {
    version: num(o["version"], "arrangement version"),
    order: arr(o["order"], "arrangement order").map(file),
    rows: arr(o["rows"], "arrangement rows").map((r) => {
      const row = obj(r, "arrangement row");
      const place = { key: str(row["key"], "row key"), label: str(row["label"], "row label"), depth: num(row["depth"], "row depth") };
      const count = (): number => num(row["count"], "row count");
      const kind = oneOf(row["kind"], ROW_KINDS, "row kind");
      switch (kind) {
        case "step":
          return { ...place, kind, step: num(row["step"], "row step"), count: count() };
        case "other":
          return { ...place, kind };
        case "dir":
          return { ...place, kind, count: count() };
        case "file":
          return { ...place, kind, file: file(row["file"]) };
        default:
          return { ...place, kind, count: count(), collapsed: row["collapsed"] !== undefined && bool(row["collapsed"], "row collapsed") };
      }
    }),
  };
}

const ROW_KINDS = ["step", "other", "dir", "vendored", "generated", "round", "file"] as const;

function toGeneration(v: unknown): number {
  const g = num(v, "generation");
  if (g < 1) throw new BadReply(`generation ${g}`);
  return g;
}

function toMoved(v: unknown): MovedComment {
  const o = obj(v, "moved comment");
  return { id: str(o["id"], "moved id"), from: toTarget(o["from"]), to: toTarget(o["to"]) };
}

function toStatusInterval(v: unknown): number {
  const ms = num(v, "status_interval_ms");
  if (ms < 1) throw new BadReply(`status_interval_ms ${ms}`);
  return ms;
}

function toQuoteLimits(v: unknown): QuoteLimits {
  const o = obj(v, "quote limits");
  const maxLines = num(o["max_lines"], "max_lines");
  const maxIds = num(o["max_ids"], "max_ids");
  if (!Number.isInteger(maxLines) || maxLines < 1 || !Number.isInteger(maxIds) || maxIds < 1) {
    throw new BadReply(`quote limits ${maxLines}, ${maxIds}`);
  }
  return { maxLines, maxIds };
}

function toSearchLimits(v: unknown): SearchLimits {
  const o = obj(v, "search limits");
  const minChars = num(o["min_chars"], "min_chars");
  const maxBytes = num(o["max_bytes"], "max_bytes");
  if (!Number.isInteger(minChars) || minChars < 1 || !Number.isInteger(maxBytes) || maxBytes < minChars) {
    throw new BadReply(`search limits ${minChars}, ${maxBytes}`);
  }
  return { minChars, maxBytes };
}

function toStatus(v: unknown): StatusReply {
  const o = obj(v, "status");
  const counts = new Map<number, LineCount>();
  for (const c of arr(o["counts"], "counts")) {
    const co = obj(c, "line count");
    counts.set(num(co["i"], "line count index"), {
      added: num(co["added"], "added"),
      deleted: num(co["deleted"], "deleted"),
      binary: co["binary"] === undefined ? false : bool(co["binary"], "binary"),
    });
  }
  const generatedDone = bool(o["generated_done"], "generated_done");
  const generated = o["generated"] === undefined ? [] : arr(o["generated"], "generated").map((i) => num(i, "generated index"));
  // Absent when the poll said it already has the marks, or the server has not finished them.
  const whitespaceDone = o["whitespace_done"] === undefined ? false : bool(o["whitespace_done"], "whitespace_done");
  const whitespace = o["whitespace"] === undefined ? [] : arr(o["whitespace"], "whitespace").map((i) => num(i, "whitespace index"));
  return {
    generation: toGeneration(o["generation"]),
    changed: bool(o["changed"], "changed"),
    counts,
    next: num(o["next"], "next"),
    countsDone: bool(o["counts_done"], "counts_done"),
    countsError: optStr(o["counts_error"], "counts_error") ?? "",
    generated: generatedDone ? generated : null,
    generatedError: optStr(o["generated_error"], "generated_error") ?? "",
    whitespace: whitespaceDone ? whitespace : null,
    whitespaceError: optStr(o["whitespace_error"], "whitespace_error") ?? "",
    derivation: oneOf(o["derivation"], DERIVE_STATES, "derivation"),
    packages: oneOf(o["packages"], PACKAGES_STATES, "packages"),
    arrangement: num(o["arrangement"], "arrangement counter"),
    draft: num(o["draft"], "draft counter"),
  };
}

const FILE_KINDS = ["text", "binary", "submodule", "mode", "unavailable"] as const;

function toSide(v: unknown, what: string): SideInfo {
  const o = obj(v, what);
  return { present: bool(o["present"], `${what} present`), lines: num(o["lines"], `${what} lines`), size: num(o["size"], `${what} size`) };
}

function toGap(v: unknown): Gap | undefined {
  if (v === undefined) return undefined;
  const o = obj(v, "gap");
  return { from: num(o["from"], "gap from"), to: num(o["to"], "gap to"), old_from: num(o["old_from"], "gap old_from") };
}

/** Checks the reply's shape; the lines themselves are cast, as Api's comment explains. */
function toContextLines(v: unknown): ContextLines {
  const o = obj(v, "context lines");
  return { lines: arr(o["lines"], "context lines") as Line[], highlighted: bool(o["highlighted"], "highlighted") };
}

/** Checks the diff's shape down to its hunks; the hunks' lines are not walked (see Api). */
function toFileDiff(v: unknown): FileDiff {
  const o = obj(v, "file diff");
  const kind = oneOf(o["kind"], FILE_KINDS, "file kind");
  const old = toSide(o["old"], "old side");
  const neu = toSide(o["new"], "new side");
  if (kind !== "text") return { kind, old, new: neu };
  const hunks = arr(o["hunks"], "hunks").map((h): Hunk => {
    const ho = obj(h, "hunk");
    const gap = toGap(ho["gap_before"]);
    return {
      header: str(ho["header"], "hunk header"),
      blocks: arr(ho["blocks"], "hunk blocks") as Block[],
      ...(gap ? { gap_before: gap } : {}),
    };
  });
  const gapAfter = toGap(o["gap_after"]);
  return {
    kind,
    large: bool(o["large"], "large"),
    highlighted: bool(o["highlighted"], "highlighted"),
    old,
    new: neu,
    hunks,
    ...(gapAfter ? { gap_after: gapAfter } : {}),
  };
}

function toRanges(v: unknown): (readonly [number, number])[] {
  if (v === undefined) return [];
  return arr(v, "since_added").map((r) => {
    const [a, b, ...rest] = arr(r, "since_added range");
    const from = num(a, "since_added from");
    const to = num(b, "since_added to");
    if (rest.length > 0 || from < 1 || to < from) throw new BadReply("since_added range");
    return [from, to] as const;
  });
}

function toSymbolSite(value: unknown, side: SideInfo): SymbolSite | undefined {
  if (value === undefined) return undefined;
  if (!side.present) throw new BadReply("symbol on absent side");
  const site = obj(value, "symbol site");
  const span = (v: unknown): SymbolSpan => {
    const [a, b, ...rest] = arr(v, "symbol span");
    const start = num(a, "symbol start");
    const end = num(b, "symbol end");
    if (rest.length || start < 1 || end < start || end > side.lines) throw new BadReply("symbol span");
    return [start, end];
  };
  const header = span(site["header"]);
  const body = site["body"] === undefined ? undefined : span(site["body"]);
  const doc = site["doc"] === undefined ? undefined : span(site["doc"]);
  const first = site["first"] === undefined ? undefined : num(site["first"], "changed body line");
  if (first !== undefined && (!body || first < body[0] || first > body[1])) throw new BadReply("changed body line outside body");
  if ((doc && doc[1] > header[0]) || (body && body[0] < header[1])) throw new BadReply("out of order symbol spans");
  return { header, body, doc, first };
}

function toSymbols(value: unknown, diff: FileDiff, scope: Scope): SymbolOutline | undefined {
  if (value === undefined) return undefined;
  const o = obj(value, "changed symbols");
  const rows = arr(o["entries"], "changed symbols");
  const omitted = num(o["omitted"], "omitted symbols");
  const reason = optStr(o["unavailable"], "symbols unavailable");
  if (reason !== undefined) {
    if (!reason || rows.length || omitted !== 0) throw new BadReply("symbols unavailable");
    return { kind: "unavailable", reason };
  }
  if (scope !== "all" || diff.kind !== "text" || diff.large || rows.length > 500 || omitted < 0) throw new BadReply("changed symbols");
  const entries = rows.map((v): ChangedSymbol => {
    const r = obj(v, "changed symbol");
    const name = str(r["name"], "symbol name");
    const old = toSymbolSite(r["old"], diff.old);
    const head = toSymbolSite(r["new"], diff.new);
    const header = bool(r["header"], "header change");
    const body = bool(r["body"], "body change");
    const doc = bool(r["doc"], "documentation change");
    if (!name || (!old && !head) || Boolean(old && head) !== (header || body || doc)) throw new BadReply("changed symbol");
    if ((body && !old?.body && !head?.body) || (doc && !old?.doc && !head?.doc)) throw new BadReply("missing symbol span");
    return { name, old, new: head, header, body, doc };
  });
  return { kind: "compared", entries, omitted };
}

function toFileReply(v: unknown): FileReply {
  const o = obj(v, "file reply");
  const diff = toFileDiff(o);
  const wsOnly = o["ws_only"] === undefined ? undefined : arr(o["ws_only"], "ws_only").map((b) => bool(b, "ws_only"));
  if (wsOnly && (diff.kind !== "text" || wsOnly.length !== diff.hunks.length)) throw new BadReply("ws_only does not match the hunks");
  const scope = o["scope"] === undefined ? "all" : oneOf(o["scope"], ["all", "since"] as const, "scope");
  return {
    diff,
    scope,
    symbols: toSymbols(o["symbols"], diff, scope),
    sinceUnavailable: optStr(o["since_unavailable"], "since_unavailable"),
    wsOnly,
    sinceAdded: toRanges(o["since_added"]),
    earlier: o["earlier"] === undefined ? [] : arr(o["earlier"], "earlier placements").map(toPlacement),
  };
}

function toQuotes(v: unknown): Map<string, Quote> {
  const out = new Map<string, Quote>();
  for (const [id, q] of Object.entries(obj(v, "quotes"))) out.set(id, toQuote(q));
  return out;
}

function toQuote(v: unknown): Quote {
  const o = obj(v, "quote");
  return {
    code: arr(o["code"], "quote code").map((l) => str(l, "quote line")),
    note: optStr(o["note"], "quote note") ?? "",
  };
}

function toFinishReply(v: unknown): FinishReply {
  const o = obj(v, "finish reply");
  if (bool(o["delivered"], "delivered")) return { delivered: true, markdown: optStr(o["markdown"], "markdown") ?? "" };
  return { delivered: false, error: optStr(o["error"], "error") ?? "unknown error" };
}

function toSearchReply(v: unknown, files: readonly ChangedFile[]): SearchReply {
  const o = obj(v, "search reply");
  const matches = arr(o["matches"], "search matches").map((m): SearchMatch => {
    const mo = obj(m, "search match");
    const file = num(mo["file"], "match file");
    const f = files[file];
    if (!f) throw new BadReply(`match file ${file}`);
    const side = oneOf(mo["side"], SIDES, "match side");
    if ((side === "new" ? f.newPath : f.oldPath) === undefined) throw new BadReply(`match side ${side} of file ${file}`);
    const line = num(mo["line"], "match line");
    if (line < 1) throw new BadReply(`match line ${line}`);
    const match = str(mo["match"], "match text");
    if (match === "") throw new BadReply("empty match text");
    return {
      file,
      side,
      line,
      before: str(mo["before"], "match before"),
      match,
      after: str(mo["after"], "match after"),
      cutStart: bool(mo["cut_start"], "match cut_start"),
      cutEnd: bool(mo["cut_end"], "match cut_end"),
    };
  });
  return { matches, truncated: bool(o["truncated"], "truncated") };
}

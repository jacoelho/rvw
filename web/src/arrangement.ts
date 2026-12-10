// The arrangement of the changed-file list: the files each section shows and the one order every
// list and key follows (REQ-NAV-011, REQ-NAV-013). Pure and DOM-free; FileTree renders it.

import type { ReviewStep } from "./api";

/** The facts that place a file; State provides them. */
export interface Facts {
  readonly files: readonly { readonly path: string; readonly oldPath: string | undefined; readonly vendoredDir: string | undefined }[];
  readonly generated: ReadonlySet<number>;
  readonly whitespace: ReadonlySet<number>;
  readonly hideWhitespace: boolean;
  /** Files with a comment or earlier comment at load; round groups leave them out. */
  readonly commentedAtStart: ReadonlySet<number>;
  reviewedUnchanged(i: number): boolean;
}

/**
 * Where rvw's grouping puts a file: plain files stay in the tree, or in their step; the others go to
 * a vendored directory, a generated row or a round group, whatever the steps.
 */
export type Grouping = "plain" | "vendored" | "generated" | "reviewed" | "whitespace";

/** How the file list is ordered: by the agent's review steps or by directory (REQ-NAV-012). */
export type FileOrder = "agent" | "tree";

/** Where a directory's generated files go: apart in their own row, or among its other files. */
type GeneratedPlacement = "apart" | "among";

/**
 * The one precedence rule: vendored, then a comment at load (kept out of round groups), then
 * reviewed unchanged, generated, whitespace only, and plain.
 */
export function grouping(facts: Facts, i: number): Grouping {
  if (facts.files[i]?.vendoredDir !== undefined) return "vendored";
  const generated = facts.generated.has(i);
  if (facts.commentedAtStart.has(i)) return generated ? "generated" : "plain";
  if (facts.reviewedUnchanged(i)) return "reviewed";
  if (generated) return "generated";
  if (facts.hideWhitespace && facts.whitespace.has(i)) return "whitespace";
  return "plain";
}

/** The round groups, in order; their keys start with NUL, so they cannot collide with a path. */
export const ROUND_GROUPS = [
  { key: "\0reviewed", label: "Reviewed, unchanged", grouping: "reviewed" },
  { key: "\0whitespace", label: "Whitespace only", grouping: "whitespace" },
] as const;

export interface Dir {
  readonly name: string;
  readonly dirs: Map<string, Dir>;
  readonly files: { i: number; name: string }[];
  readonly generated: { i: number; name: string }[];
  /** The server named this directory a file's vendored_dir. */
  vendored: boolean;
  /** Files at any depth below. */
  count: number;
}

/** One shown step: its index in the session's steps and the files it shows, in the agent's order. */
export interface StepSection {
  readonly step: number;
  readonly files: readonly number[];
}

export interface RoundSection {
  readonly key: string;
  readonly label: string;
  readonly dir: Dir;
  readonly count: number;
}

export interface Arrangement {
  /** The steps that show a file; empty in tree order. */
  readonly steps: readonly StepSection[];
  /** The directory tree of every other file outside a round group: the tree, or "Other changes". */
  readonly tree: Dir;
  /** The round groups that hold a file. */
  readonly rounds: readonly RoundSection[];
  /** Every arranged file in shown order: steps, the tree, then the round groups. */
  readonly order: readonly number[];
}

/**
 * Arranges the files whose path or old path contains filter (lower case): each step shows its plain
 * files, and every other file goes to the tree or a round group as in tree order. Pass no steps for
 * tree order.
 */
export function arrange(facts: Facts, steps: readonly ReviewStep[], filter: string): Arrangement {
  const shown = (i: number): boolean => {
    if (!filter) return true;
    const f = facts.files[i];
    return f !== undefined && (f.path.toLowerCase().includes(filter) || (f.oldPath ?? "").toLowerCase().includes(filter));
  };
  const order: number[] = [];
  const inStep = new Set<number>();
  const sections: StepSection[] = [];
  steps.forEach((s, step) => {
    const files = s.files.filter((i) => shown(i) && grouping(facts, i) === "plain");
    if (files.length === 0) return;
    sections.push({ step, files });
    for (const i of files) inStep.add(i);
    order.push(...files);
  });
  const main: number[] = [];
  const rounds: number[][] = ROUND_GROUPS.map(() => []);
  facts.files.forEach((_, i) => {
    if (inStep.has(i) || !shown(i)) return;
    const g = grouping(facts, i);
    const r = ROUND_GROUPS.findIndex((group) => group.grouping === g);
    (r < 0 ? main : rounds[r]!).push(i);
  });
  const tree = dirsFor(facts, main, "apart");
  orderOf(tree, order);
  const roundSections: RoundSection[] = [];
  rounds.forEach((files, r) => {
    if (files.length === 0) return;
    // A round group outranks the generated row, so its files are not split again.
    const dir = dirsFor(facts, files, "among");
    orderOf(dir, order);
    roundSections.push({ key: ROUND_GROUPS[r]!.key, label: ROUND_GROUPS[r]!.label, dir, count: files.length });
  });
  return { steps: sections, tree, rounds: roundSections, order };
}

const newDir = (name: string): Dir => ({ name, dirs: new Map(), files: [], generated: [], vendored: false, count: 0 });

/** The directory tree of files. */
function dirsFor(facts: Facts, files: readonly number[], generated: GeneratedPlacement): Dir {
  const root = newDir("");
  for (const i of files) {
    const f = facts.files[i]!;
    const parts = f.path.split("/");
    const name = parts.pop() ?? f.path;
    let d = root;
    let at = "";
    for (const p of parts) {
      at = at ? `${at}/${p}` : p;
      let next = d.dirs.get(p);
      if (!next) {
        next = newDir(p);
        d.dirs.set(p, next);
      }
      if (at === f.vendoredDir) next.vendored = true;
      next.count++;
      d = next;
    }
    (generated === "apart" && facts.generated.has(i) ? d.generated : d.files).push({ i, name });
  }
  return root;
}

/**
 * The tree order of d's files: each subdirectory's in turn, then d's own files, then its generated
 * row. Collapsing single-child directory chains into one row leaves this order unchanged.
 */
function orderOf(d: Dir, out: number[]): void {
  for (const sub of d.dirs.values()) orderOf(sub, out);
  for (const f of d.files) out.push(f.i);
  for (const f of d.generated) out.push(f.i);
}

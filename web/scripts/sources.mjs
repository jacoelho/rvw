// Reads the project's own TypeScript sources for the lint checks.
import { API } from "typescript/unstable/sync";
import { resolve } from "node:path";

/** Calls check(file, checker, name, report) for each file under src, then exits 1 if it reported any problem. */
export function checkSources(check) {
  const config = resolve(import.meta.dirname, "../tsconfig.json");
  // Only the project's own sources; the program also holds TypeScript's lib files, wherever the checkout is.
  const src = resolve(import.meta.dirname, "../src") + "/";
  const api = new API({ cwd: resolve(import.meta.dirname, "..") });
  const problems = [];
  try {
    const project = api.updateSnapshot({ openProjects: [config] }).getProject(config);
    for (const name of project.program.getSourceFileNames()) {
      if (!name.startsWith(src)) continue;
      const file = project.program.getSourceFile(name);
      check(file, project.checker, name.slice(src.length), (node, text) => problems.push(`${name}:${line(file, node.pos)}: ${text}`));
    }
  } finally {
    api.close();
  }
  for (const p of problems) console.error(p);
  process.exit(problems.length === 0 ? 0 : 1);
}

function line(file, pos) {
  const text = file.text;
  let n = 1;
  for (let i = 0; i < pos; i++) if (text.charCodeAt(i) === 10) n++;
  // pos includes leading trivia; count to the first non-space character.
  for (let i = pos; i < text.length && /\s/.test(text[i]); i++) if (text.charCodeAt(i) === 10) n++;
  return n;
}

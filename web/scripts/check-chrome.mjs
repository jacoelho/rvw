// Fails when app.css marks a chosen or hovered control with the accent as a fill or an edge bar.
// The colour budget at the top of app.css keeps chrome neutral: a chosen row, tab or pill takes the
// neutral --frame-active fill. The accent stays on focus rings, links, the line selection and data,
// which this check leaves alone because their selectors name no state.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const path = process.argv[2] ?? resolve(import.meta.dirname, "../src/app.css");
const css = readFileSync(path, "utf8");
// A state a control is in: chosen, current, pressed or hovered.
const state = /\[aria-(current|selected|pressed)|\.(selected|sel|on|active)\b|:hover/;
// A fill or an edge: what the tinted row and the left bar were drawn with.
const paint = /^(background(-color)?|box-shadow|border(-left|-right|-color)?)$/;
const problems = [];
// Comments blanked to spaces and newlines, so offsets still give line numbers.
const text = css.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "));
for (const m of text.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
  const selector = m[1].trim();
  if (selector.startsWith("@") || !state.test(selector)) continue;
  for (const decl of m[2].split(";")) {
    const [prop, ...rest] = decl.split(":");
    const value = rest.join(":");
    if (!paint.test(prop.trim()) || !/var\(--accent/.test(value)) continue;
    const line = text.slice(0, m.index + m[0].indexOf(decl)).split("\n").length;
    problems.push(`${path}:${line}: ${selector} paints ${prop.trim()} with the accent; chrome takes --frame-active`);
  }
}
for (const p of problems) console.error(p);
process.exit(problems.length === 0 ? 0 : 1);

// Fails when app.css marks a chosen or hovered control with the accent as a fill or an edge.
// The colour budget at the top of app.css keeps chrome neutral: a chosen row, tab or pill takes the
// neutral --frame-active fill. The accent stays on focus rings, links, the line selection and data,
// which this check leaves alone because their selectors name no state.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const path = process.argv[2] ?? resolve(import.meta.dirname, "../src/app.css");
const css = readFileSync(path, "utf8");
// A state a control is in: chosen, current, pressed, expanded, checked or hovered.
const state = /\[aria-(current|selected|pressed|expanded|checked)|\.(selected|sel|on|active)\b|:(hover|focus-within|checked)/;
// A fill or an edge: background, box-shadow, outline and every border.
const paint = /^(background(-color|-image)?|box-shadow|outline(-color)?|border(-[a-z-]+)?)$/;
const problems = [];
// Comments blanked to spaces and newlines, so offsets still give line numbers.
const text = css.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "));
const rules = [...text.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({
  m,
  selector: m[1].trim(),
  decls: m[2].split(";").map((d) => {
    const [prop, ...rest] = d.split(":");
    return { raw: d, prop: prop.trim(), value: rest.join(":").trim() };
  }),
}));
// The accent's own variables, and any variable set to one of them or to the same colour in the same rule.
const accent = new Set(["--accent", "--accent-soft"]);
for (let grew = true; grew; ) {
  grew = false;
  for (const r of rules) {
    const colours = new Set(r.decls.filter((d) => accent.has(d.prop)).map((d) => d.value.toLowerCase()));
    for (const d of r.decls) {
      if (!d.prop.startsWith("--") || accent.has(d.prop)) continue;
      const refs = [...d.value.matchAll(/var\((--[\w-]+)/g)].some((v) => accent.has(v[1]));
      if (refs || colours.has(d.value.toLowerCase())) {
        accent.add(d.prop);
        grew = true;
      }
    }
  }
}
for (const { m, selector, decls } of rules) {
  if (selector.startsWith("@") || !state.test(selector)) continue;
  for (const d of decls) {
    if (!paint.test(d.prop)) continue;
    const uses = [...d.value.matchAll(/var\((--[\w-]+)/g)].map((v) => v[1]).find((v) => accent.has(v));
    if (!uses) continue;
    const line = text.slice(0, m.index + m[0].indexOf(d.raw)).split("\n").length;
    problems.push(`${path}:${line}: ${selector} paints ${d.prop} with ${uses}, an accent colour; chrome takes --frame-active`);
  }
}
for (const p of problems) console.error(p);
process.exit(problems.length === 0 ? 0 : 1);

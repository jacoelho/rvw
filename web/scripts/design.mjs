import { readFileSync, writeFileSync } from "node:fs";

const design = new URL("../../DESIGN.md", import.meta.url);
const css = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");
const [light, dark] = [...css.matchAll(/:root\s*\{([^}]+)\}/g)].map(([, block]) =>
  new Map([...block.matchAll(/--([\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value])),
);

function token(theme, name) {
  const value = theme.get(name);
  if (!value) throw new Error(`Missing --${name} in web/src/app.css`);
  return value;
}

const header = ["---", "version: alpha", "name: rvw", "colors:"];
const components = [
  ["frame", "frame", "muted"],
  ["selected-file", "frame-active", "fg", "control"],
  ["sheet", "sheet", "fg", "sheet"],
  ["finding", "raised", "fg", "card"],
  ["finish", "primary", "primary-fg", "control"],
  ["unchecked", "notice-bg", "notice-ink", "control"],
  ["agent", "agent-bg", "agent-ink"],
  ["human", "you-bg", "you-ink"],
  ["added-line", "add-bg", "fg"],
  ["removed-line", "del-bg", "fg"],
  ["selection", "sel-bg", "fg"],
  ["source-link", "sheet", "link"],
  ["breaking", "sheet", "warning"],
];
const roles = new Set(components.flatMap(([, bg, text]) => [bg, text]));
for (const [name, theme] of [["light", light], ["dark", dark]]) {
  header.push("  " + name + ":");
  for (const role of roles) header.push(`    ${role}: "${token(theme, role)}"`);
}
header.push("rounded:");
for (const role of ["sheet", "card", "control"]) header.push(`  ${role}: ${token(light, "radius-" + role)}`);
header.push("spacing:");
for (const role of ["inset", "row", "control-h", "subbar-h", "bar-h"]) header.push(`  ${role}: ${token(light, role)}`);

header.push("components:");
for (const [name, bg, text, rounded] of components) {
  for (const theme of ["light", "dark"]) {
    header.push(`  ${name}-${theme}:`, `    backgroundColor: "{colors.${theme}.${bg}}"`, `    textColor: "{colors.${theme}.${text}}"`);
    if (rounded) header.push(`    rounded: "{rounded.${rounded}}"`);
  }
}

const doc = readFileSync(design, "utf8");
const start = doc.indexOf("\ntypography:\n");
if (!doc.startsWith("---\n") || start < 0 || start > doc.indexOf("\n---\n")) throw new Error("Expected typography in DESIGN.md front matter");
const next = header.join("\n") + doc.slice(start);
if (process.argv.includes("--write")) writeFileSync(design, next);
else if (doc !== next) {
  console.error("DESIGN.md tokens are stale. Run make design.");
  process.exitCode = 1;
}

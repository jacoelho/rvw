// Fails when a view gives the page text, a tooltip or an accessible name without dom.ts, which marks
// hidden characters (REQ-DIFF-014). A value whose type is a string literal is rvw's own text.
import { isAssignmentOperator, SyntaxKind } from "typescript/unstable/ast";

import { checkSources } from "./sources.mjs";

// They own the marking.
const owners = new Set(["dom.ts", "code.ts"]);
const properties = new Set(["textContent", "innerText", "nodeValue", "data", "title", "ariaLabel", "ariaDescription"]);
const attributes = new Set(["aria-label", "aria-description", "title"]);
const methods = new Set(["append", "prepend", "replaceChildren", "before", "after", "replaceWith", "createTextNode", "insertAdjacentText"]);

/** The expressions node puts on the page as text, or as nodes that may be text. */
function shown(node) {
  if (node.kind === SyntaxKind.BinaryExpression && node.left.kind === SyntaxKind.PropertyAccessExpression) {
    return isAssignmentOperator(node.operatorToken.kind) && properties.has(node.left.name.text) ? [node.right] : [];
  }
  if (node.kind === SyntaxKind.NewExpression) return node.expression.text === "Text" ? [...(node.arguments ?? [])] : [];
  if (node.kind !== SyntaxKind.CallExpression || node.expression.kind !== SyntaxKind.PropertyAccessExpression) return [];
  const name = node.expression.name.text;
  if (name === "setAttribute") return attributes.has(node.arguments[0]?.text) ? [node.arguments[1]] : [];
  return methods.has(name) ? [...node.arguments] : [];
}

checkSources((file, checker, name, report) => {
  if (owners.has(name)) return;
  const visit = (node) => {
    for (const value of shown(node)) {
      const type = checker.getTypeAtLocation(value);
      // Quoted literal types are removed, so what is left names string only for a value of any text.
      const rest = type === undefined ? "any" : checker.typeToString(type).replace(/"(?:[^"\\]|\\.)*"/g, "");
      if (/\b(?:string|any|unknown)\b/.test(rest)) report(value, "shows text directly; use h, setText, appendText, setTitle or setLabel");
    }
    node.forEachChild(visit);
  };
  file.forEachChild(visit);
});

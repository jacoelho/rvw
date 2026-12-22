// Fails when a union type is written inline instead of behind a named type alias. Two unions may
// stay inline: one type with null or undefined, which is optionality, not a union of values; and
// the key list of Pick or Omit, which names members of a type, not values.
import { SyntaxKind } from "typescript/unstable/ast";

import { checkSources } from "./sources.mjs";

const nullish = new Set([SyntaxKind.NullKeyword, SyntaxKind.UndefinedKeyword]);
const isNullish = (t) => nullish.has(t.kind) || (t.kind === SyntaxKind.LiteralType && t.literal.kind === SyntaxKind.NullKeyword);

const keyLists = new Set(["Pick", "Omit"]);
const isKeyList = (parent) =>
  parent.kind === SyntaxKind.TypeReference && parent.typeName.kind === SyntaxKind.Identifier && keyLists.has(parent.typeName.text);

checkSources((file, _checker, _name, report) => {
  const visit = (node, parent) => {
    if (node.kind === SyntaxKind.UnionType && parent.kind !== SyntaxKind.TypeAliasDeclaration && !isKeyList(parent)) {
      const values = node.types.filter((t) => !isNullish(t));
      if (values.length > 1) report(node, "inline union; name it with a type alias");
    }
    node.forEachChild((child) => visit(child, node));
  };
  file.forEachChild((child) => visit(child, file));
});

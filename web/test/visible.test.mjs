import assert from "node:assert/strict";
import { test } from "node:test";

import { visible, visibleLine } from "../src/visible.ts";

test("characters that hide or reorder text are marked", () => {
  for (const [text, want] of [
    ["if admin { /*\u{202e} } \u{2066}if user\u{2069} */", "if admin { /*<U+202E> } <U+2066>if user<U+2069> */"],
    ["a\u{200b}b\u{ad}c\u{feff}", "a<U+200B>b<U+00AD>c<U+FEFF>"],
    ["x\x1b[31m\x9b\x7f\0", "x<U+001B>[31m<U+009B><U+007F><U+0000>"],
    ["\u{3164} = 1\u{2028}", "<U+3164> = 1<U+2028>"],
    ["a\u{e0041}", "a<U+E0041>"],
    ["user\u{200d}Name\u{fe0f}", "user<U+200D>Name<U+FE0F>"],
    ["\u{200d}x", "<U+200D>x"],
    ["\xe9\u{e0100}\u{e0101}\u{fe01}", "\xe9\u{e0100}<U+E0101><U+FE01>"],
    ["\xe9\u{200d}\u{200d}\u{200c}", "\xe9\u{200d}<U+200D><U+200C>"],
    ["\xe9\u{200d}\u{fe0f}", "\xe9\u{200d}<U+FE0F>"],
    ["\xe9\u{fe0f}\u{200d}\u{200d}", "\xe9\u{fe0f}\u{200d}<U+200D>"],
    ["\xe9\u{200b}\u{200d}", "\xe9<U+200B><U+200D>"],
    ["// note\revil()", "// note<U+000D>evil()"],
    ["run.sh\r", "run.sh<U+000D>"],
  ]) assert.equal(visible(text), want);
});

test("ordinary text is unchanged", () => {
  const emoji = ["\u{1f469}\u{200d}\u{1f4bb}", "\u{2764}\u{fe0f}", "\u{2764}\u{fe0f}\u{200d}\u{1f525}", "\u{1f468}\u{1f3fd}\u{200d}\u{2764}\u{fe0f}\u{200d}\u{1f468}", "\u{1f44d}\u{1f3fd}"];
  const scripts = ["\u{645}\u{6cc}\u{200c}\u{62e}", "\u{5e9}\u{5dc}", "\u{65e5}\u{672c}", "\u{845b}\u{e0100}", "\u{20bb7}\u{e0100}", "\u{915}\u{94d}\u{200d}\u{937}", "no\xa0break"];
  for (const text of ["", "a\tb\nc", "crlf\r\nlast", "<U+202E>", ...emoji, ...scripts]) assert.equal(visible(text), text);
});

test("a slice is marked as it is within the whole text", () => {
  assert.equal(visible("\u{1f469}\u{200d}\u{1f4bb}", 2, 3), "\u{200d}");
  assert.equal(visible("\u{20bb7}\u{e0100}\u{e0101}", 2, 6), "\u{e0100}<U+E0101>");
  assert.equal(visible("a\rb", 0, 2), "a<U+000D>");
  assert.equal(visible("a\r\n", 0, 2), "a\r");
});

test("a line's final carriage return is unmarked, and any other is marked", () => {
  assert.equal(visibleLine("a\r"), "a\r");
  assert.equal(visibleLine("a\rb\r\r"), "a<U+000D>b<U+000D>\r");
});

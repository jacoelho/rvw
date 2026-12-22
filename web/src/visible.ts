// Every text the page shows passes through visible (REQ-DIFF-014).

/** Characters that show nothing or reorder the text around them, less tab and line feed. */
const HIDDEN_CLASS = String.raw`\0-\x08\x0b-\x1f\x7f-\x9f\u{2028}\u{2029}\u{fff9}-\u{fffb}\p{Default_Ignorable_Code_Point}\p{Bidi_Control}`;
const HIDDEN = new RegExp(`[${HIDDEN_CLASS}]`, "gu");

const VISIBLE_NON_ASCII = `[^\\0-\\x7f${HIDDEN_CLASS}]`;

/**
 * The hidden characters left unmarked: a carriage return that ends a line, and the one variation selector
 * and one joiner that emoji and some scripts put after a character. Sticky, to test one place in a text.
 */
const ALLOWED = new RegExp(
  `\\r(?=\\n)|(?<=${VISIBLE_NON_ASCII})\\p{Variation_Selector}|(?<=${VISIBLE_NON_ASCII}\\p{Variation_Selector}?)\\p{Join_Control}`,
  "uy",
);

/**
 * text[from, to) with each hidden character written as <U+202E>, except those ALLOWED matches. The rest of
 * text decides that, so a slice is marked as it is within the whole.
 */
export function visible(text: string, from = 0, to = text.length): string {
  return text.slice(from, to).replace(HIDDEN, (c, offset: number) => {
    ALLOWED.lastIndex = from + offset;
    if (ALLOWED.test(text)) return c;
    return `<U+${c.codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0")}>`;
  });
}

/** visible for one line of a file, without its line feed: a final carriage return belongs to the line break. */
export function visibleLine(line: string): string {
  return visible(`${line}\n`, 0, line.length);
}

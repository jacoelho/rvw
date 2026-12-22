# 07: Write and edit comments

Delivers: TUR-7, TUR-15, TUR-19, TUR-20, TUL-12, TUR-28, TUR-29, TUR-30, TUR-31
Tests: acceptance/07

An editor opens under the line. Ctrl+S saves. Quitting warns about unsaved text. A comment saved in one client shows in the other.

## Acceptance

1. In a new 60-line file, move to line 40, press `c`, type `first`, Enter, `second`, then Ctrl+S - screen and HTTP; catches: a one-line editor, an editor away from its line, a comment on the wrong line, Ctrl+S not saving; expected: the editor is drawn between lines 40 and 41, and GET /api/session holds one human comment on new line 40 with body `first\nsecond`; doubles: fake `open`; reuse: none [TUR-7, TUR-15]
2. Unsaved text: type three lines, press Esc then `n`, Esc then `y`; in a new editor type half a comment, press Ctrl+C then `n`, Ctrl+C then `y`; compared with Esc in an empty editor and a quit without text - screen and HTTP; catches: silent loss of text on Esc or on quit, a warning that always shows; expected: Esc asks before it drops the text, `n` keeps all three lines in the editor, and `y` closes the editor with no comment saved; the quit question says unsaved text will be lost, `n` keeps the text in the editor, and `y` exits with no comment saved; the empty editor closes without a question, and without text the quit question has no such warning; doubles: fake `open`; reuse: none [TUR-19, TUR-31]
3. On the first of two agent comments, whose body is `\tif x {\n\t\treturn\n\t}`, press Enter, append `!` and save; on the second press `x` then `n`, then `x` then `y` - screen and HTTP; catches: tabs dropped or only the first one replaced, a delete without a question, the wrong comment deleted; expected: the first body is `    if x {\n        return\n    }!` and its author is `human` (README); with the cursor on the second comment the bottom row has `enter edit` and `x delete` (design); `x` shows a question and that comment stays in GET /api/session, also after `n`; after `y` it is gone from the screen and the session, and the first comment is still there; doubles: fake `open`; reuse: none [TUR-20, TUR-28]
4. TUI and Chrome open on one review: add a comment in Chrome, then another in the TUI - screen and Chrome; catches: a client that needs a reload, sharing in one direction only; expected: each comment's text shows in the other client within 5 s of being saved; doubles: fake `open`; reuse: Chrome helpers of cmd/rvw/cdp_test.go as the model [TUL-12]
5. With the keyboard only: in a new 60-line file press `V` on line 40, Down four times, `c`, type and save, then `V` on line 54, Up four times, `c`, type and save; at 160 columns press `s` in a file whose old line 10 was changed into new line 12, and comment with `c` on that row with the old side focused, then after Tab with the new side focused - screen and HTTP; catches: a range off by one or that extends only downwards, a removed line that cannot take a comment, `c` on the wrong side; expected: GET /api/session holds exactly four new human comments with their own texts: new lines 40 to 44, new lines 50 to 54, old line 10 and new line 12; Tab moves the heavy rule from under Old to under New (design); doubles: fake `open`; reuse: none [TUR-29, TUR-30]

## Out of scope

Selecting a range with the mouse.

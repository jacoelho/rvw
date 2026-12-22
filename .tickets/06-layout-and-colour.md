# 06: Fit the screen to the terminal

Delivers: TUR-8, TUR-9, TUR-10, TUR-11, TUR-12, TUR-23, TUR-24, TUR-41
Tests: acceptance/06

The unified and side-by-side views, the narrow layouts, the size message, the light and dark palettes and the view without colour.

## Acceptance

1. At 200 columns press `s`, resize to 90, then back to 200 - screen; catches: a cramped split view, a forgotten choice; expected: at 200 the old and new text of a changed line share one screen row, at 90 they are on separate rows, back at 200 they share one row again without a key press; doubles: fake `open`; reuse: none [TUR-8]
2. One review resized through 100x30, 99x30, 80x30, 40x10, 39x24 and 80x9 - screen; catches: limits off by one, a hidden list with no way back, a broken small screen; expected: 100 shows list and diff together; 99 and 80 show one of them, and Tab shows the other and Tab again returns; 40x10 shows the review; 39x24 and 80x9 show only a message with 40 and 10 and no file name; doubles: fake `open`; reuse: none [TUR-9, TUR-10]
3. A file with one added and one removed line, on a terminal that answers the background colour query with white, then with black, then with `NO_COLOR=1 rvw attach` - screen cell colours and raw bytes; catches: one fixed palette, colour codes sent anyway, a cursor that disappears without colour; expected: on white, the text of added and removed lines is darker than its background; on black it is lighter; the added-line colours differ between the two; with NO_COLOR there are no colour codes (SGR 30-49 and 90-107), `+` is on the added line, `-` on the removed line, and the cursor line has a text style its neighbours lack, which moves with Down; doubles: the test terminal answers the query, fake `open`; reuse: none [TUR-11, TUR-12, TUR-41]
4. At 120 columns read the bottom row with the file list focused, press Tab and read it with the diff focused, then resize to 40 columns - screen; catches: one fixed row of keys for all panels, a hint cut in the middle, a lost pointer to the keys; expected: the list's row has `enter go to diff` and not `tab list`, the diff's row has `tab list` and not `enter go to diff` (Panels in the design); at 40 columns the row is the first whole hints of the diff's 120-column row in the same order, then `? keys` complete at the end, with no part of any other hint; doubles: fake `open`; reuse: none [TUR-23, TUR-24]

## Out of scope

Themes chosen by the user.

# 12: Use the mouse

Delivers: TUR-6
Tests: acceptance/12

Clicking, wheel scrolling, and dragging across line numbers to select a range.

## Acceptance

1. Click a file name, turn the wheel over the diff, then drag from line number 44 up to 40, press `c`, type and Ctrl+S - screen and HTTP; catches: mouse input ignored, a selection that only works downwards, a range off by one; expected: the clicked file's diff shows, the first visible line number rises after the wheel, and the session holds one comment on new lines 40 to 44; doubles: fake `open`; reuse: TestBrowserDragSelectsRange as the model [TUR-6]

## Out of scope

Dragging to resize regions.

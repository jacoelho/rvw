# 11: Show diagrams

Delivers: TUR-2, TUR-16, TUR-17, TUR-18
Tests: acceptance/11

Each diagram is drawn with box characters at full size, with change signs and a list of nodes that opens files.

## Acceptance

1. A seed diagram of 12 nodes and 15 edges with one added node, one modified node and one removed edge, under NO_COLOR=1 - screen; catches: a text list in place of a drawing, change marks shown only by colour; expected: all 12 labels appear inside boxes of box characters (U+2500-257F), the added node carries `+`, the modified node `~` and the removed edge `-`, and unmarked parts carry none; doubles: fake `open`; reuse: none [TUR-2, TUR-18]
2. A chain of 40 nodes, and a node with 30 targets, in a 100x30 terminal - screen; catches: a drawing shrunk or cut to fit; expected: the first two boxes and their connecting line look the same at 100 and at 200 columns; the last label of the chain is hidden at first and shows whole after scrolling right; the last target shows whole after scrolling down; doubles: fake `open`; reuse: none [TUR-16]
3. In the node list, Enter on a node naming a.txt, then on a node naming c.txt, b.txt and d.txt - screen; catches: a node that opens a guessed file; expected: the first shows the diff of a.txt; the second lists the three files, and choosing b.txt shows its diff; doubles: fake `open`; reuse: seed of TestBrowserDiagrams [TUR-17]

## Out of scope

Selecting a node in the drawing itself.

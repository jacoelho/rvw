---
version: alpha
name: rvw
colors:
  light:
    frame: "#f3f5f4"
    muted: "#5b5e60"
    frame-active: "#dfe4e3"
    fg: "#131416"
    sheet: "#ffffff"
    raised: "#f6f7f7"
    primary: "#17191b"
    primary-fg: "#ffffff"
    notice-bg: "#fffbeb"
    notice-ink: "#6b3a0b"
    agent-bg: "#eeeafb"
    agent-ink: "#47308c"
    you-bg: "#e2eff2"
    you-ink: "#0f4552"
    add-bg: "#eaf6ee"
    del-bg: "#fcecec"
    sel-bg: "#fff3bf"
    link: "#175f71"
    warning: "#92400e"
  dark:
    frame: "#0c0d0f"
    muted: "#a2a6ad"
    frame-active: "#2a2d32"
    fg: "#eceef0"
    sheet: "#141518"
    raised: "#1a1c1f"
    primary: "#f2f3f5"
    primary-fg: "#0c0d0f"
    notice-bg: "#2b2414"
    notice-ink: "#e9c47e"
    agent-bg: "#241e3b"
    agent-ink: "#c6b8fb"
    you-bg: "#10262c"
    you-ink: "#9ed6e2"
    add-bg: "#11241a"
    del-bg: "#28161a"
    sel-bg: "#3a3000"
    link: "#7cc6d6"
    warning: "#e5a93b"
rounded:
  sheet: 12px
  card: 8px
  control: 6px
spacing:
  inset: 8px
  row: 20px
  control-h: 30px
  subbar-h: 44px
  bar-h: 48px
components:
  frame-light:
    backgroundColor: "{colors.light.frame}"
    textColor: "{colors.light.muted}"
  frame-dark:
    backgroundColor: "{colors.dark.frame}"
    textColor: "{colors.dark.muted}"
  selected-file-light:
    backgroundColor: "{colors.light.frame-active}"
    textColor: "{colors.light.fg}"
    rounded: "{rounded.control}"
  selected-file-dark:
    backgroundColor: "{colors.dark.frame-active}"
    textColor: "{colors.dark.fg}"
    rounded: "{rounded.control}"
  sheet-light:
    backgroundColor: "{colors.light.sheet}"
    textColor: "{colors.light.fg}"
    rounded: "{rounded.sheet}"
  sheet-dark:
    backgroundColor: "{colors.dark.sheet}"
    textColor: "{colors.dark.fg}"
    rounded: "{rounded.sheet}"
  finding-light:
    backgroundColor: "{colors.light.raised}"
    textColor: "{colors.light.fg}"
    rounded: "{rounded.card}"
  finding-dark:
    backgroundColor: "{colors.dark.raised}"
    textColor: "{colors.dark.fg}"
    rounded: "{rounded.card}"
  finish-light:
    backgroundColor: "{colors.light.primary}"
    textColor: "{colors.light.primary-fg}"
    rounded: "{rounded.control}"
  finish-dark:
    backgroundColor: "{colors.dark.primary}"
    textColor: "{colors.dark.primary-fg}"
    rounded: "{rounded.control}"
  unchecked-light:
    backgroundColor: "{colors.light.notice-bg}"
    textColor: "{colors.light.notice-ink}"
    rounded: "{rounded.control}"
  unchecked-dark:
    backgroundColor: "{colors.dark.notice-bg}"
    textColor: "{colors.dark.notice-ink}"
    rounded: "{rounded.control}"
  agent-light:
    backgroundColor: "{colors.light.agent-bg}"
    textColor: "{colors.light.agent-ink}"
  agent-dark:
    backgroundColor: "{colors.dark.agent-bg}"
    textColor: "{colors.dark.agent-ink}"
  human-light:
    backgroundColor: "{colors.light.you-bg}"
    textColor: "{colors.light.you-ink}"
  human-dark:
    backgroundColor: "{colors.dark.you-bg}"
    textColor: "{colors.dark.you-ink}"
  added-line-light:
    backgroundColor: "{colors.light.add-bg}"
    textColor: "{colors.light.fg}"
  added-line-dark:
    backgroundColor: "{colors.dark.add-bg}"
    textColor: "{colors.dark.fg}"
  removed-line-light:
    backgroundColor: "{colors.light.del-bg}"
    textColor: "{colors.light.fg}"
  removed-line-dark:
    backgroundColor: "{colors.dark.del-bg}"
    textColor: "{colors.dark.fg}"
  selection-light:
    backgroundColor: "{colors.light.sel-bg}"
    textColor: "{colors.light.fg}"
  selection-dark:
    backgroundColor: "{colors.dark.sel-bg}"
    textColor: "{colors.dark.fg}"
  source-link-light:
    backgroundColor: "{colors.light.sheet}"
    textColor: "{colors.light.link}"
  source-link-dark:
    backgroundColor: "{colors.dark.sheet}"
    textColor: "{colors.dark.link}"
  breaking-light:
    backgroundColor: "{colors.light.sheet}"
    textColor: "{colors.light.warning}"
  breaking-dark:
    backgroundColor: "{colors.dark.sheet}"
    textColor: "{colors.dark.warning}"
typography:
  title:
    fontFamily: SF Pro Text
    fontSize: 15px
    fontWeight: 600
  body:
    fontFamily: SF Pro Text
    fontSize: 13px
    lineHeight: 1.45
  label:
    fontFamily: SF Pro Text
    fontSize: 12px
    fontWeight: 500
  code:
    fontFamily: SF Mono
    fontSize: 13px
    lineHeight: 20px
---

## Overview

rvw is a local macOS review desk. The reviewer needs to read code, check an agent's claims,
and decide what to send. Keep the surrounding controls quiet. Give the diff the largest
uninterrupted surface and keep Finish visible while the reviewer moves between views.

## Colors

Use light and dark palettes according to the system preference. The frame holds navigation.
The sheet holds evidence. Active navigation uses the neutral frame-active fill. Reserve teal
for focus, links, line selections and the current file in the review strip.

Green and red distinguish additions and deletions. Keep the plus and minus marks. Amber
draws attention to breaks, incomplete analysis and code lines that hold hidden characters. Violet identifies an agent's contribution.
Use words and accessible names for status, verdict and authorship.

## Typography

Use system fonts with no downloads. Use SF Pro for controls and sentences, and SF Mono for
source, names and locations. Keep counts aligned with tabular figures. Put the important
name first and make the full text available when the index elides it.

## Layout

Align the sidebar and file header. Maintain the inset around the sheet. When a window
narrows, let the progress strip shrink before truncating the source. At 900px the sidebar
moves behind Files and progress uses a second row. Compare old and new quotes side by side
when each has at least 360px. Otherwise stack them in reading order.

## Elevation & Depth

Use a hairline border around the sheet. Reserve the floating shadow for temporary surfaces
such as the palette and dialog. Keep the frame visible through the backdrop.

## Shapes

Use the largest radius on the sheet, the middle radius on findings and the smallest on
controls. Reserve pills for short labels. Preserve the rectangular shape of source lines.

## Motion & Micro-interaction

Keep navigation immediate. Retain the focused control when results arrive. A keyboard
user should see which declaration a jump will open. Keep the previous position on return.
Avoid animated reordering of code and controls.

## Voice & Content Strategy

Name the action and its target. Use “Show all” to leave a restricted view and “Retry” beside
a failed request. Keep the reason close to the affected package. Describe overlap as a
location. A missing comparison cannot establish compatibility.

## Components

- **Interface changes** groups the comparison status and counts above the filters. Keep
  unchecked work visible. Put toolchain settings and exclusions under Analysis scope.
- **Findings** lead with the symbol, status and verdict. Keep the package filter separate
  from the old and new source links. Distinguish the affected declaration from its cause.
- **Changed symbols** groups jump targets by side. Keep the current row visible and provide
  keyboard hints. A syntax change carries no API verdict.
- **Finish** is the primary action. Keep secondary controls outlined and cancellation distinct.

## Do's and Don'ts

- Check both themes, the narrow window and keyboard navigation with a long path.
- Keep scrolling local to the source region when a code line is too wide.
- Avoid using color alone, tinting selected tabs with the accent, or clipping focus rings.
- Keep runtime behavior in [the contract](docs/contract.md). The visual tokens above
  typography come from [app.css](web/src/app.css). Run `make design` to refresh them.

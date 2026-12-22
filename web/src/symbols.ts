import type { ChangedSymbol, Side, SymbolOutline } from "./api";
import { count, h, setLabel, setTitle } from "./dom";
import { VirtualList } from "./scroller";

type SymbolPart = "Header" | "Body" | "Docs";
type Jump = (side: Side, line: number) => void;

export interface SymbolDialog {
  open(): void;
  close(): void;
}

export function symbolDialog(outline: SymbolOutline, jump: Jump, showAll?: () => void): SymbolDialog {
  const dialog = h("dialog", "symbols");
  const view = {
    open: (): void => {
      document.body.append(dialog);
      dialog.showModal();
    },
    close: (): void => dialog.close(),
  };
  dialog.addEventListener("close", () => {
    if (!dialog.open) dialog.remove();
  });
  dialog.setAttribute("aria-label", "Changed symbols");
  dialog.addEventListener("keydown", (event) => event.stopPropagation());
  const title = h("div", "symbols-title");
  const close = h("button", "btn", "Close");
  close.addEventListener("click", () => dialog.close());
  title.append(h("strong", "", "Changed symbols"), h("span", "spacer"), close);
  dialog.append(title);
  if (outline.kind === "unavailable") {
    dialog.append(h("p", "symbols-info", outline.reason));
    if (showAll) {
      const all = h("button", "btn", "Show all");
      all.addEventListener("click", () => {
        dialog.close();
        showAll();
      });
      dialog.append(all);
    }
    return view;
  }
  const { entries, omitted } = outline;
  title.firstElementChild!.after(h("span", "symbols-count", count(entries.length + omitted)));
  dialog.append(h("p", "symbols-info", "Go source edits include formatting and ignore build selection. Unpaired entries show one side."));
  if (omitted) dialog.append(h("p", "symbols-info", `${omitted} omitted at the 500-entry or 256 KiB limit.`));
  if (!entries.length) {
    if (!omitted) dialog.append(h("p", "symbols-info", "No changed declarations in this file."));
    return view;
  }
  const scroll = h("div", "symbols-list");
  const help = h("div", "symbols-help");
  help.append(h("kbd", "", "↑"), h("kbd", "", "↓"), "Move", h("kbd", "", "Tab"), "Choose location",
    h("kbd", "", "Enter"), "Open", h("kbd", "", "Esc"), "Close");
  dialog.append(scroll, help);
  const list = new VirtualList(scroll, 0, 76);
  let last = 0;
  let action = 0;
  const focus = (): void => {
    list.scrollToIndex(last);
    const row = list.element(last)!;
    row.scrollIntoView({ block: "nearest" });
    const buttons = row.querySelectorAll("button");
    const button = buttons[Math.min(action, buttons.length - 1)]!;
    button.focus({ preventScroll: true });
    button.scrollIntoView({ block: "nearest", inline: "nearest" });
  };
  list.setSource({
    count: () => entries.length,
    key: String,
    id: String,
    variable: () => true,
    render: (i) => {
      const row = symbolRow(entries[i]!, (side, line) => {
        dialog.close();
        jump(side, line);
      });
      row.addEventListener("focusin", (event) => {
        last = i;
        action = [...row.querySelectorAll("button")].findIndex((b) => b === event.target);
      });
      return row;
    },
  });
  dialog.addEventListener("keydown", (event) => {
    switch (event.key) {
      case "ArrowUp": last = Math.max(0, last - 1); break;
      case "ArrowDown": last = Math.min(entries.length - 1, last + 1); break;
      case "Home": last = 0; break;
      case "End": last = entries.length - 1; break;
      default: return;
    }
    event.preventDefault();
    focus();
  });
  return {
    open: () => {
      view.open();
      list.refresh();
      focus();
    },
    close: view.close,
  };
}

function symbolRow(change: ChangedSymbol, jump: Jump): HTMLElement {
  const row = h("div", "symbol");
  const label = h("div", "symbol-label");
  const name = h("code", "", change.name);
  setTitle(name, change.name);
  const parts = [change.header && "Header", change.body && "Body", change.doc && "Documentation"].filter(Boolean);
  label.append(name, h("span", "muted", parts.join(" · ") || "Unpaired"));
  row.append(label);
  const actions = h("div", "symbol-links");
  for (const side of ["old", "new"] as const) {
    const site = change[side];
    if (!site) continue;
    const group = h("div", "symbol-side");
    group.append(h("span", "muted", side === "old" ? "Old" : "New"));
    actions.append(group);
    const add = (part: SymbolPart, line: number): void => {
      const button = h("button", "link", `${part} L${line}`);
      setLabel(button, `${change.name} ${side} ${part} line ${line}`);
      button.addEventListener("click", () => jump(side, line));
      group.append(button);
    };
    add("Header", site.header[0]);
    if (change.body && site.first) add("Body", site.first);
    if (change.doc && site.doc) add("Docs", site.doc[0]);
  }
  row.append(actions);
  return row;
}

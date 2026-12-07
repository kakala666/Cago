// The shortcut registry: every keyboard shortcut of the UI. The shell runs
// those with a run function and lists all of them in the shortcuts panel;
// those marked for the status bar show there too. A new shortcut is one
// entry here (and its texts in lib/i18n).
import type { ParseKeys } from "i18next";
import { useEffect, useRef } from "react";

/** What a shortcut can do. */
export interface ShortcutContext {
  /** Goes to an address, as the router's navigate. */
  go: (to: { to: string; search?: Record<string, string> }) => void;
  openSearch: () => void;
  openShortcuts: () => void;
  toggleTerminals: () => void;
  /** Opens a terminal on the selected machine, if any, as its Terminal button. */
  openSelectedTerminal: () => void;
}

export interface Shortcut {
  id: string;
  /** The i18n key of what it does. */
  labelKey: ParseKeys;
  /** Its keys as shown, such as "Ctrl+K"; several are alternatives. */
  keys: readonly string[];
  /** In a browser, the keys that stand in for keys it keeps for itself. */
  browserKeys?: readonly string[];
  /**
   * What it does. Without one, a component handles the keys itself where
   * they apply (the lists, the search) and the entry only lists them.
   */
  run?: (ctx: ShortcutContext) => void;
  /**
   * Also when the focused component takes the keys, as a terminal takes
   * almost every key: it gets them before that component does.
   */
  always?: boolean;
  /** Shown in the status bar, with this short name. */
  statusKey?: ParseKeys;
}

export const shortcuts: readonly Shortcut[] = [
  {
    id: "search",
    labelKey: "shortcuts.search",
    keys: ["Ctrl+K"],
    run: (c) => {
      c.openSearch();
    },
    statusKey: "shortcuts.statusSearch",
  },
  {
    id: "new-machine",
    labelKey: "shortcuts.newMachine",
    keys: ["Ctrl+N"],
    browserKeys: ["Alt+N"],
    // The machines page opens the new-machine wizard from this search (#30).
    run: (c) => {
      c.go({ to: "/machines", search: { newMachine: "" } });
    },
  },
  {
    id: "terminals",
    labelKey: "shortcuts.terminals",
    keys: ["Ctrl+`"],
    run: (c) => {
      c.toggleTerminals();
    },
    always: true,
  },
  {
    id: "terminal-selected",
    labelKey: "shortcuts.terminalSelected",
    keys: ["Ctrl+Shift+`"],
    run: (c) => {
      c.openSelectedTerminal();
    },
    always: true,
  },
  {
    id: "shortcuts",
    labelKey: "shortcuts.title",
    keys: ["Ctrl+/"],
    run: (c) => {
      c.openShortcuts();
    },
    statusKey: "shortcuts.statusShortcuts",
  },
  { id: "list-move", labelKey: "shortcuts.listMove", keys: ["↑", "↓"] },
  { id: "list-ends", labelKey: "shortcuts.listEnds", keys: ["Home", "End"] },
  { id: "search-go", labelKey: "shortcuts.searchGo", keys: ["Enter"] },
  { id: "close", labelKey: "shortcuts.close", keys: ["Esc"] },
];

/** The keys a shortcut answers to: in a browser, its stand-ins as well. */
export function activeKeys(s: Shortcut, inBrowser: boolean): readonly string[] {
  return inBrowser && s.browserKeys ? [...s.browserKeys, ...s.keys] : s.keys;
}

/** The keys to show for a shortcut: in a browser, its stand-ins instead. */
export function shownKeys(s: Shortcut, inBrowser: boolean): readonly string[] {
  return inBrowser && s.browserKeys ? s.browserKeys : s.keys;
}

const codes: Record<string, string> = { "`": "Backquote", "/": "Slash" };

/** Is e the chord ("Ctrl+K"), with no other modifier? */
export function matches(chord: string, e: KeyboardEvent): boolean {
  const parts = chord.split(/\+(?=.)/);
  const key = parts.pop() ?? "";
  const mods = new Set(parts);
  if (
    e.ctrlKey !== mods.has("Ctrl") ||
    e.altKey !== mods.has("Alt") ||
    e.shiftKey !== mods.has("Shift") ||
    e.metaKey !== mods.has("Meta")
  )
    return false;
  // The key's name, or where it is: Alt and the keyboard layout change e.key.
  const code =
    codes[key] ?? (/^[A-Z0-9]$/.test(key) ? `${/\d/.test(key) ? "Digit" : "Key"}${key}` : key);
  return e.key.toLowerCase() === key.toLowerCase() || e.code === code;
}

/**
 * Runs the registry's shortcuts while mounted. A shortcut does not fire when
 * the focused component has already handled the keys (a terminal, the YAML
 * editor), unless it is marked always.
 */
export function useShortcuts(ctx: ShortcutContext, inBrowser: boolean) {
  const latest = useRef(ctx);
  useEffect(() => {
    latest.current = ctx;
  });

  useEffect(() => {
    const handle = (always: boolean) => (e: KeyboardEvent) => {
      if (e.repeat || (!always && e.defaultPrevented)) return;
      const s = shortcuts.find(
        (x) =>
          x.run !== undefined &&
          (x.always === true) === always &&
          activeKeys(x, inBrowser).some((k) => matches(k, e)),
      );
      if (s?.run === undefined) return;
      e.preventDefault();
      e.stopPropagation();
      s.run(latest.current);
    };
    const early = handle(true);
    const late = handle(false);
    // Capturing, the always ones come before the focused component.
    window.addEventListener("keydown", early, true);
    window.addEventListener("keydown", late);
    return () => {
      window.removeEventListener("keydown", early, true);
      window.removeEventListener("keydown", late);
    };
  }, [inBrowser]);
}

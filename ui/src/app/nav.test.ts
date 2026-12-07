import tokens from "../kit/tokens.css?raw";
import en from "../lib/i18n/en.json";
import zh from "../lib/i18n/zh.json";
import { navEntries } from "./nav";

/** A pixel token's value in tokens.css, e.g. --nav-item-width. */
function px(name: string): number {
  const m = new RegExp(`${name}:\\s*(\\d+)px;`).exec(tokens);
  if (m?.[1] === undefined) throw new Error(`${name} is not a pixel token`);
  return Number(m[1]);
}

/**
 * A generous width for a label at a font size: a CJK character takes a full
 * em; a Latin capital at most 0.7em and anything else 0.55em, wider than the
 * UI fonts' (Segoe UI, Noto Sans) real glyphs.
 */
function widthOf(label: string, fontSize: number): number {
  let em = 0;
  for (const ch of label) {
    if (/\p{Script=Han}/u.test(ch)) em += 1;
    else if (/[A-Z]/.test(ch)) em += 0.7;
    else em += 0.55;
  }
  return em * fontSize;
}

// NavRail sizes an item by --nav-item-width and the rail by --nav-width, and
// sets its labels in --text-xs.
describe("the navigation rail", () => {
  const labels = (dict: { nav: Record<string, string> }) =>
    navEntries.map((e) => dict.nav[e.labelKey.replace(/^nav\./, "")] ?? e.labelKey);

  it.each([
    ["English", en],
    ["Chinese", zh],
  ])("fits every %s label on one line", (_, dict) => {
    const room = px("--nav-item-width");
    for (const label of labels(dict)) {
      expect(widthOf(label, px("--text-xs")), label).toBeLessThanOrEqual(room);
    }
  });

  it("holds its items with room on both sides", () => {
    expect(px("--nav-width")).toBeGreaterThanOrEqual(px("--nav-item-width") + 2 * px("--space-1"));
  });
});

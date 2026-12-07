import { describe, expect, it } from "vitest";
import en from "./en.json";
import zh from "./zh.json";

/** The keys of a nested message tree, with the placeholders of each message. */
function messages(tree: object, prefix = ""): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const [k, v] of Object.entries(tree)) {
    const key = prefix + k;
    if (typeof v === "string") {
      out.set(key, [...v.matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1] ?? "").sort());
    } else {
      for (const [kk, vv] of messages(v as object, key + ".")) out.set(kk, vv);
    }
  }
  return out;
}

describe("UI texts", () => {
  it("has every message in both languages, with the same placeholders", () => {
    expect(Object.fromEntries(messages(en))).toEqual(Object.fromEntries(messages(zh)));
  });

  it("has no empty message", () => {
    const blank = (tree: object): boolean =>
      Object.values(tree).some((v) =>
        typeof v === "string" ? v.trim() === "" : blank(v as object),
      );
    expect(blank(zh) || blank(en)).toBe(false);
  });
});

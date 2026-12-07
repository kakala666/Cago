// A new Machine's name for the fake Api, checked as internal/ui's CheckName
// does: cagod's rules, then a valid name to use instead, fixing one problem
// at a time.
import type { NameCheck } from "./types";

const maxLength = 32;

/** The words a Machine cannot be named (the CLI's subcommands). */
const reserved = new Set(
  (
    "cp completion config create daemon delete doctor edit egress exec help identity image " +
    "info init list login logs ls mount port ports restart rm run secret settings setup shell snapshot " +
    "ssh start status stop storage sync template tool update version"
  ).split(" "),
);

const messages: Record<"en" | "zh", Record<string, (name: string) => string>> = {
  en: {
    empty: () => "Enter a name.",
    "invalid-char": () => "Use only letters, digits and '-'.",
    "must-start-with-letter": () => "The name must start with a letter.",
    "ends-with-hyphen": () => "The name cannot end with '-'.",
    "too-long": () => "Use at most 32 characters.",
    reserved: (n) => `"${n}" is a reserved word and cannot be used as a name.`,
    taken: (n) => `${n} already exists.`,
  },
  zh: {
    empty: () => "请输入名称。",
    "invalid-char": () => "只能使用字母、数字和“-”。",
    "must-start-with-letter": () => "名称必须以字母开头。",
    "ends-with-hyphen": () => "名称不能以“-”结尾。",
    "too-long": () => "最多 32 个字符。",
    reserved: (n) => `“${n}”是保留字，不能用作名称。`,
    taken: (n) => `${n} 已存在。`,
  },
};

function problemOf(name: string, taken: Set<string>): string {
  if (name === "") return "empty";
  if (name.length > maxLength) return "too-long";
  if (!/^[A-Za-z0-9-]*$/.test(name)) return "invalid-char";
  if (!/^[A-Za-z]/.test(name)) return "must-start-with-letter";
  if (name.endsWith("-")) return "ends-with-hyphen";
  const lower = name.toLowerCase();
  if (reserved.has(lower)) return "reserved";
  if (taken.has(lower)) return "taken";
  return "";
}

function withSuffix(name: string, from: number, taken: Set<string>): string {
  for (let n = from; ; n++) {
    const suffix = `-${String(n)}`;
    const c = name.slice(0, maxLength - suffix.length).replace(/-+$/, "") + suffix;
    if (problemOf(c, taken) === "") return c;
  }
}

function suggest(name: string, taken: Set<string>): string {
  for (let i = 0; i < 8; i++) {
    switch (problemOf(name, taken)) {
      case "":
        return name.toLowerCase();
      case "empty":
        return "";
      case "invalid-char":
        name = name.replace(/[^A-Za-z0-9-]+/g, "-").replace(/--+/g, "-");
        break;
      case "must-start-with-letter":
        name = name.replace(/^-+/, "");
        if (name !== "" && !/^[A-Za-z]/.test(name)) name = "m-" + name;
        break;
      case "ends-with-hyphen":
        name = name.replace(/-+$/, "");
        break;
      case "too-long":
        name = name.slice(0, maxLength);
        break;
      case "reserved":
        return withSuffix(name.toLowerCase(), 1, taken);
      case "taken":
        return withSuffix(name.toLowerCase(), 2, taken);
    }
  }
  return "";
}

export function checkName(name: string, takenNames: string[], lang: "en" | "zh"): NameCheck {
  const taken = new Set(takenNames.map((n) => n.toLowerCase()));
  const problem = problemOf(name, taken);
  if (problem === "") return { name: name.toLowerCase() };
  const message = messages[lang][problem]?.(name.toLowerCase()) ?? problem;
  const suggestion = suggest(name, taken);
  return {
    name: "",
    problem,
    message,
    ...(suggestion === "" ? {} : { suggestion }),
  };
}

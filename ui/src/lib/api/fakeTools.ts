// The Tools of the fake Api, and what a choice of them comes to, as
// internal/ui works it out with the domain's rules.
import type { MachineSettings, ToolMachine, ToolOption, ToolPlan } from "./types";
import { ApiError, ToolSource } from "./types";

/**
 * A Tool of the fake catalog, described in both languages: built-in unless
 * said otherwise, and with the Machines the tool page says get it (none by
 * default).
 */
export interface FakeTool extends Omit<ToolOption, "description"> {
  description: string;
  descriptionZh?: string;
  builtIn?: boolean;
  machines?: ToolMachine[];
  /** Machines whose Tools could not be worked out. */
  unresolved?: string[];
}

/** The Tools to choose from in fake mode: Cago's built-in ones, more or less. */
export function sampleTools(): FakeTool[] {
  const tool = (t: Partial<FakeTool> & Pick<FakeTool, "name" | "description">): FakeTool => ({
    default: false,
    preinstalled: false,
    versions: [],
    requires: [],
    updatable: false,
    ...t,
  });
  return [
    tool({
      name: "build-tools",
      description: "Compilers and make",
      descriptionZh: "编译器和 make",
      default: true,
      preinstalled: true,
    }),
    tool({
      name: "bun",
      description: "The Bun JavaScript runtime",
      descriptionZh: "Bun JavaScript 运行时",
    }),
    tool({
      name: "cjk-fonts",
      description: "Chinese, Japanese and Korean fonts",
      descriptionZh: "中日韩字体",
      default: true,
      preinstalled: true,
    }),
    tool({
      name: "claude-code",
      description: "Claude Code, Anthropic's coding agent",
      descriptionZh: "Claude Code，Anthropic 的编程智能体",
      requires: ["node"],
      updatable: true,
    }),
    tool({
      name: "codex",
      description: "Codex CLI, OpenAI's coding agent",
      descriptionZh: "Codex 命令行，OpenAI 的编程智能体",
      requires: ["node"],
      updatable: true,
    }),
    tool({ name: "git", description: "Git", default: true, preinstalled: true }),
    tool({
      name: "node",
      description: "Node.js and npm",
      descriptionZh: "Node.js 和 npm",
      default: true,
      preinstalled: true,
      versions: ["24", "22", "20"],
      // As sampleMachines() would get it, for the tool page.
      machines: [
        {
          machine: "oss",
          version: "24",
          source: ToolSource.ToolDefault,
          sources: [ToolSource.ToolDefault],
        },
        {
          machine: "work",
          version: "22",
          source: ToolSource.ToolSelected,
          sources: [ToolSource.ToolSelected, ToolSource.ToolDependency],
        },
      ],
      unresolved: ["legacy"],
    }),
  ];
}

const sourceOrder = ["selected", "default", "dependency", "locale"] as const;
type Source = (typeof sourceOrder)[number];

/** What settings' Tools come to with catalog, the language following hostLanguage. */
export function planTools(
  settings: MachineSettings,
  catalog: FakeTool[],
  hostLanguage: string,
  lang: "zh" | "en",
): ToolPlan {
  const plan: ToolPlan = {
    options: catalog.map((t) => ({
      name: t.name,
      description: lang === "zh" && t.descriptionZh ? t.descriptionZh : t.description,
      default: t.default,
      preinstalled: t.preinstalled,
      versions: [...t.versions],
      requires: [...t.requires],
      updatable: t.updatable,
    })),
    dependencies: [],
    localeTools: [],
  };
  const byName = new Map(catalog.map((t) => [t.name, t]));
  const problem = settings.tools.findIndex((t) => {
    const d = byName.get(t.name);
    return (
      d === undefined ||
      (t.version !== "" && !d.versions.includes(t.version)) ||
      (t.update && !d.updatable)
    );
  });
  if (problem >= 0) {
    const t = settings.tools[problem];
    const d = t === undefined ? undefined : byName.get(t.name);
    plan.problem = new ApiError(
      d === undefined ? "unknown-tool" : t?.update && !d.updatable ? "tool-update" : "tool-version",
      `Invalid configuration: tool "${t?.name ?? ""}" cannot be installed as chosen`,
      `tools[${String(problem)}]`,
    );
    return plan;
  }

  const sources = new Map<string, Source[]>();
  const order: string[] = [];
  const add = (name: string, source: Source) => {
    const known = sources.get(name);
    if (known) {
      if (!known.includes(source)) known.push(source);
      return;
    }
    sources.set(name, [source]);
    for (const req of byName.get(name)?.requires ?? []) add(req, "dependency");
    order.push(name);
  };
  if (settings.defaultTools) for (const t of catalog) if (t.default) add(t.name, "default");
  for (const t of settings.tools) add(t.name, "selected");
  const language = settings.locale.language || hostLanguage;
  if (/^(zh|ja|ko)_/.test(language)) add("cjk-fonts", "locale");

  for (const name of order) {
    const s = (sources.get(name) ?? []).toSorted(
      (a, b) => sourceOrder.indexOf(a) - sourceOrder.indexOf(b),
    );
    if (s[0] === "dependency") {
      plan.dependencies.push({
        name,
        requiredBy: order.filter((o) => byName.get(o)?.requires.includes(name)),
      });
    } else if (s.length === 1 && s[0] === "locale") {
      plan.localeTools.push(name);
    }
  }
  return plan;
}

// The Tools of the fake Api, and what a test says a choice of them comes to.
import type { MachineSettings, ToolMachine, ToolOption, ToolPlan } from "./types";
import { ToolSource } from "./types";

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

/**
 * What a test says a choice of Tools comes to: the dependencies and
 * language Tools it adds, or a problem with it. None by default: the fake
 * works none of it out, as cagod's rules are tested in Go.
 */
export type FakeToolPlan = (settings: MachineSettings) => Partial<Omit<ToolPlan, "options">>;

/** The plan of settings' Tools: catalog's options, with what arranged says. */
export function planTools(
  settings: MachineSettings,
  catalog: FakeTool[],
  lang: "zh" | "en",
  arranged: FakeToolPlan | undefined,
): ToolPlan {
  return {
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
    ...arranged?.(settings),
  };
}

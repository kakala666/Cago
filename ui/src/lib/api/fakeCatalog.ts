// The fake's Templates and Tools: what cagod's catalog and the user's files
// would give, with sample ones to look at in `pnpm dev:fake`.
import {
  ApiError,
  EgressMode,
  ImageKind,
  ToolSource,
  type LoadProblem,
  type TemplateConfig,
  type TemplateList,
  type TemplateMachine,
  type ToolDetail,
  type ToolList,
  type ToolRow,
} from "./types";

/** A Tool of the fake: its row, and any of the Machines that get it. */
export type FakeTool = ToolRow & Partial<Pick<ToolDetail, "machines" | "unresolved">>;

export interface FakeCatalog {
  templates: TemplateConfig[];
  tools: FakeTool[];
  templateProblems: LoadProblem[];
  toolProblems: LoadProblem[];
}

export function catalogApi(c: FakeCatalog) {
  return {
    templates: {
      list: (): Promise<TemplateList> =>
        Promise.resolve({
          templates: c.templates.map((t) => ({
            name: t.name,
            builtIn: t.builtIn,
            description: t.description,
            descriptionZh: t.descriptionZh,
            tools: t.machine.tools.map((x) => x.name),
          })),
          problems: c.templateProblems.map((p) => ({ ...p })),
        }),
      config: (name: string): Promise<TemplateConfig> => {
        const t = c.templates.find((x) => x.name === name);
        if (t === undefined) return Promise.reject(notFound(name));
        return Promise.resolve(structuredClone(t));
      },
    },
    tools: {
      list: (): Promise<ToolList> =>
        Promise.resolve({
          tools: c.tools.map((tool) => {
            const row: Partial<FakeTool> = structuredClone(tool);
            delete row.machines;
            delete row.unresolved;
            return row as ToolRow;
          }),
          problems: c.toolProblems.map((p) => ({ ...p })),
        }),
      detail: (name: string): Promise<ToolDetail> => {
        const t = c.tools.find((x) => x.name === name);
        if (t === undefined) return Promise.reject(notFound(name));
        return Promise.resolve(structuredClone({ machines: [], unresolved: [], ...t }));
      },
    },
  };
}

function notFound(name: string) {
  return new ApiError("not-found", `${name} does not exist.`);
}

/** A Template's Machine, as a Machine without configuration has it. */
export function defaultTemplateMachine(): TemplateMachine {
  return {
    resources: { cpus: 4, memory: "4GiB", disk: "100GiB" },
    image: ImageKind.ImageGolden,
    egress: { mode: EgressMode.EgressDirect },
    hostAccess: [],
    defaultTools: true,
    tools: [],
    ports: [],
    mounts: [],
  };
}

/** The Templates to look at: the built-in one, and a user's. */
export function sampleTemplates(): TemplateConfig[] {
  return [
    {
      name: "claude-code-dev",
      builtIn: true,
      description: "Claude Code development",
      descriptionZh: "Claude Code 开发环境",
      yaml: "apiVersion: cago/v1\nkind: Template\nname: claude-code-dev\ndescription:\n  en: Claude Code development\n  zh: Claude Code 开发环境\ntools:\n  - claude-code\n",
      setFields: ["tools"],
      machine: { ...defaultTemplateMachine(), tools: [{ name: "claude-code" }] },
    },
    {
      name: "team-dev",
      builtIn: false,
      description: "Team development",
      descriptionZh: "",
      yaml: "apiVersion: cago/v1\nkind: Template\nname: team-dev\ndescription: Team development\n# Small, and offline.\nresources:\n  cpus: 2\negress:\n  mode: offline\nidentity: work\ntools:\n  - node: 22\n",
      setFields: ["egress.mode", "identity", "resources.cpus", "tools"],
      machine: {
        ...defaultTemplateMachine(),
        identity: "work",
        resources: { cpus: 2, memory: "4GiB", disk: "100GiB" },
        egress: { mode: EgressMode.EgressOffline },
        tools: [{ name: "node", version: "22" }],
      },
    },
  ];
}

/** The Tools to look at: built-in ones, default or not, and a user's. */
export function sampleTools(): FakeTool[] {
  const row = (r: Partial<ToolRow> & { name: string }): ToolRow => ({
    builtIn: true,
    description: "",
    descriptionZh: "",
    default: false,
    preinstalled: false,
    updatable: false,
    versions: [],
    requires: [],
    ...r,
  });
  return [
    {
      ...row({
        name: "claude-code",
        description: "Anthropic's coding agent",
        descriptionZh: "Anthropic 的编程智能体",
        updatable: true,
        requires: ["node"],
      }),
      machines: [
        { machine: "work", source: ToolSource.ToolSelected, sources: [ToolSource.ToolSelected] },
      ],
    },
    {
      ...row({
        name: "cjk-fonts",
        description: "Chinese, Japanese and Korean fonts",
        descriptionZh: "中日韩字体",
        default: true,
        preinstalled: true,
      }),
      machines: [
        {
          machine: "oss",
          source: ToolSource.ToolDefault,
          sources: [ToolSource.ToolDefault, ToolSource.ToolLocale],
        },
        { machine: "spike", source: ToolSource.ToolLocale, sources: [ToolSource.ToolLocale] },
      ],
    },
    {
      ...row({
        name: "node",
        description: "Node.js",
        default: true,
        preinstalled: true,
        versions: ["24", "22"],
      }),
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
    },
    row({ name: "deno", builtIn: false, description: "Deno, from my own file" }),
  ];
}

// The fake's Templates and its Tools' pages: what cagod's catalog and the
// user's files would give, with sample Templates to look at in
// `pnpm dev:fake` (the sample Tools are fakeTools.ts's).
import type { FakeTool } from "./fakeTools";
import {
  ApiError,
  EgressMode,
  ImageKind,
  type LoadProblem,
  type TemplateConfig,
  type TemplateList,
  type TemplateMachine,
  type ToolDetail,
  type ToolList,
  type ToolRow,
} from "./types";

function toolRow(t: FakeTool): ToolRow {
  return {
    name: t.name,
    builtIn: t.builtIn ?? true,
    description: t.description,
    descriptionZh: t.descriptionZh ?? "",
    default: t.default,
    preinstalled: t.preinstalled,
    updatable: t.updatable,
    versions: [...t.versions],
    requires: [...t.requires],
  };
}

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
        if (t === undefined) return Promise.reject(notFound("Template", name));
        return Promise.resolve(structuredClone(t));
      },
    },
    tools: {
      list: (): Promise<ToolList> =>
        Promise.resolve({
          tools: c.tools.map(toolRow),
          problems: c.toolProblems.map((p) => ({ ...p })),
        }),
      detail: (name: string): Promise<ToolDetail> => {
        const t = c.tools.find((x) => x.name === name);
        if (t === undefined) return Promise.reject(notFound("Tool", name));
        return Promise.resolve({
          ...toolRow(t),
          machines: structuredClone(t.machines ?? []),
          unresolved: [...(t.unresolved ?? [])],
        });
      },
    },
  };
}

function notFound(kind: "Template" | "Tool", name: string) {
  return new ApiError("not-found", `${kind} ${name} does not exist.`);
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

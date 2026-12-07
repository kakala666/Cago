import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MachineState, ToolSource, type FakeTool, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const node: FakeTool = {
  name: "node",
  builtIn: true,
  description: "Node.js",
  descriptionZh: "",
  default: true,
  preinstalled: true,
  updatable: false,
  versions: ["24", "22"],
  requires: [],
  machines: [
    {
      machine: "app",
      version: "22",
      source: ToolSource.ToolSelected,
      sources: [ToolSource.ToolSelected, ToolSource.ToolDependency],
    },
    {
      machine: "lean",
      version: "24",
      source: ToolSource.ToolDependency,
      sources: [ToolSource.ToolDependency],
    },
  ],
  unresolved: ["stale"],
};

const claude: FakeTool = {
  name: "claude-code",
  builtIn: true,
  description: "Anthropic's coding agent",
  descriptionZh: "Anthropic 的编程智能体",
  default: false,
  preinstalled: false,
  updatable: true,
  versions: [],
  requires: ["node"],
};

const deno: FakeTool = {
  name: "deno",
  builtIn: false,
  description: "Deno",
  descriptionZh: "",
  default: false,
  preinstalled: false,
  updatable: false,
  versions: [],
  requires: [],
};

const machines: MachineRow[] = [
  { name: "app", state: MachineState.MachineStopped, ports: 0 },
  { name: "lean", state: MachineState.MachineStopped, ports: 0 },
];

async function openTools(path = "/tools", lang: "en" | "zh" = "en") {
  return renderApp(path, {
    machines,
    tools: [claude, node, deno],
    toolProblems: [{ name: "broken", message: "unknown field nope" }],
    lang,
  });
}

function fact(label: string) {
  const term = within(screen.getByRole("region", { name: "About" })).getByText(label, {
    selector: "dt",
  });
  const row = term.parentElement;
  if (!row) throw new Error(`no fact ${label}`);
  return row;
}

describe("the tool page", () => {
  it("is in the navigation", async () => {
    await openTools("/tools/node");
    const nav = await screen.findByRole("navigation", { name: "Navigation" });
    const link = within(nav).getByRole("link", { name: "Tools" });
    expect(link).toHaveAttribute("href", "#/tools");
    expect(link).toHaveAttribute("aria-current", "page");
  });

  it("lists every tool, marking the default and preinstalled ones", async () => {
    await openTools();
    const list = await screen.findByRole("listbox", { name: "Tools" });
    const rows = within(list).getAllByRole("option");
    expect(rows.map((r) => r.textContent)).toEqual([
      expect.stringMatching(/^claude-code/),
      expect.stringMatching(/^node/),
      expect.stringMatching(/^deno/),
    ]);
    expect(rows[0]).toHaveTextContent("Anthropic's coding agent");
    expect(rows[1]).toHaveTextContent("Default");
    expect(rows[1]).toHaveTextContent("Preinstalled");
    expect(rows[2]).not.toHaveTextContent("Default");
    expect(screen.getByText(/broken/)).toHaveTextContent("unknown field nope");
  });

  it("shows descriptions in Chinese when there are", async () => {
    await openTools("/tools", "zh");
    const list = await screen.findByRole("listbox", { name: "工具" });
    const rows = within(list).getAllByRole("option");
    expect(rows[0]).toHaveTextContent("Anthropic 的编程智能体");
    expect(rows[1]).toHaveTextContent("Node.js");
    expect(rows[1]).toHaveTextContent("已预装");
  });

  it("shows a tool's versions, what it requires, and how it is installed", async () => {
    await openTools("/tools/claude-code");
    const page = await screen.findByRole("article");
    expect(within(page).getByRole("heading", { level: 2 })).toHaveTextContent("claude-code");
    expect(page).toHaveTextContent("Anthropic's coding agent");
    await screen.findByRole("region", { name: "About" });
    expect(fact("Requires")).toHaveTextContent("node");
    expect(fact("Versions")).toHaveTextContent("No versions to choose from");
    expect(fact("Update at start")).toHaveTextContent("Supported");
    expect(fact("In the golden image")).toHaveTextContent("Not preinstalled");
    expect(fact("Defined by")).toHaveTextContent("Cago (built-in)");
    expect(screen.getByRole("region", { name: "Machines that get it" })).toHaveTextContent(
      "No machine gets it.",
    );
  });

  it("shows the default version and whether it is preinstalled", async () => {
    await openTools("/tools/node");
    await screen.findByRole("region", { name: "About" });
    expect(fact("Versions")).toHaveTextContent("24 (default), 22");
    expect(fact("In the golden image")).toHaveTextContent("Preinstalled, at its default version");
    expect(fact("Update at start")).toHaveTextContent("Not supported");
    expect(fact("Default tool")).toHaveTextContent("Yes");
  });

  it("lists the machines that get it, and why", async () => {
    const { user, history } = await openTools("/tools/node");
    const section = await screen.findByRole("region", { name: "Machines that get it" });
    const table = await within(section).findByRole("table");
    const rows = within(table).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("app");
    expect(rows[0]).toHaveTextContent("22");
    expect(rows[0]).toHaveTextContent("Selected");
    expect(rows[0]).toHaveTextContent("Required by another tool");
    expect(rows[1]).toHaveTextContent("lean");
    expect(rows[1]).toHaveTextContent("Required by another tool");
    expect(section).toHaveTextContent("The tools of stale could not be worked out");

    await user.click(within(section).getByRole("button", { name: "app" }));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/app");
    });
  });

  it("says when a tool does not exist", async () => {
    await openTools("/tools/ghost");
    expect(await screen.findByText("There is no tool ghost")).toBeVisible();
  });
});

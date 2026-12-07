import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EgressMode, ImageKind, type TemplateConfig } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const builtIn: TemplateConfig = {
  name: "claude-code-dev",
  builtIn: true,
  description: "Claude Code development",
  descriptionZh: "Claude Code 开发环境",
  yaml: "apiVersion: cago/v1\nkind: Template\nname: claude-code-dev\ntools:\n  - claude-code\n",
  setFields: ["tools"],
  machine: {
    resources: { cpus: 4, memory: "4GiB", disk: "100GiB" },
    image: ImageKind.ImageGolden,
    egress: { mode: EgressMode.EgressDirect },
    hostAccess: [],
    defaultTools: true,
    tools: [{ name: "claude-code" }],
    ports: [],
    mounts: [],
  },
};

const team: TemplateConfig = {
  name: "team-dev",
  builtIn: false,
  description: "Team development",
  descriptionZh: "",
  yaml: "apiVersion: cago/v1\nkind: Template\nname: team-dev\n# Small, and offline.\nresources:\n  cpus: 2\negress:\n  mode: offline\nidentity: work\ntools:\n  - node: 22\nmounts:\n  - host: C:/code\n    target: /home/cago/code\n",
  setFields: ["egress.mode", "identity", "mounts", "resources.cpus", "tools"],
  machine: {
    identity: "work",
    resources: { cpus: 2, memory: "4GiB", disk: "100GiB" },
    image: ImageKind.ImageGolden,
    egress: { mode: EgressMode.EgressOffline },
    hostAccess: [],
    defaultTools: true,
    tools: [{ name: "node", version: "22" }],
    ports: [],
    mounts: [
      {
        host: "C:\\code",
        target: "/home/cago/code",
        writable: false,
        sync: false,
        fromIdentity: false,
      },
    ],
  },
};

async function openTemplates(path = "/templates", lang: "en" | "zh" = "en") {
  return renderApp(path, {
    templates: [builtIn, team],
    templateProblems: [{ name: "broken", message: "unknown field nope" }],
    lang,
  });
}

/** The value of a fact of the settings, and its row. */
function fact(label: string) {
  const term = within(screen.getByRole("region", { name: "Settings" })).getByText(label, {
    selector: "dt",
  });
  const row = term.parentElement;
  if (!row) throw new Error(`no fact ${label}`);
  return row;
}

describe("the template page", () => {
  it("is in the navigation", async () => {
    await openTemplates("/templates/team-dev");
    const nav = await screen.findByRole("navigation", { name: "Navigation" });
    const link = within(nav).getByRole("link", { name: "Templates" });
    expect(link).toHaveAttribute("href", "#/templates");
    expect(link).toHaveAttribute("aria-current", "page");
  });

  it("lists the built-in and the user's templates", async () => {
    await openTemplates();
    const list = await screen.findByRole("listbox", { name: "Templates" });
    const rows = within(list).getAllByRole("option");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("claude-code-dev");
    expect(rows[0]).toHaveTextContent("Claude Code development");
    expect(rows[0]).toHaveTextContent("Built-in");
    expect(rows[1]).toHaveTextContent("team-dev");
    expect(rows[1]).not.toHaveTextContent("Built-in");
    // A file that could not be read is said so.
    expect(screen.getByText(/broken/)).toHaveTextContent("unknown field nope");
  });

  it("shows descriptions in Chinese when there are", async () => {
    await openTemplates("/templates", "zh");
    const list = await screen.findByRole("listbox", { name: "模板" });
    const rows = within(list).getAllByRole("option");
    expect(rows[0]).toHaveTextContent("Claude Code 开发环境");
    expect(rows[0]).toHaveTextContent("内置");
    // Without a Chinese one, the only one there is.
    expect(rows[1]).toHaveTextContent("Team development");
  });

  it("shows a template's settings, telling its own from the defaults", async () => {
    await openTemplates("/templates/team-dev");
    const page = await screen.findByRole("article");
    expect(within(page).getByRole("heading", { level: 2 })).toHaveTextContent("team-dev");
    expect(page).toHaveTextContent("Team development");
    await screen.findByRole("region", { name: "Settings" });

    expect(fact("CPUs")).toHaveTextContent("2");
    expect(fact("CPUs")).toHaveTextContent("From the template");
    expect(fact("Memory")).toHaveTextContent("4GiB");
    expect(fact("Memory")).toHaveTextContent("Default");
    expect(fact("Egress")).toHaveTextContent("Offline");
    expect(fact("Egress")).toHaveTextContent("From the template");
    expect(fact("Suggested identity")).toHaveTextContent("work");
    expect(fact("Suggested identity")).toHaveTextContent("From the template");
    expect(fact("Tools")).toHaveTextContent("node 22");
    expect(fact("Tools")).toHaveTextContent("From the template");
    expect(fact("Default tools")).toHaveTextContent("Default");
    expect(fact("Image")).toHaveTextContent("Golden image");
    expect(fact("Image")).toHaveTextContent("Default");
    expect(fact("Mounts")).toHaveTextContent("/home/cago/code");

    // The file as written, comments and all.
    const file = screen.getByRole("region", { name: "Template file" });
    expect(file).toHaveTextContent("# Small, and offline.");
  });

  it("says when a template does not exist", async () => {
    await openTemplates("/templates/ghost");
    expect(await screen.findByText("There is no template ghost")).toBeVisible();
  });

  it("starts a new machine from the template", async () => {
    const { user, history } = await openTemplates("/templates/team-dev");
    await user.click(await screen.findByRole("button", { name: "New machine from this template" }));
    // The new-machine wizard opens on the machines page with the template chosen.
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines");
    });
    const dialog = await screen.findByRole("dialog", { name: "New machine" });
    expect(within(dialog).getByRole("radio", { name: /team-dev/ })).toBeChecked();
  });
});

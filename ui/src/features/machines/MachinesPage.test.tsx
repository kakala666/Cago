import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MachineState, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  {
    name: "work",
    display: "Client project",
    state: MachineState.MachineRunning,
    identity: "acme",
    tools: ["git", "claude-code"],
    ports: 2,
  },
  {
    name: "oss",
    display: "Open source",
    state: MachineState.MachineStopped,
    identity: "personal",
    tools: ["git", "bun"],
    ports: 0,
  },
  { name: "scratch", state: MachineState.MachineNotCreated, ports: 0 },
  { name: "legacy", state: MachineState.MachineBroken, ports: 0 },
];

async function listRows() {
  const list = await screen.findByRole("listbox", { name: "Machine list" });
  return within(list).getAllByRole("option");
}

function at(rows: HTMLElement[], i: number): HTMLElement {
  const row = rows[i];
  if (row === undefined) throw new Error(`no row ${String(i)}`);
  return row;
}

function names(rows: HTMLElement[]) {
  return rows.map((r) => r.querySelector("span")?.textContent);
}

describe("the machine list", () => {
  it("shows each machine's state in words, name, display name, identity and ports", async () => {
    await renderApp("/machines", { machines });
    const rows = await listRows();
    expect(names(rows)).toEqual(["work", "oss", "scratch", "legacy"]);
    expect(rows[0]).toHaveTextContent("running");
    expect(rows[0]).toHaveTextContent("Client project");
    expect(rows[0]).toHaveTextContent("Identity: acme");
    expect(rows[0]).toHaveTextContent("Ports: 2");
    expect(rows[1]).toHaveTextContent("stopped");
    expect(rows[1]).not.toHaveTextContent("Ports");
    expect(rows[2]).toHaveTextContent("never started");
    expect(rows[3]).toHaveTextContent("broken");
    expect(screen.getByRole("contentinfo")).toHaveTextContent("Machines: 4, running: 1");
  });

  it("is in Chinese when the Go side says so", async () => {
    await renderApp("/machines", { machines, lang: "zh" });
    const list = await screen.findByRole("listbox", { name: "机器列表" });
    const rows = within(list).getAllByRole("option");
    expect(rows[0]).toHaveTextContent("运行中");
    expect(rows[0]).toHaveTextContent("身份：acme");
    expect(rows[2]).toHaveTextContent("从未启动");
  });

  it("searches names, display names and identities", async () => {
    const { user } = await renderApp("/machines", { machines });
    await listRows();
    const search = screen.getByRole("searchbox", { name: "Search machines" });

    await user.type(search, "PERSONAL");
    expect(names(await listRows())).toEqual(["oss"]);

    await user.clear(search);
    await user.type(search, "client");
    expect(names(await listRows())).toEqual(["work"]);

    await user.clear(search);
    await user.type(search, "nothing like it");
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
    expect(screen.getByText("No machines match")).toBeInTheDocument();
  });

  it("searches the tools machines get too", async () => {
    const { user } = await renderApp("/machines", { machines });
    await listRows();
    const search = screen.getByRole("searchbox", { name: "Search machines" });
    expect(search).toHaveAttribute("placeholder", "Name, display name, identity or tool");

    await user.type(search, "claude");
    expect(names(await listRows())).toEqual(["work"]);

    // Machines listed without their tools, as by an older cagod, have none.
    await user.clear(search);
    await user.type(search, "git");
    expect(names(await listRows())).toEqual(["work", "oss"]);
  });

  it("filters by state", async () => {
    const { user } = await renderApp("/machines", { machines });
    await listRows();
    const filter = screen.getByRole("group", { name: "Filter by status" });

    await user.click(within(filter).getByRole("button", { name: "Running" }));
    expect(names(await listRows())).toEqual(["work"]);

    await user.click(within(filter).getByRole("button", { name: "Not running" }));
    expect(names(await listRows())).toEqual(["oss", "scratch", "legacy"]);

    // Choosing the chosen filter again keeps it.
    await user.click(within(filter).getByRole("button", { name: "Not running" }));
    expect(names(await listRows())).toEqual(["oss", "scratch", "legacy"]);

    await user.click(within(filter).getByRole("button", { name: "All" }));
    expect(await listRows()).toHaveLength(4);
  });

  it("selects with a click and with the up and down keys, and shows the selected machine", async () => {
    const { user, history } = await renderApp("/machines", { machines });
    const rows = await listRows();
    expect(screen.getByText("Select a machine to see its details.")).toBeInTheDocument();

    await user.click(at(rows, 1));
    expect(history.location.pathname).toBe("/machines/oss");
    expect(await screen.findByRole("heading", { name: "oss" })).toBeInTheDocument();
    expect(rows[1]).toHaveAttribute("aria-selected", "true");

    await user.keyboard("{ArrowDown}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/scratch");
    });
    const scratch = at(await listRows(), 2);
    expect(scratch).toHaveAttribute("aria-selected", "true");
    expect(scratch).toHaveFocus();

    await user.keyboard("{ArrowUp}{ArrowUp}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/work");
    });
    expect(screen.getByRole("heading", { name: "work" })).toBeInTheDocument();

    // At the top, up stays there.
    await user.keyboard("{ArrowUp}");
    expect(history.location.pathname).toBe("/machines/work");
  });

  it("keeps the search while the selection changes", async () => {
    const { user, history } = await renderApp("/machines", { machines });
    await listRows();
    await user.type(screen.getByRole("searchbox", { name: "Search machines" }), "o");
    const rows = await listRows();
    await user.click(at(rows, 0));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/work");
    });
    expect(screen.getByRole("searchbox", { name: "Search machines" })).toHaveValue("o");
  });

  it("says how to create a machine when there is none", async () => {
    await renderApp("/machines", { machines: [] });
    expect(await screen.findByText("No machines yet")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Create your first machine" })).toBeInTheDocument();
  });

  it("opens on the machine list", async () => {
    const { history } = await renderApp("/", { machines });
    await listRows();
    expect(history.location.pathname).toBe("/machines");
    expect(screen.getByRole("link", { name: "Machines" })).toHaveAttribute("aria-current", "page");
  });
});

describe("cagod", () => {
  it("says why it could not be started, and where its log is", async () => {
    await renderApp("/machines", {
      machines,
      cagod: {
        ready: false,
        problem: "Could not start cagod: not found.",
        log: "C:\\cago\\cagod.log",
      },
    });
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("cagod could not be started");
    expect(alert).toHaveTextContent("Could not start cagod: not found.");
    expect(alert).toHaveTextContent("C:\\cago\\cagod.log");
    expect(screen.queryByRole("listbox")).not.toBeInTheDocument();
  });

  it("warns when it is of another version than the UI", async () => {
    await renderApp("/machines", {
      machines,
      cagod: {
        ready: true,
        mismatch: { ui: "0.2.0", cagod: "0.1.0", pidFile: "C:\\cago\\cagod.pid" },
      },
    });
    await listRows();
    const warning = screen.getByRole("status");
    expect(warning).toHaveTextContent("The UI and cagod are of different versions");
    expect(warning).toHaveTextContent("0.2.0");
    expect(warning).toHaveTextContent("0.1.0");
    expect(warning).toHaveTextContent("C:\\cago\\cagod.pid");
    expect(warning).toHaveTextContent("Creating and editing are off until the versions match");
  });

  it("does not let a machine be edited while it is of another version", async () => {
    await renderApp("/machines/work", {
      machines,
      cagod: { ready: true, mismatch: { ui: "0.2.0", cagod: "0.1.0" } },
    });
    const page = await screen.findByRole("article");
    const edit = await within(page).findByRole("button", { name: "Edit" });
    expect(edit).toBeDisabled();
  });
});

import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ApiError, MachineState, StartStage, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  { name: "work", state: MachineState.MachineRunning, ports: 0 },
  { name: "spike", state: MachineState.MachineRunning, ports: 0 },
  { name: "oss", state: MachineState.MachineStopped, ports: 0 },
];

async function row(name: string) {
  const list = await screen.findByRole("listbox", { name: /Machine list|机器列表/ });
  const found = within(list)
    .getAllByRole("option")
    .find((r) => r.querySelector("span")?.textContent === name);
  if (found === undefined) throw new Error(`no row ${name}`);
  return found;
}

function dock() {
  return screen.getByRole("region", { name: "Terminals" });
}

function tab(name: string | RegExp) {
  return within(dock()).getByRole("tab", { name });
}

/** The shown terminal's screen and input. */
function shown() {
  const panel = within(dock())
    .getAllByRole("tabpanel")
    .find((p) => !p.hidden);
  if (panel === undefined) throw new Error("no terminal shown");
  return panel;
}

describe("the terminal panel", () => {
  it("is not there until a terminal opens", async () => {
    await renderApp("/machines", { machines });
    await row("work");
    expect(screen.queryByRole("region", { name: "Terminals" })).not.toBeInTheDocument();
  });

  it("opens a terminal on a running machine, sending keys and showing what comes back", async () => {
    const { user, fake } = await renderApp("/machines", { machines });
    await user.click(within(await row("work")).getByRole("button", { name: "Terminal" }));

    expect(tab("work")).toHaveAttribute("aria-selected", "true");
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Welcome to work");
    });
    expect(fake.terminals).toHaveLength(1);
    expect(fake.terminals[0]?.machine).toBe("work");
    expect(fake.terminals[0]?.sizes).toEqual([{ columns: 80, rows: 24 }]);

    await user.type(within(shown()).getByLabelText("Terminal input"), "ls{Enter}");
    expect(fake.terminals[0]?.input).toBe("ls\r");
    expect(shown()).toHaveTextContent("ls: command not found");

    act(() => {
      fake.output(0, "more output");
    });
    expect(shown()).toHaveTextContent("more output");
  });

  it("keeps several terminals in tabs, switches between them and closes them", async () => {
    const { user, fake } = await renderApp("/machines", { machines });
    await user.click(within(await row("work")).getByRole("button", { name: "Terminal" }));
    await user.click(within(await row("spike")).getByRole("button", { name: "Terminal" }));
    await user.click(within(await row("work")).getByRole("button", { name: "Terminal" }));

    expect(
      within(dock())
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["work", "spike", "work (2)"]);
    expect(tab("work (2)")).toHaveAttribute("aria-selected", "true");
    await waitFor(() => {
      expect(fake.terminals).toHaveLength(3);
    });
    act(() => {
      fake.output(1, "on spike");
    });

    await user.click(tab("spike"));
    expect(tab("spike")).toHaveAttribute("aria-selected", "true");
    expect(shown()).toHaveTextContent("on spike");
    expect(shown()).toHaveTextContent("Welcome to spike");

    await user.click(within(dock()).getByRole("button", { name: "Close the terminal of spike" }));
    expect(
      within(dock())
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["work", "work (2)"]);
    expect(fake.terminals[1]?.closed).toBe(true);
    expect(fake.terminals[0]?.closed).toBe(false);
    // The next one shows.
    expect(tab("work (2)")).toHaveAttribute("aria-selected", "true");

    await user.click(within(dock()).getByRole("button", { name: "Close the terminal of work" }));
    // The one left on work is numbered no more.
    expect(
      within(dock())
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["work"]);
    expect(fake.terminals[0]?.closed).toBe(true);
    expect(fake.terminals[2]?.closed).toBe(false);
    await user.click(within(dock()).getByRole("button", { name: "Close the terminal of work" }));
    expect(within(dock()).queryAllByRole("tab")).toHaveLength(0);
    expect(dock()).toHaveTextContent("No terminal is open");
  });

  it("says a session ended when its shell exits or its machine stops, and keeps what it showed", async () => {
    const { user, fake } = await renderApp("/machines", { machines });
    await user.click(within(await row("work")).getByRole("button", { name: "Terminal" }));
    await user.click(within(await row("spike")).getByRole("button", { name: "Terminal" }));
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Welcome to spike");
    });

    await user.type(within(shown()).getByLabelText("Terminal input"), "exit{Enter}");
    expect(tab(/spike/)).toHaveTextContent("Ended");
    expect(shown()).toHaveTextContent("The shell exited with status 0.");
    expect(shown()).toHaveTextContent("Welcome to spike");

    act(() => {
      fake.state("work", MachineState.MachineStopped);
    });
    expect(tab(/work/)).toHaveTextContent("Ended");
    await user.click(tab(/work/));
    expect(shown()).toHaveTextContent("The shell exited with status 255.");
  });

  it("starts a stopped machine first, showing its progress, then opens the terminal", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("oss")).getByRole("button", { name: "Terminal" }));
    expect(fake.calls).toEqual([["start", "oss"]]);
    expect(tab(/oss/)).toHaveTextContent("Starting");
    expect(shown()).toHaveTextContent("Starting oss; its terminal opens once it runs.");

    act(() => {
      fake.progress("oss", {
        stage: StartStage.StageDownloadingImage,
        done: 512 * 1024 ** 2,
        total: 1024 ** 3,
      });
    });
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Downloading the image: 512.0 MiB / 1.0 GiB (50%)");
    });
    expect(await row("oss")).toHaveTextContent("Downloading the image");
    act(() => {
      fake.progress("oss", { stage: StartStage.StageBooting, done: 0, total: 0 });
    });
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Booting");
    });
    expect(fake.terminals).toHaveLength(0);

    act(() => {
      fake.state("oss", MachineState.MachineRunning);
      fake.finish("oss");
    });
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Welcome to oss");
    });
    expect(tab(/oss/)).not.toHaveTextContent("Starting");
    expect(fake.terminals.map((t) => t.machine)).toEqual(["oss"]);
  });

  it("says why when the machine could not be started", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("oss")).getByRole("button", { name: "Terminal" }));
    act(() => {
      fake.state("oss", MachineState.MachineStopped, {
        stage: StartStage.StageBooting,
        message: "Error: QEMU exited",
      });
      fake.finish("oss", new ApiError("internal", "Error: QEMU exited"));
    });
    await waitFor(() => {
      expect(tab(/oss/)).toHaveTextContent("Failed");
    });
    expect(shown()).toHaveTextContent("oss could not be started, so its terminal did not open.");
    expect(shown()).toHaveTextContent("Error: QEMU exited");
    expect(fake.terminals).toHaveLength(0);
  });

  it("opens from a machine's details too", async () => {
    const { user, fake } = await renderApp("/machines/spike", { machines });
    const details = await screen.findByRole("article", { name: "spike" });
    await user.click(within(details).getByRole("button", { name: "Terminal" }));
    await waitFor(() => {
      expect(fake.terminals.map((t) => t.machine)).toEqual(["spike"]);
    });
  });

  it("opens on the selected machine with Ctrl+Shift+`", async () => {
    const { user, fake } = await renderApp("/machines/spike", { machines });
    await screen.findByRole("article", { name: "spike" });
    await user.keyboard("{Control>}{Shift>}`{/Shift}{/Control}");
    await waitFor(() => {
      expect(fake.terminals.map((t) => t.machine)).toEqual(["spike"]);
    });
  });

  it("starts the selected machine first on Ctrl+Shift+`, as the Terminal button", async () => {
    const { user, fake } = await renderApp("/machines/oss", { machines, manual: true });
    await screen.findByRole("article", { name: "oss" });
    await user.keyboard("{Control>}{Shift>}`{/Shift}{/Control}");
    await waitFor(() => {
      expect(fake.calls).toEqual([["start", "oss"]]);
    });
  });

  it("opens nothing on Ctrl+Shift+` with no machine selected", async () => {
    const { user, fake } = await renderApp("/machines", { machines });
    await row("work");
    await user.keyboard("{Control>}{Shift>}`{/Shift}{/Control}");
    expect(screen.queryByRole("region", { name: "Terminals" })).not.toBeInTheDocument();
    expect(fake.terminals).toHaveLength(0);
  });

  it("collapses and expands, with its button or Ctrl+`, keeping its terminals", async () => {
    const { user, fake } = await renderApp("/machines", { machines });
    await user.click(within(await row("work")).getByRole("button", { name: "Terminal" }));
    await waitFor(() => {
      expect(shown()).toHaveTextContent("Welcome to work");
    });

    await user.click(within(dock()).getByRole("button", { name: "Hide the terminals (Ctrl+`)" }));
    expect(within(dock()).queryByRole("tabpanel")).not.toBeInTheDocument();
    expect(tab("work")).toBeInTheDocument();

    await user.keyboard("{Control>}`{/Control}");
    expect(shown()).toHaveTextContent("Welcome to work");
    await user.keyboard("{Control>}`{/Control}");
    expect(within(dock()).queryByRole("tabpanel")).not.toBeInTheDocument();

    await user.click(within(dock()).getByRole("button", { name: "Show the terminals (Ctrl+`)" }));
    expect(shown()).toHaveTextContent("Welcome to work");
    expect(fake.terminals).toHaveLength(1);
    expect(fake.terminals[0]?.closed).toBe(false);
  });

  it("opens empty on Ctrl+` with no terminal", async () => {
    const { user } = await renderApp("/machines", { machines });
    await row("work");
    await user.keyboard("{Control>}`{/Control}");
    expect(dock()).toHaveTextContent("No terminal is open");
  });

  it("changes its height with the keyboard on its edge", async () => {
    const { user } = await renderApp("/machines", { machines });
    await row("work");
    await user.keyboard("{Control>}`{/Control}");
    const edge = within(dock()).getByRole("separator", { name: "Height of the terminal panel" });
    expect(edge).toHaveAttribute("aria-valuenow", "280");
    edge.focus();
    await user.keyboard("{ArrowUp}");
    expect(edge).toHaveAttribute("aria-valuenow", "304");
  });

  it("keeps its height for the next time the UI opens", async () => {
    const first = await renderApp("/machines", { machines });
    await row("work");
    await first.user.keyboard("{Control>}`{/Control}");
    within(dock()).getByRole("separator", { name: "Height of the terminal panel" }).focus();
    await first.user.keyboard("{ArrowUp}{ArrowUp}");
    await waitFor(() => {
      expect(first.fake.uiPrefs().terminalHeight).toBe(328);
    });
    first.unmount();

    // The next run of the UI reads it from ui.yaml.
    const next = await renderApp("/machines", { machines, terminalHeight: 328 });
    await row("work");
    await next.user.keyboard("{Control>}`{/Control}");
    expect(
      within(dock()).getByRole("separator", { name: "Height of the terminal panel" }),
    ).toHaveAttribute("aria-valuenow", "328");
  });
});

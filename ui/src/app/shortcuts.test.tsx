import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MachineState, type MachineRow } from "../lib/api";
import { renderApp } from "../test/renderApp";

const machines: MachineRow[] = [{ name: "work", state: MachineState.MachineStopped, ports: 0 }];

async function open(opts: { lang?: "zh" | "en"; inBrowser?: boolean } = {}) {
  const r = await renderApp("/machines", { machines, ...opts });
  await screen.findByRole("option", { name: /work/ });
  return r;
}

function help(name = "Keyboard shortcuts") {
  return screen.getByRole("dialog", { name });
}

/** The shortcuts the panel lists, as "keys: what", one per row. */
function rows(panel: HTMLElement) {
  return within(panel)
    .getAllByRole("row")
    .map((r) =>
      within(r)
        .getAllByRole("cell")
        .map((c) => c.textContent)
        .join(": "),
    );
}

describe("the keyboard shortcuts", () => {
  it("are listed on Ctrl+/, every one of them", async () => {
    const { user } = await open();
    await user.keyboard("{Control>}/{/Control}");
    expect(rows(help())).toEqual([
      "Ctrl+K: Search pages, machines, identities, templates and tools",
      "Ctrl+N: New machine",
      "Ctrl+`: Show or hide the terminals",
      "Ctrl+Shift+`: Open a terminal on the selected machine",
      "Ctrl+/: Keyboard shortcuts",
      "↑ ↓: Choose in a list or in the search",
      "Home End: First or last in a list",
      "Enter: Go to the one chosen in the search",
      "Esc: Close the search or a dialog",
    ]);
  });

  it("are listed in Chinese in a Chinese UI", async () => {
    const { user } = await open({ lang: "zh" });
    await user.keyboard("{Control>}/{/Control}");
    expect(rows(help("快捷键"))[1]).toBe("Ctrl+N: 新建机器");
  });

  it("have stand-ins in a browser for the keys it takes", async () => {
    const { user, history } = await open({ inBrowser: true });
    await user.keyboard("{Control>}/{/Control}");
    expect(rows(help())[1]).toBe("Alt+N: New machine");
    expect(help()).toHaveTextContent(
      "In a browser, Alt+N stands in for Ctrl+N, which the browser keeps for itself.",
    );
    await user.keyboard("{Escape}");
    await user.keyboard("{Alt>}n{/Alt}");
    expect(await screen.findByRole("dialog", { name: "New machine" })).toBeInTheDocument();
    // Opened: the address no longer asks for it.
    await waitFor(() => {
      expect(history.location.search).toBe("");
    });
  });

  it("open the new-machine wizard on Ctrl+N", async () => {
    const { user, history } = await open();
    await user.click(screen.getByRole("option", { name: /work/ }));
    await user.keyboard("{Control>}n{/Control}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines");
    });
    expect(await screen.findByRole("dialog", { name: "New machine" })).toBeInTheDocument();
  });

  it("show the common ones in the status bar, which open them too", async () => {
    const { user } = await open();
    const bar = screen.getByRole("contentinfo");
    await user.click(within(bar).getByRole("button", { name: "Ctrl+K Search" }));
    expect(screen.getByRole("dialog", { name: "Search" })).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.click(within(bar).getByRole("button", { name: "Ctrl+/ Shortcuts" }));
    expect(help()).toBeInTheDocument();
  });

  it("leave the keys a focused editor takes to it", async () => {
    const { user } = await open();
    const input = document.createElement("input");
    input.addEventListener("keydown", (e) => {
      e.preventDefault();
    });
    document.body.append(input);
    input.focus();
    await user.keyboard("{Control>}k{/Control}");
    expect(screen.queryByRole("dialog", { name: "Search" })).not.toBeInTheDocument();
    input.remove();
  });
});

import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MachineState, type MachineRow } from "../lib/api";
import { renderApp } from "../test/renderApp";

const machines: MachineRow[] = [
  { name: "app", state: MachineState.MachineStopped, identity: "work", ports: 0 },
  { name: "api", state: MachineState.MachineRunning, identity: "work", ports: 0 },
  { name: "solo", state: MachineState.MachineStopped, ports: 0 },
];

async function open(path = "/machines", lang?: "zh" | "en") {
  const r = await renderApp(path, { machines, identities: ["personal", "work"], lang });
  await screen.findByRole("option", { name: /app/ });
  return r;
}

function search() {
  return screen.getByRole("dialog", { name: "Search" });
}

describe("Ctrl+K", () => {
  it("finds a Machine and goes to it", async () => {
    const { user, history } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("solo");
    await user.keyboard("{Enter}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/solo");
    });
    expect(screen.queryByRole("dialog", { name: "Search" })).not.toBeInTheDocument();
  });

  it("finds an Identity and goes to it", async () => {
    const { user, history } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("work");
    const choice = await within(search()).findByRole("option", { name: /work/ });
    expect(choice).toHaveTextContent("Identity");
    await user.keyboard("{Enter}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/identities/work");
    });
  });

  it("chooses with the arrow keys", async () => {
    const { user, history } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("ap");
    await within(search()).findByRole("option", { name: /api/ });
    await user.keyboard("{ArrowDown}{Enter}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/api");
    });
  });

  it("goes to a page", async () => {
    const { user, history } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("settings");
    await user.keyboard("{Enter}");
    await waitFor(() => {
      expect(history.location.pathname).toBe("/settings");
    });
  });

  it("finds Templates and Tools", async () => {
    const { user } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("node");
    expect(await within(search()).findByRole("option", { name: /node/ })).toHaveTextContent("Tool");
    await user.clear(within(search()).getByRole("combobox"));
    await user.keyboard("team");
    expect(await within(search()).findByRole("option", { name: /team-dev/ })).toHaveTextContent(
      "Template",
    );
  });

  it("says when nothing matches, and closes on Escape", async () => {
    const { user, history } = await open();
    await user.keyboard("{Control>}k{/Control}");
    await user.keyboard("nothing-like-this");
    expect(await within(search()).findByText("Nothing matches.")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog", { name: "Search" })).not.toBeInTheDocument();
    expect(history.location.pathname).toBe("/machines");
  });

  it("is in Chinese in a Chinese UI", async () => {
    const { user } = await open("/machines", "zh");
    await user.keyboard("{Control>}k{/Control}");
    const dialog = screen.getByRole("dialog", { name: "搜索" });
    await user.keyboard("work");
    expect(await within(dialog).findByRole("option", { name: /work/ })).toHaveTextContent("身份");
  });
});

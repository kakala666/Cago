import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ApiError, Change, MachineState, StartStage, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  { name: "work", state: MachineState.MachineRunning, ports: 0 },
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

/** Waits until the list is read again after before reads, and shown. */
async function listReadAgain(fake: { machineReads(): number }, before: number) {
  await waitFor(() => {
    expect(fake.machineReads()).toBeGreaterThan(before);
  });
  await act(async () => {});
}

function statusBar() {
  return screen.getByRole("contentinfo");
}

describe("starting and stopping machines", () => {
  it("shows each step of a start as it goes, then the machine running", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("oss")).getByRole("button", { name: "Start" }));
    expect(fake.calls).toEqual([["start", "oss"]]);
    expect(await row("oss")).toHaveTextContent("starting");

    const steps: [Parameters<typeof fake.progress>[1], string][] = [
      [
        { stage: StartStage.StageDownloadingImage, done: 512 * 1024 ** 2, total: 1024 ** 3 },
        "Downloading the image: 512.0 MiB / 1.0 GiB (50%)",
      ],
      [{ stage: StartStage.StageBooting, done: 0, total: 0 }, "Booting"],
      [{ stage: StartStage.StageProvisioning, done: 0, total: 0 }, "Running the init scripts"],
      [{ stage: StartStage.StageSyncing, done: 3, total: 10 }, "First sync: 3/10 files"],
    ];
    for (const [progress, text] of steps) {
      act(() => {
        fake.progress("oss", progress);
      });
      expect(await row("oss")).toHaveTextContent(text);
    }
    expect(within(await row("oss")).getByRole("button", { name: "Start" })).toBeDisabled();

    act(() => {
      fake.state("oss", MachineState.MachineRunning);
      fake.finish("oss");
    });
    await waitFor(async () => {
      expect(await row("oss")).toHaveTextContent("running");
    });
    expect(await row("oss")).not.toHaveTextContent("First sync");
    expect(within(await row("oss")).getByRole("button", { name: "Stop" })).toBeEnabled();
    expect(statusBar()).toHaveTextContent("Machines: 2, running: 2");
  });

  it("keeps a failure when the list is read again, as a snapshot or a stop makes it", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("oss")).getByRole("button", { name: "Start" }));
    act(() => {
      fake.state("oss", MachineState.MachineStopped, {
        stage: StartStage.StageBooting,
        message: "Error: QEMU exited",
      });
      fake.finish("oss", new ApiError("internal", "Error: QEMU exited"));
    });
    expect(await within(await row("oss")).findByRole("alert")).toHaveTextContent(
      "Error: QEMU exited",
    );

    const reads = fake.machineReads();
    act(() => {
      fake.snapshot("oss", "clean", Change.ChangeCreated);
    });
    // The list is read again for the disk the snapshot takes; cagod keeps no failure.
    await listReadAgain(fake, reads);
    expect(within(await row("oss")).getByRole("alert")).toHaveTextContent("Error: QEMU exited");
  });

  it("keeps a start's progress when the list is read again in the same state", async () => {
    const { fake } = await renderApp("/machines", { machines, manual: true });
    await row("oss");
    act(() => {
      fake.state("oss", MachineState.MachineStarting);
      fake.progress("oss", { stage: StartStage.StageBooting, done: 0, total: 0 });
    });
    expect(await row("oss")).toHaveTextContent("Booting");

    const reads = fake.machineReads();
    act(() => {
      fake.reload();
    });
    // The list is read again; cagod keeps no progress, and still says starting.
    await listReadAgain(fake, reads);
    expect(await row("oss")).toHaveTextContent("Booting");
  });

  it("names the step a start failed in and why, and retries", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("oss")).getByRole("button", { name: "Start" }));
    act(() => {
      fake.progress("oss", { stage: StartStage.StageBooting, done: 0, total: 0 });
      fake.state("oss", MachineState.MachineStopped, {
        stage: StartStage.StageBooting,
        message: "Error: QEMU exited",
      });
      fake.finish("oss", new ApiError("internal", "Error: QEMU exited"));
    });
    const alert = await within(await row("oss")).findByRole("alert");
    expect(alert).toHaveTextContent("Start failed while booting");
    expect(alert).toHaveTextContent("Error: QEMU exited");
    expect(await row("oss")).toHaveTextContent("stopped");

    await user.click(within(alert).getByRole("button", { name: "Retry" }));
    expect(fake.calls).toEqual([
      ["start", "oss"],
      ["start", "oss"],
    ]);
    await waitFor(async () => {
      expect(within(await row("oss")).queryByRole("alert")).not.toBeInTheDocument();
    });
    expect(await row("oss")).toHaveTextContent("starting");
  });

  it("says why a start was refused before it began", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true, lang: "zh" });
    await user.click(within(await row("oss")).getByRole("button", { name: "启动" }));
    act(() => {
      fake.state("oss", MachineState.MachineStopped);
      fake.finish("oss", new ApiError("insufficient-memory", "机器 oss 需要 8 GiB 内存"));
    });
    const alert = await within(await row("oss")).findByRole("alert");
    expect(alert).toHaveTextContent("启动失败");
    expect(alert).toHaveTextContent("机器 oss 需要 8 GiB 内存");
  });

  it("shows a machine stopping, then stopped", async () => {
    const { user, fake } = await renderApp("/machines", { machines, manual: true });
    await user.click(within(await row("work")).getByRole("button", { name: "Stop" }));
    expect(fake.calls).toEqual([["stop", "work"]]);
    expect(await row("work")).toHaveTextContent("stopping");
    expect(within(await row("work")).getByRole("button", { name: "Stop" })).toBeDisabled();

    act(() => {
      fake.state("work", MachineState.MachineStopped);
      fake.finish("work");
    });
    await waitFor(async () => {
      expect(await row("work")).toHaveTextContent("stopped");
    });
    expect(statusBar()).toHaveTextContent("Machines: 2, running: 0");
  });

  it("follows a machine started elsewhere, as from the CLI", async () => {
    const { fake } = await renderApp("/machines", { machines, manual: true, lang: "zh" });
    await row("oss");
    act(() => {
      fake.state("oss", MachineState.MachineStarting);
      fake.progress("oss", { stage: StartStage.StageProvisioning, done: 0, total: 0 });
    });
    expect(await row("oss")).toHaveTextContent("执行初始化脚本");
    act(() => {
      fake.state("oss", MachineState.MachineRunning);
    });
    await waitFor(async () => {
      expect(await row("oss")).toHaveTextContent("运行中");
    });
  });

  it("reads everything again when told to reload", async () => {
    const { fake } = await renderApp("/machines", { machines, manual: true });
    await row("oss");
    act(() => {
      fake.setMachines([
        ...machines,
        { name: "new", state: MachineState.MachineNotCreated, ports: 0 },
      ]);
    });
    expect(screen.queryByText("new")).not.toBeInTheDocument();
    act(() => {
      fake.reload();
    });
    await waitFor(async () => {
      expect(await row("new")).toHaveTextContent("never started");
    });
    expect(statusBar()).toHaveTextContent("Machines: 3");
  });
});

describe("the status bar", () => {
  it("says when the connection to cagod is lost and back", async () => {
    const { fake } = await renderApp("/machines", { machines, manual: true });
    await row("work");
    expect(statusBar()).toHaveTextContent("cagod connected");
    act(() => {
      fake.connection(false);
    });
    expect(await within(statusBar()).findByText("Reconnecting to cagod…")).toBeInTheDocument();
    act(() => {
      fake.connection(true);
    });
    expect(await within(statusBar()).findByText("cagod connected")).toBeInTheDocument();
  });
});

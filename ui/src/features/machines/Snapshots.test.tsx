import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
  ApiError,
  EgressMode,
  ImageKind,
  MachineState,
  type MachineDetail,
  type MachineRow,
  type Snapshot,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  { name: "oss", state: MachineState.MachineStopped, ports: 0 },
  { name: "work", state: MachineState.MachineRunning, ports: 0 },
  { name: "scratch", state: MachineState.MachineNotCreated, ports: 0 },
];

/** oss syncs a Mount, which a restore starts again. */
const oss: MachineDetail = {
  name: "oss",
  resources: { cpus: 2, memory: "4GiB", disk: "100GiB" },
  image: ImageKind.ImageGolden,
  egress: { mode: EgressMode.EgressDirect },
  hostAccess: [],
  defaultTools: true,
  tools: [],
  installedTools: [],
  ports: [],
  mounts: [{ host: "D:\\code", target: "/work", writable: true, sync: true, fromIdentity: false }],
};

const clean: Snapshot = { name: "clean", created: Date.UTC(2026, 11, 1, 9, 30) };
const unknownTime: Snapshot = { name: "imported", created: 0 };

async function open(path: string, opts: { lang?: "en" | "zh" } = {}) {
  const r = await renderApp(path, {
    machines,
    details: { oss },
    // cagod lists none for a machine never started; the fake does as told.
    snapshots: { oss: [clean, unknownTime], work: [clean], scratch: [unknownTime] },
    manual: true,
    lang: opts.lang ?? "en",
  });
  const section = await screen.findByRole("region", {
    name: opts.lang === "zh" ? "快照" : "Snapshots",
  });
  // Every machine here has a snapshot: wait for the list.
  await within(section).findByRole("table");
  return { ...r, section };
}

function rowOf(section: HTMLElement, name: string): HTMLElement {
  const row = within(section).getByText(name).closest("tr");
  if (row === null) throw new Error(`no row for ${name}`);
  return row;
}

describe("snapshots", () => {
  it("lists a machine's snapshots with when each was taken", async () => {
    const { section } = await open("/machines/oss");
    const rows = await within(section).findAllByRole("row");
    expect(rows.slice(1).map((r) => r.querySelector("td")?.textContent)).toEqual([
      "clean",
      "imported",
    ]);
    expect(rowOf(section, "clean")).toHaveTextContent("2026");
    expect(rowOf(section, "imported")).toHaveTextContent("Unknown");
  });

  it("says when there are none", async () => {
    const r = await renderApp("/machines/oss", { machines, manual: true });
    const section = await screen.findByRole("region", { name: "Snapshots" });
    expect(await within(section).findByText("No snapshots yet.")).toBeInTheDocument();
    r.unmount();
  });

  it("takes a snapshot, which then shows in the list", async () => {
    const { section, user } = await open("/machines/oss");
    await user.click(within(section).getByRole("button", { name: "Take snapshot" }));
    const dialog = await screen.findByRole("dialog", { name: "Take a snapshot of oss" });
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "before-upgrade");
    await user.click(within(dialog).getByRole("button", { name: "Take snapshot" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(await within(section).findByText("before-upgrade")).toBeInTheDocument();
  });

  it("shows cagod's objection to a name under the field", async () => {
    const { section, user, fake } = await open("/machines/oss");
    await user.click(within(section).getByRole("button", { name: "Take snapshot" }));
    const dialog = await screen.findByRole("dialog");
    const name = within(dialog).getByRole("textbox", { name: "Name" });
    fake.fail("snapshots.create", new ApiError("already-exists", "clean already exists.", "name"));
    await user.type(name, "clean{Enter}");

    expect(await within(dialog).findByText("clean already exists.")).toBeInTheDocument();
    expect(name).toHaveAttribute("aria-invalid", "true");
    // The dialog stays, to fix the name.
    await user.clear(name);
    await user.type(name, "second{Enter}");
    expect(await within(section).findByText("second")).toBeInTheDocument();
  });

  it("asks to stop a running machine first, as cagod requires", async () => {
    const { section } = await open("/machines/work");
    expect(
      within(section).getByText("Stop the machine to take, restore or delete snapshots."),
    ).toBeInTheDocument();
    expect(within(section).getByRole("button", { name: "Take snapshot" })).toBeDisabled();
    const row = await waitFor(() => rowOf(section, "clean"));
    expect(within(row).getByRole("button", { name: "Restore" })).toBeDisabled();
    expect(within(row).getByRole("button", { name: "Delete" })).toBeDisabled();
  });

  it("allows snapshots once the machine stops", async () => {
    const { section, fake } = await open("/machines/work");
    act(() => {
      fake.state("work", MachineState.MachineStopped);
    });
    await waitFor(() => {
      expect(within(section).getByRole("button", { name: "Take snapshot" })).toBeEnabled();
    });
    expect(within(section).queryByText(/Stop the machine/)).toBeNull();
  });

  it("asks to start a machine once before its first snapshot", async () => {
    const { section } = await open("/machines/scratch");
    expect(
      within(section).getByText(
        "Start the machine once before taking snapshots: it has no disk yet.",
      ),
    ).toBeInTheDocument();
    expect(within(section).getByRole("button", { name: "Take snapshot" })).toBeDisabled();
  });

  it("restores a snapshot only once confirmed, saying what is lost and what is kept", async () => {
    const { section, user, fake } = await open("/machines/oss");
    const restore = () =>
      user.click(within(rowOf(section, "clean")).getByRole("button", { name: "Restore" }));

    await restore();
    let dialog = await screen.findByRole("alertdialog", { name: "Restore oss to clean?" });
    expect(dialog).toHaveTextContent(
      "Changes made in the machine since the snapshot was taken will be lost.",
    );
    expect(dialog).toHaveTextContent("Folders mounted from the host are not affected.");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(fake.calls).toEqual([]);

    await restore();
    dialog = await screen.findByRole("alertdialog");
    await user.click(within(dialog).getByRole("button", { name: "Restore" }));
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(fake.calls).toEqual([["restore-snapshot", "oss/clean"]]);
    expect(await within(section).findByRole("status")).toHaveTextContent(
      "Restored to clean. Synced folders sync again from the host when the machine next starts.",
    );
  });

  it("shows why a restore failed in its dialog", async () => {
    const { section, user, fake } = await open("/machines/oss");
    await user.click(within(rowOf(section, "clean")).getByRole("button", { name: "Restore" }));
    const dialog = await screen.findByRole("alertdialog");
    // Started meanwhile, from the command line.
    fake.setMachines(
      machines.map((m) => (m.name === "oss" ? { ...m, state: MachineState.MachineRunning } : m)),
    );
    fake.fail(
      "snapshots.restore",
      new ApiError("machine-state", "Machine oss is running; stop it first."),
    );
    await user.click(within(dialog).getByRole("button", { name: "Restore" }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Machine oss is running; stop it first.",
    );
  });

  it("deletes a snapshot once confirmed", async () => {
    const { section, user } = await open("/machines/oss");
    await user.click(within(rowOf(section, "clean")).getByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Delete snapshot clean?" });
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));
    await waitFor(() => {
      expect(within(section).queryByText("clean")).toBeNull();
    });
    expect(within(section).getByText("imported")).toBeInTheDocument();
  });

  it("shows each snapshot's note", async () => {
    const r = await renderApp("/machines/oss", {
      machines,
      details: { oss },
      snapshots: { oss: [{ ...clean, note: "Fresh install" }, unknownTime] },
      manual: true,
    });
    const section = await screen.findByRole("region", { name: "Snapshots" });
    await within(section).findByRole("table");
    expect(within(section).getByRole("columnheader", { name: "Note" })).toBeInTheDocument();
    expect(rowOf(section, "clean")).toHaveTextContent("Fresh install");
    r.unmount();
  });

  it("takes a snapshot with a note", async () => {
    const { section, user } = await open("/machines/oss");
    await user.click(within(section).getByRole("button", { name: "Take snapshot" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "before-upgrade");
    await user.type(within(dialog).getByRole("textbox", { name: "Note" }), "  Before node 24  ");
    await user.click(within(dialog).getByRole("button", { name: "Take snapshot" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(rowOf(section, "before-upgrade")).toHaveTextContent("Before node 24");
    });
  });

  it("shows cagod's objection to a note under its field", async () => {
    const { section, user, fake } = await open("/machines/oss");
    await user.click(within(section).getByRole("button", { name: "Take snapshot" }));
    const dialog = await screen.findByRole("dialog");
    fake.fail(
      "snapshots.create",
      new ApiError(
        "control-char",
        "Write it on one line, without tabs or invisible characters.",
        "note",
      ),
    );
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "tabbed");
    const note = within(dialog).getByRole("textbox", { name: "Note" });
    await user.type(note, "a");
    // A tab cannot be typed into the field; pasted, it can.
    await user.paste("\tb");
    await user.click(within(dialog).getByRole("button", { name: "Take snapshot" }));

    expect(
      await within(dialog).findByText(
        "Write it on one line, without tabs or invisible characters.",
      ),
    ).toBeInTheDocument();
    expect(note).toHaveAttribute("aria-invalid", "true");
    expect(within(section).queryByText("tabbed")).toBeNull();
  });

  it("says when a snapshot was taken but not its note", async () => {
    const r = await renderApp("/machines/oss", {
      machines,
      details: { oss },
      snapshots: { oss: [clean] },
      dropNotes: true,
      manual: true,
    });
    const section = await screen.findByRole("region", { name: "Snapshots" });
    await r.user.click(within(section).getByRole("button", { name: "Take snapshot" }));
    const dialog = await screen.findByRole("dialog");
    await r.user.type(within(dialog).getByRole("textbox", { name: "Name" }), "second");
    await r.user.type(within(dialog).getByRole("textbox", { name: "Note" }), "kept?");
    await r.user.click(within(dialog).getByRole("button", { name: "Take snapshot" }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    // In a toast, which screen readers are told of too.
    expect(await screen.findAllByText("Snapshot taken, without its note")).not.toHaveLength(0);
    expect(
      screen.getAllByText(
        "The snapshot second was taken, but cagod is from an older Cago and did not keep its note.",
      ),
    ).not.toHaveLength(0);
    expect(await within(section).findByText("second")).toBeInTheDocument();
    r.unmount();
  });

  it("is in Chinese too", async () => {
    const { section, user } = await open("/machines/oss", { lang: "zh" });
    expect(within(section).getByRole("button", { name: "创建快照" })).toBeEnabled();
    await user.click(within(rowOf(section, "clean")).getByRole("button", { name: "恢复" }));
    const dialog = await screen.findByRole("alertdialog", { name: "将 oss 恢复到快照 clean？" });
    expect(dialog).toHaveTextContent("从宿主挂载的目录不受影响。");
  });
});

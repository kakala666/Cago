import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ApiError, MachineState, sampleMachines, type MachineRow } from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  { name: "work", state: MachineState.MachineStopped, ports: 0 },
  { name: "shell-1", state: MachineState.MachineStopped, ports: 0 },
];

async function openWizard(path = "/machines", opts: Parameters<typeof renderApp>[1] = {}) {
  const app = await renderApp(path, { machines, manual: true, ...opts });
  await app.user.click(await screen.findByRole("button", { name: "New machine" }));
  return { ...app, dialog: await screen.findByRole("dialog", { name: "New machine" }) };
}

function radio(name: string | RegExp) {
  return screen.getByRole("radio", { name });
}

describe("the new-machine wizard", () => {
  it("creates a machine from a template, with its settings filled in", async () => {
    const { user, dialog, history, fake } = await openWizard("/machines", {
      nameChecks: { MyDev: { name: "mydev" } },
    });
    // The templates, with their descriptions; blank first.
    expect(radio(/Blank/)).toBeChecked();
    expect(radio(/claude-code-dev/)).toHaveAccessibleName(/Claude Code development/);
    await user.click(radio(/team-dev/));
    await user.click(within(dialog).getByRole("button", { name: "Next" }));

    // Capitals are not wrong: they become lowercase.
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "MyDev");
    expect(await within(dialog).findByText("It will be named mydev.")).toBeVisible();
    // In one change: typed key by key, the wizard renders for each key.
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Display name" }), {
      target: { value: "My dev box" },
    });
    await user.click(within(dialog).getByRole("button", { name: "Next" }));

    // Filled in from the template.
    const cpus = await within(dialog).findByRole("textbox", { name: "CPUs" });
    expect(cpus).toHaveValue("2");
    expect(within(dialog).getByRole("combobox", { name: "Identity" })).toHaveValue("work");
    expect(within(dialog).getByText(/Secrets and the proxy password/)).toBeVisible();
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Memory" }), {
      target: { value: "8GiB" },
    });
    await user.click(within(dialog).getByRole("button", { name: "Create" }));

    // Listed, and selected.
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/mydev");
    });
    expect(screen.queryByRole("dialog", { name: "New machine" })).toBeNull();
    const list = screen.getByRole("listbox", { name: "Machine list" });
    expect(within(list).getByRole("option", { selected: true })).toHaveTextContent("mydev");
    const yaml = fake.machineYaml("mydev") ?? "";
    expect(yaml).toContain("memory: 8GiB");
    expect(yaml).toContain("cpus: 2");
    expect(yaml).toContain("displayName: My dev box");
    expect(yaml).toContain("mode: offline");
  });

  it("creates a blank machine", async () => {
    const { user, dialog, history } = await openWizard();
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "dev");
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    expect(await within(dialog).findByRole("textbox", { name: "CPUs" })).toHaveValue("4");
    expect(within(dialog).getByRole("combobox", { name: "Identity" })).toHaveValue("");
    await user.click(within(dialog).getByRole("button", { name: "Create" }));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/dev");
    });
  });

  it("says what is wrong with a name, and offers one that is right", async () => {
    const problem = (problem: string, message: string, suggestion?: string) => ({
      name: "",
      problem,
      message,
      ...(suggestion === undefined ? {} : { suggestion }),
    });
    const { user, dialog } = await openWizard("/machines", {
      nameChecks: {
        shell: problem(
          "reserved",
          '"shell" is a reserved word and cannot be used as a name.',
          "shell-2",
        ),
        Work: problem("taken", "work already exists.", "work-2"),
        "my box": problem("invalid-char", "Use only letters, digits and '-'.", "my-box"),
        "2fast": problem("must-start-with-letter", "The name must start with a letter."),
      },
    });
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    const name = within(dialog).getByRole("textbox", { name: "Name" });

    await user.type(name, "shell");
    expect(
      await within(dialog).findByText('"shell" is a reserved word and cannot be used as a name.'),
    ).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Use shell-2" }));
    expect(name).toHaveValue("shell-2");
    await waitFor(() => {
      expect(within(dialog).queryByText(/reserved word/)).toBeNull();
    });

    await user.clear(name);
    await user.type(name, "Work");
    expect(await within(dialog).findByText("work already exists.")).toBeVisible();
    expect(within(dialog).getByRole("button", { name: "Use work-2" })).toBeVisible();

    await user.clear(name);
    await user.type(name, "my box");
    expect(await within(dialog).findByText("Use only letters, digits and '-'.")).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: "Use my-box" }));
    expect(name).toHaveValue("my-box");

    // A name that is not valid goes no further.
    await user.clear(name);
    await user.type(name, "2fast");
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    expect(within(dialog).getByText("The name must start with a letter.")).toBeVisible();
    expect(within(dialog).queryByRole("textbox", { name: "CPUs" })).toBeNull();
  });

  it("shows a setting cagod refuses where it is", async () => {
    const { user, dialog, fake } = await openWizard("/machines", {
      failures: {
        "machines.create": [
          new ApiError("size", 'Invalid size "lots": e.g. 8GiB.', "resources.disk"),
        ],
      },
    });
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "dev");
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    const disk = await within(dialog).findByRole("textbox", { name: "Disk" });
    await user.clear(disk);
    await user.type(disk, "lots");
    await user.click(within(dialog).getByRole("button", { name: "Create" }));
    expect(
      await within(dialog).findByRole("textbox", { name: "Disk" }),
    ).toHaveAccessibleDescription(/lots/);
    expect(fake.machineYaml("dev")).toBeUndefined();
  });

  it("drops a setting's refusal once that setting is changed, and only that one", async () => {
    const refusal = 'Invalid size "lots": e.g. 8GiB.';
    const { user, dialog } = await openWizard("/machines", {
      failures: { "machines.create": [new ApiError("size", refusal, "resources.disk")] },
    });
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "dev");
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    const disk = await within(dialog).findByRole("textbox", { name: "Disk" });
    fireEvent.change(disk, { target: { value: "lots" } });
    await user.click(within(dialog).getByRole("button", { name: "Create" }));
    await waitFor(() => {
      expect(disk).toHaveAccessibleDescription(/lots/);
    });

    // Other settings leave it.
    const memory = within(dialog).getByRole("textbox", { name: "Memory" });
    fireEvent.change(memory, { target: { value: "4GiB" } });
    expect(disk).toHaveAccessibleDescription(/lots/);
    expect(disk).toHaveAttribute("aria-invalid", "true");

    fireEvent.change(disk, { target: { value: "40GiB" } });
    await waitFor(() => {
      expect(disk).not.toHaveAccessibleDescription(/lots/);
    });
    expect(disk).not.toHaveAttribute("aria-invalid", "true");
  });

  it("goes back and keeps what was typed", async () => {
    const { user, dialog } = await openWizard();
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    await user.type(within(dialog).getByRole("textbox", { name: "Name" }), "dev");
    await user.click(within(dialog).getByRole("button", { name: "Back" }));
    expect(radio(/Blank/)).toBeChecked();
    await user.click(within(dialog).getByRole("button", { name: "Next" }));
    expect(within(dialog).getByRole("textbox", { name: "Name" })).toHaveValue("dev");
  });

  it("opens with the template the address names", async () => {
    const { history } = await renderApp("/machines?newMachine=team-dev", {
      machines,
      manual: true,
    });
    const dialog = await screen.findByRole("dialog", { name: "New machine" });
    expect(within(dialog).getByRole("radio", { name: /team-dev/ })).toBeChecked();
    // Opened: the address no longer asks for it.
    await waitFor(() => {
      expect(history.location.search).not.toContain("newMachine");
    });
  });

  it("opens with Ctrl+N", async () => {
    await renderApp("/identities", { machines, manual: true });
    await screen.findByRole("navigation", { name: "Navigation" });
    fireEvent.keyDown(window, { key: "n", code: "KeyN", ctrlKey: true });
    expect(await screen.findByRole("dialog", { name: "New machine" })).toBeVisible();
  });

  it("cannot be opened while cagod is of another version", async () => {
    await renderApp("/machines", {
      machines,
      cagod: { ready: true, mismatch: { ui: "1.1.0", cagod: "1.0.0" } },
    });
    expect(await screen.findByRole("button", { name: "New machine" })).toBeDisabled();
  });

  it("is in Chinese", async () => {
    const { user } = await renderApp("/machines", {
      machines,
      manual: true,
      lang: "zh",
      nameChecks: {
        stop: {
          name: "",
          problem: "reserved",
          message: "“stop”是保留字，不能用作名称。",
          suggestion: "stop-1",
        },
      },
    });
    await user.click(await screen.findByRole("button", { name: "新建机器" }));
    const dialog = await screen.findByRole("dialog", { name: "新建机器" });
    expect(within(dialog).getByRole("radio", { name: /空白/ })).toBeChecked();
    await user.click(within(dialog).getByRole("button", { name: "下一步" }));
    await user.type(within(dialog).getByRole("textbox", { name: "名称" }), "stop");
    expect(await within(dialog).findByText("“stop”是保留字，不能用作名称。")).toBeVisible();
    expect(within(dialog).getByRole("button", { name: "使用 stop-1" })).toBeVisible();
  });
});

describe("no machines yet", () => {
  it("says what Cago is for, and starts the first machine from a template", async () => {
    const { user } = await renderApp("/machines", { machines: [], manual: true });
    const list = await screen.findByRole("region", { name: "Machines" });
    expect(await within(list).findByText("No machines yet")).toBeVisible();
    const welcome = await screen.findByRole("region", { name: "Welcome to Cago" });
    expect(welcome).toHaveTextContent(/isolated Linux virtual machines/);
    expect(
      within(welcome).getByRole("button", { name: "Create your first machine" }),
    ).toBeVisible();

    await user.click(await within(welcome).findByRole("button", { name: /claude-code-dev/ }));
    const dialog = await screen.findByRole("dialog", { name: "New machine" });
    expect(within(dialog).getByRole("radio", { name: /claude-code-dev/ })).toBeChecked();
  });

  it("starts the first machine blank", async () => {
    const { user } = await renderApp("/machines", { machines: [], manual: true });
    const welcome = await screen.findByRole("region", { name: "Welcome to Cago" });
    await user.click(within(welcome).getByRole("button", { name: "Create your first machine" }));
    const dialog = await screen.findByRole("dialog", { name: "New machine" });
    expect(within(dialog).getByRole("radio", { name: /Blank/ })).toBeChecked();
  });

  it("is not shown while there are machines", async () => {
    await renderApp("/machines", { machines: sampleMachines(), manual: true });
    await screen.findByRole("listbox", { name: "Machine list" });
    expect(screen.queryByRole("region", { name: "Welcome to Cago" })).toBeNull();
  });
});

describe("deleting a machine", () => {
  async function openDelete(opts: Parameters<typeof renderApp>[1] = {}) {
    const app = await renderApp("/machines/work", { machines, manual: true, ...opts });
    const section = await screen.findByRole("region", { name: "Delete" });
    await app.user.click(within(section).getByRole("button", { name: "Delete machine" }));
    return { ...app, dialog: await screen.findByRole("alertdialog", { name: "Delete work?" }) };
  }

  it("says what goes and what stays before it deletes", async () => {
    const { user, dialog, history } = await openDelete();
    expect(dialog).toHaveTextContent("disk and all its snapshots");
    expect(dialog).toHaveTextContent("stopped first");
    expect(dialog).toHaveTextContent("secrets and proxy password");
    expect(dialog).toHaveTextContent("host folders it mounts are not touched");

    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines");
    });
    const list = screen.getByRole("listbox", { name: "Machine list" });
    expect(within(list).queryByText("work")).toBeNull();
    expect(await screen.findByText("work deleted")).toBeVisible();
  });

  it("deletes nothing when canceled", async () => {
    const { user, dialog } = await openDelete();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    const list = screen.getByRole("listbox", { name: "Machine list" });
    expect(within(list).getByText("work")).toBeVisible();
  });

  it("says how to remove the secrets it could not", async () => {
    const { user, dialog, history } = await openDelete({ secretsLeft: ["work"] });
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    const callout = await screen.findByText(
      "Machine deleted, but its secrets could not be removed",
    );
    expect(callout.closest("[data-tone]")).toHaveTextContent("machine/work/");
    expect(history.location.pathname).toBe("/machines");
    const list = screen.getByRole("listbox", { name: "Machine list" });
    expect(within(list).queryByText("work")).toBeNull();
  });

  it("is in Chinese", async () => {
    const app = await renderApp("/machines/work", { machines, manual: true, lang: "zh" });
    const section = await screen.findByRole("region", { name: "删除" });
    await app.user.click(within(section).getByRole("button", { name: "删除机器" }));
    const dialog = await screen.findByRole("alertdialog", { name: "删除 work？" });
    expect(dialog).toHaveTextContent("挂载的宿主目录不受影响");
  });
});

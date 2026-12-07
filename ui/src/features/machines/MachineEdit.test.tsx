import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  ApiError,
  EgressMode,
  ImageKind,
  MachineState,
  Operation,
  StartStage,
  type MachineDetail,
  type MachineRow,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

// jsdom cannot type into CodeMirror: a text area stands in.
vi.mock("../../kit/YamlEditor/YamlEditor", async () => ({
  YamlEditor: (await import("../../test/fakeYamlEditor")).FakeYamlEditor,
}));

const machines: MachineRow[] = [
  {
    name: "work",
    display: "Client project",
    state: MachineState.MachineStopped,
    identity: "personal",
    ports: 0,
  },
  { name: "oss", state: MachineState.MachineStopped, ports: 0 },
];

const work: MachineDetail = {
  name: "work",
  display: "Client project",
  identity: "personal",
  resources: { cpus: 4, memory: "8GiB", disk: "100GiB" },
  image: ImageKind.ImageGolden,
  egress: { mode: EgressMode.EgressDirect },
  hostAccess: [],
  defaultTools: true,
  tools: [],
  installedTools: [],
  ports: [],
  mounts: [],
};

const workYaml = `apiVersion: cago/v1
kind: Machine
name: work
displayName: Client project
identity: personal
resources:
  cpus: 4
  memory: 8GiB
  disk: 100GiB
env:
  EDITOR: vim
provisionScripts:
  - content: apt-get install -y jq
autoStart: true
idleStop: 30m
`;

async function openEditor(opts: { machines?: MachineRow[]; lang?: "en" | "zh" } = {}) {
  const r = await renderApp("/machines/work", {
    machines: opts.machines ?? machines,
    details: { work },
    configs: { work: workYaml },
    identities: ["personal", "client"],
    lang: opts.lang,
    manual: true,
  });
  const page = await screen.findByRole("article");
  await r.user.click(
    await within(page).findByRole("button", { name: opts.lang === "zh" ? "编辑" : "Edit" }),
  );
  await screen.findByRole("tab", { name: opts.lang === "zh" ? "表单" : "Form" });
  return { ...r, page };
}

/** cagod's refusal of a smaller disk, at line in the YAML if given. */
function diskShrink(line?: number) {
  return new ApiError(
    "resources/disk-shrink",
    "Invalid configuration: the disk can only grow (from 100GiB, not down to 50GiB).",
    "resources.disk",
    line,
  );
}

function input(label: string) {
  return screen.getByLabelText(label);
}

async function retype(
  user: ReturnType<typeof import("@testing-library/user-event").default.setup>,
  label: string,
  value: string,
) {
  await user.clear(input(label));
  await user.type(input(label), value);
}

describe("editing a machine's settings", () => {
  it("starts from its settings, in the form", async () => {
    await openEditor();
    expect(input("Display name")).toHaveValue("Client project");
    expect(input("Identity")).toHaveValue("personal");
    expect(input("CPUs")).toHaveValue("4");
    expect(input("Memory")).toHaveValue("8GiB");
    expect(input("Disk")).toHaveValue("100GiB");
    expect(screen.getByRole("switch", { name: "Start with Cago" })).toBeChecked();
    expect(input("Stop when idle")).toHaveValue("30m");
  });

  it("saves the form, keeping the rest, and says when it takes effect", async () => {
    const { user, fake, page } = await openEditor();
    await retype(user, "Display name", "Renamed");
    await user.selectOptions(input("Identity"), "client");
    await retype(user, "Memory", "16GiB");
    await user.click(screen.getByRole("switch", { name: "Start with Cago" }));
    await retype(user, "Stop when idle", "2h");

    await user.click(screen.getByRole("button", { name: "Save" }));

    await screen.findByText("They take effect the next time it starts.");
    expect(fake.saved).toHaveLength(1);
    const [name, saved] = fake.saved[0] ?? ["", ""];
    expect(name).toBe("work");
    expect(saved).toContain("displayName: Renamed");
    expect(saved).toContain("identity: client");
    expect(saved).toContain("memory: 16GiB");
    expect(saved).not.toContain("autoStart");
    expect(saved).toContain("idleStop: 2h");
    expect(saved).toContain("EDITOR: vim");
    expect(saved).toContain("apt-get install -y jq");
    // Editing has ended; the details show what was saved.
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    await waitFor(() => {
      expect(page.querySelector("header")).toHaveTextContent("Renamed");
    });
  });

  it("keeps the form and the YAML in step", async () => {
    const { user } = await openEditor();
    await retype(user, "Memory", "16GiB");

    await user.click(screen.getByRole("tab", { name: "YAML" }));
    const text = screen.getByLabelText("machine.yaml");
    expect((text as HTMLTextAreaElement).value).toContain("memory: 16GiB");
    expect((text as HTMLTextAreaElement).value).toContain("EDITOR: vim");

    fireEvent.change(text, {
      target: { value: (text as HTMLTextAreaElement).value.replace("cpus: 4", "cpus: 6") },
    });
    await user.click(screen.getByRole("tab", { name: "Form" }));
    expect(input("CPUs")).toHaveValue("6");
    expect(input("Memory")).toHaveValue("16GiB");
  });

  it("shows a field's error beside it", async () => {
    const { user, fake } = await openEditor();
    await retype(user, "Disk", "50GiB");
    fake.fail("machines.saveConfig", diskShrink());

    await user.click(screen.getByRole("button", { name: "Save" }));

    const disk = input("Disk");
    await waitFor(() => {
      expect(disk).toHaveAttribute("aria-invalid", "true");
    });
    const resources = screen.getByRole("region", { name: "Resources" });
    expect(within(resources).getByText(/the disk can only grow/)).toBeVisible();
    expect(fake.saved).toHaveLength(0);
    // Still editing, nothing lost.
    expect(disk).toHaveValue("50GiB");
  });

  it("refuses to switch to YAML with an invalid value, saying where", async () => {
    const { user, fake } = await openEditor();
    await retype(user, "Memory", "lots");
    fake.fail(
      "machines.settingsToYaml",
      new ApiError("size", 'Invalid size "lots": e.g. 8GiB.', "resources.memory"),
    );

    await user.click(screen.getByRole("tab", { name: "YAML" }));

    await waitFor(() => {
      expect(input("Memory")).toHaveAttribute("aria-invalid", "true");
    });
    expect(screen.getByRole("tab", { name: "Form" })).toHaveAttribute("aria-selected", "true");
  });

  it("points at the line of an error in the YAML", async () => {
    const { user, fake } = await openEditor();
    await user.click(screen.getByRole("tab", { name: "YAML" }));
    const text = screen.getByLabelText("machine.yaml");
    fireEvent.change(text, {
      target: { value: (text as HTMLTextAreaElement).value.replace("disk: 100GiB", "disk: 50GiB") },
    });
    fake.fail("machines.saveConfig", diskShrink(9));

    await user.click(screen.getByRole("button", { name: "Save" }));

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Line 9");
    expect(alert).toHaveTextContent("the disk can only grow");
    expect(fake.saved).toHaveLength(0);
  });

  it("asks before leaving unsaved changes", async () => {
    const { user } = await openEditor();
    await retype(user, "Display name", "Renamed");

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    const dialog = await screen.findByRole("alertdialog", { name: "Discard your changes?" });
    await user.click(within(dialog).getByRole("button", { name: "Keep editing" }));
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).toBeNull();
    });
    expect(input("Display name")).toHaveValue("Renamed");

    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Discard changes",
      }),
    );
    await waitFor(() => {
      expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
    });
  });

  it("leaves without asking when nothing changed", async () => {
    const { user } = await openEditor();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  it("asks before switching to another machine with unsaved changes", async () => {
    const { user, history } = await openEditor();
    await retype(user, "Display name", "Renamed");
    const list = screen.getByRole("listbox");

    await user.click(within(list).getByText("oss"));
    const dialog = await screen.findByRole("alertdialog", { name: "Discard your changes?" });
    expect(history.location.pathname).toBe("/machines/work");

    await user.click(within(dialog).getByRole("button", { name: "Discard changes" }));
    await waitFor(() => {
      expect(history.location.pathname).toBe("/machines/oss");
    });
  });

  it("opens the init scripts when a start failed running them", async () => {
    const failed: MachineRow[] = [
      {
        ...(machines[0] as MachineRow),
        failure: {
          operation: Operation.OperationStart,
          stage: StartStage.StageProvisioning,
          message: "init script exited with status 1",
        },
      },
      machines[1] as MachineRow,
    ];
    const r = await renderApp("/machines/work", {
      machines: failed,
      details: { work },
      configs: { work: workYaml },
      manual: true,
    });
    const page = await screen.findByRole("article");

    await r.user.click(await within(page).findByRole("button", { name: "Edit the init scripts" }));

    expect(await screen.findByRole("tab", { name: "YAML" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByLabelText("machine.yaml")).toHaveAttribute("data-focus-line", "12");
  });

  it("is in Chinese too", async () => {
    await openEditor({ lang: "zh" });
    expect(screen.getByRole("region", { name: "资源" })).toBeVisible();
    expect(input("内存")).toHaveValue("8GiB");
    expect(screen.getByRole("button", { name: "保存" })).toBeDisabled();
  });
});

describe("editing a machine changed elsewhere", () => {
  const fromCli = workYaml.replace("cpus: 4", "cpus: 2");

  it("says so when the CLI saves it meanwhile, and reloads it on request", async () => {
    const { user, fake } = await openEditor();
    await retype(user, "Display name", "Renamed");

    act(() => {
      fake.editConfig("work", fromCli);
    });

    const notice = await conflictNotice("These settings were changed elsewhere");
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    // The edits are not lost: they can be copied first.
    await user.click(within(notice).getByRole("button", { name: "Copy my YAML" }));
    expect(fake.copied.at(-1)).toContain("displayName: Renamed");
    expect(input("Display name")).toHaveValue("Renamed");

    await user.click(within(notice).getByRole("button", { name: "Reload" }));

    await waitFor(() => {
      expect(input("CPUs")).toHaveValue("2");
    });
    expect(input("Display name")).toHaveValue("Client project");
    expect(screen.queryByText("These settings were changed elsewhere")).not.toBeInTheDocument();
    await retype(user, "Memory", "16GiB");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("They take effect the next time it starts.");
    expect(fake.saved.at(-1)?.[1]).toContain("cpus: 2");
  });

  it("refuses to save over a change it was not told of", async () => {
    const { user, fake } = await openEditor();
    await retype(user, "Display name", "Renamed");
    // The CLI saves, and the event is lost.
    fake.editConfig("work", fromCli, { silent: true });

    await user.click(screen.getByRole("button", { name: "Save" }));

    const notice = await conflictNotice("These settings were changed elsewhere");
    expect(within(notice).getByRole("button", { name: "Reload" })).toBeEnabled();
    expect(fake.saved).toHaveLength(0);
    expect(input("Display name")).toHaveValue("Renamed");
  });

  it("does not take its own save for another's", async () => {
    const { user, fake } = await openEditor({});
    await retype(user, "Memory", "16GiB");
    await user.click(screen.getByRole("button", { name: "Save" }));
    await screen.findByText("They take effect the next time it starts.");
    expect(fake.saved).toHaveLength(1);
    expect(screen.queryByText("These settings were changed elsewhere")).not.toBeInTheDocument();
  });

  it("says so in Chinese too", async () => {
    const { fake } = await openEditor({ lang: "zh" });
    act(() => {
      fake.editConfig("work", fromCli);
    });
    await conflictNotice("这些设置已在别处被修改");
    expect(screen.getByRole("button", { name: "重新加载" })).toBeEnabled();
  });
});

/** The notice that the settings changed elsewhere, found by its title. */
async function conflictNotice(title: string): Promise<HTMLElement> {
  const heading = await screen.findByText(title);
  const notice = heading.closest<HTMLElement>("[data-tone]");
  if (notice === null) throw new Error("no notice");
  return notice;
}

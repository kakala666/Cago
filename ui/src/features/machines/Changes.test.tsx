// What the CLI (or cagod) changes shows without the user asking: cagod's
// events, which the fake pushes, refresh what the UI has read.
import { act, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import {
  Change,
  EgressMode,
  ImageKind,
  MachineState,
  type MachineDetail,
  type MachineRow,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  { name: "work", state: MachineState.MachineStopped, identity: "personal", ports: 0 },
];

const work: MachineDetail = {
  name: "work",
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
identity: personal
resources:
  cpus: 4
  memory: 8GiB
  disk: 100GiB
`;

async function open() {
  const r = await renderApp("/machines/work", {
    machines,
    details: { work },
    configs: { work: workYaml },
    manual: true,
  });
  const page = await screen.findByRole("article");
  const overview = await within(page).findByRole("region", { name: "Overview" });
  await within(overview).findByText("4 CPUs, 8GiB of memory");
  return { ...r, page, overview };
}

describe("changes made elsewhere", () => {
  it("shows a machine's settings saved by the CLI", async () => {
    const { fake, overview } = await open();
    expect(within(overview).getByText("4 CPUs, 8GiB of memory")).toBeInTheDocument();

    act(() => {
      fake.editConfig("work", workYaml.replace("cpus: 4", "cpus: 2"));
    });

    expect(await within(overview).findByText("2 CPUs, 8GiB of memory")).toBeInTheDocument();
  });

  it("shows a change of the identity a machine is bound to", async () => {
    const { fake, page } = await open();
    const mount = {
      host: "C:\\Users\\me\\.claude",
      target: "~/.claude",
      writable: true,
      sync: false,
      fromIdentity: true,
    };
    fake.setDetail("work", { ...work, mounts: [mount] });

    act(() => {
      fake.identity("personal", Change.ChangeModified);
    });

    expect(await within(page).findByText("~/.claude")).toBeInTheDocument();
  });

  it("lists a snapshot taken by the CLI", async () => {
    const { fake, page } = await open();
    const section = within(page).getByRole("region", { name: "Snapshots" });
    await within(section).findByText("No snapshots yet.");

    act(() => {
      fake.snapshot("work", "clean", Change.ChangeCreated);
    });

    expect(await within(section).findByText("clean")).toBeInTheDocument();
  });
});

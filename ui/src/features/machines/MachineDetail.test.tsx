import { act, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  EgressMode,
  ImageKind,
  MachineState,
  SyncPhase,
  type MachineDetail,
  type MachineRow,
} from "../../lib/api";
import { renderApp } from "../../test/renderApp";

const machines: MachineRow[] = [
  {
    name: "work",
    display: "Client project",
    state: MachineState.MachineRunning,
    identity: "personal",
    ports: 1,
  },
  { name: "oss", state: MachineState.MachineStopped, ports: 0 },
];

const work: MachineDetail = {
  name: "work",
  display: "Client project",
  identity: "personal",
  resources: { cpus: 4, memory: "8GiB", disk: "100GiB" },
  image: ImageKind.ImageMinimal,
  egress: { mode: EgressMode.EgressProxy, proxy: "http://alice@proxy.example:3128" },
  hostAccess: [5432, 11434],
  defaultTools: true,
  tools: [{ name: "claude-code" }, { name: "node", version: "22" }],
  installedTools: [],
  ports: [
    { protocol: "tcp", guestPort: 3000, host: "127.0.0.1:3000", rule: false, lan: false },
    { protocol: "tcp", guestPort: 5432, rule: true, lan: true },
  ],
  mounts: [
    { host: "D:\\data", target: "/data", writable: false, sync: false, fromIdentity: true },
    {
      host: "D:\\code\\app",
      target: "/work/app",
      writable: true,
      sync: true,
      fromIdentity: false,
      syncStatus: { target: "/work/app", phase: SyncPhase.SyncConnecting, done: 0, total: 0 },
    },
  ],
};

const oss: MachineDetail = {
  ...work,
  name: "oss",
  display: undefined,
  identity: undefined,
  image: ImageKind.ImageGolden,
  egress: { mode: EgressMode.EgressOffline },
  hostAccess: [],
  defaultTools: false,
  tools: [],
  installedTools: [],
  ports: [],
  mounts: [],
};

async function open(path: string, lang: "en" | "zh" = "en") {
  const r = await renderApp(path, { machines, details: { work, oss }, lang, manual: true });
  const page = await screen.findByRole("article");
  await within(page).findAllByRole("region");
  return { ...r, page };
}

/** The page's header: names, state, actions. */
function header_(page: HTMLElement): HTMLElement {
  const h = page.querySelector("header");
  if (h === null) throw new Error("no header");
  return h;
}

function section(name: RegExp | string) {
  return screen.getByRole("region", { name });
}

/** The value next to a label in a list of facts. */
function fact(container: HTMLElement, label: string) {
  const term = within(container).getByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent;
}

describe("a machine's details", () => {
  it("heads the page with its names, state and main action", async () => {
    const { page } = await open("/machines/work");
    const header = header_(page);
    expect(header).toHaveTextContent("work");
    expect(header).toHaveTextContent("Client project");
    expect(header).toHaveTextContent("running");
    expect(within(header).getByRole("button", { name: "Stop" })).toBeEnabled();
  });

  it("tells how long it runs, once the UI saw it start", async () => {
    const { page, fake, user } = await open("/machines/oss");
    const header = header_(page);
    expect(header).not.toHaveTextContent("Up");
    await user.click(within(header).getByRole("button", { name: "Start" }));
    act(() => {
      fake.state("oss", MachineState.MachineRunning);
      fake.finish("oss");
    });
    await waitFor(() => {
      expect(header).toHaveTextContent("Up less than a minute");
    });
  });

  it("tells how long it has run as cagod says, even from before the UI opened", async () => {
    const started = Date.now() - (2 * 60 + 5) * 60_000;
    await renderApp("/machines/work", {
      machines: [{ ...machines[0], started } as MachineRow],
      details: { work },
      manual: true,
    });
    const page = await screen.findByRole("article");
    expect(header_(page)).toHaveTextContent("Up 2 h 5 min");
  });

  it("says a running machine's time is unknown when cagod does not tell", async () => {
    const { page } = await open("/machines/work");
    expect(header_(page)).toHaveTextContent("Up for an unknown time");
  });

  it("shows the disk used, snapshots included, against its size", async () => {
    const gib = 1024 ** 3;
    const rows: MachineRow[] = [
      { ...(machines[0] as MachineRow), diskUsed: 12.5 * gib, diskSize: 100 * gib },
      { ...(machines[1] as MachineRow), diskUsed: 120 * gib, diskSize: 100 * gib },
    ];
    const r = await renderApp("/machines/work", {
      machines: rows,
      details: { work, oss },
      manual: true,
    });
    let overview = await screen.findByRole("region", { name: "Overview" });
    expect(fact(overview, "Disk")).toBe("12.5 GiB of 100.0 GiB used (13%), snapshots included");
    const meter = within(overview).getByRole("meter", { name: "Disk space used" });
    expect(meter).toHaveAttribute("aria-valuenow", "13");
    r.unmount();

    // A disk can take more than its size, with its snapshots.
    await renderApp("/machines/oss", { machines: rows, details: { work, oss }, manual: true });
    overview = await screen.findByRole("region", { name: "Overview" });
    expect(fact(overview, "Disk")).toBe("120.0 GiB of 100.0 GiB used (120%), snapshots included");
    expect(within(overview).getByRole("meter")).toHaveAttribute("aria-valuenow", "100");
  });

  it("shows the disk used in Chinese", async () => {
    const gib = 1024 ** 3;
    await renderApp("/machines/work", {
      machines: [{ ...(machines[0] as MachineRow), diskUsed: 12.5 * gib, diskSize: 100 * gib }],
      details: { work },
      manual: true,
      lang: "zh",
    });
    const overview = await screen.findByRole("region", { name: "概览" });
    expect(fact(overview, "磁盘")).toBe("已用 12.5 GiB（含快照），共 100.0 GiB，占 13%");
  });

  it("shows the overview: resources, disk, image, identity, egress, host access, tools", async () => {
    await open("/machines/work");
    const overview = section("Overview");
    expect(fact(overview, "Resources")).toBe("4 CPUs, 8GiB of memory");
    expect(fact(overview, "Disk")).toBe("100GiB; space used unknown");
    expect(fact(overview, "Image")).toBe("Minimal image");
    expect(fact(overview, "Identity")).toBe("personal");
    expect(fact(overview, "Egress")).toBe("Through the proxy http://alice@proxy.example:3128");
    expect(fact(overview, "Host access")).toBe("Ports 5432, 11434");
    expect(fact(overview, "Tools")).toBe("The default tools, and claude-code, node 22");
  });

  it("says what a machine has not set", async () => {
    await open("/machines/oss");
    const overview = section("Overview");
    expect(fact(overview, "Image")).toBe("Golden image");
    expect(fact(overview, "Identity")).toBe("None");
    expect(fact(overview, "Egress")).toBe("Offline");
    expect(fact(overview, "Host access")).toBe("Off");
    expect(fact(overview, "Tools")).toBe("None");
    // No Mounts: no section for them.
    expect(screen.queryByRole("region", { name: "Mounts" })).toBeNull();
  });

  it("is in Chinese too", async () => {
    await open("/machines/work", "zh");
    const overview = section("概览");
    expect(fact(overview, "资源")).toBe("4 个 CPU，8GiB 内存");
    expect(fact(overview, "镜像")).toBe("最小镜像");
    expect(fact(overview, "出口")).toBe("经代理 http://alice@proxy.example:3128");
    expect(section("端口转发")).toHaveTextContent("局域网");
    expect(section("挂载")).toHaveTextContent("同步");
  });
});

describe("port forwards", () => {
  it("lists each with its address on the host, a rule and one open to the LAN marked", async () => {
    await open("/machines/work");
    const rows = within(section("Port forwards")).getAllByRole("row").slice(1);
    expect(rows[0]).toHaveTextContent("3000");
    expect(rows[0]).toHaveTextContent("127.0.0.1:3000");
    expect(rows[1]).toHaveTextContent("5432");
    expect(rows[1]).toHaveTextContent("Not listening");
    expect(rows[1]).toHaveTextContent("Rule");
    expect(rows[1]).toHaveTextContent("Open to the LAN");
  });

  it("copies an address and opens it in the browser", async () => {
    const { user, fake } = await open("/machines/work");
    const ports = section("Port forwards");
    await user.click(within(ports).getByRole("button", { name: "Copy 127.0.0.1:3000" }));
    expect(fake.copied).toEqual(["127.0.0.1:3000"]);
    await user.click(within(ports).getByRole("button", { name: "Open 127.0.0.1:3000" }));
    expect(fake.opened).toEqual(["http://127.0.0.1:3000"]);
  });

  it("shows a port the machine starts listening on, and drops one it stops", async () => {
    const { fake } = await open("/machines/work");
    act(() => {
      fake.port("work", {
        protocol: "tcp",
        guestPort: 8080,
        host: "127.0.0.1:8080",
        rule: false,
        lan: false,
      });
    });
    const ports = section("Port forwards");
    expect(await within(ports).findByText("127.0.0.1:8080")).toBeInTheDocument();
    act(() => {
      fake.port("work", { protocol: "tcp", guestPort: 3000, rule: false, lan: false }, true);
    });
    await waitFor(() => {
      expect(within(ports).queryByText("127.0.0.1:3000")).toBeNull();
    });
    // The list's count of ports follows.
    const list = screen.getByRole("listbox", { name: "Machine list" });
    await waitFor(() => {
      expect(list).toHaveTextContent("Ports: 1");
    });
  });

  it("keeps only the rules, not listening, once the machine stops", async () => {
    const { fake } = await open("/machines/work");
    const ports = section("Port forwards");
    act(() => {
      fake.state("work", MachineState.MachineStopped);
    });
    await waitFor(() => {
      expect(within(ports).queryByText("127.0.0.1:3000")).toBeNull();
    });
    const rows = within(ports).getAllByRole("row").slice(1);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("5432");
    expect(rows[0]).toHaveTextContent("Not listening");
  });

  it("marks a port moved off a taken host port, and says why", async () => {
    const { fake } = await open("/machines/work");
    act(() => {
      fake.port("work", {
        protocol: "tcp",
        guestPort: 5432,
        host: "0.0.0.0:15433",
        rule: true,
        lan: true,
        movedFrom: 15432,
      });
    });
    const ports = section("Port forwards");
    const row = (await within(ports).findByText("0.0.0.0:15433")).closest("tr");
    if (row === null) throw new Error("no row");
    expect(row).toHaveTextContent("Port changed");
    expect(row).toHaveTextContent("Host port 15432 was taken, so it listens on 15433.");
    // Open to the LAN, it opens on this host.
    await screen.findByRole("button", { name: "Open 0.0.0.0:15433" });
  });

  it("says why a port could not listen", async () => {
    const { fake } = await open("/machines/work");
    act(() => {
      fake.port("work", {
        protocol: "udp",
        guestPort: 9000,
        rule: false,
        lan: false,
        failure: "Error: bind: permission denied",
      });
    });
    expect(
      await within(section("Port forwards")).findByText("Error: bind: permission denied"),
    ).toBeInTheDocument();
  });
});

describe("mounts", () => {
  it("lists each with how it is shared and its access", async () => {
    await open("/machines/work");
    const rows = within(section("Mounts")).getAllByRole("row").slice(1);
    expect(rows[0]).toHaveTextContent("D:\\data");
    expect(rows[0]).toHaveTextContent("/data");
    expect(rows[0]).toHaveTextContent("Shared");
    expect(rows[0]).toHaveTextContent("Read-only");
    expect(rows[0]).toHaveTextContent("From the identity");
    expect(rows[1]).toHaveTextContent("Synced");
    expect(rows[1]).toHaveTextContent("Writable");
    expect(rows[1]).toHaveTextContent("Connecting");
  });

  it("follows a sync's progress until it is done", async () => {
    const { fake } = await open("/machines/work");
    const mounts = section("Mounts");
    act(() => {
      fake.sync("work", { target: "/work/app", phase: SyncPhase.SyncSyncing, done: 3, total: 10 });
    });
    expect(await within(mounts).findByText("Syncing: 3/10 files")).toBeInTheDocument();
    act(() => {
      fake.sync("work", {
        target: "/work/app",
        phase: SyncPhase.SyncSynced,
        done: 0,
        total: 0,
        conflicts: ["a.txt"],
      });
    });
    expect(await within(mounts).findByText("Up to date")).toBeInTheDocument();
    expect(within(mounts).getByText("Changed on both sides: a.txt")).toBeInTheDocument();
    act(() => {
      fake.sync("work", {
        target: "/work/app",
        phase: SyncPhase.SyncFailed,
        done: 0,
        total: 0,
        message: "Halted due to root deletion",
      });
    });
    expect(await within(mounts).findByRole("alert")).toHaveTextContent(
      "Halted due to root deletion",
    );
  });
});

describe("the section index", () => {
  it("lists the sections and jumps to one", async () => {
    const scrolled = vi.spyOn(Element.prototype, "scrollIntoView");
    const { user } = await open("/machines/work");
    const index = screen.getByRole("navigation", { name: "Sections" });
    const links = within(index).getAllByRole("link");
    expect(links.map((l) => l.textContent)).toEqual([
      "Overview",
      "Port forwards",
      "Mounts",
      "Snapshots",
      "Delete",
    ]);
    expect(links[0]).toHaveAttribute("aria-current", "location");

    await user.click(within(index).getByRole("link", { name: "Mounts" }));
    expect(scrolled.mock.contexts.at(-1)).toBe(section("Mounts"));
    expect(within(index).getByRole("link", { name: "Mounts" })).toHaveAttribute(
      "aria-current",
      "location",
    );
    expect(within(index).getByRole("link", { name: "Overview" })).not.toHaveAttribute(
      "aria-current",
    );
    scrolled.mockRestore();
  });
});

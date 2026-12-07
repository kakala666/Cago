// The fake Api: cagod's state in memory. Tests run on it, and so does
// `pnpm dev:fake`, in a browser without cagod or Wails.
import {
  ApiError,
  EgressMode,
  HostCheckStatus,
  ImageKind,
  MachineState,
  Operation,
  StartStage,
  SyncPhase,
  type Api,
  type CagodStatus,
  type Failure,
  type HostCheck,
  type MachineDetail,
  type MachineRow,
  type MountSync,
  type PortForward,
  type StartProgress,
  type UIEventName,
  type Settings,
  type Snapshot,
  type UIEvents,
} from "./types";

export interface FakeOptions {
  machines?: MachineRow[];
  lang?: "zh" | "en";
  version?: string;
  /** How connecting to cagod ends; ready by default. */
  cagod?: CagodStatus;
  /**
   * Starts and stops wait for the test, which plays cagod through
   * FakeControl; otherwise they go through their steps on their own.
   */
  manual?: boolean;
  /** Machines whose start fails, on their own, and how. */
  failStarts?: Record<string, Failure>;
  /** The Machines' details; a Machine without gets plain ones. */
  details?: Record<string, MachineDetail>;
  settings?: Settings;
  /** What the folder dialog answers; "" is a cancel. */
  chosenFolder?: string;
  /** How long moving the storage takes, in milliseconds. */
  moveStorageMs?: number;
  /** The Host Checks' results; by default, every check passes. */
  hostChecks?: HostCheck[];
  /** The Machines' Snapshots; none by default. */
  snapshots?: Record<string, Snapshot[]>;
}

/** What a test does as cagod would, on the fake Api. */
export interface FakeControl {
  /**
   * The calls to start and stop so far, as [operation, machine], and those
   * that restore a Snapshot, as ["restore-snapshot", "machine/snapshot"].
   */
  readonly calls: [string, string][];
  /** A Machine reaches a state, as cagod reports it. */
  state(name: string, state: MachineState, failure?: Failure): void;
  /** A Machine's start gets further. */
  progress(name: string, progress: StartProgress): void;
  /** The pending start or stop of a Machine ends, failing with error if given. */
  finish(name: string, error?: ApiError): void;
  /** Changes the Machines without a word, as when events are lost. */
  setMachines(machines: MachineRow[]): void;
  /** Tells the UI to read everything again. */
  reload(): void;
  /** A running Machine's Port Forward changes, or is removed. */
  port(name: string, port: PortForward, removed?: boolean): void;
  /** The sync of a running Machine's synced Mount changes. */
  sync(name: string, sync: MountSync): void;
  /** What was put on the clipboard, in order. */
  readonly copied: string[];
  /** The URLs opened in the browser, in order. */
  readonly opened: string[];
  /** The connection to cagod breaks, or is back. */
  connection(connected: boolean): void;
  /** The host changes: the Host Checks come out so from now on. */
  setHostChecks(checks: HostCheck[]): void;
}

type Handler = (data: never) => void;

export function createFake(opts: FakeOptions = {}): { api: Api; control: FakeControl } {
  let machines = (opts.machines ?? []).map((m) => ({ ...m }));
  const details = new Map(Object.entries(opts.details ?? {}).map(([k, d]) => [k, copyDetail(d)]));
  const copied: string[] = [];
  const opened: string[] = [];
  function detailOf(name: string): MachineDetail | undefined {
    let d = details.get(name);
    if (d === undefined) {
      const m = machines.find((x) => x.name === name);
      if (m === undefined) return undefined;
      d = plainDetail(m);
      details.set(name, d);
    }
    return d;
  }
  const listeners = new Map<string, Set<Handler>>();
  const pending = new Map<string, { resolve: () => void; reject: (e: ApiError) => void }>();
  const calls: [string, string][] = [];
  let settings: Settings = { ...(opts.settings ?? defaultSettings) };
  const copy = (): Settings => ({ ...settings, imageMirrors: [...settings.imageMirrors] });
  let hostChecks = opts.hostChecks ?? passingHostChecks();
  const snapshots = new Map(
    Object.entries(opts.snapshots ?? {}).map(([k, list]) => [k, list.map((x) => ({ ...x }))]),
  );

  /** Runs a Snapshot operation as cagod does: on a stopped Machine, with a valid name. */
  function snapshotOp(machine: string, name: string, op: (list: Snapshot[], name: string) => void) {
    const m = machines.find((x) => x.name === machine);
    if (m === undefined) {
      return Promise.reject(new ApiError("not-found", `${machine} does not exist.`));
    }
    if (m.state !== MachineState.MachineStopped) {
      const status = m.state === MachineState.MachineNotCreated ? "not created" : m.state;
      return Promise.reject(
        new ApiError(
          "machine-state",
          `Machine ${machine} is ${status}; this needs a stopped machine.`,
        ),
      );
    }
    if (!/^[A-Za-z]([A-Za-z0-9-]{0,30}[A-Za-z0-9])?$/.test(name)) {
      return Promise.reject(
        new ApiError(
          "snapshot-name/invalid-char",
          `Invalid name "${name}": use 1-32 letters, digits and '-', starting with a letter and not ending with '-'.`,
          "name",
        ),
      );
    }
    const list = snapshots.get(machine) ?? [];
    snapshots.set(machine, list);
    try {
      op(list, name.toLowerCase());
    } catch (e) {
      return Promise.reject(e instanceof Error ? e : new Error(String(e)));
    }
    return Promise.resolve();
  }

  function snapshotIndex(list: Snapshot[], name: string): number {
    const i = list.findIndex((x) => x.name === name);
    if (i < 0) throw new ApiError("not-found", `${name} does not exist.`);
    return i;
  }

  function emit<K extends UIEventName>(name: K, data: UIEvents[K]) {
    for (const h of listeners.get(name) ?? []) (h as (d: UIEvents[K]) => void)(data);
  }

  const control: FakeControl = {
    calls,
    copied,
    opened,
    state(name, state, failure) {
      machines =
        state === MachineState.MachineDeleted
          ? machines.filter((m) => m.name !== name)
          : machines.map((m) => (m.name === name ? { ...m, state } : m));
      const d = detailOf(name);
      if (d && state !== MachineState.MachineRunning) {
        // Not running, it forwards nothing and syncs nothing; its rules stay.
        details.set(name, {
          ...d,
          ports: d.ports
            .filter((p) => p.rule)
            .map((p) => ({ protocol: p.protocol, guestPort: p.guestPort, rule: true, lan: p.lan })),
          mounts: d.mounts.map((m) => ({ ...m, syncStatus: null })),
        });
      }
      emit("machine:state", { machine: name, state, failure: failure ?? null });
    },
    port(name, port, removed = false) {
      const d = detailOf(name);
      if (d) {
        const rest = d.ports.filter(
          (p) => !(p.protocol === port.protocol && p.guestPort === port.guestPort),
        );
        const ports = removed ? rest : [...rest, port];
        ports.sort((a, b) => a.guestPort - b.guestPort);
        details.set(name, { ...d, ports });
        machines = machines.map((m) =>
          m.name === name ? { ...m, ports: ports.filter((p) => p.host).length } : m,
        );
      }
      emit("machine:port", { machine: name, port, removed });
    },
    sync(name, sync) {
      const d = detailOf(name);
      if (d) {
        details.set(name, {
          ...d,
          mounts: d.mounts.map((m) => (m.target === sync.target ? { ...m, syncStatus: sync } : m)),
        });
      }
      emit("machine:mount-sync", { machine: name, sync });
    },
    progress(name, progress) {
      emit("machine:start-progress", { machine: name, progress });
    },
    finish(name, error) {
      const p = pending.get(name);
      pending.delete(name);
      if (error) p?.reject(error);
      else p?.resolve();
    },
    setMachines(next) {
      machines = next.map((m) => ({ ...m }));
    },
    reload() {
      emit("ui:reload", {});
    },
    connection(connected) {
      emit("cagod:connection", { connected });
    },
    setHostChecks(checks) {
      hostChecks = checks;
    },
  };

  function operation(op: "start" | "stop", name: string): Promise<void> {
    calls.push([op, name]);
    if (!machines.some((m) => m.name === name)) {
      return Promise.reject(new ApiError("not-found", `${name} does not exist.`));
    }
    const done = new Promise<void>((resolve, reject) => {
      pending.set(name, { resolve, reject });
    });
    control.state(
      name,
      op === "start" ? MachineState.MachineStarting : MachineState.MachineStopping,
    );
    if (!opts.manual) {
      if (op === "start") simulateStart(control, name, opts.failStarts?.[name]);
      else simulateStop(control, name);
    }
    return done;
  }

  const api: Api = {
    app: {
      info: () =>
        Promise.resolve({ lang: opts.lang ?? "en", version: opts.version ?? "0.0.0-fake" }),
      cagod: () => Promise.resolve(opts.cagod ?? { ready: true }),
    },
    machines: {
      list: () => Promise.resolve(machines.map((m) => ({ ...m }))),
      detail: (name) => {
        const d = detailOf(name);
        if (d === undefined) {
          return Promise.reject(new ApiError("not-found", `${name} does not exist.`));
        }
        return Promise.resolve(copyDetail(d));
      },
      start: (name) => operation("start", name),
      stop: (name) => operation("stop", name),
    },
    snapshots: {
      list: (machine) => {
        if (!machines.some((m) => m.name === machine)) {
          return Promise.reject(new ApiError("not-found", `${machine} does not exist.`));
        }
        return Promise.resolve((snapshots.get(machine) ?? []).map((x) => ({ ...x })));
      },
      create: (machine, name) =>
        snapshotOp(machine, name, (list, n) => {
          if (list.some((x) => x.name === n)) {
            throw new ApiError("already-exists", `${n} already exists.`, "name");
          }
          list.push({ name: n, created: Date.now() });
        }),
      restore: (machine, name) =>
        snapshotOp(machine, name, (list, n) => {
          snapshotIndex(list, n);
          calls.push(["restore-snapshot", `${machine}/${n}`]);
        }),
      delete: (machine, name) =>
        snapshotOp(machine, name, (list, n) => {
          list.splice(snapshotIndex(list, n), 1);
        }),
    },
    hostChecks: {
      check: () => Promise.resolve(hostChecks.map((c) => ({ ...c, fixes: [...c.fixes] }))),
    },
    system: {
      copyText: (text) => {
        copied.push(text);
        return Promise.resolve();
      },
      openURL: (url) => {
        opened.push(url);
        if (import.meta.env.MODE === "fake") window.open(url, "_blank", "noopener");
        return Promise.resolve();
      },
    },
    events: {
      on(name, handler) {
        let set = listeners.get(name);
        if (!set) {
          set = new Set();
          listeners.set(name, set);
        }
        set.add(handler);
        return () => {
          set.delete(handler);
        };
      },
    },
    settings: {
      get: () => Promise.resolve(copy()),
      setImageMirrors: (mirrors) => {
        const kept = mirrors.map((m) => m.trim()).filter((m) => m !== "");
        const bad = kept.findIndex((m) => !validMirror(m));
        if (bad >= 0) {
          return Promise.reject(
            new ApiError(
              "image-mirror",
              `Invalid image mirror ${kept[bad] ?? ""}: use an http or https base URL, e.g. https://mirror.example/cago/`,
              `imageMirrors[${String(bad)}]`,
            ),
          );
        }
        settings = { ...settings, imageMirrors: kept };
        return Promise.resolve();
      },
      chooseStorageDir: () => Promise.resolve(opts.chosenFolder ?? "D:\\CagoData"),
      moveStorage: async (dir) => {
        const running = machines
          .filter((m) => m.state === MachineState.MachineRunning)
          .map((m) => m.name)
          .sort();
        if (running.length > 0) {
          throw new ApiError(
            "machines-running",
            `Stop these machines first: ${running.join(", ")}`,
          );
        }
        await new Promise((resolve) => setTimeout(resolve, opts.moveStorageMs ?? 0));
        settings = { ...settings, storageDir: dir };
        return copy();
      },
    },
  };
  return { api, control };
}

const defaultSettings: Settings = { imageMirrors: [], storageDir: "C:\\Users\\me\\.cago" };

/** As cagod checks an image mirror: an http(s) URL with a host, no query, fragment or user. */
function validMirror(m: string): boolean {
  try {
    const u = new URL(m);
    return (
      (u.protocol === "http:" || u.protocol === "https:") &&
      u.host !== "" &&
      u.search === "" &&
      u.hash === "" &&
      u.username === ""
    );
  } catch {
    return false;
  }
}

export function createFakeApi(opts: FakeOptions = {}): Api {
  return createFake(opts).api;
}

const stepDelay = 600;
const imageSize = 1024 ** 3;

/** A start that goes through every step, or fails in one. */
function simulateStart(control: FakeControl, name: string, failure: Failure | undefined) {
  const steps: StartProgress[] = [
    ...[0, 1, 2, 3, 4].map((i) => ({
      stage: StartStage.StageDownloadingImage,
      done: (imageSize * i) / 4,
      total: imageSize,
    })),
    { stage: StartStage.StageBooting, done: 0, total: 0 },
    { stage: StartStage.StageProvisioning, done: 0, total: 0 },
  ];
  steps.forEach((p, i) => {
    setTimeout(
      () => {
        if (failure?.stage !== undefined && stageIndex(p.stage) > stageIndex(failure.stage)) return;
        control.progress(name, p);
      },
      (i + 1) * stepDelay,
    );
  });
  setTimeout(
    () => {
      if (failure) {
        control.state(name, MachineState.MachineStopped, failure);
        control.finish(name, new ApiError("internal", failure.message));
        return;
      }
      control.state(name, MachineState.MachineRunning);
      control.finish(name);
    },
    (steps.length + 1) * stepDelay,
  );
}

function stageIndex(stage: StartStage): number {
  return [
    StartStage.StageDownloadingImage,
    StartStage.StageBooting,
    StartStage.StageProvisioning,
    StartStage.StageSyncing,
  ].indexOf(stage);
}

function simulateStop(control: FakeControl, name: string) {
  setTimeout(() => {
    control.state(name, MachineState.MachineStopped);
    control.finish(name);
  }, stepDelay * 2);
}

/** Machines to look at in `pnpm dev:fake`: one in each state. */
export function sampleMachines(): MachineRow[] {
  return [
    {
      name: "work",
      display: "Client project",
      state: MachineState.MachineRunning,
      identity: "work",
      ports: 3,
    },
    {
      name: "oss",
      display: "Open source",
      state: MachineState.MachineStopped,
      identity: "personal",
      ports: 0,
    },
    { name: "scratch", state: MachineState.MachineNotCreated, ports: 0 },
    { name: "legacy", display: "Old VM", state: MachineState.MachineBroken, ports: 0 },
    { name: "spike", state: MachineState.MachineRunning, identity: "personal", ports: 0 },
  ];
}

/** A Linux host that has everything Machines need. */
export function passingHostChecks(): HostCheck[] {
  return [
    {
      name: "qemu",
      title: "QEMU",
      status: HostCheckStatus.HostCheckPassed,
      message: "qemu-system-x86_64 8.2.2",
      fixes: [],
    },
    {
      name: "kvm",
      title: "KVM",
      status: HostCheckStatus.HostCheckPassed,
      message: "/dev/kvm is usable",
      fixes: [],
    },
  ];
}

/** In `pnpm dev:fake`, a host with a warning, to look at. */
export function sampleHostChecks(): HostCheck[] {
  return [
    ...passingHostChecks(),
    {
      name: "virtiofsd",
      title: "virtiofsd",
      status: HostCheckStatus.HostCheckWarning,
      message:
        "AppArmor keeps Cago's virtiofsd from starting its sandbox, so Mounts are shared over SSHFS, which is slower. sudo cago setup installs an AppArmor profile that allows it for Cago's virtiofsd alone; restart cagod after running it. (permission denied)",
      fixes: [{ label: "AppArmor", command: "sudo cago setup" }],
    },
  ];
}

/** In `pnpm dev:fake`, Snapshots to look at: oss is stopped, so they can be changed. */
export function sampleSnapshots(): Record<string, Snapshot[]> {
  const day = 24 * 60 * 60 * 1000;
  return {
    oss: [
      { name: "clean", created: Date.now() - 30 * day },
      { name: "before-upgrade", created: Date.now() - 2 * day },
    ],
    work: [{ name: "baseline", created: Date.now() - 7 * day }],
  };
}

/** In `pnpm dev:fake`, a start that fails, to look at. */
export function sampleFailures(): Record<string, Failure> {
  return {
    scratch: {
      operation: Operation.OperationStart,
      stage: StartStage.StageProvisioning,
      message: "Error: init script exited with status 1",
    },
  };
}

function copyDetail(d: MachineDetail): MachineDetail {
  return {
    ...d,
    hostAccess: [...d.hostAccess],
    tools: d.tools.map((t) => ({ ...t })),
    ports: d.ports.map((p) => ({ ...p })),
    mounts: d.mounts.map((m) => ({ ...m })),
  };
}

/** The details of a Machine configured with the defaults. */
function plainDetail(m: MachineRow): MachineDetail {
  return {
    name: m.name,
    display: m.display,
    identity: m.identity,
    resources: { cpus: 2, memory: "4GiB", disk: "100GiB" },
    image: ImageKind.ImageGolden,
    egress: { mode: EgressMode.EgressDirect },
    hostAccess: [],
    defaultTools: true,
    tools: [],
    ports: [],
    mounts: [],
  };
}

/** Details to look at in `pnpm dev:fake`: ports and mounts in every case. */
export function sampleDetails(): Record<string, MachineDetail> {
  const syncing: MountSync = {
    target: "/work/app",
    phase: SyncPhase.SyncSyncing,
    done: 120,
    total: 480,
  };
  const ports: PortForward[] = [
    {
      protocol: "tcp",
      guestPort: 3000,
      host: "127.0.0.1:3001",
      rule: true,
      lan: false,
      movedFrom: 3000,
    },
    { protocol: "tcp", guestPort: 5173, host: "127.0.0.1:5173", rule: false, lan: false },
    { protocol: "tcp", guestPort: 5432, host: "0.0.0.0:15432", rule: true, lan: true },
    {
      protocol: "udp",
      guestPort: 9000,
      rule: false,
      lan: false,
      failure: "Error: bind: permission denied",
    },
  ];
  return {
    work: {
      name: "work",
      display: "Client project",
      identity: "work",
      resources: { cpus: 4, memory: "8GiB", disk: "100GiB" },
      image: ImageKind.ImageGolden,
      egress: { mode: EgressMode.EgressProxy, proxy: "http://alice@proxy.example:3128" },
      hostAccess: [5432, 11434],
      defaultTools: true,
      tools: [{ name: "claude-code" }, { name: "node", version: "22" }],
      ports,
      mounts: [
        {
          host: "D:\\datasets",
          target: "/data",
          writable: false,
          sync: false,
          fromIdentity: false,
        },
        {
          host: "C:\\Users\\me\\.ssh\\keys",
          target: "/home/cago/.keys",
          writable: false,
          sync: false,
          fromIdentity: true,
        },
        {
          host: "D:\\code\\app",
          target: "/work/app",
          writable: true,
          sync: true,
          fromIdentity: false,
          syncStatus: syncing,
        },
      ],
    },
  };
}

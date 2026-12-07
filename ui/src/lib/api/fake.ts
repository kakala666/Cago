// The fake Api: cagod's state in memory. Tests run on it, and so does
// `pnpm dev:fake`, in a browser without cagod or Wails.
import { MachineState, type Api, type CagodStatus, type MachineRow } from "./types";

export interface FakeOptions {
  machines?: MachineRow[];
  lang?: "zh" | "en";
  version?: string;
  /** How connecting to cagod ends; ready by default. */
  cagod?: CagodStatus;
}

export function createFakeApi(opts: FakeOptions = {}): Api {
  const machines = (opts.machines ?? []).map((m) => ({ ...m }));
  return {
    app: {
      info: () =>
        Promise.resolve({ lang: opts.lang ?? "en", version: opts.version ?? "0.0.0-fake" }),
      cagod: () => Promise.resolve(opts.cagod ?? { ready: true }),
    },
    machines: {
      list: () => Promise.resolve(machines.map((m) => ({ ...m }))),
    },
  };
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

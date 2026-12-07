// The fake Api: cagod's state in memory. Tests run on it, and so does
// `pnpm dev:fake`, in a browser without cagod or Wails.
import {
  ApiError,
  MachineState,
  type Api,
  type CagodStatus,
  type MachineRow,
  type Settings,
} from "./types";

export interface FakeOptions {
  machines?: MachineRow[];
  lang?: "zh" | "en";
  version?: string;
  /** How connecting to cagod ends; ready by default. */
  cagod?: CagodStatus;
  settings?: Settings;
  /** What the folder dialog answers; "" is a cancel. */
  chosenFolder?: string;
  /** How long moving the storage takes, in milliseconds. */
  moveStorageMs?: number;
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
  const machines = (opts.machines ?? []).map((m) => ({ ...m }));
  let settings: Settings = { ...(opts.settings ?? defaultSettings) };
  const copy = (): Settings => ({ ...settings, imageMirrors: [...settings.imageMirrors] });
  return {
    app: {
      info: () =>
        Promise.resolve({ lang: opts.lang ?? "en", version: opts.version ?? "0.0.0-fake" }),
      cagod: () => Promise.resolve(opts.cagod ?? { ready: true }),
    },
    machines: {
      list: () => Promise.resolve(machines.map((m) => ({ ...m }))),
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

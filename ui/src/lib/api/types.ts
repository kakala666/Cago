// The frontend's view of the UI's Go services. Both implementations, the real
// one on the Wails bindings (wails.ts) and the fake one in memory (fake.ts),
// implement Api, so the type checker keeps them in step.
import type { Events } from "@wailsio/runtime";
import type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Failure,
  HostCheck as GoHostCheck,
  HostFix,
  MachineDetail as GoMachineDetail,
  MachineRow,
  MachineStateEvent,
  Mount,
  MountSync,
  MountSyncEvent,
  PortChangedEvent,
  PortForward,
  ReloadEvent,
  Resources,
  StartProgress,
  StartProgressEvent,
  Settings as GoSettings,
  Snapshot,
  ToolChoice,
  VersionMismatch,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";

// MachineState, StartStage, Operation and HostCheckStatus are values (enums);
// their module imports nothing, so the fake does not load the Wails runtime.
export {
  EgressMode,
  HostCheckStatus,
  ImageKind,
  Operation,
  MachineState,
  StartStage,
  SyncPhase,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";
export type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Failure,
  HostFix,
  MachineRow,
  MachineStateEvent,
  Mount,
  MountSync,
  MountSyncEvent,
  PortChangedEvent,
  PortForward,
  ReloadEvent,
  Resources,
  StartProgress,
  Snapshot,
  StartProgressEvent,
  ToolChoice,
  VersionMismatch,
};

/**
 * The UI events by name, with their data: what internal/ui registers with
 * Wails, as the generated bindings declare it.
 */
export type UIEvents = Events.CustomEvents;
export type UIEventName = keyof UIEvents;

/** Cago's own settings; the Go side never sends null mirrors. */
export type Settings = Omit<GoSettings, "imageMirrors"> & { imageMirrors: string[] };

/** One Host Check, as `cago doctor` shows it; the Go side never sends null fixes. */
export type HostCheck = Omit<GoHostCheck, "fixes"> & { fixes: HostFix[] };

/** A Machine's details; the Go side never sends null lists. */
export type MachineDetail = Omit<GoMachineDetail, "hostAccess" | "tools" | "ports" | "mounts"> & {
  hostAccess: number[];
  tools: ToolChoice[];
  ports: PortForward[];
  mounts: Mount[];
};

export interface Api {
  app: {
    /** The UI's language and version. */
    info(): Promise<AppInfo>;
    /** Waits until connecting to cagod has ended, starting it if needed. */
    cagod(): Promise<CagodStatus>;
  };
  machines: {
    list(): Promise<MachineRow[]>;
    /** A Machine's configuration and, while it runs, its ports and syncs. */
    detail(name: string): Promise<MachineDetail>;
    /** Starts a Machine; resolves once it runs. Events tell how it goes. */
    start(name: string): Promise<void>;
    /** Stops a Machine; resolves once it has stopped. */
    stop(name: string): Promise<void>;
  };
  snapshots: {
    /** A Machine's Snapshots, in cagod's order. */
    list(machine: string): Promise<Snapshot[]>;
    /**
     * Takes a Snapshot of a stopped Machine (code machine-state otherwise);
     * a taken or invalid name fails with field "name".
     */
    create(machine: string, name: string): Promise<void>;
    /** Rolls a stopped Machine's disk back to a Snapshot. */
    restore(machine: string, name: string): Promise<void>;
    /** Deletes a Snapshot of a stopped Machine. */
    delete(machine: string, name: string): Promise<void>;
  };
  hostChecks: {
    /** Runs the Host Checks, in cagod's order, with their texts translated. */
    check(): Promise<HostCheck[]>;
  };
  system: {
    /** Puts text on the clipboard. */
    copyText(text: string): Promise<void>;
    /** Opens url in the system's browser. */
    openURL(url: string): Promise<void>;
  };
  events: {
    /** Calls handler with each event of that name; returns what stops it. */
    on<K extends UIEventName>(name: K, handler: (data: UIEvents[K]) => void): () => void;
  };
  settings: {
    get(): Promise<Settings>;
    /** Replaces the image mirrors; an invalid one fails with field imageMirrors[i]. */
    setImageMirrors(mirrors: string[]): Promise<void>;
    /** Asks for a folder with the system's dialog; "" when canceled. */
    chooseStorageDir(): Promise<string>;
    /** Moves the storage to dir, while no machine runs (code machines-running). */
    moveStorage(dir: string): Promise<Settings>;
  };
}

/** How a call fails: a reason code, a localized message, the form field it is about. */
export class ApiError extends Error {
  readonly code: string;
  readonly field: string | undefined;

  constructor(code: string, message: string, field?: string) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.field = field;
  }
}

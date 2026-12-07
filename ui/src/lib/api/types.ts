// The frontend's view of the UI's Go services. Both implementations, the real
// one on the Wails bindings (wails.ts) and the fake one in memory (fake.ts),
// implement Api, so the type checker keeps them in step.
import type { Events } from "@wailsio/runtime";
import type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Failure,
  MachineRow,
  MachineStateEvent,
  ReloadEvent,
  StartProgress,
  StartProgressEvent,
  VersionMismatch,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";

// MachineState, StartStage and Operation are values (enums); their module imports
// nothing, so the fake does not load the Wails runtime.
export {
  Operation,
  MachineState,
  StartStage,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";
export type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Failure,
  MachineRow,
  MachineStateEvent,
  ReloadEvent,
  StartProgress,
  StartProgressEvent,
  VersionMismatch,
};

/**
 * The UI events by name, with their data: what internal/ui registers with
 * Wails, as the generated bindings declare it.
 */
export type UIEvents = Events.CustomEvents;
export type UIEventName = keyof UIEvents;

export interface Api {
  app: {
    /** The UI's language and version. */
    info(): Promise<AppInfo>;
    /** Waits until connecting to cagod has ended, starting it if needed. */
    cagod(): Promise<CagodStatus>;
  };
  machines: {
    list(): Promise<MachineRow[]>;
    /** Starts a Machine; resolves once it runs. Events tell how it goes. */
    start(name: string): Promise<void>;
    /** Stops a Machine; resolves once it has stopped. */
    stop(name: string): Promise<void>;
  };
  events: {
    /** Calls handler with each event of that name; returns what stops it. */
    on<K extends UIEventName>(name: K, handler: (data: UIEvents[K]) => void): () => void;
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

// The frontend's view of the UI's Go services. Both implementations, the real
// one on the Wails bindings (wails.ts) and the fake one in memory (fake.ts),
// implement Api, so the type checker keeps them in step.
import type {
  AppInfo,
  CagodStatus,
  MachineRow,
  VersionMismatch,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";

// MachineState is a value (an enum); its module imports nothing, so the fake
// does not load the Wails runtime.
export { MachineState } from "../../../bindings/github.com/kakala666/cago/internal/ui/models";
export type { AppInfo, CagodStatus, MachineRow, VersionMismatch };

export interface Api {
  app: {
    /** The UI's language and version. */
    info(): Promise<AppInfo>;
    /** Waits until connecting to cagod has ended, starting it if needed. */
    cagod(): Promise<CagodStatus>;
  };
  machines: {
    list(): Promise<MachineRow[]>;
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

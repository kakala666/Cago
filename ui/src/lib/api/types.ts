// The frontend's view of the UI's Go services. Both implementations, the real
// one on the Wails bindings (wails.ts) and the fake one in memory (fake.ts),
// implement Api, so the type checker keeps them in step.
import type { Events } from "@wailsio/runtime";
import type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Created,
  EnvVar,
  Failure,
  GitSettings,
  HostCheck as GoHostCheck,
  HostFix,
  IdentityConfig as GoIdentityConfig,
  IdentityDetail as GoIdentityDetail,
  IdentityEvent,
  IdentityMount,
  IdentityRow,
  IdentitySettings as GoIdentitySettings,
  Script,
  SecretChange as GoSecretChange,
  SecretStatus as GoSecretStatus,
  SecretState,
  SavedConfig,
  SSHSettings as GoSSHSettings,
  InstalledTool as GoInstalledTool,
  EgressSettings,
  LocaleChoices as GoLocaleChoices,
  LocaleOption,
  LocaleSettings,
  MachineConfig as GoMachineConfig,
  MachineConfigEvent,
  MachineSettings as GoMachineSettings,
  MountSettings,
  PortForwardSettings,
  RequiredTool as GoRequiredTool,
  ResourceSettings,
  ToolOption as GoToolOption,
  ToolPlan as GoToolPlan,
  ToolSettings,
  MachineDetail as GoMachineDetail,
  MachineRow,
  MachineStateEvent,
  Mount,
  MountSync,
  MountSyncEvent,
  PortChangedEvent,
  PortForward,
  ProxyAccount,
  ReloadEvent,
  Resources,
  StartProgress,
  StartProgressEvent,
  Settings as GoSettings,
  StorageMove,
  Snapshot,
  SnapshotEvent,
  NewMachineConfig as GoNewMachineConfig,
  TemplateConfig as GoTemplateConfig,
  TemplateMachine as GoTemplateMachine,
  TemplateRow as GoTemplateRow,
  ToolChoice,
  ToolDetail as GoToolDetail,
  ToolMachine as GoToolMachine,
  ToolRow as GoToolRow,
  LoadProblem,
  NameCheck,
  Language,
  LanguageChoice,
  UIPrefs,
  VersionMismatch,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";

// MachineState, StartStage, Operation and HostCheckStatus are values (enums);
// their module imports nothing, so the fake does not load the Wails runtime.
export {
  Change,
  EgressMode,
  HostCheckStatus,
  ImageKind,
  LanguageChoice,
  Operation,
  MachineState,
  StartStage,
  SyncPhase,
  ToolSource,
} from "../../../bindings/github.com/kakala666/cago/internal/ui/models";
export type {
  AppInfo,
  CagodConnectionEvent,
  CagodStatus,
  Created,
  EnvVar,
  Failure,
  GitSettings,
  HostFix,
  IdentityEvent,
  IdentityMount,
  IdentityRow,
  SavedConfig,
  Script,
  SecretState,
  EgressSettings,
  LocaleOption,
  LocaleSettings,
  MachineConfigEvent,
  MountSettings,
  PortForwardSettings,
  ResourceSettings,
  ToolSettings,
  MachineRow,
  MachineStateEvent,
  Mount,
  MountSync,
  MountSyncEvent,
  PortChangedEvent,
  PortForward,
  ProxyAccount,
  ReloadEvent,
  Resources,
  StartProgress,
  Snapshot,
  SnapshotEvent,
  StartProgressEvent,
  StorageMove,
  LoadProblem,
  NameCheck,
  ToolChoice,
  Language,
  UIPrefs,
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

/** A Tool a Machine gets, and why; the Go side never sends null sources. */
export type InstalledTool = Omit<GoInstalledTool, "sources"> & {
  sources: GoInstalledTool["source"][];
};

/** A Machine's details; the Go side never sends null lists. */
export type MachineDetail = Omit<
  GoMachineDetail,
  "hostAccess" | "tools" | "installedTools" | "ports" | "mounts"
> & {
  hostAccess: number[];
  tools: ToolChoice[];
  installedTools: InstalledTool[];
  ports: PortForward[];
  mounts: Mount[];
};

/** Which SSH keys an Identity's Machines may use; the Go side never sends null keys. */
export type SSHSettings = Omit<GoSSHSettings, "keys"> & { keys: string[] };

/** The parts of an identity.yaml the form edits; never null lists. */
export type IdentitySettings = Omit<GoIdentitySettings, "ssh" | "secrets"> & {
  ssh: SSHSettings;
  secrets: string[];
};

/** An Identity's configuration, to edit. */
export type IdentityConfig = Omit<GoIdentityConfig, "settings"> & { settings: IdentitySettings };

/** An Identity's details and the Machines bound to it; never null lists. */
export type IdentityDetail = Omit<
  GoIdentityDetail,
  "ssh" | "env" | "secrets" | "mounts" | "provisionScripts" | "startupScripts" | "machines"
> & {
  ssh: SSHSettings;
  env: EnvVar[];
  secrets: string[];
  mounts: IdentityMount[];
  provisionScripts: Script[];
  startupScripts: Script[];
  machines: string[];
};

/**
 * What setting or deleting a Secret did to the configuration declaring it:
 * the Secrets it declares now, and its version, to go on editing from.
 */
export type SecretChange = Omit<GoSecretChange, "secrets"> & { secrets: string[] };
/**
 * Which Secrets of a Machine or an Identity have a value, and whether a
 * Machine's proxy password has; known is false from a cagod too old to
 * tell. Values are never read back.
 */
export type SecretStatus = Omit<GoSecretStatus, "secrets"> & { secrets: SecretState[] };
/**
 * A configuration saved: the version it is at now, and, if something the
 * save should have done is left undone, what, and how to do it by hand.
 */
export interface Saved {
  version: string;
  warning?: string;
}
/** The form's part of a configuration; the Go side never sends null lists. */
export type MachineSettings = Omit<GoMachineSettings, "mounts" | "portForwards" | "tools"> & {
  mounts: MountSettings[];
  portForwards: PortForwardSettings[];
  tools: ToolSettings[];
};

/** A Machine's configuration, to edit. */
export type MachineConfig = Omit<GoMachineConfig, "settings"> & { settings: MachineSettings };

/** A new Machine's configuration from a Template, ready to create it from. */
export type NewMachineConfig = Omit<GoNewMachineConfig, "settings"> & { settings: MachineSettings };

/** A Tool the settings form offers; the Go side never sends null lists. */
export type ToolOption = Omit<GoToolOption, "versions" | "requires"> & {
  versions: string[];
  requires: string[];
};

/** A Tool that comes only with others. */
export type RequiredTool = Omit<GoRequiredTool, "requiredBy"> & { requiredBy: string[] };

/** What a choice of Tools comes to; the Go side never sends null lists. */
export type ToolPlan = Omit<GoToolPlan, "options" | "dependencies" | "localeTools"> & {
  options: ToolOption[];
  dependencies: RequiredTool[];
  localeTools: string[];
};

/** The languages and time zones to choose from, and the host's. */
export type LocaleChoices = Omit<GoLocaleChoices, "languages" | "timezones"> & {
  languages: LocaleOption[];
  timezones: string[];
};

/**
 * The configuration of a Machine made from a Template, shaped as a Machine's
 * details; the Go side never sends null lists.
 */
export type TemplateMachine = Omit<
  GoTemplateMachine,
  "hostAccess" | "tools" | "ports" | "mounts"
> & {
  hostAccess: number[];
  tools: ToolChoice[];
  ports: PortForward[];
  mounts: Mount[];
};

/**
 * A Template's whole configuration: its file as written, the fields it sets
 * (machine.yaml paths) and the Machine it makes; the Go side never sends
 * null lists.
 */
export type TemplateConfig = Omit<GoTemplateConfig, "setFields" | "machine"> & {
  setFields: string[];
  machine: TemplateMachine;
};

/** A Template in the list of them; the Go side never sends null tools. */
export type TemplateRow = Omit<GoTemplateRow, "tools"> & { tools: string[] };

/** The Templates, and the user's files that could not be read as one. */
export interface TemplateList {
  templates: TemplateRow[];
  problems: LoadProblem[];
}

/** A Tool in the list of them; the Go side never sends null lists. */
export type ToolRow = Omit<GoToolRow, "versions" | "requires"> & {
  versions: string[];
  requires: string[];
};

/** The Tools, and the user's files that could not be read as one. */
export interface ToolList {
  tools: ToolRow[];
  problems: LoadProblem[];
}

/** A Machine that gets a Tool, and why; the Go side never sends null sources. */
export type ToolMachine = Omit<GoToolMachine, "sources"> & {
  sources: GoToolMachine["source"][];
};

/**
 * A Tool, and the Machines that get it when they next start: the selected,
 * default, required and language-needed ones alike. Unresolved are those
 * whose Tools could not be worked out.
 */
export type ToolDetail = Omit<GoToolDetail, "versions" | "requires" | "machines" | "unresolved"> &
  ToolRow & {
    machines: ToolMachine[];
    unresolved: string[];
  };

export interface Api {
  app: {
    /** The UI's language and version. */
    info(): Promise<AppInfo>;
    /** Waits until connecting to cagod has ended, starting it if needed. */
    cagod(): Promise<CagodStatus>;
    /**
     * Whether the UI runs in a browser (`pnpm dev:fake`) rather than its
     * own window, where the browser keeps some keys for itself.
     */
    inBrowser: boolean;
  };
  machines: {
    list(): Promise<MachineRow[]>;
    /** A Machine's configuration and, while it runs, its ports and syncs. */
    detail(name: string): Promise<MachineDetail>;
    /** Starts a Machine; resolves once it runs. Events tell how it goes. */
    start(name: string): Promise<void>;
    /** Stops a Machine; resolves once it has stopped. */
    stop(name: string): Promise<void>;
    /**
     * A Machine's configuration, to edit: its whole YAML, the form's part of
     * it, and the version it is at, to save with ("" from an older cagod).
     */
    config(name: string): Promise<MachineConfig>;
    /**
     * The form's part of a YAML text; fails, with the field and line, on a
     * text cagod would refuse.
     */
    yamlToSettings(yaml: string): Promise<MachineSettings>;
    /**
     * The YAML text with the form's settings written in and the rest kept;
     * fails with the field of a setting cagod would refuse.
     */
    settingsToYaml(yaml: string, settings: MachineSettings): Promise<string>;
    /**
     * Saves a Machine's configuration, which takes effect at its next start,
     * if it is still at version, the one it was read at ("" not to check);
     * resolves to the version it is at now. Fails with code config-changed
     * if it changed since, and with the field and line an error is about.
     * A proxy password the configuration no longer takes (another proxy
     * host, port or username, or no proxy) is deleted; proxyPasswordLeft
     * says it could not be, and how to remove it by hand.
     */
    saveConfig(name: string, yaml: string, version: string): Promise<SavedConfig>;
    /**
     * Which of a Machine's Secrets, and whether its proxy password, have a
     * value. After setting one, go by what setting it returned: this is
     * read without the configuration's lock.
     */
    secretStatus(name: string): Promise<SecretStatus>;
    /**
     * Stores the password of a Machine's proxy as a secret, never in its
     * configuration: save the proxy, with its username, first (code
     * no-proxy-user otherwise).
     */
    setProxyPassword(name: string, password: string): Promise<void>;
    /**
     * What the form's choice of Tools comes to, worked out as cagod does:
     * the Tools to choose from, those that come only with others or for the
     * language, and why it cannot be worked out, if it cannot.
     */
    toolPlan(settings: MachineSettings): Promise<ToolPlan>;
    /**
     * What after, the Egress the form has come to, means for the proxy
     * password of before, the Egress saved, worked out as cagod does when
     * it saves: whether the address names a user, another account than
     * the one saved, and whether saving deletes the password stored.
     */
    proxyAccount(before: EgressSettings, after: EgressSettings): Promise<ProxyAccount>;
    /** The languages and time zones to offer, and the host's. */
    localeChoices(): Promise<LocaleChoices>;
    /** Asks for a folder to mount with the system's dialog, opened at start; "" when canceled. */
    chooseMountFolder(start: string): Promise<string>;
    /**
     * Creates a Machine from its whole machine.yaml, which names it, in one
     * step: an invalid one creates nothing and fails with the field and
     * line it is about. Resolves to its name and the version to edit it
     * from. Secrets and the proxy password are set afterwards.
     */
    create(yaml: string): Promise<Created>;
    /**
     * Checks a new Machine's name as it is typed, as cagod would, against
     * taken, the names there are: the name it gets (in lowercase), or why
     * it is not valid and a valid one to use instead.
     */
    checkName(name: string, taken: string[]): Promise<NameCheck>;
    /**
     * Deletes a Machine, stopping it first if it runs: its disk, Snapshots,
     * Secrets and proxy password; mounted host folders stay. Fails with code
     * secrets-left when the Machine is gone but its Secrets could not be
     * removed.
     */
    delete(name: string): Promise<void>;
  };
  identities: {
    list(): Promise<IdentityRow[]>;
    /**
     * Creates an Identity from its whole identity.yaml, in one step, as
     * machines.create does. Secrets are set afterwards.
     */
    create(yaml: string): Promise<Created>;
    /** An Identity's configuration, and the Machines bound to it. */
    detail(name: string): Promise<IdentityDetail>;
    /** An Identity's configuration, to edit, as machines.config. */
    config(name: string): Promise<IdentityConfig>;
    /** The form's part of an identity.yaml text, as machines.yamlToSettings. */
    yamlToSettings(yaml: string): Promise<IdentitySettings>;
    /** The text with the form's settings written in, as machines.settingsToYaml. */
    settingsToYaml(yaml: string, settings: IdentitySettings): Promise<string>;
    /**
     * Saves an Identity's configuration at the version it was read at, as
     * machines.saveConfig; renaming it fails with code identity-renamed.
     */
    save(name: string, yaml: string, version: string): Promise<string>;
    /** Deletes an Identity; one bound to Machines fails with code identity-in-use. */
    delete(name: string): Promise<void>;
    /** Adds an Identity's Secret, or replaces its value. Values are never read back. */
    setSecret(identity: string, name: string, value: string): Promise<SecretChange>;
    /** Removes an Identity's Secret. */
    deleteSecret(identity: string, name: string): Promise<SecretChange>;
    /** Which of an Identity's Secrets have a value, as machines.secretStatus. */
    secretStatus(identity: string): Promise<SecretStatus>;
    /**
     * Asks for an SSH private key with the system's dialog, opened where
     * current is; "" when canceled.
     */
    chooseSshKey(current: string): Promise<string>;
  };
  templates: {
    /** The built-in and the user's Templates, in cagod's order. */
    list(): Promise<TemplateList>;
    /** A Template's whole configuration: a user's, or else the built-in one. */
    config(name: string): Promise<TemplateConfig>;
    /**
     * The whole configuration of a new Machine named machine made from the
     * Template ("" for a blank one), to fill the new-machine form with; an
     * invalid name fails with field "name". droppedIdentity names the
     * Identity the Template suggests that there is none of.
     */
    newMachine(template: string, machine: string): Promise<NewMachineConfig>;
  };
  tools: {
    /** The Tools Machines can install, in cagod's order. */
    list(): Promise<ToolList>;
    /** A Tool, and the Machines that get it. */
    detail(name: string): Promise<ToolDetail>;
  };
  snapshots: {
    /** A Machine's Snapshots, in cagod's order. */
    list(machine: string): Promise<Snapshot[]>;
    /**
     * Takes a Snapshot of a stopped Machine (code machine-state otherwise),
     * with a note ("" for none); a taken or invalid name fails with field
     * "name", a note on more than one line with field "note". A Snapshot
     * taken without its note fails with code snapshot-note or
     * note-not-saved (an older cagod).
     */
    create(machine: string, name: string, note: string): Promise<void>;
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
  terminals: {
    /**
     * Opens a terminal session: a login shell in a running Machine, on a
     * terminal of size. Its output and how it ends go to handlers; end is
     * called once, last.
     */
    open(machine: string, size: TerminalSize, handlers: TerminalHandlers): TerminalSession;
  };
  settings: {
    get(): Promise<Settings>;
    /**
     * Replaces the image mirrors, if the settings are still at version, the
     * one they were read at (code config-changed if not); resolves to the
     * version they are at now. An invalid one fails with field imageMirrors[i].
     */
    setImageMirrors(mirrors: string[], version: string): Promise<string>;
    /** Asks for a folder with the system's dialog; "" when canceled. */
    chooseStorageDir(): Promise<string>;
    /**
     * What moving the storage to dir would do, without doing it: renamed on
     * the same disk, or copied, of a measured size if it could be measured.
     * Fails, with a message to show, for a folder that cannot take it (codes
     * storage-same, storage-inside, storage-occupied, storage-read-only,
     * storage-no-space). Aborting signal cancels the measuring.
     */
    planStorageMove(dir: string, signal?: AbortSignal): Promise<StorageMove>;
    /** Moves the storage to dir, while no machine runs (code machines-running). */
    moveStorage(dir: string): Promise<Settings>;
  };
  /** The UI's own preferences, which it keeps in ui.yaml; cagod never sees them. */
  prefs: {
    get(): Promise<UIPrefs>;
    /**
     * Chooses the UI's language, which the Go side switches to at once, and
     * then tells the UI to read everything again ("ui:reload"); fails with
     * code language-from-env while CAGO_LANG decides it.
     */
    setLanguage(choice: LanguageChoice): Promise<Language>;
    /** Saves the terminals' panel's height, in pixels, for the next run. */
    setTerminalHeight(height: number): Promise<void>;
  };
}

/** A terminal's size in characters. */
export interface TerminalSize {
  columns: number;
  rows: number;
}

/**
 * How a terminal session ended: its shell exited with exitCode (as when the
 * Machine stops), or it could not run or broke, for error (localized), or
 * the connection to it was lost.
 */
export interface TerminalEnd {
  exitCode?: number;
  error?: string;
  lost?: boolean;
}

export interface TerminalHandlers {
  /** What the shell writes, as it comes. */
  output(data: Uint8Array | string): void;
  end(end: TerminalEnd): void;
}

/** A terminal session that is open. */
export interface TerminalSession {
  /** Sends the keys typed. */
  input(data: string): void;
  /** Tells the shell its terminal's new size. */
  resize(size: TerminalSize): void;
  /** Ends the session, and its shell; end is not called. */
  close(): void;
}

/**
 * How a call fails: a reason code, a localized message, the field it is
 * about (as the Go side writes it, "mounts[1].host"; lib/fieldPath turns it
 * into a form's) and, for a YAML text, the line, from 1.
 */
export class ApiError extends Error {
  readonly code: string;
  readonly field: string | undefined;
  readonly line: number | undefined;

  constructor(code: string, message: string, field?: string, line?: number) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.field = field;
    this.line = line;
  }
}

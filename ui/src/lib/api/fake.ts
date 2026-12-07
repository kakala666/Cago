// The fake Api: cagod's state in memory. Tests run on it, and so does
// `pnpm dev:fake`, in a browser without cagod or Wails.
import {
  ApiError,
  Change,
  EgressMode,
  HostCheckStatus,
  ImageKind,
  LanguageChoice,
  MachineState,
  Operation,
  StartStage,
  SyncPhase,
  ToolSource,
  type Api,
  type CagodStatus,
  type Failure,
  type HostCheck,
  type IdentityDetail,
  type Language,
  type MachineDetail,
  type MachineRow,
  type MountSync,
  type PortForward,
  type StartProgress,
  type TerminalEnd,
  type TerminalHandlers,
  type TerminalSession,
  type TerminalSize,
  type UIEventName,
  type Settings,
  type Snapshot,
  type UIEvents,
  type LoadProblem,
  type TemplateConfig,
  type TemplateMachine,
  type MachineSettings,
  type EgressSettings,
  type SavedConfig,
} from "./types";
import { catalogApi, defaultTemplateMachine, sampleTemplates } from "./fakeCatalog";
import { checkName } from "./fakeNames";
import { configOf, lineOf, settingsToYaml, toCreate, toSave, yamlToSettings } from "./fakeConfig";
import {
  identityConfigOf,
  identitySettingsToYaml,
  identityYamlToSettings,
  parseIdentity,
} from "./fakeIdentity";
import { planTools, sampleTools, type FakeTool } from "./fakeTools";

export interface FakeOptions {
  machines?: MachineRow[];
  /**
   * The system's language, which the UI is in unless langChoice is another;
   * English by default.
   */
  lang?: "zh" | "en";
  /** The language chosen in ui.yaml; the system's by default. */
  langChoice?: LanguageChoice;
  /** Whether CAGO_LANG decides the language, which is then lang. */
  langFromEnv?: boolean;
  /** The terminals' panel's height kept in ui.yaml; 0, by default, if never changed. */
  terminalHeight?: number;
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
  /** Cago's settings; the fake keeps their version. */
  settings?: Omit<Settings, "version">;
  /** What the folder dialog answers; "" is a cancel. */
  chosenFolder?: string;
  /** How long moving the storage takes, in milliseconds. */
  moveStorageMs?: number;
  /**
   * How many bytes moving the storage to another disk copies; null when
   * it could not be measured. 23.4 GiB by default.
   */
  storageSize?: number | null;
  /** How long measuring the storage takes, in milliseconds. */
  planStorageMs?: number;
  /** cagod is too old to plan a storage move: the plan says only from where to where. */
  noStoragePlan?: boolean;
  /** The Host Checks' results; by default, every check passes. */
  hostChecks?: HostCheck[];
  /** The Machines' Snapshots; none by default. */
  snapshots?: Record<string, Snapshot[]>;
  /** Snapshots are taken without their notes, as by a cagod older than notes. */
  dropNotes?: boolean;
  /**
   * The Identities, by name or with details; by default, personal and work.
   * Their Machines are those of machines bound to them.
   */
  identities?: (string | FakeIdentity)[];
  /** Whether the UI runs in a browser, as with `pnpm dev:fake`; not by default. */
  inBrowser?: boolean;
  /** What the file dialog answers; "" is a cancel. */
  chosenFile?: string;
  /**
   * The Machines' machine.yaml texts; a Machine without gets one from its
   * details.
   */
  configs?: Record<string, string>;
  /**
   * The Tools, in cagod's order, to choose from and for the tool page, with
   * the Machines that get them; sampleTools() by default.
   */
  tools?: FakeTool[];
  /** The host's language and time zone as cagod detected them; "" when it could not. */
  hostLocale?: { language: string; timezone: string };
  /** How many proxy passwords to refuse, as when the credential store cannot be reached. */
  failProxyPasswords?: number;
  /** The Templates, in cagod's order; sample ones by default. */
  templates?: TemplateConfig[];
  /** The user's Template files that could not be read. */
  templateProblems?: LoadProblem[];
  /** The user's Tool files that could not be read. */
  toolProblems?: LoadProblem[];
  /** Machines whose Secrets deleting them leaves, as when the credential store is locked. */
  secretsLeft?: string[];
  /** The Secrets each Machine declares, by name, and whether they have a value; none by default. */
  machineSecrets?: Record<string, Record<string, boolean>>;
  /** The Identities' Secret values stored at first, by "identity/<identity>/<name>". */
  secretValues?: Record<string, string>;
  /** The proxy passwords stored at first, by Machine. */
  proxyPasswords?: Record<string, string>;
  /** cagod is too old to say which Secrets are set. */
  noSecretStatus?: boolean;
  /**
   * Machines whose old proxy password a save that no longer takes it
   * cannot delete, as when the credential store is locked.
   */
  proxyPasswordsLeft?: string[];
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
  /** The terminal sessions opened so far, in order. */
  readonly terminals: readonly FakeTerminal[];
  /** The shell of the i-th session writes data. */
  output(i: number, data: string): void;
  /** The i-th session ends. */
  endTerminal(i: number, end: TerminalEnd): void;
  /** The host changes: the Host Checks come out so from now on. */
  setHostChecks(checks: HostCheck[]): void;
  /** The configurations saved so far, as [machine, yaml]. */
  readonly saved: [string, string][];
  /**
   * Another client, as the CLI, saves a Machine's configuration; cagod
   * reports it, unless silent (as when the event is lost).
   */
  editConfig(name: string, yaml: string, opts?: { silent?: boolean }): void;
  /** Changes a Machine's details without a word. */
  setDetail(name: string, detail: MachineDetail): void;
  /** An Identity is created, modified or deleted, as cagod reports it. */
  identity(name: string, change: Change): void;
  /**
   * Another client saves an Identity's configuration; cagod reports it.
   */
  editIdentity(name: string, yaml: string): void;
  /** An Identity's configuration as the fake has it. */
  identityYaml(name: string): string | undefined;
  /** A Machine's machine.yaml, if it was created or saved through the Api. */
  machineYaml(name: string): string | undefined;
  /** The Secret values stored, by "identity/<identity>/<name>". */
  secrets(): Record<string, string>;
  /** A Snapshot of a Machine is created, restored or deleted, as cagod reports it. */
  snapshot(machine: string, name: string, change: Change): void;
  /** Another client saves Cago's image mirrors; no event tells of it. */
  editSettings(mirrors: string[]): void;
  /** Cago's settings as the fake has them. */
  settings(): Settings;
  /** How many measurings of a storage move were canceled. */
  storagePlansCanceled(): number;
  /** How many times the Machine list was read. */
  machineReads(): number;
  /** The proxy passwords stored, by Machine. */
  readonly proxyPasswords: Readonly<Record<string, string>>;
  /** The folders the folder dialog was opened at, in order. */
  readonly folderStarts: readonly string[];
  /** The UI's preferences as ui.yaml has them. */
  uiPrefs(): { language: LanguageChoice; terminalHeight: number };
}

/** A terminal session on the fake, with what the UI sent it. */
export interface FakeTerminal {
  readonly machine: string;
  /** Every key sent, in order. */
  readonly input: string;
  /** The size it opened with, then each resize. */
  readonly sizes: readonly TerminalSize[];
  /** Whether the UI closed it. */
  readonly closed: boolean;
  /** How it ended, if it did. */
  readonly ended: TerminalEnd | undefined;
}

/** An Identity of the fake: its name, and any of its details. */
export type FakeIdentity = Partial<IdentityDetail> & { name: string };

interface FakeIdentityState {
  yaml: string;
  /** What the fake does not read from the YAML: env, mounts, scripts. */
  extras: IdentityDetail;
  saves: number;
}

/** The whole details of an Identity, the rest empty. */
function identityDetail(init: FakeIdentity): IdentityDetail {
  return {
    git: { userName: "", email: "" },
    ssh: { keys: [], hostAgent: false },
    env: [],
    secrets: [],
    mounts: [],
    provisionScripts: [],
    startupScripts: [],
    machines: [],
    ...init,
  };
}

function copyIdentity(d: IdentityDetail): IdentityDetail {
  return {
    ...d,
    git: { ...d.git },
    ssh: { ...d.ssh, keys: [...d.ssh.keys] },
    env: d.env.map((e) => ({ ...e })),
    secrets: [...d.secrets],
    mounts: d.mounts.map((m) => ({ ...m })),
    provisionScripts: d.provisionScripts.map((s) => ({ ...s })),
    startupScripts: d.startupScripts.map((s) => ({ ...s })),
    machines: [...d.machines],
  };
}

/** The end of a shell whose Machine stopped under it, as ssh reports it. */
const machineGone: TerminalEnd = { exitCode: 255 };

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
  // The UI's preferences, as ui.yaml keeps them.
  const systemLang = opts.lang ?? "en";
  let langChoice = opts.langChoice ?? LanguageChoice.LanguageSystem;
  let terminalHeight = opts.terminalHeight ?? 0;
  const language = (): Language => ({
    lang:
      opts.langFromEnv === true || langChoice === LanguageChoice.LanguageSystem
        ? systemLang
        : langChoice,
    choice: langChoice,
    fromEnv: opts.langFromEnv ?? false,
  });
  let settings: Omit<Settings, "version"> = { ...(opts.settings ?? defaultSettings) };
  // cagod's versions: a count of the saves, of the settings and of each Machine.
  let settingsSaves = 0;
  const configSaves = new Map<string, number>();
  const configVersion = (name: string) => `v${String(configSaves.get(name) ?? 0)}`;
  const copy = (): Settings => ({
    ...settings,
    imageMirrors: [...settings.imageMirrors],
    version: `s${String(settingsSaves)}`,
  });
  let storagePlansCanceled = 0;
  let machineReads = 0;
  /** Refuses, as cagod does, a save at another version than the current one. */
  function checkVersion(current: string, version: string, message: string) {
    if (version !== "" && version !== current) throw new ApiError("config-changed", message);
  }
  let hostChecks = opts.hostChecks ?? passingHostChecks();
  const snapshots = new Map(
    Object.entries(opts.snapshots ?? {}).map(([k, list]) => [k, list.map((x) => ({ ...x }))]),
  );

  /**
   * Runs a Snapshot operation as cagod does: on a stopped Machine, with a
   * valid name; and reports the change.
   */
  function snapshotOp(
    machine: string,
    name: string,
    change: Change,
    op: (list: Snapshot[], name: string) => void,
  ) {
    const m = machines.find((x) => x.name === machine);
    if (m === undefined) {
      return Promise.reject(new ApiError("not-found", `Machine ${machine} does not exist.`));
    }
    if (m.state === MachineState.MachineNotCreated && change !== Change.ChangeCreated) {
      return Promise.reject(new ApiError("not-found", `Snapshot ${name} does not exist.`));
    }
    if (m.state !== MachineState.MachineStopped) {
      return Promise.reject(
        new ApiError(
          "machine-state",
          m.state === MachineState.MachineNotCreated
            ? `Machine ${machine} has never been started, so it has no disk to snapshot yet; start it once first.`
            : `Machine ${machine} is ${m.state}; stop it first.`,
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
    emit("machine:snapshot", { machine, snapshot: name.toLowerCase(), change });
    return Promise.resolve();
  }

  function snapshotIndex(list: Snapshot[], name: string): number {
    const i = list.findIndex((x) => x.name === name);
    if (i < 0) throw new ApiError("not-found", `Snapshot ${name} does not exist.`);
    return i;
  }

  // Each Identity: its configuration as written, the details the fake does
  // not read from it (env, mounts, scripts), and its count of saves.
  const identities = new Map<string, FakeIdentityState>();
  for (const init of opts.identities ?? ["personal", "work"]) {
    const d = identityDetail(typeof init === "string" ? { name: init } : init);
    identities.set(d.name, { yaml: identityConfigOf(d), extras: d, saves: 0 });
  }
  const identityNames = () => [...identities.keys()];
  const identityVersion = (name: string) => `iv${String(identities.get(name)?.saves ?? 0)}-${name}`;
  const secretValues = new Map<string, string>(Object.entries(opts.secretValues ?? {}));
  function identityOf(name: string): FakeIdentityState {
    const id = identities.get(name);
    if (id === undefined) throw new ApiError("not-found", `Identity ${name} does not exist.`);
    return id;
  }
  /** Stores an Identity's configuration and reports it; returns its new version. */
  function storeIdentity(name: string, yaml: string): string {
    const id = identityOf(name);
    id.yaml = yaml;
    id.saves++;
    const version = identityVersion(name);
    emit("identity:changed", { identity: name, change: Change.ChangeModified, version });
    return version;
  }
  /** Changes an Identity's Secrets, as cagod declares them in its configuration. */
  function changeSecrets(identity: string, change: (names: string[]) => string[]) {
    const id = identityOf(identity);
    const settings = identityYamlToSettings(id.yaml);
    const secrets = change(settings.secrets);
    const version = storeIdentity(
      identity,
      identitySettingsToYaml(id.yaml, { ...settings, secrets }),
    );
    return { secrets, version };
  }
  const configs = new Map(Object.entries(opts.configs ?? {}));
  const saved: [string, string][] = [];
  const proxyPasswords: Record<string, string> = { ...opts.proxyPasswords };
  /**
   * The status of a Machine's or an Identity's Secrets, as cagod reports it;
   * unknown from a cagod too old.
   */
  function secretStatus(secrets: { name: string; set: boolean }[], proxyPassword = false) {
    if (opts.noSecretStatus === true) return { known: false, secrets: [], proxyPassword: false };
    return { known: true, secrets, proxyPassword };
  }
  const folderStarts: string[] = [];
  let proxyPasswordFailures = opts.failProxyPasswords ?? 0;
  const tools = opts.tools ?? sampleTools();
  const hostLocale = opts.hostLocale ?? { language: "zh_CN.UTF-8", timezone: "Asia/Shanghai" };
  function configText(name: string): string | undefined {
    const text = configs.get(name);
    if (text !== undefined) return text;
    const d = detailOf(name);
    return d && configOf(d);
  }
  /**
   * Saves a Machine's configuration, from the UI or elsewhere, into its
   * details and row as cagod would read them back; returns its new version.
   */
  function storeConfig(name: string, yaml: string, silent = false): string {
    const before = configText(name);
    const d = detailOf(name);
    if (before === undefined || d === undefined) {
      throw new ApiError("not-found", `Machine ${name} does not exist.`);
    }
    const s = toSave(name, yaml, yamlToSettings(before), identityNames());
    configs.set(name, yaml);
    const display = s.displayName === "" ? undefined : s.displayName;
    const identity = s.identity === "" ? undefined : s.identity;
    details.set(name, {
      ...d,
      display,
      identity,
      resources: { ...s.resources },
      egress: { mode: s.egress.mode, proxy: s.egress.proxy === "" ? undefined : s.egress.proxy },
      defaultTools: s.defaultTools,
      tools: s.tools.map((t) => ({
        name: t.name,
        version: t.version === "" ? undefined : t.version,
      })),
      mounts: [
        ...d.mounts.filter((m) => m.fromIdentity),
        ...s.mounts.map((m) => ({ ...m, fromIdentity: false })),
      ],
      ports: [
        ...d.ports.filter((p) => !p.rule),
        ...s.portForwards.map((p) => ({
          protocol: "tcp",
          guestPort: p.guest,
          rule: true,
          lan: p.lan,
        })),
      ],
    });
    machines = machines.map((m) => (m.name === name ? { ...m, display, identity } : m));
    configSaves.set(name, (configSaves.get(name) ?? 0) + 1);
    const version = configVersion(name);
    if (!silent) emit("machine:config", { machine: name, version });
    return version;
  }

  /** Runs f as a call that may fail as cagod does. */
  function attempt<T>(f: () => T): Promise<T> {
    try {
      return Promise.resolve(f());
    } catch (e) {
      return Promise.reject(e instanceof Error ? e : new Error(String(e)));
    }
  }

  const terminals: FakeShell[] = [];

  function emit<K extends UIEventName>(name: K, data: UIEvents[K]) {
    for (const h of listeners.get(name) ?? []) (h as (d: UIEvents[K]) => void)(data);
  }

  function endTerminal(t: FakeShell, end: TerminalEnd) {
    if (t.ended || t.closed) return;
    t.ended = end;
    t.handlers.end(end);
  }

  const control: FakeControl = {
    calls,
    copied,
    opened,
    terminals,
    state(name, state, failure) {
      machines =
        state === MachineState.MachineDeleted
          ? machines.filter((m) => m.name !== name)
          : machines.map((m) =>
              m.name === name
                ? {
                    ...m,
                    state,
                    // As cagod says: since it started, while it runs.
                    started:
                      state === MachineState.MachineRunning ? (m.started ?? Date.now()) : null,
                  }
                : m,
            );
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
      if (state !== MachineState.MachineRunning) {
        for (const t of terminals) if (t.machine === name) endTerminal(t, machineGone);
      }
    },
    output(i, data) {
      const t = terminals[i];
      if (t && !t.ended && !t.closed) t.handlers.output(data);
    },
    endTerminal(i, end) {
      const t = terminals[i];
      if (t) endTerminal(t, end);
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
    saved,
    proxyPasswords,
    folderStarts,
    setHostChecks(checks) {
      hostChecks = checks;
    },
    editConfig(name, yaml, editOpts) {
      storeConfig(name, yaml, editOpts?.silent);
    },
    setDetail(name, detail) {
      details.set(name, copyDetail(detail));
    },
    identity(name, change) {
      emit("identity:changed", {
        identity: name,
        change,
        version: change === Change.ChangeDeleted ? "" : `i-${name}-${String(Date.now())}`,
      });
    },
    editIdentity(name, yaml) {
      storeIdentity(name, yaml);
    },
    identityYaml: (name) => identities.get(name)?.yaml,
    machineYaml: (name) => configs.get(name),
    secrets: () => Object.fromEntries(secretValues),
    snapshot(machine, name, change) {
      const list = snapshots.get(machine) ?? [];
      snapshots.set(machine, list);
      if (change === Change.ChangeCreated) list.push({ name, created: Date.now() });
      if (change === Change.ChangeDeleted) {
        const i = list.findIndex((x) => x.name === name);
        if (i >= 0) list.splice(i, 1);
      }
      emit("machine:snapshot", { machine, snapshot: name, change });
    },
    editSettings(mirrors) {
      settings = { ...settings, imageMirrors: [...mirrors] };
      settingsSaves++;
    },
    settings: copy,
    storagePlansCanceled: () => storagePlansCanceled,
    machineReads: () => machineReads,
    uiPrefs: () => ({ language: langChoice, terminalHeight }),
  };

  function operation(op: "start" | "stop", name: string): Promise<void> {
    calls.push([op, name]);
    if (!machines.some((m) => m.name === name)) {
      return Promise.reject(new ApiError("not-found", `Machine ${name} does not exist.`));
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

  const templates = structuredClone(opts.templates ?? sampleTemplates());
  const catalog = catalogApi({
    templates,
    tools,
    templateProblems: opts.templateProblems ?? [],
    toolProblems: opts.toolProblems ?? [],
  });
  const fakeLang = () => (language().lang === "zh" ? "zh" : "en");

  const api: Api = {
    ...catalog,
    templates: {
      ...catalog.templates,
      newMachine: (template, machine) =>
        attempt(() => {
          const check = checkName(machine, [], fakeLang());
          if (check.problem !== undefined && check.problem !== "") {
            throw new ApiError(
              `machine-name/${check.problem}`,
              `Invalid configuration: ${check.message ?? ""}`,
              "name",
            );
          }
          let m = defaultTemplateMachine();
          if (template !== "") {
            const t = templates.find((x) => x.name === template);
            if (t === undefined)
              throw new ApiError("not-found", `Template ${template} does not exist.`);
            m = t.machine;
          }
          const identity = m.identity ?? "";
          const dropped = identity !== "" && !identityNames().includes(identity);
          const settings = newMachineSettings(m, dropped ? "" : identity);
          const yaml = settingsToYaml(
            `apiVersion: cago/v1\nkind: Machine\nname: ${check.name}\n`,
            settings,
          );
          return { yaml, settings, ...(dropped ? { droppedIdentity: identity } : {}) };
        }),
    },
    app: {
      info: () => Promise.resolve({ lang: language().lang, version: opts.version ?? "0.0.0-fake" }),
      cagod: () => Promise.resolve(opts.cagod ?? { ready: true }),
      inBrowser: opts.inBrowser ?? false,
    },
    machines: {
      list: () => {
        machineReads++;
        return Promise.resolve(machines.map((m) => ({ ...m })));
      },
      detail: (name) => {
        const d = detailOf(name);
        if (d === undefined) {
          return Promise.reject(new ApiError("not-found", `Machine ${name} does not exist.`));
        }
        return Promise.resolve(copyDetail(d));
      },
      start: (name) => operation("start", name),
      stop: (name) => operation("stop", name),
      config: (name) =>
        attempt(() => {
          const yaml = configText(name);
          if (yaml === undefined)
            throw new ApiError("not-found", `Machine ${name} does not exist.`);
          return { yaml, settings: yamlToSettings(yaml), version: configVersion(name) };
        }),
      yamlToSettings: (yaml) => attempt(() => yamlToSettings(yaml)),
      settingsToYaml: (yaml, settings) => attempt(() => settingsToYaml(yaml, settings)),
      saveConfig: (name, yaml, version) =>
        attempt(() => {
          checkVersion(
            configVersion(name),
            version,
            `${name} was changed elsewhere after you opened it. Reload it and make your changes again.`,
          );
          const before = configText(name);
          const next = storeConfig(name, yaml);
          saved.push([name, yaml]);
          const result: SavedConfig = { version: next };
          if (
            before !== undefined &&
            name in proxyPasswords &&
            proxyPasswordStale(yamlToSettings(before).egress, yamlToSettings(yaml).egress)
          ) {
            if (opts.proxyPasswordsLeft?.includes(name) === true) {
              result.proxyPasswordLeft =
                `The settings of machine ${name} were saved, but the old proxy password, which the new settings no longer use, ` +
                `could not be removed: the keyring is locked. Remove it by hand in the system's credential store: ` +
                `the entry whose name contains proxy/${name}/.`;
            } else {
              Reflect.deleteProperty(proxyPasswords, name);
            }
          }
          return result;
        }),
      secretStatus: (name) =>
        attempt(() => {
          if (configText(name) === undefined) {
            throw new ApiError("not-found", `Machine ${name} does not exist.`);
          }
          const declared = Object.entries(opts.machineSecrets?.[name] ?? {});
          return secretStatus(
            declared.map(([n, set]) => ({ name: n, set })),
            name in proxyPasswords,
          );
        }),
      setProxyPassword: (name, password) =>
        attempt(() => {
          const text = configText(name);
          if (text === undefined)
            throw new ApiError("not-found", `Machine ${name} does not exist.`);
          const { egress } = yamlToSettings(text);
          if (egress.mode !== EgressMode.EgressProxy || !/\/\/[^/@]+@/.test(egress.proxy)) {
            throw new ApiError("no-proxy-user", `Machine ${name} has no proxy with a username.`);
          }
          if (proxyPasswordFailures > 0) {
            proxyPasswordFailures--;
            throw new ApiError(
              "secret-store",
              "The host credential store cannot be reached: see cago doctor.",
            );
          }
          proxyPasswords[name] = password;
        }),
      toolPlan: (s) => attempt(() => planTools(s, tools, hostLocale.language, opts.lang ?? "en")),
      localeChoices: () =>
        Promise.resolve({
          hostLanguage: hostLocale.language,
          hostTimezone: hostLocale.timezone,
          languages: [
            { value: "en_US.UTF-8", label: "English (United States)" },
            { value: "zh_CN.UTF-8", label: "中文（简体）" },
            { value: "ja_JP.UTF-8", label: "日本語" },
            { value: "ko_KR.UTF-8", label: "한국어" },
            { value: "de_DE.UTF-8", label: "Deutsch" },
          ],
          timezones: ["UTC", "Asia/Shanghai", "Asia/Tokyo", "Europe/Berlin", "America/New_York"],
        }),
      chooseMountFolder: (start) => {
        folderStarts.push(start);
        return Promise.resolve(opts.chosenFolder ?? "D:/code/app");
      },
      create: (yaml) =>
        attempt(() => {
          const { name, settings: s } = toCreate(
            yaml,
            machines.map((m) => m.name),
            identityNames(),
          );
          const row: MachineRow = {
            name,
            display: s.displayName === "" ? undefined : s.displayName,
            identity: s.identity === "" ? undefined : s.identity,
            state: MachineState.MachineNotCreated,
            ports: 0,
          };
          machines = [...machines, row];
          details.set(name, { ...plainDetail(row), resources: { ...s.resources } });
          configs.set(name, yaml);
          emit("machine:state", { machine: name, state: row.state, failure: null });
          return { name, version: configVersion(name) };
        }),
      checkName: (name, taken) => Promise.resolve(checkName(name, taken, fakeLang())),
      delete: (name) =>
        attempt(() => {
          if (!machines.some((m) => m.name === name)) {
            throw new ApiError("not-found", `Machine ${name} does not exist.`);
          }
          machines = machines.filter((m) => m.name !== name);
          details.delete(name);
          configs.delete(name);
          snapshots.delete(name);
          emit("machine:state", {
            machine: name,
            state: MachineState.MachineDeleted,
            failure: null,
          });
          if (opts.secretsLeft?.includes(name) === true) {
            throw new ApiError(
              "secrets-left",
              `Machine ${name} was deleted, but its secrets could not be removed: the keyring is locked. ` +
                `Remove them by hand in the system's credential store: the entries whose names contain machine/${name}/ or proxy/${name}/.`,
            );
          }
          Reflect.deleteProperty(proxyPasswords, name);
        }),
    },
    identities: {
      list: () =>
        Promise.resolve(
          [...identities.entries()].map(([name, id]) => ({
            name,
            description: identityYamlToSettings(id.yaml).description,
          })),
        ),
      create: (yaml) =>
        attempt(() => {
          const { name } = parseIdentity(yaml);
          if (identityNames().includes(name)) {
            throw new ApiError("already-exists", `${name} already exists.`);
          }
          identities.set(name, { yaml, extras: identityDetail({ name }), saves: 0 });
          const version = identityVersion(name);
          emit("identity:changed", { identity: name, change: Change.ChangeCreated, version });
          return { name, version };
        }),
      detail: (name) =>
        attempt(() => {
          const id = identityOf(name);
          const s = identityYamlToSettings(id.yaml);
          return {
            ...copyIdentity(id.extras),
            description: s.description === "" ? undefined : s.description,
            git: s.git,
            ssh: s.ssh,
            secrets: s.secrets,
            machines: machines
              .filter((m) => m.identity === name)
              .map((m) => m.name)
              .sort(),
          };
        }),
      config: (name) =>
        attempt(() => {
          const id = identityOf(name);
          return {
            yaml: id.yaml,
            settings: identityYamlToSettings(id.yaml),
            version: identityVersion(name),
          };
        }),
      yamlToSettings: (yaml) => attempt(() => identityYamlToSettings(yaml)),
      settingsToYaml: (yaml, s) => attempt(() => identitySettingsToYaml(yaml, s)),
      save: (name, yaml, version) =>
        attempt(() => {
          checkVersion(
            identityVersion(name),
            version,
            `${name} was changed elsewhere after you opened it. Reload it and make your changes again.`,
          );
          if (parseIdentity(yaml).name !== name) {
            throw new ApiError(
              "identity-renamed",
              `This is the configuration of ${name}: its name cannot change here`,
              "name",
              lineOf(yaml, "name"),
            );
          }
          return storeIdentity(name, yaml);
        }),
      delete: (name) =>
        attempt(() => {
          identityOf(name);
          const users = machines
            .filter((m) => m.identity === name)
            .map((m) => m.name)
            .sort();
          if (users.length > 0) {
            throw new ApiError(
              "identity-in-use",
              `Identity ${name} is still used by: ${users.join(",")}`,
            );
          }
          identities.delete(name);
          emit("identity:changed", { identity: name, change: Change.ChangeDeleted, version: "" });
        }),
      setSecret: (identity, name, value) =>
        attempt(() => {
          if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(name)) {
            throw new ApiError("env-name", `Invalid environment variable name "${name}".`);
          }
          const change = changeSecrets(identity, (names) =>
            names.includes(name) ? names : [...names, name],
          );
          secretValues.set(`identity/${identity}/${name}`, value);
          return change;
        }),
      deleteSecret: (identity, name) =>
        attempt(() => {
          const change = changeSecrets(identity, (names) => {
            if (!names.includes(name))
              throw new ApiError("not-found", `Secret ${name} does not exist.`);
            return names.filter((n) => n !== name);
          });
          secretValues.delete(`identity/${identity}/${name}`);
          return change;
        }),
      secretStatus: (identity) =>
        attempt(() => {
          const { secrets } = identityYamlToSettings(identityOf(identity).yaml);
          return secretStatus(
            secrets.map((n) => ({ name: n, set: secretValues.has(`identity/${identity}/${n}`) })),
          );
        }),
      chooseSshKey: () => Promise.resolve(opts.chosenFile ?? "C:/Users/me/.ssh/id_ed25519"),
    },
    snapshots: {
      list: (machine) => {
        if (!machines.some((m) => m.name === machine)) {
          return Promise.reject(new ApiError("not-found", `Machine ${machine} does not exist.`));
        }
        return Promise.resolve((snapshots.get(machine) ?? []).map((x) => ({ ...x })));
      },
      create: async (machine, name, note) => {
        const kept = note.trim();
        // As cagod's control-char rule: one line, nothing invisible.
        if (/[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(kept)) {
          throw new ApiError(
            "control-char",
            "Write it on one line, without tabs or invisible characters.",
            "note",
          );
        }
        await snapshotOp(machine, name, Change.ChangeCreated, (list, n) => {
          if (list.some((x) => x.name === n)) {
            throw new ApiError("already-exists", `${n} already exists.`, "name");
          }
          const dropped = kept !== "" && opts.dropNotes === true;
          list.push({ name: n, created: Date.now(), ...(kept && !dropped ? { note: kept } : {}) });
        });
        if (kept !== "" && opts.dropNotes) {
          throw new ApiError(
            "note-not-saved",
            `The snapshot ${name.toLowerCase()} was taken, but cagod is from an older Cago and did not keep its note.`,
          );
        }
      },
      restore: (machine, name) =>
        snapshotOp(machine, name, Change.ChangeRestored, (list, n) => {
          snapshotIndex(list, n);
          calls.push(["restore-snapshot", `${machine}/${n}`]);
        }),
      delete: (machine, name) =>
        snapshotOp(machine, name, Change.ChangeDeleted, (list, n) => {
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
    terminals: {
      open(machine, size, handlers) {
        const t: FakeShell = {
          machine,
          input: "",
          sizes: [size],
          closed: false,
          ended: undefined,
          handlers,
          line: "",
        };
        terminals.push(t);
        // As the real one, asynchronously: output arrives after open returns.
        queueMicrotask(() => {
          const m = machines.find((x) => x.name === machine);
          if (!m) {
            endTerminal(t, { error: `Machine ${machine} does not exist.` });
          } else if (m.state !== MachineState.MachineRunning) {
            endTerminal(t, { error: `${machine} is not running.` });
          } else if (!t.closed) {
            handlers.output(`Welcome to ${machine}, a fake machine. Type exit to leave.\r\n$ `);
          }
        });
        const session: TerminalSession = {
          input(keys) {
            if (t.closed || t.ended) return;
            t.input += keys;
            fakeShellInput(t, keys, (end) => {
              endTerminal(t, end);
            });
          },
          resize(next) {
            if (!t.closed) t.sizes.push(next);
          },
          close() {
            t.closed = true;
          },
        };
        return session;
      },
    },
    settings: {
      get: () => Promise.resolve(copy()),
      setImageMirrors: (mirrors, version) => {
        try {
          checkVersion(
            copy().version,
            version,
            "The settings were changed elsewhere after you opened them. Reload them and make your changes again.",
          );
        } catch (e) {
          return Promise.reject(e instanceof Error ? e : new Error(String(e)));
        }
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
        settingsSaves++;
        return Promise.resolve(copy().version);
      },
      chooseStorageDir: () => Promise.resolve(opts.chosenFolder ?? "D:\\CagoData"),
      planStorageMove: async (dir, signal) => {
        await new Promise<void>((resolve, reject) => {
          const timer = setTimeout(resolve, opts.planStorageMs ?? 0);
          signal?.addEventListener(
            "abort",
            () => {
              clearTimeout(timer);
              storagePlansCanceled++;
              reject(new ApiError("canceled", "Canceled."));
            },
            { once: true },
          );
        });
        const from = settings.storageDir;
        if (opts.noStoragePlan === true) {
          return { from, to: dir, planned: false, sameDisk: false, size: 0, measured: false };
        }
        const lower = (p: string) => p.toLowerCase();
        if (lower(dir) === lower(from)) {
          throw new ApiError("storage-same", `The storage is already in ${from}.`);
        }
        if (lower(dir).startsWith(`${lower(from)}\\`)) {
          throw new ApiError(
            "storage-inside",
            `${dir} is inside the storage's folder ${from}: choose a folder outside it.`,
          );
        }
        // Windows paths: a drive is a disk.
        const sameDisk = lower(dir.slice(0, 2)) === lower(from.slice(0, 2));
        const size =
          opts.storageSize === undefined ? Math.round(23.4 * 1024 ** 3) : opts.storageSize;
        return {
          from,
          to: dir,
          planned: true,
          sameDisk,
          size: sameDisk || size === null ? 0 : size,
          measured: !sameDisk && size !== null,
        };
      },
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
        settingsSaves++;
        return copy();
      },
    },
    prefs: {
      get: () => Promise.resolve({ language: language(), terminalHeight }),
      setLanguage: (choice) => {
        if (opts.langFromEnv === true) {
          return Promise.reject(
            new ApiError(
              "language-from-env",
              "The language is set by the environment variable CAGO_LANG.",
            ),
          );
        }
        langChoice = choice;
        // As the Go side: what it translated is read again.
        emit("ui:reload", {});
        return Promise.resolve(language());
      },
      setTerminalHeight: (height) => {
        terminalHeight = height;
        return Promise.resolve();
      },
    },
  };
  return { api, control };
}

const defaultSettings: Omit<Settings, "version"> = {
  imageMirrors: [],
  storageDir: "C:\\Users\\me\\.cago",
};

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

interface FakeShell {
  machine: string;
  input: string;
  sizes: TerminalSize[];
  closed: boolean;
  ended: TerminalEnd | undefined;
  handlers: TerminalHandlers;
  /** The line typed so far. */
  line: string;
}

/**
 * A shell to type into in `pnpm dev:fake`: it echoes keys, and answers each
 * line; "exit" ends it, "yes" writes a lot, to watch the terminal keep up.
 */
function fakeShellInput(t: FakeShell, keys: string, end: (e: TerminalEnd) => void) {
  for (const key of keys) {
    if (key === "\r") {
      const line = t.line.trim();
      t.line = "";
      if (line === "exit") {
        t.handlers.output("\r\n");
        end({ exitCode: 0 });
        return;
      }
      let answer = "";
      if (line === "yes") answer = "y\r\n".repeat(5000);
      else if (line !== "") answer = `${line}: command not found\r\n`;
      t.handlers.output(`\r\n${answer}$ `);
    } else if (key === "\x7f") {
      if (t.line !== "") {
        t.line = t.line.slice(0, -1);
        t.handlers.output("\b \b");
      }
    } else if (key >= " ") {
      t.line += key;
      t.handlers.output(key);
    }
  }
}

/** Machines to look at in `pnpm dev:fake`: one in each state. */
export function sampleMachines(): MachineRow[] {
  const gib = 1024 ** 3;
  const disk = 100 * gib;
  return [
    {
      name: "work",
      display: "Client project",
      state: MachineState.MachineRunning,
      identity: "work",
      tools: ["cjk-fonts", "git", "node", "claude-code"],
      ports: 3,
      started: Date.now() - (3 * 60 + 25) * 60_000,
      diskUsed: 23.4 * gib,
      diskSize: disk,
    },
    {
      name: "oss",
      display: "Open source",
      state: MachineState.MachineStopped,
      identity: "personal",
      tools: ["cjk-fonts", "git", "node", "bun"],
      ports: 0,
      diskUsed: 41.7 * gib,
      diskSize: disk,
    },
    {
      name: "scratch",
      state: MachineState.MachineNotCreated,
      ports: 0,
      diskUsed: 0,
      diskSize: disk,
    },
    // Its disk outgrew its size, with its snapshots.
    {
      name: "legacy",
      display: "Old VM",
      state: MachineState.MachineBroken,
      ports: 0,
      diskUsed: 27.1 * gib,
      diskSize: 20 * gib,
    },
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
      { name: "clean", created: Date.now() - 30 * day, note: "Fresh install, tools only" },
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

/** The form's settings of a new Machine made from a Template's Machine. */
function newMachineSettings(m: TemplateMachine, identity: string): MachineSettings {
  return {
    displayName: "",
    identity,
    resources: { ...m.resources },
    mounts: m.mounts.map((x) => ({
      host: x.host,
      target: x.target,
      writable: x.writable,
      sync: x.sync,
    })),
    portForwards: m.ports.map((p) => ({
      guest: p.guestPort,
      host: Number(/:(\d+)$/.exec(p.host ?? "")?.[1] ?? 0),
      lan: p.lan,
    })),
    egress: { mode: m.egress.mode, proxy: m.egress.proxy ?? "" },
    defaultTools: m.defaultTools,
    tools: m.tools.map((t) => ({ name: t.name, version: t.version ?? "", update: false })),
    locale: { language: "", timezone: "" },
    autoStart: false,
    idleStop: "",
  };
}

/**
 * Whether the proxy password kept for before's proxy no longer belongs to
 * after, as cagod decides: no proxy, or another host, port or username.
 */
function proxyPasswordStale(before: EgressSettings, after: EgressSettings): boolean {
  const endpoint = (e: EgressSettings) => {
    if (e.mode !== EgressMode.EgressProxy || e.proxy === "") return undefined;
    try {
      const u = new URL(e.proxy);
      return { host: u.hostname.toLowerCase(), port: u.port, user: u.username };
    } catch {
      return undefined;
    }
  };
  const old = endpoint(before);
  if (old === undefined || old.user === "") return false;
  const now = endpoint(after);
  return now?.host !== old.host || now.port !== old.port || now.user !== old.user;
}

function copyDetail(d: MachineDetail): MachineDetail {
  return {
    ...d,
    hostAccess: [...d.hostAccess],
    tools: d.tools.map((t) => ({ ...t })),
    installedTools: d.installedTools.map((t) => ({ ...t, sources: [...t.sources] })),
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
    installedTools: [],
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
      installedTools: [
        { name: "build-tools", source: ToolSource.ToolDefault, sources: [ToolSource.ToolDefault] },
        {
          name: "cjk-fonts",
          source: ToolSource.ToolDefault,
          sources: [ToolSource.ToolDefault, ToolSource.ToolLocale],
        },
        { name: "git", source: ToolSource.ToolDefault, sources: [ToolSource.ToolDefault] },
        {
          name: "node",
          version: "22",
          source: ToolSource.ToolSelected,
          sources: [ToolSource.ToolSelected, ToolSource.ToolDefault, ToolSource.ToolDependency],
        },
        {
          name: "claude-code",
          source: ToolSource.ToolSelected,
          sources: [ToolSource.ToolSelected],
        },
      ],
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

/** In `pnpm dev:fake`, a configuration with init scripts, for the start that fails in them. */
export function sampleConfigs(): Record<string, string> {
  return {
    scratch: `apiVersion: cago/v1
kind: Machine
name: scratch
resources:
  cpus: 2
  memory: 4GiB
  disk: 100GiB
egress:
  mode: direct
env:
  EDITOR: vim
provisionScripts:
  - content: |
      apt-get update
      apt-get install -y jq
    asRoot: true
`,
  };
}

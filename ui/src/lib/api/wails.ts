// The real Api, on the bindings Wails generates from internal/ui. This is the
// only module that imports the bindings and the Wails runtime; it is loaded
// only outside fake mode.
import { Browser, Call, Clipboard, Events } from "@wailsio/runtime";
// The events' types (an augmentation of @wailsio/runtime) and their names.
import "../../../bindings/events";
import {
  AppService,
  HostCheckService,
  IdentityService,
  MachineService,
  SettingsService,
  SnapshotService,
  TemplateService,
  ToolService,
  UIPrefsService,
  type IdentitySettings as GoIdentitySettings,
  type MachineSettings as GoMachineSettings,
  type ToolRow as GoToolRow,
  type SecretChange as GoSecretChange,
  type SecretStatus as GoSecretStatus,
  type Settings as GoSettings,
  type SSHSettings as GoSSHSettings,
} from "../../../bindings/github.com/kakala666/cago/internal/ui";
import { openTerminal } from "./terminal";
import {
  ApiError,
  type Api,
  type IdentitySettings,
  type MachineSettings,
  type SecretChange,
  type SecretStatus,
  type Settings,
  type SSHSettings,
  type ToolRow,
} from "./types";

interface GoError {
  code: string;
  message: string;
  field?: string;
  line?: number;
}

function isGoError(v: unknown): v is GoError {
  return (
    typeof v === "object" &&
    v !== null &&
    typeof (v as GoError).code === "string" &&
    typeof (v as GoError).message === "string"
  );
}

/** Turns a rejected call into an ApiError: internal/ui's ServiceError arrives as the cause. */
function toApiError(e: unknown): ApiError {
  if (e instanceof Call.RuntimeError && isGoError(e.cause)) {
    return new ApiError(e.cause.code, e.cause.message, e.cause.field, e.cause.line);
  }
  return new ApiError("internal", e instanceof Error ? e.message : String(e));
}

async function call<T>(p: PromiseLike<T>): Promise<T> {
  try {
    return await p;
  } catch (e) {
    throw toApiError(e);
  }
}

export function createWailsApi(): Api {
  return {
    app: {
      info: () => call(AppService.Info()),
      cagod: () => call(AppService.Cagod()),
      inBrowser: false,
    },
    machines: {
      list: async () => (await call(MachineService.List())) ?? [],
      start: (name) => call(MachineService.Start(name)),
      stop: (name) => call(MachineService.Stop(name)),
      detail: async (name) => {
        const d = await call(MachineService.Detail(name));
        return {
          ...d,
          hostAccess: d.hostAccess ?? [],
          tools: d.tools ?? [],
          installedTools: (d.installedTools ?? []).map((t) => ({ ...t, sources: t.sources ?? [] })),
          ports: d.ports ?? [],
          mounts: d.mounts ?? [],
        };
      },
      config: async (name) => {
        const c = await call(MachineService.Config(name));
        return { ...c, settings: withLists(c.settings) };
      },
      yamlToSettings: async (yaml) => withLists(await call(MachineService.YAMLToSettings(yaml))),
      settingsToYaml: (yaml, settings) => call(MachineService.SettingsToYAML(yaml, settings)),
      saveConfig: (name, yaml, version) => call(MachineService.SaveConfig(name, yaml, version)),
      secretStatus: async (name) => withSet(await call(MachineService.SecretStatus(name))),
      setProxyPassword: (name, password) => call(MachineService.SetProxyPassword(name, password)),
      proxyAccount: (before, after) => call(MachineService.ProxyAccount(before, after)),
      toolPlan: async (settings) => {
        const p = await call(MachineService.ToolPlan(settings));
        return {
          ...p,
          options: (p.options ?? []).map((o) => ({
            ...o,
            versions: o.versions ?? [],
            requires: o.requires ?? [],
          })),
          dependencies: (p.dependencies ?? []).map((d) => ({
            ...d,
            requiredBy: d.requiredBy ?? [],
          })),
          localeTools: p.localeTools ?? [],
        };
      },
      localeChoices: async () => {
        const c = await call(MachineService.LocaleChoices());
        return { ...c, languages: c.languages ?? [], timezones: c.timezones ?? [] };
      },
      chooseMountFolder: (start) => call(MachineService.ChooseMountFolder(start)),
      create: (yaml) => call(MachineService.Create(yaml)),
      checkName: (name, taken) => call(MachineService.CheckName(name, taken)),
      delete: (name) => call(MachineService.Delete(name)),
    },
    identities: {
      list: async () => (await call(IdentityService.List())) ?? [],
      create: (yaml) => call(IdentityService.Create(yaml)),
      detail: async (name) => {
        const d = await call(IdentityService.Detail(name));
        return {
          ...d,
          ssh: withKeys(d.ssh),
          env: d.env ?? [],
          secrets: d.secrets ?? [],
          mounts: d.mounts ?? [],
          provisionScripts: d.provisionScripts ?? [],
          startupScripts: d.startupScripts ?? [],
          machines: d.machines ?? [],
        };
      },
      config: async (name) => {
        const c = await call(IdentityService.Config(name));
        return { ...c, settings: identitySettings(c.settings) };
      },
      yamlToSettings: async (yaml) =>
        identitySettings(await call(IdentityService.YAMLToSettings(yaml))),
      settingsToYaml: (yaml, settings) => call(IdentityService.SettingsToYAML(yaml, settings)),
      save: (name, yaml, version) => call(IdentityService.Save(name, yaml, version)),
      delete: (name) => call(IdentityService.Delete(name)),
      setSecret: async (identity, name, value) =>
        withSecrets(await call(IdentityService.SetSecret(identity, name, value))),
      deleteSecret: async (identity, name) =>
        withSecrets(await call(IdentityService.DeleteSecret(identity, name))),
      secretStatus: async (identity) => withSet(await call(IdentityService.SecretStatus(identity))),
      chooseSshKey: (current) => call(IdentityService.ChooseSSHKey(current)),
    },
    templates: {
      list: async () => {
        const l = await call(TemplateService.List());
        return {
          templates: (l.templates ?? []).map((t) => ({ ...t, tools: t.tools ?? [] })),
          problems: l.problems ?? [],
        };
      },
      config: async (name) => {
        const c = await call(TemplateService.Config(name));
        const m = c.machine;
        return {
          ...c,
          setFields: c.setFields ?? [],
          machine: {
            ...m,
            hostAccess: m.hostAccess ?? [],
            tools: m.tools ?? [],
            ports: m.ports ?? [],
            mounts: m.mounts ?? [],
          },
        };
      },
      newMachine: async (template, machine) => {
        const c = await call(TemplateService.NewMachine(template, machine));
        return { ...c, settings: withLists(c.settings) };
      },
    },
    tools: {
      list: async () => {
        const l = await call(ToolService.List());
        return { tools: (l.tools ?? []).map(toolRow), problems: l.problems ?? [] };
      },
      detail: async (name) => {
        const d = await call(ToolService.Detail(name));
        return {
          ...d,
          ...toolRow(d),
          machines: (d.machines ?? []).map((m) => ({ ...m, sources: m.sources ?? [] })),
          unresolved: d.unresolved ?? [],
        };
      },
    },
    snapshots: {
      list: async (machine) => (await call(SnapshotService.List(machine))) ?? [],
      create: (machine, name, note) => call(SnapshotService.Create(machine, name, note)),
      restore: (machine, name) => call(SnapshotService.Restore(machine, name)),
      delete: (machine, name) => call(SnapshotService.Delete(machine, name)),
    },
    system: {
      copyText: (text) => call(Clipboard.SetText(text)),
      openURL: (url) => call(Browser.OpenURL(url)),
    },
    hostChecks: {
      check: async () =>
        ((await call(HostCheckService.Check())) ?? []).map((c) => ({
          ...c,
          fixes: c.fixes ?? [],
        })),
    },
    events: {
      on: (name, handler) =>
        Events.On(name, (ev) => {
          handler(ev.data);
        }),
    },
    terminals: { open: openTerminal },
    settings: {
      get: async () => withMirrors(await call(SettingsService.Get())),
      setImageMirrors: (mirrors, version) =>
        call(SettingsService.SetImageMirrors(mirrors, version)),
      chooseStorageDir: () => call(SettingsService.ChooseStorageDir()),
      planStorageMove: (dir, signal) => {
        const p = SettingsService.PlanStorageMove(dir);
        // Aborting cancels the Go call's context.
        return call(signal === undefined ? p : p.cancelOn(signal));
      },
      moveStorage: async (dir) => withMirrors(await call(SettingsService.MoveStorage(dir))),
    },
    prefs: {
      get: () => call(UIPrefsService.Get()),
      setLanguage: (choice) => call(UIPrefsService.SetLanguage(choice)),
      setTerminalHeight: (height) => call(UIPrefsService.SetTerminalHeight(height)),
    },
  };
}

function withLists(s: GoMachineSettings): MachineSettings {
  return {
    ...s,
    mounts: s.mounts ?? [],
    portForwards: s.portForwards ?? [],
    tools: s.tools ?? [],
  };
}

function toolRow<T extends GoToolRow>(t: T): T & ToolRow {
  return { ...t, versions: t.versions ?? [], requires: t.requires ?? [] };
}

function withMirrors(s: GoSettings): Settings {
  return { ...s, imageMirrors: s.imageMirrors ?? [] };
}

function withKeys(s: GoSSHSettings): SSHSettings {
  return { ...s, keys: s.keys ?? [] };
}

function identitySettings(s: GoIdentitySettings): IdentitySettings {
  return { ...s, ssh: withKeys(s.ssh), secrets: s.secrets ?? [] };
}

function withSecrets(c: GoSecretChange): SecretChange {
  return { ...c, secrets: c.secrets ?? [] };
}

function withSet(s: GoSecretStatus): SecretStatus {
  return { ...s, secrets: s.secrets ?? [] };
}

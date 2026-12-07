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
  type MachineSettings as GoMachineSettings,
  type Settings as GoSettings,
} from "../../../bindings/github.com/kakala666/cago/internal/ui";
import { openTerminal } from "./terminal";
import { ApiError, type Api, type MachineSettings, type Settings } from "./types";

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
      setProxyPassword: (name, password) => call(MachineService.SetProxyPassword(name, password)),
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
    },
    identities: {
      list: async () => (await call(IdentityService.List())) ?? [],
      create: (yaml) => call(IdentityService.Create(yaml)),
    },
    snapshots: {
      list: async (machine) => (await call(SnapshotService.List(machine))) ?? [],
      create: (machine, name) => call(SnapshotService.Create(machine, name)),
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
      moveStorage: async (dir) => withMirrors(await call(SettingsService.MoveStorage(dir))),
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

function withMirrors(s: GoSettings): Settings {
  return { ...s, imageMirrors: s.imageMirrors ?? [] };
}

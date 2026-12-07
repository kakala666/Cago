import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { createContext, useContext, useRef, type ReactNode } from "react";
import { queryKeys, updateMachine } from "./cache";
import {
  Operation,
  type ApiError,
  type Api,
  type AppInfo,
  type Created,
  type EgressSettings,
  type Language,
  type LanguageChoice,
  type MachineRow,
  type MachineSettings,
  type Saved,
  type SecretChange,
  type SecretStatus,
  type UIPrefs,
} from "./types";

const ApiContext = createContext<Api | null>(null);

/** Makes api the one the components below use: the real one, or a fake. */
export function ApiProvider({ api, children }: { api: Api; children: ReactNode }) {
  return <ApiContext value={api}>{children}</ApiContext>;
}

export function useApi(): Api {
  const api = useContext(ApiContext);
  if (api === null) throw new Error("useApi outside ApiProvider");
  return api;
}

export { queryKeys };

/** The UI's language and version. */
export function useAppInfo() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.appInfo, queryFn: () => api.app.info() });
}

/** The UI's own preferences: its language, and the terminals' panel's height. */
export function useUIPrefs() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.uiPrefs, queryFn: () => api.prefs.get() });
}

/**
 * Chooses the UI's language. The Go side switches at once and has
 * everything read again; the UI's language follows its info (App.tsx).
 */
export function useSetLanguage() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<Language, ApiError, LanguageChoice>({
    mutationFn: (choice) => api.prefs.setLanguage(choice),
    onSuccess: (language) => {
      qc.setQueryData<UIPrefs>(queryKeys.uiPrefs, (p) => p && { ...p, language });
      qc.setQueryData<AppInfo>(queryKeys.appInfo, (i) => i && { ...i, lang: language.lang });
    },
  });
}

/** How connecting to cagod ended; pending while it starts. */
export function useCagodStatus() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.cagod, queryFn: () => api.app.cagod() });
}

/**
 * Whether creating and editing are off: while cagod is of another version
 * than the UI, which may send what that cagod does not know and would
 * silently drop (the shell's banner says why).
 */
export function useWritesBlocked(): boolean {
  return useCagodStatus().data?.mismatch != null;
}

export function useMachines() {
  const api = useApi();
  const qc = useQueryClient();
  return useQuery({
    queryKey: queryKeys.machines,
    queryFn: async () => {
      const rows = await api.machines.list();
      // cagod keeps no progress or failure: events brought them, and a row
      // read again in the same state keeps them.
      const before = qc.getQueryData<MachineRow[]>(queryKeys.machines) ?? [];
      return rows.map((r) => {
        const b = before.find((x) => x.name === r.name);
        if (b?.state !== r.state) return r;
        return {
          ...r,
          ...(b.progress ? { progress: b.progress } : {}),
          ...(b.failure ? { failure: b.failure } : {}),
        };
      });
    },
  });
}

/** A Machine's details; events keep its ports and syncs up to date. */
export function useMachineDetail(name: string) {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.machine(name), queryFn: () => api.machines.detail(name) });
}

/**
 * When the Machine started running, in milliseconds since the epoch, if the
 * UI saw it start; null otherwise. Only events set it: reading it again
 * keeps what is known.
 */
export function useRunningSince(name: string): number | null {
  const qc = useQueryClient();
  const key = queryKeys.runningSince(name);
  const { data } = useQuery({
    queryKey: key,
    queryFn: () => qc.getQueryData<number | null>(key) ?? null,
  });
  return data ?? null;
}

/**
 * Starting or stopping a Machine. Events show how it goes; a failure stays
 * on the Machine's row, with the step a start failed in, until it is started
 * or stopped again.
 */
function useMachineOperation(op: "start" | "stop") {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => api.machines[op](name),
    onMutate: (name) => {
      updateMachine(qc, name, (m) => ({ ...m, failure: null }));
    },
    onError: (err: ApiError, name) => {
      updateMachine(qc, name, (m) => ({
        ...m,
        progress: null,
        failure: {
          operation: op === "start" ? Operation.OperationStart : Operation.OperationStop,
          stage: m.failure?.stage ?? m.progress?.stage,
          message: err.message,
        },
      }));
    },
  });
}

export function useStartMachine() {
  return useMachineOperation("start");
}

export function useStopMachine() {
  return useMachineOperation("stop");
}

/** A Machine's Snapshots. */
export function useSnapshots(machine: string) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.snapshots(machine),
    queryFn: () => api.snapshots.list(machine),
  });
}

/**
 * Restoring or deleting a Snapshot of machine, by name; the list is read
 * again once it is done, whether it worked or not.
 */
export function useSnapshotOperation(machine: string, op: "restore" | "delete") {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<unknown, ApiError, string>({
    mutationFn: (name) => api.snapshots[op](machine, name),
    onSettled: () => qc.invalidateQueries({ queryKey: queryKeys.snapshots(machine) }),
  });
}

/** Taking a Snapshot of machine, with a note; the list is read again after. */
export function useTakeSnapshot(machine: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<unknown, ApiError, { name: string; note: string }>({
    mutationFn: ({ name, note }) => api.snapshots.create(machine, name, note),
    onSettled: () => qc.invalidateQueries({ queryKey: queryKeys.snapshots(machine) }),
  });
}

/** Cago's own settings. */
export function useSettings() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.settings, queryFn: () => api.settings.get() });
}

/**
 * The Host Checks. They run when first needed and again on refetch, as when
 * the user asks to check again; nothing tells when the host changes.
 */
export function useHostChecks() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.hostChecks, queryFn: () => api.hostChecks.check() });
}

/** Puts text on the system's clipboard. */
export function useCopyToClipboard() {
  const api = useApi();
  return useMutation({ mutationFn: (text: string) => api.system.copyText(text) });
}

/**
 * A Machine's configuration, to start editing from: read afresh each time
 * editing starts, and not kept after.
 */
export function useMachineConfig(name: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useQuery({
    queryKey: queryKeys.machineConfig(name),
    queryFn: async () => {
      const config = await api.machines.config(name);
      qc.setQueryData(queryKeys.configVersion(name), config.version);
      return config;
    },
    staleTime: 0,
    gcTime: 0,
  });
}

/**
 * The version the Machine's configuration was last known to be at, by a
 * read, a save or an event; undefined if none is known. An editor that read
 * another one is out of date.
 */
export function useConfigVersion(name: string): string | undefined {
  return useKnownVersion(queryKeys.configVersion(name));
}

/** The version an Identity's configuration was last known to be at, as useConfigVersion. */
export function useIdentityVersion(name: string): string | undefined {
  return useKnownVersion(queryKeys.identityVersion(name));
}

function useKnownVersion(key: readonly string[]): string | undefined {
  const qc = useQueryClient();
  const { data } = useQuery({
    queryKey: key,
    queryFn: () => qc.getQueryData<string>(key) ?? null,
    staleTime: Infinity,
  });
  return data ?? undefined;
}

/** The Identities. */
export function useIdentities() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.identities, queryFn: () => api.identities.list() });
}

/** An Identity's details; its events read them again. */
export function useIdentityDetail(name: string) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.identity(name),
    queryFn: () => api.identities.detail(name),
  });
}

/** An Identity's configuration, to start editing from, as useMachineConfig. */
export function useIdentityConfig(name: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useQuery({
    queryKey: queryKeys.identityConfig(name),
    queryFn: async () => {
      const config = await api.identities.config(name);
      qc.setQueryData(queryKeys.identityVersion(name), config.version);
      return config;
    },
    staleTime: 0,
    gcTime: 0,
  });
}

/** The Templates, and the user's files that could not be read. */
export function useTemplates() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.templates, queryFn: () => api.templates.list() });
}

/** A Template's whole configuration. */
export function useTemplateConfig(name: string) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.template(name),
    queryFn: () => api.templates.config(name),
  });
}

/** The Tools, and the user's files that could not be read. */
export function useTools() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.tools, queryFn: () => api.tools.list() });
}

/** A Tool, and the Machines that get it. */
export function useToolDetail(name: string) {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.tool(name), queryFn: () => api.tools.detail(name) });
}

/** Reads an Identity, and the list, again after it changed. */
function refreshIdentity(qc: QueryClient, name: string) {
  return Promise.all([
    qc.invalidateQueries({ queryKey: queryKeys.identity(name) }),
    qc.invalidateQueries({ queryKey: queryKeys.identities }),
  ]);
}

/** Saving an Identity's configuration at the version it was read at. */
export function useSaveIdentityConfig(name: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<Saved, ApiError, { yaml: string; version: string }>({
    mutationFn: async ({ yaml, version }) => ({
      version: await api.identities.save(name, yaml, version),
    }),
    onSuccess: async ({ version }) => {
      qc.setQueryData(queryKeys.identityVersion(name), version);
      await refreshIdentity(qc, name);
    },
  });
}

/** Creating a Machine from its whole machine.yaml. */
export function useCreateMachine() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<Created, ApiError, string>({
    mutationFn: (yaml) => api.machines.create(yaml),
    onSuccess: async (created) => {
      qc.setQueryData(queryKeys.configVersion(created.name), created.version);
      await qc.invalidateQueries({ queryKey: queryKeys.machines });
    },
  });
}

/**
 * Deleting a Machine, by name. One deleted with its Secrets left (code
 * secrets-left) is gone all the same: the list is read again either way.
 */
export function useDeleteMachine() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<unknown, ApiError, string>({
    mutationFn: (name) => api.machines.delete(name),
    onSettled: async (_, error, name) => {
      if (error === null || error.code === "secrets-left") {
        qc.removeQueries({ queryKey: queryKeys.machine(name) });
        qc.removeQueries({ queryKey: queryKeys.machineConfig(name) });
        qc.removeQueries({ queryKey: queryKeys.snapshots(name) });
      }
      await qc.invalidateQueries({ queryKey: queryKeys.machines });
    },
  });
}

/** Creating an Identity from its whole identity.yaml. */
export function useCreateIdentity() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<Created, ApiError, string>({
    mutationFn: (yaml) => api.identities.create(yaml),
    onSuccess: async (created) => {
      qc.setQueryData(queryKeys.identityVersion(created.name), created.version);
      await qc.invalidateQueries({ queryKey: queryKeys.identities });
    },
  });
}

/** Deleting an Identity, by name. */
export function useDeleteIdentity() {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<unknown, ApiError, string>({
    mutationFn: (name) => api.identities.delete(name),
    onSuccess: async (_, name) => {
      qc.removeQueries({ queryKey: queryKeys.identity(name) });
      await qc.invalidateQueries({ queryKey: queryKeys.identities });
    },
  });
}

/**
 * Setting (adding or replacing) or deleting one of an Identity's Secrets.
 * It changes the configuration: the version it returns becomes the known
 * one, so an editor that adopts it does not take it for another's change.
 */
export function useIdentitySecret(identity: string) {
  const api = useApi();
  const qc = useQueryClient();
  const send = useSecretMutation<SecretChange, { name: string; set: boolean }>({
    mutationFn: ({ name, set }, value) =>
      set
        ? api.identities.setSecret(identity, name, value)
        : api.identities.deleteSecret(identity, name),
    onSuccess: async (change, { name, set }) => {
      if (change.version !== "") {
        qc.setQueryData(queryKeys.identityVersion(identity), change.version);
      }
      // What it did is the status from then on: a read begun before it may
      // say otherwise.
      const key = queryKeys.identitySecrets(identity);
      await qc.cancelQueries({ queryKey: key });
      qc.setQueryData<SecretStatus>(
        key,
        (st) =>
          st && {
            ...st,
            secrets: change.secrets.map((n) => ({
              name: n,
              set: n === name ? set : (st.secrets.find((s) => s.name === n)?.set ?? false),
            })),
          },
      );
      await refreshIdentity(qc, identity);
    },
  });
  return {
    /** Sets the Secret to value, or deletes it if value is undefined. */
    mutateAsync: ({ name, value }: { name: string; value?: string }) =>
      send({ name, set: value !== undefined }, value ?? ""),
  };
}

/**
 * A mutation that sends a secret value (a Secret, a proxy password) which
 * the request cache never holds: its variables carry a token for it, and
 * the value is handed to mutationFn and then forgotten. Nor is the
 * mutation kept once it ends.
 */
function useSecretMutation<TData, TVars extends object>(options: {
  mutationFn: (vars: TVars, secret: string) => Promise<TData>;
  onSuccess?: (data: TData, vars: TVars) => Promise<void> | void;
}): (vars: TVars, secret: string) => Promise<TData> {
  const secrets = useRef(new Map<number, string>());
  const tokens = useRef(0);
  const { mutateAsync } = useMutation<TData, ApiError, { vars: TVars; token: number }>({
    gcTime: 0,
    mutationFn: ({ vars, token }) => {
      const secret = secrets.current.get(token) ?? "";
      secrets.current.delete(token);
      return options.mutationFn(vars, secret);
    },
    onSuccess: (data, { vars }) => options.onSuccess?.(data, vars),
  });
  return async (vars, secret) => {
    const token = ++tokens.current;
    secrets.current.set(token, secret);
    try {
      return await mutateAsync({ vars, token });
    } finally {
      secrets.current.delete(token);
    }
  };
}

/**
 * Saving a Machine's configuration at the version it was read at; its row
 * and details are read again after.
 */
export function useSaveMachineConfig(name: string) {
  const api = useApi();
  const qc = useQueryClient();
  return useMutation<Saved, ApiError, { yaml: string; version: string }>({
    mutationFn: async ({ yaml, version }) => {
      const saved = await api.machines.saveConfig(name, yaml, version);
      return { version: saved.version, warning: saved.proxyPasswordLeft };
    },
    onSuccess: async ({ version }) => {
      qc.setQueryData(queryKeys.configVersion(name), version);
      await Promise.all([
        qc.invalidateQueries({ queryKey: queryKeys.machine(name) }),
        qc.invalidateQueries({ queryKey: queryKeys.machines }),
        // A proxy password the save deleted.
        qc.invalidateQueries({ queryKey: queryKeys.machineSecrets(name) }),
      ]);
    },
  });
}

/**
 * Which of a Machine's Secrets, and whether its proxy password, have a
 * value: read again when its configuration changes.
 */
export function useMachineSecretStatus(name: string) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.machineSecrets(name),
    queryFn: () => api.machines.secretStatus(name),
  });
}

/**
 * Setting the password of a Machine's proxy. What it did is the status
 * from then on: a read begun before it may say otherwise, so none is
 * awaited.
 */
export function useSetProxyPassword(name: string) {
  const api = useApi();
  const qc = useQueryClient();
  const send = useSecretMutation<unknown, object>({
    mutationFn: (_, password) => api.machines.setProxyPassword(name, password),
    onSuccess: async () => {
      const key = queryKeys.machineSecrets(name);
      await qc.cancelQueries({ queryKey: key });
      qc.setQueryData<SecretStatus>(key, (st) => st && { ...st, proxyPassword: true });
    },
  });
  return { mutateAsync: (password: string) => send({}, password) };
}

/** Which of an Identity's Secrets have a value: read again when it changes. */
export function useIdentitySecretStatus(name: string) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.identitySecrets(name),
    queryFn: () => api.identities.secretStatus(name),
  });
}

/**
 * What a choice of Tools comes to, worked out by the Go side as cagod does:
 * read again when the default Tools, the Tools or the language change, the
 * last answer kept meanwhile.
 */
export function useToolPlan(settings: MachineSettings) {
  const api = useApi();
  const { defaultTools, tools, locale } = settings;
  return useQuery({
    queryKey: queryKeys.toolPlan(defaultTools, tools, locale.language),
    queryFn: () => api.machines.toolPlan(settings),
    placeholderData: keepPreviousData,
  });
}

/**
 * What after, the Egress the form has come to, means for the proxy password
 * of before, the Egress saved, worked out by the Go side as cagod does: read
 * again when either changes, the last answer kept meanwhile.
 */
export function useProxyAccount(before: EgressSettings, after: EgressSettings) {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.proxyAccount(before, after),
    queryFn: () => api.machines.proxyAccount(before, after),
    placeholderData: keepPreviousData,
  });
}

/** The languages and time zones to offer, and the host's. */
export function useLocaleChoices() {
  const api = useApi();
  return useQuery({
    queryKey: queryKeys.localeChoices,
    queryFn: () => api.machines.localeChoices(),
    staleTime: Infinity,
  });
}

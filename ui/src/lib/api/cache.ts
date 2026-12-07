// The TanStack Query cache of cagod's state: its keys, and the changes that
// events and calls make to it.
import type { QueryClient } from "@tanstack/react-query";
import type { CagodStatus, EgressSettings, MachineDetail, MachineRow, ToolSettings } from "./types";

/**
 * The query keys of cagod's state. Events change these entries directly;
 * "reload" invalidates them all.
 */
export const queryKeys = {
  appInfo: ["appInfo"] as const,
  cagod: ["cagod"] as const,
  machines: ["machines"] as const,
  /** A Machine's details. */
  machine: (name: string) => ["machine", name] as const,
  /** When the UI saw the Machine start running; cagod does not say. */
  runningSince: (name: string) => ["runningSince", name] as const,
  /** A Machine's Snapshots; their events read them again. */
  snapshots: (name: string) => ["snapshots", name] as const,
  settings: ["settings"] as const,
  hostChecks: ["hostChecks"] as const,
  /** A Machine's configuration, as editing starts from it. */
  machineConfig: (name: string) => ["machineConfig", name] as const,
  /**
   * The version a Machine's configuration was last known to be at: as read,
   * saved, or told by an event. Only these set it; reading it keeps it.
   */
  configVersion: (name: string) => ["configVersion", name] as const,
  /** Which of a Machine's Secrets, and whether its proxy password, are set. */
  machineSecrets: (name: string) => ["machineSecrets", name] as const,
  /** Which of an Identity's Secrets are set. */
  identitySecrets: (name: string) => ["identitySecrets", name] as const,
  identities: ["identities"] as const,
  /** An Identity's details. */
  identity: (name: string) => ["identity", name] as const,
  /** An Identity's configuration, as editing starts from it. */
  identityConfig: (name: string) => ["identityConfig", name] as const,
  /** The version an Identity's configuration was last known to be at, as configVersion. */
  identityVersion: (name: string) => ["identityVersion", name] as const,
  /** What a choice of Tools comes to: it depends on these settings only. */
  toolPlan: (defaultTools: boolean, tools: readonly ToolSettings[], language: string) =>
    ["toolPlan", defaultTools, tools, language] as const,
  /** What an Egress means for the proxy password of the one saved. */
  proxyAccount: (before: EgressSettings, after: EgressSettings) =>
    ["proxyAccount", before, after] as const,
  localeChoices: ["localeChoices"] as const,
  /** What the new-machine wizard says of a name, given the names taken. */
  nameCheck: (name: string, taken: readonly string[]) => ["nameCheck", name, taken] as const,
  /** The UI's own preferences, from ui.yaml. */
  uiPrefs: ["uiPrefs"] as const,
  /** The Templates; no event tells of changes to their files. */
  templates: ["templates"] as const,
  /** A Template's whole configuration. */
  template: (name: string) => ["template", name] as const,
  tools: ["tools"] as const,
  /** A Tool and the Machines that get it; Machines' changes read it again. */
  tool: (name: string) => ["tool", name] as const,
};

/** Changes the named Machine's details, once they have been read. */
export function updateDetail(
  qc: QueryClient,
  name: string,
  change: (d: MachineDetail) => MachineDetail,
) {
  qc.setQueryData<MachineDetail>(queryKeys.machine(name), (d) => d && change(d));
}

/**
 * Changes the named Machine's row with change, and reports whether the list
 * had it. Nothing changes while the list has not been read.
 */
export function updateMachine(
  qc: QueryClient,
  name: string,
  change: (row: MachineRow) => MachineRow | null,
): boolean {
  let found = false;
  qc.setQueryData<MachineRow[]>(queryKeys.machines, (rows) => {
    if (!rows) return rows;
    const i = rows.findIndex((m) => m.name === name);
    const row = rows[i];
    if (row === undefined) return rows;
    found = true;
    const next = change(row);
    return next === null ? rows.toSpliced(i, 1) : rows.with(i, next);
  });
  return found;
}

/** Changes what is known of cagod, once it has been read. */
export function updateCagod(qc: QueryClient, change: (st: CagodStatus) => CagodStatus) {
  qc.setQueryData<CagodStatus>(queryKeys.cagod, (st) => st && change(st));
}

// The TanStack Query cache of cagod's state: its keys, and the changes that
// events and calls make to it.
import type { QueryClient } from "@tanstack/react-query";
import type { CagodStatus, MachineRow } from "./types";

/**
 * The query keys of cagod's state. Events change these entries directly;
 * "reload" invalidates them all.
 */
export const queryKeys = {
  appInfo: ["appInfo"] as const,
  cagod: ["cagod"] as const,
  machines: ["machines"] as const,
  settings: ["settings"] as const,
  hostChecks: ["hostChecks"] as const,
};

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

import type { ParseKeys } from "i18next";
import type { StatusTone } from "../../kit";
import {
  MachineState,
  Operation,
  StartStage,
  type MachineRow,
  type StartProgress,
} from "../../lib/api";
import { formatBytes } from "../../lib/format";

type StateKey =
  "running" | "stopped" | "neverStarted" | "broken" | "starting" | "stopping" | "unknown";

/** How a Machine's state shows: the kit's tone (shape and colour) and its words. */
export function stateView(state: MachineState): {
  tone: StatusTone;
  key: `machines.state.${StateKey}`;
} {
  switch (state) {
    case MachineState.MachineRunning:
      return { tone: "running", key: "machines.state.running" };
    case MachineState.MachineStopped:
      return { tone: "stopped", key: "machines.state.stopped" };
    case MachineState.MachineNotCreated:
      return { tone: "stopped", key: "machines.state.neverStarted" };
    case MachineState.MachineBroken:
      return { tone: "error", key: "machines.state.broken" };
    case MachineState.MachineStarting:
      return { tone: "busy", key: "machines.state.starting" };
    case MachineState.MachineStopping:
      return { tone: "busy", key: "machines.state.stopping" };
    default:
      return { tone: "stopped", key: "machines.state.unknown" };
  }
}

/** Whether the Machine is on its way to another state, so it takes no start or stop. */
export function isBusy(state: MachineState): boolean {
  return state === MachineState.MachineStarting || state === MachineState.MachineStopping;
}

/** A text key and its values. */
export interface Text {
  key: ParseKeys;
  values: Record<string, string | number>;
}

const stageKeys = {
  [StartStage.StageDownloadingImage]: "downloading",
  [StartStage.StageBooting]: "booting",
  [StartStage.StageProvisioning]: "provisioning",
  [StartStage.StageSyncing]: "syncing",
} as const;

/** What a start's progress says: the step, with bytes or files where it counts them. */
export function progressText(p: StartProgress): Text | undefined {
  if (p.stage === StartStage.$zero) return undefined;
  const step = stageKeys[p.stage];
  if (p.stage === StartStage.StageDownloadingImage && p.total > 0) {
    return {
      key: "machines.progress.downloadingOf",
      values: {
        done: formatBytes(p.done),
        total: formatBytes(p.total),
        percent: Math.floor((p.done * 100) / p.total),
      },
    };
  }
  if (p.stage === StartStage.StageDownloadingImage && p.done > 0) {
    return { key: "machines.progress.downloadingSoFar", values: { done: formatBytes(p.done) } };
  }
  if (p.stage === StartStage.StageSyncing && p.total > 0) {
    return { key: "machines.progress.syncingOf", values: { done: p.done, total: p.total } };
  }
  return { key: `machines.progress.${step}`, values: {} };
}

/** What failed: a start (in which step, if known), a stop, or something. */
export function failureTitle(f: NonNullable<MachineRow["failure"]>): Text {
  if (f.operation === Operation.OperationStop) return { key: "machines.failure.stop", values: {} };
  if (f.stage !== undefined && f.stage !== StartStage.$zero) {
    return { key: `machines.failure.startWhile.${stageKeys[f.stage]}`, values: {} };
  }
  if (f.operation === Operation.OperationStart)
    return { key: "machines.failure.start", values: {} };
  return { key: "machines.failure.other", values: {} };
}

export type StateFilter = "all" | "running" | "notRunning";

/** The Machines that pass the state filter and whose name, display name or identity contains query. */
export function filterMachines(
  machines: readonly MachineRow[],
  filter: StateFilter,
  query: string,
): MachineRow[] {
  const q = query.trim().toLowerCase();
  return machines.filter((m) => {
    const running = m.state === MachineState.MachineRunning;
    if ((filter === "running" && !running) || (filter === "notRunning" && running)) return false;
    if (q === "") return true;
    return [m.name, m.display, m.identity, ...(m.tools ?? [])].some((f) =>
      f?.toLowerCase().includes(q),
    );
  });
}

/** How long a Machine has run, from ms milliseconds: in minutes, hours or days. */
export function uptimeText(ms: number): Text {
  const minutes = Math.floor(ms / 60_000);
  if (minutes < 1) return { key: "machines.uptime.justStarted", values: {} };
  const hours = Math.floor(minutes / 60);
  if (hours < 1) return { key: "machines.uptime.minutes", values: { m: minutes } };
  const days = Math.floor(hours / 24);
  if (days < 1) return { key: "machines.uptime.hours", values: { h: hours, m: minutes % 60 } };
  return { key: "machines.uptime.days", values: { d: days, h: hours % 24 } };
}

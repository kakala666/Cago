import type { StatusTone } from "../../kit";
import { MachineState, type MachineRow } from "../../lib/api";

type StateKey = "running" | "stopped" | "notCreated" | "broken" | "unknown";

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
      return { tone: "stopped", key: "machines.state.notCreated" };
    case MachineState.MachineBroken:
      return { tone: "error", key: "machines.state.broken" };
    default:
      return { tone: "stopped", key: "machines.state.unknown" };
  }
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
    return [m.name, m.display, m.identity].some((f) => f?.toLowerCase().includes(q));
  });
}

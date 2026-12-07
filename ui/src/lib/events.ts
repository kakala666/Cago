// The Go side's events, each changing a part of the cache
// (docs/ARCHITECTURE.md §10). A new event in internal/ui needs a handler
// here: handlers lists every event the bindings declare, so the type checker
// says when one is missing.
import type { QueryClient } from "@tanstack/react-query";
import {
  MachineState,
  queryKeys,
  updateCagod,
  updateMachine,
  type Api,
  type UIEventName,
  type UIEvents,
} from "./api";

type Handlers = { [K in UIEventName]: (qc: QueryClient, data: UIEvents[K]) => void };

const handlers: Handlers = {
  /** The Machine's row: its state, and its failure if the operation failed. */
  "machine:state": (qc, ev) => {
    const known = updateMachine(qc, ev.machine, (m) => {
      if (ev.state === MachineState.MachineDeleted) return null;
      const busy =
        ev.state === MachineState.MachineStarting || ev.state === MachineState.MachineStopping;
      return {
        ...m,
        state: ev.state,
        progress: ev.state === MachineState.MachineStarting ? m.progress : null,
        failure: ev.failure ?? (busy ? null : m.failure),
      };
    });
    // A new Machine: its row needs what only the list has.
    if (!known && ev.state !== MachineState.MachineDeleted) {
      void qc.invalidateQueries({ queryKey: queryKeys.machines });
    }
  },
  /** The Machine's row: how far its start has got. */
  "machine:start-progress": (qc, ev) => {
    updateMachine(qc, ev.machine, (m) => ({
      ...m,
      state: MachineState.MachineStarting,
      progress: ev.progress,
      failure: null,
    }));
  },
  /** cagod's status: whether the UI is reconnecting to it. */
  "cagod:connection": (qc, ev) => {
    updateCagod(qc, (st) => ({ ...st, reconnecting: !ev.connected }));
  },
  /** Everything: read it all again. */
  "ui:reload": (qc) => {
    void qc.invalidateQueries();
  },
};

function listen<K extends UIEventName>(
  api: Api,
  qc: QueryClient,
  name: K,
  handle: Handlers[K],
): () => void {
  return api.events.on(name, (data) => {
    handle(qc, data);
  });
}

/** Keeps qc up to date with the Go side's events; returns what stops it. */
export function subscribeEvents(api: Api, qc: QueryClient): () => void {
  const offs = (Object.keys(handlers) as UIEventName[]).map((name) =>
    listen(api, qc, name, handlers[name]),
  );
  return () => {
    for (const off of offs) off();
  };
}

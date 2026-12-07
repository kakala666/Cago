// The Go side's events, each changing a part of the cache
// (docs/ARCHITECTURE.md §10). A new event in internal/ui needs a handler
// here: handlers lists every event the bindings declare, so the type checker
// says when one is missing.
import type { QueryClient } from "@tanstack/react-query";
import {
  MachineState,
  queryKeys,
  updateCagod,
  updateDetail,
  updateMachine,
  type Api,
  type MachineDetail,
  type PortForward,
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
        // Not running, it has not started; running, the list says since when.
        started: ev.state === MachineState.MachineRunning ? m.started : null,
      };
    });
    // Started or stopped: when it started and the disk it uses, which only
    // the list knows.
    if (
      known &&
      (ev.state === MachineState.MachineRunning || ev.state === MachineState.MachineStopped)
    ) {
      void qc.invalidateQueries({ queryKey: queryKeys.machines });
    }
    // A new Machine: its row needs what only the list has.
    if (!known && ev.state !== MachineState.MachineDeleted) {
      void qc.invalidateQueries({ queryKey: queryKeys.machines });
    }
    // The Tools' Machines: one more, or one fewer.
    if (!known || ev.state === MachineState.MachineDeleted) {
      void qc.invalidateQueries({ queryKey: [queryKeys.tool("")[0]] });
    }
    // Its details: running, it has ports and syncs; stopped, none.
    if (ev.state !== MachineState.MachineStarting && ev.state !== MachineState.MachineStopping) {
      void qc.invalidateQueries({ queryKey: queryKeys.machine(ev.machine) });
    }
    qc.setQueryData(
      queryKeys.runningSince(ev.machine),
      ev.state === MachineState.MachineRunning ? Date.now() : null,
    );
  },
  /**
   * The Machine's details: the Port Forward, added, changed or gone; and its
   * row's count of ports, which only the list knows.
   */
  "machine:port": (qc, ev) => {
    const p = ev.port;
    const same = (q: PortForward) => q.protocol === p.protocol && q.guestPort === p.guestPort;
    updateDetail(qc, ev.machine, (d) => {
      const rest = d.ports.filter((q) => !same(q));
      const ports = ev.removed ? rest : [...rest, p];
      ports.sort((a, b) => a.guestPort - b.guestPort || a.protocol.localeCompare(b.protocol));
      return { ...d, ports };
    });
    void qc.invalidateQueries({ queryKey: queryKeys.machines });
  },
  /** The Machine's details: the sync of the Mount. */
  "machine:mount-sync": (qc, ev) => {
    updateDetail(qc, ev.machine, (d) => ({
      ...d,
      mounts: d.mounts.map((m) =>
        m.sync && m.target === ev.sync.target ? { ...m, syncStatus: ev.sync } : m,
      ),
    }));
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
  /**
   * The Machine's configuration was saved, here or elsewhere: its row and
   * details are read again, as are the Tools' Machines and which of its
   * Secrets are set, and an editor of it learns the version it is at.
   */
  "machine:config": (qc, ev) => {
    qc.setQueryData(queryKeys.configVersion(ev.machine), ev.version);
    void qc.invalidateQueries({ queryKey: queryKeys.machine(ev.machine) });
    void qc.invalidateQueries({ queryKey: queryKeys.machines });
    void qc.invalidateQueries({ queryKey: [queryKeys.tool("")[0]] });
    void qc.invalidateQueries({ queryKey: queryKeys.machineSecrets(ev.machine) });
  },
  /** The Machine's Snapshots: read again. */
  "machine:snapshot": (qc, ev) => {
    void qc.invalidateQueries({ queryKey: queryKeys.snapshots(ev.machine) });
    // The disk it uses, Snapshots included.
    void qc.invalidateQueries({ queryKey: queryKeys.machines });
  },
  /**
   * The Identities, the Identity's details and Secrets' status, and the details of the Machines
   * bound to it, which show its Mounts; an editor of it learns the version
   * it is at.
   */
  "identity:changed": (qc, ev) => {
    if (ev.version !== "") qc.setQueryData(queryKeys.identityVersion(ev.identity), ev.version);
    void qc.invalidateQueries({ queryKey: queryKeys.identities });
    void qc.invalidateQueries({ queryKey: queryKeys.identity(ev.identity) });
    void qc.invalidateQueries({ queryKey: queryKeys.identitySecrets(ev.identity) });
    void qc.invalidateQueries({
      predicate: (q) =>
        q.queryKey[0] === queryKeys.machine("")[0] &&
        (q.state.data as MachineDetail | undefined)?.identity === ev.identity,
    });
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

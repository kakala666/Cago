// The open terminals: their tabs, which one shows, and the panel they are in.
// Each tab's session lives in its pane (TerminalDock.tsx); this keeps what
// the tabs show.
import { useQueryClient } from "@tanstack/react-query";
import {
  createContext,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import {
  MachineState,
  queryKeys,
  useApi,
  useStartMachine,
  useUIPrefs,
  type MachineRow,
} from "../../lib/api";

/**
 * Where a tab's session is: waiting for its Machine to start, running, ended
 * (the shell exited, the Machine stopped, the session broke), or never
 * opened because the start failed.
 */
export type Phase = "starting" | "running" | "ended" | "failed";

export interface TerminalTab {
  id: string;
  machine: string;
  phase: Phase;
}

interface State {
  tabs: TerminalTab[];
  active: string | undefined;
  expanded: boolean;
  /** The panel's height in pixels, once the user changed it in this run. */
  height: number | undefined;
}

export interface Terminals extends Omit<State, "height"> {
  /** The panel's height in pixels. */
  height: number;
  /** Opens a terminal on machine in a new tab, starting the machine first if it is not running. */
  open: (machine: string) => void;
  /** Closes a tab, ending its session. */
  close: (id: string) => void;
  select: (id: string) => void;
  setPhase: (id: string, phase: Phase) => void;
  setExpanded: (expanded: boolean) => void;
  setHeight: (height: number) => void;
}

const defaultHeight = 280;
/** How long the height stays unchanged before it is saved, in milliseconds: dragging changes it all along. */
const saveHeightAfter = 300;

const TerminalsContext = createContext<Terminals | null>(null);

/** Is a Machine's state one a start will lead out of? */
function startable(state: MachineState | undefined): boolean {
  return state !== MachineState.MachineRunning && state !== MachineState.MachineStarting;
}

/**
 * Keeps the open terminals for the components below, and toggles their
 * panel on Ctrl+` (also while a terminal has the keys).
 */
export function TerminalsProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const api = useApi();
  const start = useStartMachine();
  const [state, setState] = useState<State>({
    tabs: [],
    active: undefined,
    expanded: false,
    height: undefined,
  });
  const seq = useRef(0);
  // As the UI last left it, from ui.yaml.
  const saved = useUIPrefs().data?.terminalHeight;
  const height = state.height ?? (saved !== undefined && saved > 0 ? saved : defaultHeight);

  // Kept for the next run, once the user stops changing it.
  useEffect(() => {
    if (state.height === undefined) return;
    const h = state.height;
    const timer = setTimeout(() => {
      // Not kept is no reason to bother the user: the next run opens it at the default.
      api.prefs.setTerminalHeight(h).catch(() => undefined);
    }, saveHeightAfter);
    return () => {
      clearTimeout(timer);
    };
  }, [api, state.height]);

  const terminals = useMemo<Terminals>(() => {
    const setPhase = (id: string, phase: Phase) => {
      setState((s) => ({
        ...s,
        tabs: s.tabs.map((t) => (t.id === id ? { ...t, phase } : t)),
      }));
    };
    return {
      ...state,
      height,
      open(machine) {
        seq.current += 1;
        const id = `t${String(seq.current)}`;
        const row = qc
          .getQueryData<MachineRow[]>(queryKeys.machines)
          ?.find((m) => m.name === machine);
        const running = row?.state === MachineState.MachineRunning;
        setState((s) => ({
          ...s,
          tabs: [...s.tabs, { id, machine, phase: running ? "running" : "starting" }],
          active: id,
          expanded: true,
        }));
        // A Machine already starting is waited for: its pane watches its row.
        if (!running && startable(row?.state)) {
          start.mutateAsync(machine).then(
            () => {
              setPhaseIfStarting(id, "running");
            },
            () => {
              setPhaseIfStarting(id, "failed");
            },
          );
        }
      },
      close(id) {
        setState((s) => {
          const i = s.tabs.findIndex((t) => t.id === id);
          const tabs = s.tabs.filter((t) => t.id !== id);
          const active =
            s.active === id ? (tabs[Math.min(i, tabs.length - 1)] ?? tabs.at(-1))?.id : s.active;
          return { ...s, tabs, active };
        });
      },
      select(id) {
        setState((s) => ({ ...s, active: id }));
      },
      setPhase,
      setExpanded(expanded) {
        setState((s) => ({ ...s, expanded }));
      },
      setHeight(height) {
        setState((s) => ({ ...s, height }));
      },
    };

    function setPhaseIfStarting(id: string, phase: Phase) {
      setState((s) => ({
        ...s,
        tabs: s.tabs.map((t) => (t.id === id && t.phase === "starting" ? { ...t, phase } : t)),
      }));
    }
  }, [state, height, qc, start]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        (e.code !== "Backquote" && e.key !== "`") ||
        !e.ctrlKey ||
        e.shiftKey ||
        e.altKey ||
        e.metaKey
      )
        return;
      e.preventDefault();
      e.stopPropagation();
      setState((s) => ({ ...s, expanded: !s.expanded }));
    };
    // Capturing: a terminal with the keys would take it as input.
    window.addEventListener("keydown", onKey, true);
    return () => {
      window.removeEventListener("keydown", onKey, true);
    };
  }, []);

  return <TerminalsContext value={terminals}>{children}</TerminalsContext>;
}

export function useTerminals(): Terminals {
  const t = useContext(TerminalsContext);
  if (t === null) throw new Error("useTerminals outside TerminalsProvider");
  return t;
}

/** What opens a terminal on a Machine, starting it first if needed. */
export function useOpenTerminal(): (machine: string) => void {
  return useTerminals().open;
}

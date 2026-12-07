import { useEffect, useRef } from "react";
import {
  Callout,
  Dock,
  DockPanel,
  EmptyState,
  Note,
  StatusBadge,
  Terminal,
  type DockTab,
  type TerminalScreen,
} from "../../kit";
import {
  MachineState,
  useApi,
  useMachines,
  type TerminalEnd,
  type TerminalSession,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { progressText } from "../machines";
import { useTerminals, type TerminalTab } from "./sessions";

/**
 * The terminals' panel along the bottom of the window: a tab per terminal,
 * any number at once, even several on one Machine. It shows once a terminal
 * is open, or Ctrl+` opens it.
 */
export function TerminalDock() {
  const { t } = useTranslation();
  const terms = useTerminals();
  if (terms.tabs.length === 0 && !terms.expanded) return null;

  const tabs: DockTab[] = terms.tabs.map((tab) => {
    const same = terms.tabs.filter((x) => x.machine === tab.machine);
    const n = same.indexOf(tab) + 1;
    return {
      key: tab.id,
      label: n > 1 ? t("terminal.numbered", { machine: tab.machine, n }) : tab.machine,
      status: <PhaseBadge phase={tab.phase} />,
    };
  });

  return (
    <Dock
      label={t("terminal.label")}
      tabs={tabs}
      activeKey={terms.active}
      onSelect={terms.select}
      onClose={terms.close}
      closeLabel={(tab) => t("terminal.close", { name: tab.label })}
      expanded={terms.expanded}
      onExpandedChange={terms.setExpanded}
      expandLabel={t("terminal.expand")}
      collapseLabel={t("terminal.collapse")}
      height={terms.height}
      onHeightChange={terms.setHeight}
      resizeLabel={t("terminal.resize")}
      empty={t("terminal.empty")}
    >
      {terms.tabs.map((tab) => (
        <DockPanel key={tab.id} tabKey={tab.id} active={tab.id === terms.active}>
          <Pane tab={tab} active={terms.expanded && tab.id === terms.active} />
        </DockPanel>
      ))}
    </Dock>
  );
}

function PhaseBadge({ phase }: { phase: TerminalTab["phase"] }) {
  const { t } = useTranslation();
  switch (phase) {
    case "starting":
      return <StatusBadge tone="busy" label={t("terminal.starting")} />;
    case "ended":
      return <StatusBadge tone="stopped" label={t("terminal.ended")} />;
    case "failed":
      return <StatusBadge tone="error" label={t("terminal.failed")} />;
    default:
      return null;
  }
}

function Pane({ tab, active }: { tab: TerminalTab; active: boolean }) {
  if (tab.phase === "starting" || tab.phase === "failed") return <Starting tab={tab} />;
  return <Session tab={tab} active={active} />;
}

/** A tab whose Machine is starting: how far it has got, or why it failed. */
function Starting({ tab }: { tab: TerminalTab }) {
  const { t } = useTranslation();
  const { setPhase } = useTerminals();
  const row = useMachines().data?.find((m) => m.name === tab.machine);
  const state = row?.state;

  // Started elsewhere (the list, the command line): the session opens.
  useEffect(() => {
    if (tab.phase === "starting" && state === MachineState.MachineRunning) {
      setPhase(tab.id, "running");
    }
  }, [tab.phase, tab.id, state, setPhase]);

  if (tab.phase === "failed") {
    return (
      <Callout tone="error" title={t("terminal.startFailed", { machine: tab.machine })}>
        {row?.failure?.message}
      </Callout>
    );
  }
  const progress = row?.progress ? progressText(row.progress) : undefined;
  return (
    <EmptyState title={t("terminal.startingMachine", { machine: tab.machine })}>
      {progress && <Note tone="busy">{t(progress.key, progress.values)}</Note>}
    </EmptyState>
  );
}

/** A running session: the terminal, its keys and size going to the shell. */
function Session({ tab, active }: { tab: TerminalTab; active: boolean }) {
  const { t } = useTranslation();
  const api = useApi();
  const { setPhase } = useTerminals();
  const session = useRef<TerminalSession | null>(null);
  const ended = tab.phase === "ended";

  // The session ends with the pane: closing the tab ends the shell.
  useEffect(
    () => () => {
      session.current?.close();
      session.current = null;
    },
    [],
  );

  const endText = (e: TerminalEnd): string => {
    if (e.exitCode !== undefined) return t("terminal.exited", { code: e.exitCode });
    if (e.lost) return t("terminal.lost");
    return e.error ?? t("terminal.lost");
  };

  const onReady = (screen: TerminalScreen) => {
    if (ended) return;
    session.current?.close();
    session.current = api.terminals.open(
      tab.machine,
      { columns: screen.columns, rows: screen.rows },
      {
        output: (data) => {
          screen.write(data);
        },
        end: (e) => {
          session.current = null;
          // Dimmed, on a line of its own.
          screen.write(`\r\n\x1b[2m${endText(e)}\x1b[0m\r\n`);
          setPhase(tab.id, "ended");
        },
      },
    );
  };

  return (
    <Terminal
      label={t("terminal.screen", { machine: tab.machine })}
      active={active}
      onReady={onReady}
      onInput={(data) => session.current?.input(data)}
      onResize={(columns, rows) => session.current?.resize({ columns, rows })}
    />
  );
}

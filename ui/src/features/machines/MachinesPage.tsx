import { useState } from "react";
import {
  Button,
  Callout,
  Code,
  DetailPage,
  EmptyState,
  List,
  ListPane,
  ListRow,
  MasterDetail,
  Note,
  RetryIcon,
  SearchField,
  Segmented,
  StartIcon,
  StatusBadge,
  StopIcon,
  TerminalIcon,
} from "../../kit";
import {
  MachineState,
  Operation,
  useMachines,
  useStartMachine,
  useStopMachine,
  type MachineRow,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import {
  failureTitle,
  filterMachines,
  isBusy,
  progressText,
  stateView,
  type StateFilter,
} from "./state";

export interface MachinesPageProps {
  /** The selected Machine's name, from the address. */
  selected: string | undefined;
  onSelect: (name: string) => void;
  /** Opens a terminal on the named Machine, starting it first if needed. */
  onOpenTerminal: (name: string) => void;
}

/** The machine list beside the selected Machine's details. */
export function MachinesPage({ selected, onSelect, onOpenTerminal }: MachinesPageProps) {
  const { t } = useTranslation();
  const machines = useMachines();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<StateFilter>("all");

  const all = machines.data ?? [];
  const shown = filterMachines(all, filter, query);

  let body;
  if (machines.isPending) {
    body = null;
  } else if (machines.isError) {
    body = (
      <Callout tone="error" title={t("machines.loadFailed")}>
        {machines.error.message}
      </Callout>
    );
  } else if (all.length === 0) {
    body = (
      <EmptyState title={t("machines.empty")}>
        <p>{t("machines.emptyHint")}</p>
        <Code>{t("machines.createCommand")}</Code>
      </EmptyState>
    );
  } else if (shown.length === 0) {
    body = <EmptyState title={t("machines.noMatch")} />;
  } else {
    body = (
      <List
        label={t("machines.listLabel")}
        items={shown}
        getKey={(m) => m.name}
        selectedKey={selected}
        onSelect={onSelect}
        renderRow={(m) => <MachineListRow machine={m} onOpenTerminal={onOpenTerminal} />}
      />
    );
  }

  const list = (
    <ListPane
      title={t("machines.title")}
      count={machines.isSuccess ? all.length : undefined}
      toolbar={
        <>
          <SearchField
            label={t("machines.searchLabel")}
            placeholder={t("machines.searchPlaceholder")}
            value={query}
            onChange={setQuery}
          />
          <Segmented
            label={t("machines.filterLabel")}
            value={filter}
            onChange={setFilter}
            options={[
              { value: "all", label: t("machines.filter.all") },
              { value: "running", label: t("machines.filter.running") },
              { value: "notRunning", label: t("machines.filter.notRunning") },
            ]}
          />
        </>
      }
    >
      {body}
    </ListPane>
  );

  return (
    <MasterDetail
      list={list}
      detail={
        <MachineDetail name={selected} machines={machines.data} onOpenTerminal={onOpenTerminal} />
      }
    />
  );
}

function MachineListRow({
  machine: m,
  onOpenTerminal,
}: {
  machine: MachineRow;
  onOpenTerminal: (name: string) => void;
}) {
  const { t } = useTranslation();
  const start = useStartMachine();
  const stop = useStopMachine();
  const state = stateView(m.state);
  const running = m.state === MachineState.MachineRunning;
  const busy = isBusy(m.state) || start.isPending || stop.isPending;
  const progress =
    m.state === MachineState.MachineStarting && m.progress && progressText(m.progress);

  let footer;
  if (m.failure) {
    const title = failureTitle(m.failure);
    footer = (
      <Note
        tone="error"
        title={t(title.key, title.values)}
        action={
          m.failure.operation === Operation.OperationStart && (
            <Button
              variant="quiet"
              icon={<RetryIcon size="sm" />}
              disabled={busy}
              onClick={() => {
                start.mutate(m.name);
              }}
            >
              {t("machines.retry")}
            </Button>
          )
        }
      >
        {m.failure.message}
      </Note>
    );
  } else if (progress) {
    footer = <Note tone="busy">{t(progress.key, progress.values)}</Note>;
  }

  return (
    <ListRow
      title={m.name}
      aside={<StatusBadge tone={state.tone} label={t(state.key)} />}
      details={[
        m.display,
        m.identity && t("machines.identity", { identity: m.identity }),
        m.ports > 0 && t("machines.ports", { count: m.ports }),
      ]}
      footer={footer}
      actions={
        <>
          {running || m.state === MachineState.MachineStopping ? (
            <Button
              variant="quiet"
              icon={<StopIcon size="sm" />}
              disabled={busy}
              onClick={() => {
                stop.mutate(m.name);
              }}
            >
              {t("machines.stop")}
            </Button>
          ) : (
            <Button
              variant="quiet"
              icon={<StartIcon size="sm" />}
              disabled={busy}
              onClick={() => {
                start.mutate(m.name);
              }}
            >
              {t("machines.start")}
            </Button>
          )}
          {/* A Machine not running starts first, its progress shown here and in the terminal's tab. */}
          <Button
            variant="quiet"
            icon={<TerminalIcon size="sm" />}
            disabled={m.state === MachineState.MachineStopping}
            onClick={() => {
              onOpenTerminal(m.name);
            }}
          >
            {t("machines.terminal")}
          </Button>
        </>
      }
    />
  );
}

function MachineDetail({
  name,
  machines,
  onOpenTerminal,
}: {
  name: string | undefined;
  machines: MachineRow[] | undefined;
  onOpenTerminal: (name: string) => void;
}) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("machines.selectHint")} />;
  if (machines === undefined) return null;
  const m = machines.find((x) => x.name === name);
  if (!m) return <EmptyState title={t("machines.notFound", { name })} />;
  const state = stateView(m.state);
  return (
    <DetailPage
      title={m.name}
      subtitle={m.display}
      aside={
        <>
          <StatusBadge tone={state.tone} label={t(state.key)} />
          <Button
            variant="quiet"
            icon={<TerminalIcon size="sm" />}
            disabled={m.state === MachineState.MachineStopping}
            onClick={() => {
              onOpenTerminal(m.name);
            }}
          >
            {t("machines.terminal")}
          </Button>
        </>
      }
    >
      <p>{t("machines.detailLater")}</p>
    </DetailPage>
  );
}

import { useState } from "react";
import {
  Button,
  Callout,
  Code,
  EmptyState,
  List,
  ListPane,
  ListRow,
  MasterDetail,
  Note,
  RetryIcon,
  SearchField,
  Segmented,
  StatusBadge,
} from "../../kit";
import {
  MachineState,
  Operation,
  useMachines,
  useStartMachine,
  type MachineRow,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { StartStopButton, TerminalButton } from "./Actions";
import { MachineDetail } from "./MachineDetail";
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
  const state = stateView(m.state);
  const busy = isBusy(m.state) || start.isPending;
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
          <StartStopButton machine={m} />
          <TerminalButton machine={m} onOpen={onOpenTerminal} />
        </>
      }
    />
  );
}

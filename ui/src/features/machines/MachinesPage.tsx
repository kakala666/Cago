import { useState } from "react";
import {
  AddIcon,
  Button,
  Callout,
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
  useWritesBlocked,
  type MachineRow,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { StartStopButton, TerminalButton } from "./Actions";
import { MachineDetail } from "./MachineDetail";
import { NewMachine } from "./new/NewMachine";
import { Welcome } from "./new/Welcome";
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
  /** Selects a Machine, or none. */
  onSelect: (name: string | undefined) => void;
  /** Opens a terminal on the named Machine, starting it first if needed. */
  onOpenTerminal: (name: string) => void;
  /**
   * The Template the new-machine wizard is open with ("" for a blank
   * Machine); undefined while it is closed.
   */
  newMachine: string | undefined;
  /** Opens the wizard with a Template ("" for none), or closes it (undefined). */
  onNewMachine: (template: string | undefined) => void;
}

/** The machine list beside the selected Machine's details. */
export function MachinesPage({
  selected,
  onSelect,
  onOpenTerminal,
  newMachine,
  onNewMachine,
}: MachinesPageProps) {
  const { t } = useTranslation();
  const machines = useMachines();
  const writesBlocked = useWritesBlocked();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<StateFilter>("all");
  // A Machine deleted with its Secrets left: how to remove them, until dismissed.
  const [leftover, setLeftover] = useState<string | undefined>(undefined);

  const all = machines.data ?? [];
  const shown = filterMachines(all, filter, query);
  const none = machines.isSuccess && all.length === 0;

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
      aside={
        <Button
          icon={<AddIcon size="sm" />}
          disabled={writesBlocked}
          onClick={() => {
            onNewMachine("");
          }}
        >
          {t("machines.new.new")}
        </Button>
      }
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
      {leftover !== undefined && (
        <Callout
          tone="error"
          title={t("machines.delete.secretsLeft")}
          action={
            <Button
              onClick={() => {
                setLeftover(undefined);
              }}
            >
              {t("machines.delete.dismiss")}
            </Button>
          }
        >
          {leftover}
        </Callout>
      )}
      {body}
    </ListPane>
  );

  return (
    <>
      <MasterDetail
        list={list}
        detail={
          none ? (
            <Welcome blocked={writesBlocked} onNewMachine={onNewMachine} />
          ) : (
            <MachineDetail
              name={selected}
              machines={machines.data}
              onOpenTerminal={onOpenTerminal}
              onDeleted={(secretsLeft) => {
                setLeftover(secretsLeft);
                onSelect(undefined);
              }}
            />
          )
        }
      />
      {newMachine !== undefined && (
        <NewMachine
          template={newMachine}
          onClose={() => {
            onNewMachine(undefined);
          }}
          onCreated={(name) => {
            onNewMachine(undefined);
            onSelect(name);
          }}
        />
      )}
    </>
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

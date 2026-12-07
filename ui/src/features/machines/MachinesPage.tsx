import { useState } from "react";
import {
  Callout,
  Code,
  DetailPage,
  EmptyState,
  List,
  ListPane,
  ListRow,
  MasterDetail,
  SearchField,
  Segmented,
  StatusBadge,
} from "../../kit";
import { useMachines, type MachineRow } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { filterMachines, stateView, type StateFilter } from "./state";

export interface MachinesPageProps {
  /** The selected Machine's name, from the address. */
  selected: string | undefined;
  onSelect: (name: string) => void;
}

/** The machine list beside the selected Machine's details. */
export function MachinesPage({ selected, onSelect }: MachinesPageProps) {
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
        renderRow={(m) => <MachineListRow machine={m} />}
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
    <MasterDetail list={list} detail={<MachineDetail name={selected} machines={machines.data} />} />
  );
}

function MachineListRow({ machine: m }: { machine: MachineRow }) {
  const { t } = useTranslation();
  const state = stateView(m.state);
  return (
    <ListRow
      title={m.name}
      aside={<StatusBadge tone={state.tone} label={t(state.key)} />}
      details={[
        m.display,
        m.identity && t("machines.identity", { identity: m.identity }),
        m.ports > 0 && t("machines.ports", { count: m.ports }),
      ]}
    />
  );
}

function MachineDetail({
  name,
  machines,
}: {
  name: string | undefined;
  machines: MachineRow[] | undefined;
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
      aside={<StatusBadge tone={state.tone} label={t(state.key)} />}
    >
      <p>{t("machines.detailLater")}</p>
    </DetailPage>
  );
}

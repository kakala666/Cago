import { useEffect, useState } from "react";
import { Callout, DetailPage, DetailSection, EmptyState, Note, StatusBadge } from "../../kit";
import { MachineState, useMachineDetail, useRunningSince, type MachineRow } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { StartStopButton, TerminalButton } from "./Actions";
import { shownSections } from "./sections";
import { failureTitle, progressText, stateView, uptimeText } from "./state";

export interface MachineDetailProps {
  name: string | undefined;
  machines: MachineRow[] | undefined;
  /** Opens a terminal on the named Machine, starting it first if needed. */
  onOpenTerminal: (name: string) => void;
}

/** The selected Machine as one page: its header, then its sections. */
export function MachineDetail({ name, machines, onOpenTerminal }: MachineDetailProps) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("machines.selectHint")} />;
  if (machines === undefined) return null;
  const m = machines.find((x) => x.name === name);
  if (!m) return <EmptyState title={t("machines.notFound", { name })} />;
  return <Page key={m.name} machine={m} onOpenTerminal={onOpenTerminal} />;
}

function Page({
  machine: m,
  onOpenTerminal,
}: {
  machine: MachineRow;
  onOpenTerminal: (name: string) => void;
}) {
  const { t } = useTranslation();
  const detail = useMachineDetail(m.name);
  const state = stateView(m.state);

  let body;
  let index;
  if (detail.isError) {
    body = (
      <Callout tone="error" title={t("machines.detail.loadFailed")}>
        {detail.error.message}
      </Callout>
    );
  } else if (detail.isSuccess) {
    const props = { machine: m, detail: detail.data };
    const shown = shownSections(props);
    index = shown.map((s) => ({ id: s.id, label: t(s.title) }));
    body = shown.map((s) => (
      <DetailSection
        key={s.id}
        id={s.id}
        title={t(s.title)}
        aside={s.Aside && <s.Aside {...props} />}
      >
        <s.Component {...props} />
      </DetailSection>
    ));
  }

  return (
    <DetailPage
      title={m.name}
      subtitle={m.display}
      aside={<StatusBadge tone={state.tone} label={t(state.key)} />}
      meta={<Meta machine={m} />}
      actions={
        <>
          <StartStopButton machine={m} />
          <TerminalButton machine={m} onOpen={onOpenTerminal} />
        </>
      }
      index={index}
      indexLabel={t("machines.detail.indexLabel")}
    >
      {body}
    </DetailPage>
  );
}

/** Under the title: how far a start has got, why it failed, or how long it runs. */
function Meta({ machine: m }: { machine: MachineRow }) {
  const { t } = useTranslation();
  const since = useRunningSince(m.name);
  const now = useNow(since !== null);
  if (m.failure) {
    const title = failureTitle(m.failure);
    return (
      <Note tone="error" title={t(title.key, title.values)}>
        {m.failure.message}
      </Note>
    );
  }
  const progress =
    m.state === MachineState.MachineStarting && m.progress && progressText(m.progress);
  if (progress) return <Note tone="busy">{t(progress.key, progress.values)}</Note>;
  if (m.state === MachineState.MachineRunning && since !== null) {
    const up = uptimeText(Math.max(0, now - since));
    return t(up.key, up.values);
  }
  return null;
}

/** The time now, updated every half minute while on. */
function useNow(on: boolean): number {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!on) return;
    const timer = setInterval(() => {
      setNow(Date.now());
    }, 30_000);
    return () => {
      clearInterval(timer);
    };
  }, [on]);
  return now;
}

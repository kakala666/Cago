import { useEffect, useState } from "react";
import {
  Button,
  Callout,
  DetailPage,
  DetailSection,
  EditIcon,
  EmptyState,
  Note,
  StatusBadge,
} from "../../kit";
import {
  MachineState,
  Operation,
  StartStage,
  useMachineDetail,
  useRunningSince,
  useWritesBlocked,
  type MachineRow,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { StartStopButton, TerminalButton } from "./Actions";
import { DeleteMachine } from "./DeleteMachine";
import { MachineEditor, type EditStart } from "./edit";
import { shownSections } from "./sections";
import { failureTitle, progressText, stateView, uptimeText } from "./state";

export interface MachineDetailProps {
  name: string | undefined;
  machines: MachineRow[] | undefined;
  /** Opens a terminal on the named Machine, starting it first if needed. */
  onOpenTerminal: (name: string) => void;
  /**
   * The Machine was deleted; secretsLeft says how to remove the Secrets it
   * left, if it could not.
   */
  onDeleted: (secretsLeft?: string) => void;
}

/** The selected Machine as one page: its header, then its sections. */
export function MachineDetail({ name, machines, onOpenTerminal, onDeleted }: MachineDetailProps) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("machines.selectHint")} />;
  if (machines === undefined) return null;
  const m = machines.find((x) => x.name === name);
  if (!m) return <EmptyState title={t("machines.notFound", { name })} />;
  return <Page key={m.name} machine={m} onOpenTerminal={onOpenTerminal} onDeleted={onDeleted} />;
}

function Page({
  machine: m,
  onOpenTerminal,
  onDeleted,
}: {
  machine: MachineRow;
  onOpenTerminal: (name: string) => void;
  onDeleted: (secretsLeft?: string) => void;
}) {
  const { t } = useTranslation();
  const detail = useMachineDetail(m.name);
  const writesBlocked = useWritesBlocked();
  const state = stateView(m.state);
  // Set while the settings are being edited, in the same column.
  const [editing, setEditing] = useState<EditStart | null>(null);

  let body;
  let index;
  if (detail.isSuccess && editing !== null) {
    body = (
      <MachineEditor
        machine={m}
        start={editing}
        onDone={() => {
          setEditing(null);
        }}
      />
    );
  } else if (detail.isError) {
    body = (
      <Callout tone="error" title={t("machines.detail.loadFailed")}>
        {detail.error.message}
      </Callout>
    );
  } else if (detail.isSuccess) {
    const props = { machine: m, detail: detail.data };
    const shown = shownSections(props);
    index = [
      ...shown.map((s) => ({ id: s.id, label: t(s.title) })),
      { id: "delete", label: t("machines.delete.section") },
    ];
    body = (
      <>
        {shown.map((s) => (
          <DetailSection
            key={s.id}
            id={s.id}
            title={t(s.title)}
            aside={s.Aside && <s.Aside {...props} />}
          >
            <s.Component {...props} />
          </DetailSection>
        ))}
        {/* Last, away from the actions used every day. */}
        <DetailSection id="delete" title={t("machines.delete.section")}>
          <DeleteMachine name={m.name} disabled={writesBlocked} onDeleted={onDeleted} />
        </DetailSection>
      </>
    );
  }

  return (
    <DetailPage
      title={m.name}
      subtitle={m.display}
      aside={<StatusBadge tone={state.tone} label={t(state.key)} />}
      meta={
        <Meta
          machine={m}
          onEditScripts={
            editing === null && detail.isSuccess && !writesBlocked
              ? () => {
                  setEditing({ view: "yaml", focus: "provisionScripts" });
                }
              : undefined
          }
        />
      }
      actions={
        <>
          {editing === null && (
            <Button
              icon={<EditIcon size="sm" />}
              disabled={!detail.isSuccess || writesBlocked}
              onClick={() => {
                setEditing({ view: "form" });
              }}
            >
              {t("machines.edit.edit")}
            </Button>
          )}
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
function Meta({
  machine: m,
  onEditScripts,
}: {
  machine: MachineRow;
  /** Opens the init scripts to edit; given while they can be. */
  onEditScripts?: () => void;
}) {
  const { t } = useTranslation();
  // cagod's word, or, from an older cagod, when the UI saw it start.
  const seen = useRunningSince(m.name);
  const since = m.started ?? seen;
  const now = useNow(since !== null);
  if (m.failure) {
    const title = failureTitle(m.failure);
    const inScripts =
      m.failure.operation === Operation.OperationStart &&
      m.failure.stage === StartStage.StageProvisioning;
    return (
      <Note
        tone="error"
        title={t(title.key, title.values)}
        action={
          inScripts &&
          onEditScripts && (
            <Button variant="quiet" icon={<EditIcon size="sm" />} onClick={onEditScripts}>
              {t("machines.edit.editScripts")}
            </Button>
          )
        }
      >
        {m.failure.message}
      </Note>
    );
  }
  const progress =
    m.state === MachineState.MachineStarting && m.progress && progressText(m.progress);
  if (progress) return <Note tone="busy">{t(progress.key, progress.values)}</Note>;
  if (m.state !== MachineState.MachineRunning) return null;
  if (since === null) return t("machines.uptime.unknown");
  const up = uptimeText(Math.max(0, now - since));
  return t(up.key, up.values);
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

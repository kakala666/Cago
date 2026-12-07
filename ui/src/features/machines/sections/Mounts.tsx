import { CellGroup, CellStack, Note, Table, Tag } from "../../../kit";
import { SyncPhase, type MountSync } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import type { MachineSection, SectionProps } from "./types";

function Mounts({ detail }: SectionProps) {
  const { t } = useTranslation();
  return (
    <Table
      label={t("machines.sections.mounts")}
      rows={detail.mounts}
      getKey={(m) => m.target}
      columns={[
        { key: "host", header: t("machines.mounts.host"), mono: true, cell: (m) => m.host },
        { key: "target", header: t("machines.mounts.target"), mono: true, cell: (m) => m.target },
        {
          key: "how",
          header: t("machines.mounts.how"),
          grow: true,
          cell: (m) => (
            <CellStack>
              <CellGroup>
                <Tag>{m.sync ? t("machines.mounts.synced") : t("machines.mounts.shared")}</Tag>
                <Tag>
                  {m.writable ? t("machines.mounts.writable") : t("machines.mounts.readOnly")}
                </Tag>
                {m.fromIdentity && <Tag>{t("machines.mounts.fromIdentity")}</Tag>}
              </CellGroup>
              {m.sync && m.syncStatus && <SyncStatus sync={m.syncStatus} />}
            </CellStack>
          ),
        },
      ]}
    />
  );
}

/** How a synced Mount's sync goes: its progress, done, or why it stopped; and what it could not settle. */
function SyncStatus({ sync: s }: { sync: MountSync }) {
  const { t } = useTranslation();
  const conflicts = s.conflicts ?? [];
  const problems = s.problems ?? [];
  let status;
  switch (s.phase) {
    case SyncPhase.SyncFailed:
      status = (
        <Note tone="error" title={t("machines.mounts.sync.failed")}>
          {s.message ?? ""}
        </Note>
      );
      break;
    case SyncPhase.SyncSynced:
      status = <span>{t("machines.mounts.sync.synced")}</span>;
      break;
    case SyncPhase.SyncSyncing:
      status = (
        <Note tone="busy">
          {s.total > 0
            ? t("machines.mounts.sync.syncingOf", { done: s.done, total: s.total })
            : t("machines.mounts.sync.syncing")}
        </Note>
      );
      break;
    default:
      status = <Note tone="busy">{t("machines.mounts.sync.connecting")}</Note>;
  }
  return (
    <>
      {status}
      {conflicts.length > 0 && (
        <span>{t("machines.mounts.sync.conflicts", { paths: conflicts.join(", ") })}</span>
      )}
      {problems.length > 0 && (
        <span>{t("machines.mounts.sync.problems", { paths: problems.join(", ") })}</span>
      )}
    </>
  );
}

export const mounts: MachineSection = {
  id: "mounts",
  title: "machines.sections.mounts",
  Component: Mounts,
  shown: ({ detail }) => detail.mounts.length > 0,
};

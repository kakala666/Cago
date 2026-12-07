import { useState } from "react";
import { Button, Callout, CellGroup, ConfirmDialog, Dialog, Table, TextField } from "../../../kit";
import {
  MachineState,
  useSnapshotOperation,
  useSnapshots,
  type MachineRow,
} from "../../../lib/api";
import { formatDateTime } from "../../../lib/format";
import { useTranslation } from "../../../lib/i18n";
import type { MachineSection, SectionProps } from "./types";

/**
 * Why the Machine's Snapshots cannot change now, as cagod rules: only a
 * stopped Machine's, and only once it has a disk.
 */
function blockedKey(m: MachineRow) {
  switch (m.state) {
    case MachineState.MachineStopped:
      return undefined;
    case MachineState.MachineNotCreated:
      return "machines.snapshots.startFirst" as const;
    default:
      return "machines.snapshots.stopFirst" as const;
  }
}

interface Confirming {
  op: "restore" | "delete";
  snapshot: string;
}

function Snapshots({ machine: m, detail }: SectionProps) {
  const { t, i18n } = useTranslation();
  const list = useSnapshots(m.name);
  const restore = useSnapshotOperation(m.name, "restore");
  const remove = useSnapshotOperation(m.name, "delete");
  const [confirming, setConfirming] = useState<Confirming | undefined>(undefined);
  const [restored, setRestored] = useState<string | undefined>(undefined);
  const blocked = blockedKey(m);
  const synced = detail.mounts.some((x) => x.sync);

  function ask(op: Confirming["op"], snapshot: string) {
    restore.reset();
    remove.reset();
    setConfirming({ op, snapshot });
  }

  let body;
  if (list.isError) {
    body = (
      <Callout tone="error" title={t("machines.snapshots.loadFailed")}>
        {list.error.message}
      </Callout>
    );
  } else if (list.isSuccess && list.data.length === 0) {
    body = <p>{t("machines.snapshots.none")}</p>;
  } else if (list.isSuccess) {
    body = (
      <Table
        label={t("machines.sections.snapshots")}
        rows={list.data}
        getKey={(x) => x.name}
        columns={[
          { key: "name", header: t("machines.snapshots.name"), mono: true, cell: (x) => x.name },
          {
            key: "created",
            header: t("machines.snapshots.created"),
            grow: true,
            cell: (x) =>
              x.created > 0
                ? formatDateTime(x.created, i18n.language)
                : t("machines.snapshots.createdUnknown"),
          },
          {
            key: "actions",
            header: t("machines.snapshots.actions"),
            cell: (x) => (
              <CellGroup>
                <Button
                  variant="quiet"
                  disabled={blocked !== undefined}
                  onClick={() => {
                    ask("restore", x.name);
                  }}
                >
                  {t("machines.snapshots.restore")}
                </Button>
                <Button
                  variant="quiet"
                  disabled={blocked !== undefined}
                  onClick={() => {
                    ask("delete", x.name);
                  }}
                >
                  {t("machines.snapshots.delete")}
                </Button>
              </CellGroup>
            ),
          },
        ]}
      />
    );
  }

  const op = confirming?.op === "delete" ? remove : restore;
  const close = () => {
    setConfirming(undefined);
  };
  return (
    <>
      {blocked && <p>{t(blocked)}</p>}
      {restored !== undefined && (
        <p role="status">
          {t("machines.snapshots.restored", { snapshot: restored })}
          {synced && ` ${t("machines.snapshots.restoredSync")}`}
        </p>
      )}
      {body}
      <ConfirmDialog
        open={confirming !== undefined}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={
          confirming?.op === "delete"
            ? t("machines.snapshots.deleteTitle", { snapshot: confirming.snapshot })
            : t("machines.snapshots.restoreTitle", {
                machine: m.name,
                snapshot: confirming?.snapshot ?? "",
              })
        }
        confirmLabel={
          confirming?.op === "delete"
            ? t("machines.snapshots.delete")
            : t("machines.snapshots.restore")
        }
        cancelLabel={t("machines.snapshots.cancel")}
        busy={op.isPending}
        error={op.error?.message}
        onConfirm={() => {
          if (confirming === undefined) return;
          const { snapshot } = confirming;
          op.mutate(snapshot, {
            onSuccess: () => {
              close();
              setRestored(confirming.op === "restore" ? snapshot : undefined);
            },
          });
        }}
      >
        {confirming?.op === "delete" ? (
          <p>{t("machines.snapshots.deleteWhat")}</p>
        ) : (
          <>
            <p>{t("machines.snapshots.restoreLoses")}</p>
            <p>{t("machines.snapshots.restoreKeeps")}</p>
            {synced && <p>{t("machines.snapshots.restoreSync")}</p>}
          </>
        )}
      </ConfirmDialog>
    </>
  );
}

/** Beside the title: taking a Snapshot, named in a dialog. */
function TakeSnapshot({ machine: m }: SectionProps) {
  const { t } = useTranslation();
  const create = useSnapshotOperation(m.name, "create");
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const fieldError = create.error?.field === "name" ? create.error.message : undefined;
  return (
    <>
      <Button
        disabled={blockedKey(m) !== undefined}
        onClick={() => {
          create.reset();
          setName("");
          setOpen(true);
        }}
      >
        {t("machines.snapshots.take")}
      </Button>
      <Dialog
        open={open}
        onOpenChange={setOpen}
        title={t("machines.snapshots.takeTitle", { machine: m.name })}
        description={t("machines.snapshots.takeWhat")}
        submitLabel={t("machines.snapshots.take")}
        cancelLabel={t("machines.snapshots.cancel")}
        busy={create.isPending}
        error={create.isError && fieldError === undefined ? create.error.message : undefined}
        onSubmit={() => {
          create.mutate(name.trim(), {
            onSuccess: () => {
              setOpen(false);
            },
          });
        }}
      >
        <TextField
          label={t("machines.snapshots.name")}
          description={t("machines.snapshots.nameHint")}
          value={name}
          mono
          onChange={(v) => {
            setName(v);
            if (create.isError) create.reset();
          }}
          error={fieldError}
          disabled={create.isPending}
        />
      </Dialog>
    </>
  );
}

export const snapshots: MachineSection = {
  id: "snapshots",
  title: "machines.sections.snapshots",
  Component: Snapshots,
  Aside: TakeSnapshot,
};

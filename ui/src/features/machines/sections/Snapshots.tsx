import { useState } from "react";
import {
  Button,
  Callout,
  CellGroup,
  ConfirmDialog,
  Dialog,
  Table,
  TextField,
  useToast,
} from "../../../kit";
import {
  MachineState,
  useSnapshotOperation,
  useSnapshots,
  useTakeSnapshot,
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
            cell: (x) =>
              x.created > 0
                ? formatDateTime(x.created, i18n.language)
                : t("machines.snapshots.createdUnknown"),
          },
          {
            key: "note",
            header: t("machines.snapshots.note"),
            grow: true,
            cell: (x) => x.note ?? "",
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

/** The codes of a Snapshot taken whose note was not kept. */
const noteLostCodes = ["snapshot-note", "note-not-saved"];

/** Beside the title: taking a Snapshot, named and noted in a dialog. */
function TakeSnapshot({ machine: m }: SectionProps) {
  const { t } = useTranslation();
  const create = useTakeSnapshot(m.name);
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const err = create.error;
  const noteLost = err !== null && noteLostCodes.includes(err.code);
  const nameError = err?.field === "name" ? err.message : undefined;
  const noteError = err?.field === "note" ? err.message : undefined;
  const edited = () => {
    if (create.isError) create.reset();
  };
  return (
    <>
      <Button
        disabled={blockedKey(m) !== undefined}
        onClick={() => {
          create.reset();
          setName("");
          setNote("");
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
        error={
          create.isError && !noteLost && nameError === undefined && noteError === undefined
            ? create.error.message
            : undefined
        }
        onSubmit={() => {
          create.mutate(
            { name: name.trim(), note },
            {
              onSuccess: () => {
                setOpen(false);
              },
              // Taken all the same: the dialog has done its part.
              onError: (e) => {
                if (!noteLostCodes.includes(e.code)) return;
                setOpen(false);
                toast({
                  title: t("machines.snapshots.noteLost"),
                  description: e.message,
                  tone: "error",
                });
              },
            },
          );
        }}
      >
        <TextField
          label={t("machines.snapshots.name")}
          description={t("machines.snapshots.nameHint")}
          value={name}
          mono
          onChange={(v) => {
            setName(v);
            edited();
          }}
          error={nameError}
          disabled={create.isPending}
        />
        <TextField
          label={t("machines.snapshots.note")}
          description={t("machines.snapshots.noteHint")}
          value={note}
          onChange={(v) => {
            setNote(v);
            edited();
          }}
          error={noteError}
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

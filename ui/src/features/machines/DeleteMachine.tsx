import { useState } from "react";
import { Button, ConfirmDialog, DeleteIcon, FieldHint, useToast } from "../../kit";
import { ApiError, useDeleteMachine } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";

/**
 * Deleting a Machine, after saying what goes (its disk, Snapshots, Secrets
 * and proxy password) and what stays (the host folders it mounts).
 */
export function DeleteMachine({
  name,
  disabled,
  onDeleted,
}: {
  name: string;
  disabled: boolean;
  /** It was deleted; secretsLeft says how to remove the Secrets it left, if any. */
  onDeleted: (secretsLeft?: string) => void;
}) {
  const { t } = useTranslation();
  const toast = useToast();
  const remove = useDeleteMachine();
  const [open, setOpen] = useState(false);

  // The event of its deletion takes the page away before the call returns:
  // what follows is done on the promise, not on callbacks of the page.
  async function confirm() {
    try {
      await remove.mutateAsync(name);
      toast({ title: t("machines.delete.deleted", { name }) });
      onDeleted();
    } catch (err) {
      // Any other failure stays in the dialog, to retry.
      if (err instanceof ApiError && err.code === "secrets-left") onDeleted(err.message);
    }
  }

  return (
    <>
      <FieldHint>{t("machines.delete.sectionText")}</FieldHint>
      <div>
        <Button
          variant="danger"
          icon={<DeleteIcon size="sm" />}
          disabled={disabled}
          onClick={() => {
            remove.reset();
            setOpen(true);
          }}
        >
          {t("machines.delete.delete")}
        </Button>
      </div>
      <ConfirmDialog
        open={open}
        onOpenChange={(o) => {
          if (!o) setOpen(false);
        }}
        title={t("machines.delete.title", { name })}
        confirmLabel={t("machines.delete.confirm")}
        cancelLabel={t("machines.delete.cancel")}
        busy={remove.isPending}
        error={remove.error?.code === "secrets-left" ? undefined : remove.error?.message}
        onConfirm={() => void confirm()}
      >
        <p>{t("machines.delete.disk")}</p>
        <p>{t("machines.delete.secrets")}</p>
        <p>{t("machines.delete.folders")}</p>
      </ConfirmDialog>
    </>
  );
}

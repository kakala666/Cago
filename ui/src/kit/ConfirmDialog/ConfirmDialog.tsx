import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Button } from "../Button/Button";
import s from "./ConfirmDialog.module.css";

export interface ConfirmDialogProps {
  open: boolean;
  title: string;
  description?: string;
  /** What confirming does, e.g. "Discard changes". */
  confirmLabel: string;
  cancelLabel: string;
  onConfirm: () => void;
  /** Also when the dialog is dismissed with Escape. */
  onCancel: () => void;
}

/** Asks the user to confirm something that cannot be undone. */
export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  cancelLabel,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  return (
    <AlertDialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
    >
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={s.backdrop} />
        <AlertDialog.Popup className={s.popup}>
          <AlertDialog.Title className={s.title}>{title}</AlertDialog.Title>
          {description && (
            <AlertDialog.Description className={s.description}>
              {description}
            </AlertDialog.Description>
          )}
          <div className={s.actions}>
            <Button onClick={onCancel}>{cancelLabel}</Button>
            <Button variant="primary" onClick={onConfirm}>
              {confirmLabel}
            </Button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}

import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import type { ReactNode } from "react";
import { Button } from "../Button/Button";
import { cx } from "../cx";
import { Note } from "../Notice/Notice";
import s from "./Dialog.module.css";

interface CommonProps {
  open: boolean;
  /** Called with false when the user cancels: Cancel, Escape, or a click outside. */
  onOpenChange: (open: boolean) => void;
  title: string;
  cancelLabel: string;
  /** While the action runs: it cannot be started again. */
  busy?: boolean;
  /** Why the action failed, in the dialog, so that the user can try again. */
  error?: string;
}

export interface DialogProps extends CommonProps {
  /** Says what the dialog is for, under the title. */
  description?: ReactNode;
  /** The fields to fill in. */
  children?: ReactNode;
  submitLabel: string;
  /** The form is submitted, with its button or Enter in a field. */
  onSubmit: () => void;
  /** Another way out, before the submit button, as going back a step. */
  secondary?: { label: string; onClick: () => void };
  /** Wider, for a form with sections, as a wizard's. */
  wide?: boolean;
}

/** A small form over the page, as for naming something to create. */
export function Dialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  submitLabel,
  cancelLabel,
  onSubmit,
  busy,
  error,
  secondary,
  wide = false,
}: DialogProps) {
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={s.backdrop} />
        <BaseDialog.Viewport className={s.viewport}>
          <BaseDialog.Popup className={cx(s.popup, wide && s.wide)}>
            <form
              className={s.form}
              onSubmit={(e) => {
                e.preventDefault();
                if (!busy) onSubmit();
              }}
            >
              <BaseDialog.Title className={s.title}>{title}</BaseDialog.Title>
              {description && (
                <BaseDialog.Description className={s.description} render={<div />}>
                  {description}
                </BaseDialog.Description>
              )}
              {children}
              {error && <Note tone="error">{error}</Note>}
              <div className={s.actions}>
                <Button
                  onClick={() => {
                    onOpenChange(false);
                  }}
                >
                  {cancelLabel}
                </Button>
                {secondary && (
                  <Button disabled={busy} onClick={secondary.onClick}>
                    {secondary.label}
                  </Button>
                )}
                <Button type="submit" variant="primary" disabled={busy}>
                  {submitLabel}
                </Button>
              </div>
            </form>
          </BaseDialog.Popup>
        </BaseDialog.Viewport>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

export interface InfoDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  closeLabel: string;
  children: ReactNode;
}

/** Something to read over the page, with nothing to do but close it. */
export function InfoDialog({ open, onOpenChange, title, closeLabel, children }: InfoDialogProps) {
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className={s.backdrop} />
        <BaseDialog.Viewport className={s.viewport}>
          <BaseDialog.Popup className={s.popup}>
            <div className={s.form}>
              <BaseDialog.Title className={s.title}>{title}</BaseDialog.Title>
              {children}
              <div className={s.actions}>
                <Button
                  onClick={() => {
                    onOpenChange(false);
                  }}
                >
                  {closeLabel}
                </Button>
              </div>
            </div>
          </BaseDialog.Popup>
        </BaseDialog.Viewport>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}

export interface ConfirmDialogProps extends CommonProps {
  /** What the action does and what it cannot undo. */
  children: ReactNode;
  confirmLabel: string;
  /** danger, by default: the action destroys something. */
  tone?: "danger" | "default";
  onConfirm: () => void;
}

/**
 * Asks before an action that cannot be undone, saying what it does. It
 * stays open while the action runs and shows why it failed; whoever opened
 * it closes it once the action is done.
 */
export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  children,
  confirmLabel,
  cancelLabel,
  tone = "danger",
  onConfirm,
  busy,
  error,
}: ConfirmDialogProps) {
  return (
    <AlertDialog.Root open={open} onOpenChange={onOpenChange}>
      <AlertDialog.Portal>
        <AlertDialog.Backdrop className={s.backdrop} />
        <AlertDialog.Viewport className={s.viewport}>
          <AlertDialog.Popup className={s.popup}>
            <div className={s.form}>
              <AlertDialog.Title className={s.title}>{title}</AlertDialog.Title>
              <AlertDialog.Description className={s.description} render={<div />}>
                {children}
              </AlertDialog.Description>
              {error && <Note tone="error">{error}</Note>}
              <div className={s.actions}>
                <Button
                  onClick={() => {
                    onOpenChange(false);
                  }}
                >
                  {cancelLabel}
                </Button>
                <Button
                  variant={tone === "danger" ? "danger" : "primary"}
                  disabled={busy}
                  onClick={onConfirm}
                >
                  {confirmLabel}
                </Button>
              </div>
            </div>
          </AlertDialog.Popup>
        </AlertDialog.Viewport>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  );
}

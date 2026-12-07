import type { ReactNode } from "react";
import s from "./EditBar.module.css";

export interface EditBarProps {
  /** Says what state the edit is in, e.g. that there are unsaved changes. */
  status?: ReactNode;
  /** The edit's actions, such as cancel and save. */
  children: ReactNode;
  /** Names the bar for screen readers. */
  label: string;
}

/** The actions of an edit, stuck to the bottom of the page so they are always in reach. */
export function EditBar({ status, children, label }: EditBarProps) {
  return (
    <div className={s.bar} role="toolbar" aria-label={label}>
      <div className={s.status}>{status}</div>
      <div className={s.actions}>{children}</div>
    </div>
  );
}

import type { ReactNode } from "react";
import { BusyIcon, ErrorIcon, WarningIcon } from "../icons";
import s from "./Notice.module.css";

export interface CalloutProps {
  tone: "warning" | "error";
  title: string;
  children?: ReactNode;
  /** A control to do something about it, at the end. */
  action?: ReactNode;
}

/** A notice that needs the user's attention, with what to do about it. */
export function Callout({ tone, title, children, action }: CalloutProps) {
  const Icon = tone === "error" ? ErrorIcon : WarningIcon;
  return (
    <div className={s.callout} data-tone={tone} role={tone === "error" ? "alert" : "status"}>
      <span className={s.icon}>
        <Icon />
      </span>
      <div className={s.body}>
        <p className={s.title}>{title}</p>
        {children && <div className={s.text}>{children}</div>}
      </div>
      {action && <div className={s.action}>{action}</div>}
    </div>
  );
}

export interface NoteProps {
  /** busy: something under way; error: something failed. */
  tone: "busy" | "error";
  /** For an error, what failed; shown before the text. */
  title?: string;
  children: ReactNode;
  /** A control to do something about it, such as retrying. */
  action?: ReactNode;
}

/** A short line inside a row or panel: progress under way, or what failed and why. */
export function Note({ tone, title, children, action }: NoteProps) {
  const Icon = tone === "error" ? ErrorIcon : BusyIcon;
  return (
    <div className={s.note} data-tone={tone} role={tone === "error" ? "alert" : "status"}>
      <span className={s.noteIcon}>
        <Icon size="sm" />
      </span>
      <span className={s.noteText}>
        {title && <span className={s.noteTitle}>{title}</span>}
        {children}
      </span>
      {action}
    </div>
  );
}

export interface EmptyStateProps {
  title: string;
  children?: ReactNode;
}

/** What fills a pane that has nothing to show yet. */
export function EmptyState({ title, children }: EmptyStateProps) {
  return (
    <div className={s.empty}>
      <p className={s.emptyTitle}>{title}</p>
      {children && <div className={s.emptyText}>{children}</div>}
    </div>
  );
}

/** A path, command or other text to be read character by character. */
export function Code({ children }: { children: ReactNode }) {
  return <code className={s.code}>{children}</code>;
}

/** Lines of code, such as a script, kept as written. */
export function CodeBlock({ label, children }: { label?: string; children: ReactNode }) {
  return (
    <pre className={s.block} aria-label={label}>
      {children}
    </pre>
  );
}

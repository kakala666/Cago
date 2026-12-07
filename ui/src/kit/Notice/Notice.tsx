import type { ReactNode } from "react";
import { ErrorIcon, WarningIcon } from "../icons";
import s from "./Notice.module.css";

export interface CalloutProps {
  tone: "warning" | "error";
  title: string;
  children?: ReactNode;
}

/** A notice that needs the user's attention, with what to do about it. */
export function Callout({ tone, title, children }: CalloutProps) {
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

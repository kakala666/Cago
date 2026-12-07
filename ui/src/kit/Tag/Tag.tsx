import type { ReactNode } from "react";
import s from "./Tag.module.css";

export interface TagProps {
  /** neutral: a plain property; accent: worth noticing; warning: not as asked. */
  tone?: "neutral" | "accent" | "warning";
  children: ReactNode;
}

/** A short label marking a property of something, as "read-only". */
export function Tag({ tone = "neutral", children }: TagProps) {
  return (
    <span className={s.tag} data-tone={tone}>
      {children}
    </span>
  );
}

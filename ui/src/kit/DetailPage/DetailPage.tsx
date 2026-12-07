import type { ReactNode } from "react";
import s from "./DetailPage.module.css";

export interface DetailPageProps {
  title: string;
  subtitle?: string;
  /** Next to the title, e.g. a status. */
  aside?: ReactNode;
  children?: ReactNode;
}

/** The right column: the selected item as one page of sections. */
export function DetailPage({ title, subtitle, aside, children }: DetailPageProps) {
  return (
    <article className={s.page} aria-label={title}>
      <header className={s.header}>
        <div className={s.heading}>
          <h2 className={s.title}>{title}</h2>
          {aside}
        </div>
        {subtitle && <p className={s.subtitle}>{subtitle}</p>}
      </header>
      {children && <div className={s.body}>{children}</div>}
    </article>
  );
}

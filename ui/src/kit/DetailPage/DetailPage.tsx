import { useId, type ReactNode } from "react";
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

export interface DetailSectionProps {
  title: string;
  /** Next to the title, e.g. an action. */
  aside?: ReactNode;
  children?: ReactNode;
}

/** One section of a detail page, a landmark named by its title. */
export function DetailSection({ title, aside, children }: DetailSectionProps) {
  const id = useId();
  return (
    <section className={s.section} aria-labelledby={id}>
      <div className={s.sectionHeading}>
        <h3 id={id} className={s.sectionTitle}>
          {title}
        </h3>
        {aside}
      </div>
      <div className={s.sectionBody}>{children}</div>
    </section>
  );
}

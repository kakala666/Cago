import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import s from "./DetailPage.module.css";

/** An entry of a detail page's section index: a section's id and title. */
export interface DetailIndexEntry {
  id: string;
  label: string;
}

export interface DetailPageProps {
  title: string;
  subtitle?: string;
  /** Next to the title, e.g. a status. */
  aside?: ReactNode;
  /** Short facts under the title, e.g. how long it runs. */
  meta?: ReactNode;
  /** The page's main actions, at the end of its header. */
  actions?: ReactNode;
  /**
   * The section index, stuck to the top while the page scrolls: each entry
   * jumps to the DetailSection of its id, and the one in view is marked.
   */
  index?: DetailIndexEntry[];
  /** What the index is called, for screen readers. */
  indexLabel?: string;
  children?: ReactNode;
}

/** The right column: the selected item as one page of sections. */
export function DetailPage({
  title,
  subtitle,
  aside,
  meta,
  actions,
  index,
  indexLabel,
  children,
}: DetailPageProps) {
  const page = useRef<HTMLElement>(null);
  const ids = index?.map((e) => e.id).join(" ") ?? "";
  const [active, setActive] = useState<string | undefined>(undefined);
  const current = index?.some((e) => e.id === active) ? active : index?.[0]?.id;

  // The section in view: the first whose top is in the upper third.
  useEffect(() => {
    const root = page.current;
    if (root === null || ids === "" || typeof IntersectionObserver === "undefined") return;
    const order = ids.split(" ");
    const seen = new Set<string>();
    const observer = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          const id = (e.target as HTMLElement).dataset.section ?? "";
          if (e.isIntersecting) seen.add(id);
          else seen.delete(id);
        }
        const first = order.find((id) => seen.has(id));
        if (first !== undefined) setActive(first);
      },
      { rootMargin: "0px 0px -66% 0px" },
    );
    for (const el of root.querySelectorAll<HTMLElement>("[data-section]")) observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [ids]);

  function jump(id: string) {
    setActive(id);
    const sections = page.current?.querySelectorAll<HTMLElement>("[data-section]") ?? [];
    [...sections]
      .find((el) => el.dataset.section === id)
      ?.scrollIntoView({ block: "start", behavior: "smooth" });
  }

  return (
    <article ref={page} className={s.page} aria-label={title}>
      <header className={s.header}>
        <div className={s.heading}>
          <h2 className={s.title}>{title}</h2>
          {aside}
          {actions && <div className={s.actions}>{actions}</div>}
        </div>
        {subtitle && <p className={s.subtitle}>{subtitle}</p>}
        {meta && <div className={s.meta}>{meta}</div>}
      </header>
      {index && index.length > 0 && (
        <nav className={s.index} aria-label={indexLabel}>
          {index.map((e) => (
            <a
              key={e.id}
              href={`#${e.id}`}
              className={s.indexLink}
              aria-current={e.id === current ? "location" : undefined}
              onClick={(ev) => {
                ev.preventDefault();
                jump(e.id);
              }}
            >
              {e.label}
            </a>
          ))}
        </nav>
      )}
      {children && <div className={s.body}>{children}</div>}
    </article>
  );
}

export interface DetailSectionProps {
  title: string;
  /** Names the section for its page's index. */
  id?: string;
  /** Next to the title, e.g. an action. */
  aside?: ReactNode;
  children?: ReactNode;
}

/** One section of a detail page, a landmark named by its title. */
export function DetailSection({ title, id, aside, children }: DetailSectionProps) {
  const titleId = useId();
  return (
    <section className={s.section} aria-labelledby={titleId} data-section={id}>
      <div className={s.sectionHeading}>
        <h3 id={titleId} className={s.sectionTitle}>
          {title}
        </h3>
        {aside}
      </div>
      <div className={s.sectionBody}>{children}</div>
    </section>
  );
}

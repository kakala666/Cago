import type { ReactNode } from "react";
import s from "./ListPane.module.css";

export interface ListPaneProps {
  title: string;
  /** How many items there are, shown next to the title. */
  count?: number;
  /** Next to the title, e.g. an action. */
  aside?: ReactNode;
  /** Below the title: search, filters. */
  toolbar?: ReactNode;
  children: ReactNode;
}

/** The middle column: a titled, scrolling list with its search and filters. */
export function ListPane({ title, count, aside, toolbar, children }: ListPaneProps) {
  return (
    <section className={s.pane} aria-label={title}>
      <header className={s.header}>
        <h1 className={s.title}>
          {title}
          {count !== undefined && <span className={s.count}>{count}</span>}
        </h1>
        {aside}
      </header>
      {toolbar && <div className={s.toolbar}>{toolbar}</div>}
      <div className={s.body}>{children}</div>
    </section>
  );
}

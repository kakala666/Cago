import type { ReactNode } from "react";
import s from "./Facts.module.css";

export interface Fact {
  label: string;
  value: ReactNode;
}

export interface FactsProps {
  items: Fact[];
}

/** Labelled values, one per line: a description list. */
export function Facts({ items }: FactsProps) {
  return (
    <dl className={s.facts}>
      {items.map((f) => (
        <div key={f.label} className={s.fact}>
          <dt className={s.label}>{f.label}</dt>
          <dd className={s.value}>{f.value}</dd>
        </div>
      ))}
    </dl>
  );
}

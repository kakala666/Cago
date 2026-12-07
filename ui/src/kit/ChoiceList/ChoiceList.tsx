import { useId, type ReactNode } from "react";
import s from "./ChoiceList.module.css";

export interface Choice<V extends string> {
  value: V;
  title: string;
  /** What choosing it means, under its title. */
  description?: ReactNode;
  /** Beside its title, as a tag. */
  aside?: ReactNode;
}

export interface ChoiceListProps<V extends string> {
  /** Names the group for screen readers. */
  label: string;
  choices: readonly Choice<V>[];
  value: V;
  onChange: (value: V) => void;
}

/** One of a few described choices, each a card with a radio button. */
export function ChoiceList<V extends string>({
  label,
  choices,
  value,
  onChange,
}: ChoiceListProps<V>) {
  const name = useId();
  return (
    <div role="radiogroup" aria-label={label} className={s.list}>
      {choices.map((c) => (
        <label key={c.value} className={s.choice} data-checked={c.value === value || undefined}>
          <input
            type="radio"
            className={s.radio}
            name={name}
            value={c.value}
            checked={c.value === value}
            onChange={() => {
              onChange(c.value);
            }}
          />
          <span className={s.text}>
            <span className={s.title}>
              {c.title}
              {c.aside}
            </span>
            {c.description && <span className={s.description}>{c.description}</span>}
          </span>
        </label>
      ))}
    </div>
  );
}

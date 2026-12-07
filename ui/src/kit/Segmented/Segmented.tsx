import { Toggle } from "@base-ui/react/toggle";
import { ToggleGroup } from "@base-ui/react/toggle-group";
import s from "./Segmented.module.css";

export interface SegmentedOption<V extends string> {
  value: V;
  label: string;
}

export interface SegmentedProps<V extends string> {
  /** Names the group for screen readers. */
  label: string;
  options: readonly SegmentedOption<V>[];
  value: V;
  onChange: (value: V) => void;
  /** Shows the choice, which cannot be changed. */
  disabled?: boolean;
}

/** A row of mutually exclusive choices, one always chosen, as a filter. */
export function Segmented<V extends string>({
  label,
  options,
  value,
  onChange,
  disabled = false,
}: SegmentedProps<V>) {
  return (
    <ToggleGroup
      className={s.group}
      aria-label={label}
      disabled={disabled}
      value={[value]}
      onValueChange={(next) => {
        // Pressing the chosen option again would leave none chosen.
        const chosen = options.find((o) => o.value === next[0]);
        if (chosen) onChange(chosen.value);
      }}
    >
      {options.map((o) => (
        <Toggle key={o.value} value={o.value} className={s.option}>
          {o.label}
        </Toggle>
      ))}
    </ToggleGroup>
  );
}

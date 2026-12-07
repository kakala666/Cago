import type { CSSProperties } from "react";
import s from "./Meter.module.css";

export interface MeterProps {
  /** What it measures, for assistive technology. */
  label: string;
  /** How much is used; may exceed max, which the bar shows full and marked. */
  value: number;
  max: number;
  /** The amount in words, as read out, e.g. "12.3 GiB of 100 GiB". */
  valueText: string;
}

/** How much of something is used, as a bar: a disk's space, say. */
export function Meter({ label, value, max, valueText }: MeterProps) {
  const ratio = max > 0 ? value / max : 0;
  const shown = Math.min(Math.max(ratio, 0), 1);
  return (
    <div
      className={s.meter}
      role="meter"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(shown * 100)}
      aria-valuetext={valueText}
      data-over={ratio > 1 || undefined}
      style={{ "--meter-fill": String(shown) } as CSSProperties}
    >
      <div className={s.fill} />
    </div>
  );
}

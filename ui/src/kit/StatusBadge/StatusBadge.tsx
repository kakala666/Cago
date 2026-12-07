import { BusyIcon, DotIcon, ErrorIcon } from "../icons";
import s from "./StatusBadge.module.css";

/**
 * A generic status; features map their own states onto these. Each has its
 * own shape as well as colour, so it reads without colour.
 */
export type StatusTone = "running" | "busy" | "error" | "stopped";

export interface StatusBadgeProps {
  tone: StatusTone;
  /** The status in words, always shown. */
  label: string;
}

const shapes = {
  running: () => <DotIcon size="sm" filled />,
  busy: () => <BusyIcon size="sm" />,
  error: () => <ErrorIcon size="sm" />,
  stopped: () => <DotIcon size="sm" />,
} satisfies Record<StatusTone, () => React.JSX.Element>;

export function StatusBadge({ tone, label }: StatusBadgeProps) {
  const Shape = shapes[tone];
  return (
    <span className={s.badge} data-tone={tone}>
      <span className={s.shape}>
        <Shape />
      </span>
      {label}
    </span>
  );
}

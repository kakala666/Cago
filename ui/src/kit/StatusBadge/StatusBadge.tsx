import { BusyIcon, DotIcon, ErrorIcon, WarningIcon } from "../icons";
import s from "./StatusBadge.module.css";

/**
 * A generic status; features map their own states onto these. Each has its
 * own shape as well as colour, so it reads without colour.
 */
export type StatusTone = "running" | "busy" | "warning" | "error" | "stopped";

export interface StatusBadgeProps {
  tone: StatusTone;
  /** The status in words, always shown. */
  label: string;
  /** Makes the badge a link to where the status is explained. */
  href?: string;
}

const shapes = {
  running: () => <DotIcon size="sm" filled />,
  busy: () => <BusyIcon size="sm" />,
  warning: () => <WarningIcon size="sm" />,
  error: () => <ErrorIcon size="sm" />,
  stopped: () => <DotIcon size="sm" />,
} satisfies Record<StatusTone, () => React.JSX.Element>;

export function StatusBadge({ tone, label, href }: StatusBadgeProps) {
  const Shape = shapes[tone];
  const content = (
    <>
      <span className={s.shape}>
        <Shape />
      </span>
      {label}
    </>
  );
  return href === undefined ? (
    <span className={s.badge} data-tone={tone}>
      {content}
    </span>
  ) : (
    <a className={s.badge} data-tone={tone} href={href}>
      {content}
    </a>
  );
}
